// Package store keeps Stevedore95's own settings in one JSON file.
package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sync"
	"time"
)

// Shortcut overrides how a container appears on the desktop, keyed by container name.
type Shortcut struct {
	Title  string `json:"title,omitempty"`
	Icon   string `json:"icon,omitempty"`
	URL    string `json:"url,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// Settings are the values the Settings app can change.
type Settings struct {
	ServerName   string `json:"serverName"`
	StacksDir    string `json:"stacksDir"`
	MediaDir     string `json:"mediaDir"`
	TerminalUser string `json:"terminalUser"`
	// Sounds holds a file from the sounds folder for each event; "" is silence.
	Sounds map[string]string `json:"sounds"`
}

type Config struct {
	Settings  Settings            `json:"settings"`
	Shortcuts map[string]Shortcut `json:"shortcuts"`
	Users     []User              `json:"users"`
	// Welcome opens the Setup Wizard when an admin logs in. Only a new server has it.
	Welcome   bool             `json:"welcome,omitempty"`
	SetupCode string           `json:"setupCode,omitempty"`
	Logins    map[string]Login `json:"logins"` // by sha256(token)
	// Mines holds the best Minesweeper times in ms, by level and user ID.
	Mines map[string]map[string]int `json:"mines,omitempty"`

	// Erasing allows formatting disks and making arrays. Only the owner can change it.
	Erasing   bool       `json:"erasing,omitempty"`
	Shares    []Share    `json:"shares,omitempty"`
	Computers []Computer `json:"computers,omitempty"`
	Backups   []Backup   `json:"backups,omitempty"`
	Parity    *Parity    `json:"parity,omitempty"`
	Notify    Notify     `json:"notify,omitzero"`
	Updater   Updater    `json:"updater,omitzero"`
	// Programs were added with the Program Installer, by ID.
	Programs map[string]Program `json:"programs,omitempty"`
	// Desktops holds the folder with the files on the desktop, by terminal account.
	Desktops map[string]string `json:"desktops,omitempty"`
	// Known holds the current alerts by their ID.
	Known map[string]Known `json:"known,omitempty"`
}

// Updater is how updates are found and installed.
type Updater struct {
	Manager string `json:"manager,omitempty"` // package manager for the system
	Every   int    `json:"every,omitempty"`   // hours between checks; 0 is the default, -1 only on request
}

type Store struct {
	mu   sync.Mutex
	path string
	raw  []byte
	mod  time.Time // of the file raw was read from
}

func Open(dir string, defaults Settings) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "config.json")}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, s.Update(func(c *Config) error { c.Settings, c.Welcome = defaults, true; return nil })
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &Config{}); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", s.path, err)
	}
	s.raw = raw
	return s, s.addUsers()
}

// addUsers converts a server from before there were users. Its password becomes
// the owner's, who picks a name at the next login.
func (s *Store) addUsers() error {
	var old struct {
		PasswordHash string
		Settings     Prefs
		Positions    map[string][2]int
	}
	if err := json.Unmarshal(s.raw, &old); err != nil || old.PasswordHash == "" {
		return err
	}
	if err := WriteFile(s.path+".before-users", s.raw, 0o600); err != nil {
		return err
	}
	return s.Update(func(c *Config) error {
		if len(c.Users) == 0 {
			u := NewUser("", Owner, old.PasswordHash)
			u.Prefs = old.Settings
			if old.Positions != nil {
				u.Positions = old.Positions
			}
			c.Users = []User{u}
		}
		return nil
	})
}

// refresh picks up changes made by another copy of the program, such as
// "stevedore95 -reset-password" while the service is running.
func (s *Store) refresh() {
	st, err := os.Stat(s.path)
	if err != nil || st.ModTime().Equal(s.mod) {
		return
	}
	if raw, err := os.ReadFile(s.path); err == nil && json.Unmarshal(raw, &Config{}) == nil {
		s.raw, s.mod = raw, st.ModTime()
	}
}

func (s *Store) decode() Config {
	c := Config{}
	if s.raw != nil {
		json.Unmarshal(s.raw, &c)
	}
	if c.Shortcuts == nil {
		c.Shortcuts = map[string]Shortcut{}
	}
	if c.Logins == nil {
		c.Logins = map[string]Login{}
	}
	return c
}

// Get returns a private copy, so callers can never race on its maps.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	return s.decode()
}

// Update applies fn and saves. Nothing changes if fn returns an error.
func (s *Store) Update(fn func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.refresh()
	c := s.decode()
	if err := fn(&c); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(c, "", "  ")
	if err != nil {
		return err
	}
	if err := WriteFile(s.path, raw, 0o600); err != nil {
		return err
	}
	s.raw = raw
	if st, err := os.Stat(s.path); err == nil {
		s.mod = st.ModTime()
	}
	return nil
}

// WriteFile replaces path atomically, so a power cut never leaves half a file.
func WriteFile(path string, data []byte, mode os.FileMode) error {
	f, err := os.CreateTemp(filepath.Dir(path), ".stevedore95-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(data)
	if err == nil {
		err = f.Chmod(mode)
	}
	if err == nil {
		err = f.Sync()
	}
	if cerr := f.Close(); err == nil {
		err = cerr
	}
	if err != nil {
		return err
	}
	if err := os.Rename(f.Name(), path); err != nil {
		return err
	}
	// Without this, a power cut could still bring the old file back.
	if d, err := os.Open(filepath.Dir(path)); err == nil {
		_ = d.Sync() // not every filesystem can do this
		d.Close()
	}
	return nil
}
