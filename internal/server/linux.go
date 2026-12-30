package server

import (
	"context"
	"log"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/sftp"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// connectSFTP gives the connection for Linux the users of the desktop, with the same rights.
func (s *Server) connectSFTP() {
	user := func(id string) *store.User { c := s.Store.Get(); return c.User(id) }
	s.SFTP.Files = s.Files
	s.SFTP.Login = func(ip, name, password string) (string, error) {
		if s.auth.blocked(ip) {
			return "", errBadLogin
		}
		c := s.Store.Get()
		u := c.UserNamed(name)
		if u == nil || !s.auth.matches(u, password) {
			s.auth.failed(ip)
			return "", errBadLogin
		}
		return u.ID, nil
	}
	s.SFTP.Allow = func(id, path string, how sftp.How) error {
		u := user(id)
		if u == nil {
			return errNoAccess
		}
		return allow(u, path, map[sftp.How]access{sftp.Read: read, sftp.Write: write, sftp.Remove: remove}[how])
	}
	s.SFTP.Roots = func(id string) (list []string, all bool) {
		u := user(id)
		if u == nil {
			return nil, false
		}
		for _, f := range u.Folders {
			list = append(list, f.Path)
		}
		return list, u.IsAdmin()
	}
	s.SFTP.Mac = func(id, path string) string {
		if u := user(id); u != nil {
			return s.onMac(u, path)
		}
		return ""
	}
}

// startSFTP brings the connection back after a restart, if it was in use.
func (s *Server) startSFTP() {
	if s.Store.Get().SFTP {
		if err := s.SFTP.Start(); err != nil {
			log.Printf("Instant Mount for Linux: %v", err)
		}
	}
}

// mountLinux turns the connection on, and says where the folder is on it.
func (s *Server) mountLinux(ctx context.Context, me *store.User, path string) (any, error) {
	path, err := files.Clean(path)
	if err != nil {
		return nil, err
	}
	if err := s.SFTP.Start(); err != nil {
		return nil, err
	}
	if !s.Store.Get().SFTP {
		if err := s.Store.Update(func(c *store.Config) error { c.SFTP = true; return nil }); err != nil {
			return nil, err
		}
	}
	return map[string]any{"port": s.SFTP.Port(), "path": path, "blocked": me.IsAdmin() && s.Shares.Closed(ctx, s.SFTP.Port())}, nil
}

func (s *Server) stopSFTP() (any, error) {
	s.SFTP.Stop()
	return nil, s.Store.Update(func(c *store.Config) error { c.SFTP = false; return nil })
}
