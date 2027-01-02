package server

import "net/http"

func (s *Server) session(_ http.ResponseWriter, r *http.Request) (any, error) {
	c := s.Store.Get()
	u := s.auth.user(bearer(r))
	return map[string]any{"setup": len(c.Users) == 0, "loggedIn": u != nil, "user": s.public(u),
		"serverName": c.Settings.ServerName, "started": s.started, "build": s.build}, nil
}

type credentials struct{ Code, Name, Password, Old string }

var errThrottled = apiError{http.StatusTooManyRequests, "too many attempts; wait five minutes"}

func (s *Server) attempt(r *http.Request, fn func(credentials) (string, error)) (any, error) {
	if s.auth.blocked(address(r)) {
		return nil, errThrottled
	}
	c, err := body[credentials](r)
	if err != nil {
		return nil, err
	}
	token, err := fn(c)
	if err != nil {
		s.auth.failed(address(r))
		return nil, err
	}
	return map[string]string{"token": token}, nil
}

func (s *Server) setup(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) { return s.auth.setup(c.Code, c.Name, c.Password) })
}

func (s *Server) login(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) {
		token, err := s.auth.login(c.Name, c.Password)
		if u := s.auth.user(token); err == nil && u != nil {
			s.learn(u.ID, c.Password)
		}
		return token, err
	})
}

func (s *Server) password(_ http.ResponseWriter, r *http.Request) (any, error) {
	return s.attempt(r, func(c credentials) (string, error) {
		token, err := s.auth.changePassword(who(r).ID, c.Old, c.Password)
		if err == nil {
			s.relogin(who(r).ID, digest(bearer(r)), digest(token))
			s.learn(who(r).ID, c.Password)
		}
		return token, err
	})
}
