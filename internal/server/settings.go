package server

import (
	"errors"
	"net/http"
	"net/url"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

var colour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)

// settings is what the Settings app sees: the server's, and the user's own.
type settings struct {
	store.Settings
	store.Prefs
}

func (s *Server) saveSettings(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[settings](r)
	if err != nil {
		return nil, err
	}
	if !colour.MatchString(in.Background) {
		return nil, bad("the background must be a colour such as #008080")
	}
	in.Prefs = in.Prefs.Fill()
	if err := in.Prefs.Check(); err != nil {
		return nil, bad(err.Error())
	}
	savePrefs := func(c *store.Config) error {
		u := c.User(who(r).ID)
		if u == nil {
			return errors.New("this account no longer exists")
		}
		u.Prefs = in.Prefs
		return nil
	}
	if !who(r).IsAdmin() { // only their own preferences
		in.Settings = s.Store.Get().Settings
		return in, s.Store.Update(savePrefs)
	}
	in.ServerName = strings.TrimSpace(in.ServerName)
	if in.ServerName == "" || len(in.ServerName) > 40 {
		return nil, bad("enter a server name of up to 40 characters")
	}
	for _, p := range []*string{&in.StacksDir, &in.MediaDir} {
		if !filepath.IsAbs(*p) || filepath.Clean(*p) == "/" {
			return nil, bad("folders must be full paths such as /opt/stacks")
		}
		*p = filepath.Clean(*p)
	}
	if in.TerminalUser != "" {
		if _, err := user.Lookup(in.TerminalUser); err != nil {
			return nil, bad("there is no account called " + in.TerminalUser)
		}
	}
	if in.ModelServer = strings.TrimRight(strings.TrimSpace(in.ModelServer), "/"); in.ModelServer != "" {
		if u, err := url.Parse(in.ModelServer); err != nil || u.Scheme != "http" && u.Scheme != "https" || u.Host == "" {
			return nil, bad("the address of the local models must start with http:// or https://")
		}
		in.ModelServer = strings.TrimSuffix(in.ModelServer, "/v1")
	}
	if in.Sounds == nil {
		in.Sounds = s.Store.Get().Settings.Sounds
	} else if err := s.checkSounds(in.Sounds); err != nil {
		return nil, err
	}
	return in, s.Store.Update(func(c *store.Config) error { c.Settings = in.Settings; return savePrefs(c) })
}

func (s *Server) savePositions(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[map[string][2]int](r)
	if err != nil {
		return nil, err
	}
	if len(in) > 2000 {
		return nil, bad("too many icons")
	}
	return nil, s.Store.Update(func(c *store.Config) error {
		if u := c.User(who(r).ID); u != nil {
			u.Positions = in
		}
		return nil
	})
}
