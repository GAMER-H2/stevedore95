package server

import (
	"errors"
	"net/http"
	"os"
	"os/user"
	"path/filepath"
	"strconv"
	"syscall"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// HomeOf is the home folder of an account on this server; "" is root.
func HomeOf(account string) (string, error) {
	if os.Geteuid() != 0 {
		return os.UserHomeDir()
	}
	if account == "" {
		account = "root"
	}
	u, err := user.Lookup(account)
	if err != nil {
		return "", errors.New("there is no account called " + account)
	}
	return u.HomeDir, nil
}

// desktopDir is the folder whose files are on the desktop. It is in the home of
// the terminal account. A folder called Desktop that was there before belongs to
// another desktop, so it is left alone.
func (s *Server) desktopDir() (string, error) {
	if s.Home == nil {
		return "", errors.New("no home folder")
	}
	s.desktopMu.Lock()
	defer s.desktopMu.Unlock()
	c := s.Store.Get()
	account := c.Settings.TerminalUser
	dir := c.Desktops[account]
	if dir == "" {
		home, err := s.Home(account)
		if err != nil {
			return "", err
		}
		dir = filepath.Join(home, "Desktop")
		if _, err := os.Lstat(dir); err == nil {
			dir = filepath.Join(home, "Desktop_stevedore95")
		}
	}
	// It comes back if somebody deleted it.
	if err := s.Files.Mkdir(filepath.Dir(dir), filepath.Base(dir), true); err != nil {
		return "", err
	}
	if c.Desktops[account] == dir {
		return dir, nil
	}
	return dir, s.Store.Update(func(c *store.Config) error {
		if c.Desktops == nil {
			c.Desktops = map[string]string{}
		}
		c.Desktops[account] = dir
		return nil
	})
}

func (s *Server) desktop(_ http.ResponseWriter, r *http.Request) (any, error) {
	type result struct {
		Path    string        `json:"path"`
		Write   bool          `json:"write"`
		Entries []files.Entry `json:"entries"`
	}
	dir, err := s.desktopDir()
	if u := who(r); !u.IsAdmin() && (err != nil || allow(u, dir, read) != nil) {
		return result{Entries: []files.Entry{}}, nil // it is somebody else's
	}
	if err != nil {
		return nil, err
	}
	l, err := s.listing(who(r), dir)
	return result{dir, allow(who(r), dir, write) == nil, l.Entries}, err
}

// diskOf tells apart the filesystems that folders are on, to decide between moving and copying.
func diskOf(path string) (string, error) {
	path, err := files.Clean(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if s, ok := st.Sys().(*syscall.Stat_t); ok {
		return strconv.FormatUint(uint64(s.Dev), 10), nil
	}
	return "", nil
}
