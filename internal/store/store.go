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
	HideNonWeb   bool   `json:"hideNonWeb"`
	Background   string `json:"background"`
	Pattern      string `json:"pattern"`
	Clock24      bool   `json:"clock24"`
}

type Config struct {
	Settings     Settings             `json:"settings"`
	Shortcuts    map[string]Shortcut  `json:"shortcuts"`
	Positions    map[string][2]int    `json:"positions"`
	PasswordHash string               `json:"passwordHash,omitempty"`
	SetupCode    string               `json:"setupCode,omitempty"`
	Sessions     map[string]time.Time `json:"sessions"` // sha256(token) -> expiry
}

type Store struct {
	mu   sync.Mutex
	path string
	raw  []byte
}

func Open(dir string, defaults Settings) (*Store, error) {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return nil, err
	}
	s := &Store{path: filepath.Join(dir, "config.json")}
	raw, err := os.ReadFile(s.path)
	if errors.Is(err, fs.ErrNotExist) {
		return s, s.Update(func(c *Config) error { c.Settings = defaults; return nil })
	}
	if err != nil {
		return nil, err
	}
	if err := json.Unmarshal(raw, &Config{}); err != nil {
		return nil, fmt.Errorf("%s is damaged: %w", s.path, err)
	}
	s.raw = raw
	return s, nil
}

func (s *Store) decode() Config {
	c := Config{}
	if s.raw != nil {
		json.Unmarshal(s.raw, &c)
	}
	if c.Shortcuts == nil {
		c.Shortcuts = map[string]Shortcut{}
	}
	if c.Positions == nil {
		c.Positions = map[string][2]int{}
	}
	if c.Sessions == nil {
		c.Sessions = map[string]time.Time{}
	}
	return c
}

// Get returns a private copy, so callers can never race on its maps.
func (s *Store) Get() Config {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.decode()
}

// Update applies fn and saves. Nothing changes if fn returns an error.
func (s *Store) Update(fn func(*Config) error) error {
	s.mu.Lock()
	defer s.mu.Unlock()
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
	return os.Rename(f.Name(), path)
}
