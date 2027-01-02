package server

import (
	"errors"
	"net/http"
	"os/user"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/agents"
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
	if a, b := who(r).Prefs, in.Prefs; a.NameColour != b.NameColour || a.MessagesOff != b.MessagesOff || a.MessagesForMe != b.MessagesForMe || a.MessagesNoAgents != b.MessagesNoAgents {
		defer s.messages.Touch()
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
		in.Settings = s.Store.Get().Settings.Fill()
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
	if in.Settings = in.Settings.Fill(); in.RecycleDays < -1 || in.RecycleDays > 365 {
		return nil, bad("the Recycle Bin can keep items for 1 to 365 days")
	}
	if in.SessionDays < -1 || in.SessionDays > 365 {
		return nil, bad("sessions can be kept for 1 to 365 days")
	}
	if in.ModelServer, err = agents.ModelAddress(in.ModelServer); err != nil {
		return nil, bad(err.Error())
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
