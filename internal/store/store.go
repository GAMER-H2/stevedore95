// Package store keeps Stevedore95's own settings in one JSON file.
package store

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// Shortcut overrides how a container appears on the desktop, keyed by container name.
type Shortcut struct {
	Title  string `json:"title,omitempty"`
	Icon   string `json:"icon,omitempty"`
	URL    string `json:"url,omitempty"` // of the main page, before 1.3.2
	Hidden bool   `json:"hidden,omitempty"`
	Open   string `json:"open,omitempty"` // "window" or "tab"; empty follows the settings
	// Page is the key of the page that opens by default; empty is the main one. Pages are changes to the pages that were
	// found, and those the user added.
	Page  string `json:"page,omitempty"`
	Pages []Page `json:"pages,omitempty"`
}

// MainPage is the key of the page a container has without any changes.
const MainPage = "main"

type Page struct {
	Key    string `json:"key"`
	Name   string `json:"name,omitempty"`
	URL    string `json:"url,omitempty"`
	Hidden bool   `json:"hidden,omitempty"`
}

// Mine reports whether the user added the page.
func (p Page) Mine() bool { return strings.HasPrefix(p.Key, "own") }

var pageKey = regexp.MustCompile(`^(main|own[0-9]{1,3}|[0-9]{1,5})$`)

// Check refuses pages the desktop couldn't use.
func (s Shortcut) Check() error {
	if len(s.Pages) > 40 || s.Page != "" && !pageKey.MatchString(s.Page) {
		return errors.New("too many web pages")
	}
	seen := map[string]bool{}
	for _, p := range append([]Page{{Key: "", URL: s.URL}}, s.Pages...) {
		if p.Key != "" && !pageKey.MatchString(p.Key) || seen[p.Key] || len(p.Name) > 200 {
			return errors.New("that web page can't be saved")
		}
		seen[p.Key] = true
		if u, err := url.Parse(p.URL); p.URL != "" && (err != nil || u.Host == "" || u.Scheme != "http" && u.Scheme != "https") {
			return errors.New("the web address must start with http:// or https://")
		}
	}
	return nil
}

// Settings are the values the Settings app can change.
type Settings struct {
	ServerName   string `json:"serverName"`
	StacksDir    string `json:"stacksDir"`
	MediaDir     string `json:"mediaDir"`
	TerminalUser string `json:"terminalUser"`
	// AppWindows opens Docker apps in windows of the desktop rather than tabs of the browser.
	AppWindows bool `json:"appWindows"`
	// ModelServer is where agents find local models, such as those of Ollama.
	ModelServer string `json:"modelServer"`
	// Sounds holds a file from the sounds folder for each event; "" is silence.
	Sounds map[string]string `json:"sounds"`
	// RecycleDays is how long the Recycle Bin keeps items; -1 is until somebody deletes them.
	RecycleDays int `json:"recycleDays"`
	// EndSessions closes the windows and terminals of a desktop together with its browser. Without it, they stay for
	// SessionDays; -1 is until somebody ends them.
	EndSessions bool `json:"endSessions"`
	SessionDays int  `json:"sessionDays"`
}

// Fill gives values that weren't chosen their defaults.
func (s Settings) Fill() Settings {
	if s.RecycleDays == 0 {
		s.RecycleDays = 30
	}
	if s.SessionDays == 0 {
		s.SessionDays = 30
	}
	return s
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
	// SFTP is on once somebody used Instant Mount on Linux.
	SFTP    bool     `json:"sftp,omitempty"`
	Backups []Backup `json:"backups,omitempty"`
	Parity  *Parity  `json:"parity,omitempty"`
	Notify  Notify   `json:"notify,omitzero"`
	Updater Updater  `json:"updater,omitzero"`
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
	return s, nil
}

// refresh picks up changes made by another copy of the program, such as
// "stevedore95 password" while the service is running.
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
	for name, sc := range c.Shortcuts {
		if sc.URL != "" {
			sc.Pages, sc.URL = append([]Page{{Key: MainPage, URL: sc.URL}}, sc.Pages...), ""
			c.Shortcuts[name] = sc
		}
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

// Append adds a line to a file. If that fails, nothing of it stays there.
func Append(path string, line []byte) error {
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	st, err := f.Stat()
	if err == nil {
		if _, err = f.Write(append(line, '\n')); err != nil {
			f.Truncate(st.Size())
		}
	}
	return errors.Join(err, f.Close())
}

// Lines reads the lines of a file that Append wrote, of any length. After a power cut the last one may not be complete:
// it gets its end, so that the next one isn't lost with it.
func Lines(path string, each func([]byte)) error {
	f, err := os.OpenFile(path, os.O_RDWR|os.O_APPEND, 0)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	for r := bufio.NewReader(f); ; {
		line, err := r.ReadBytes('\n')
		if len(line) > 0 {
			each(line)
		}
		if errors.Is(err, io.EOF) {
			if len(line) > 0 {
				_, err = f.Write([]byte{'\n'})
				return err
			}
			return nil
		}
		if err != nil {
			return err
		}
	}
}
