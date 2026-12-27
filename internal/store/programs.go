package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// ManifestFile describes a program that others made for Stevedore95; see docs/programs.md.
const ManifestFile = "stevedore95.json"

// Manifest is what a program says about itself.
type Manifest struct {
	ID          string `json:"id"`
	Name        string `json:"name"`
	Version     string `json:"version"`
	Author      string `json:"author,omitempty"`
	Description string `json:"description,omitempty"`
	Website     string `json:"website,omitempty"`
	Icon        string `json:"icon,omitempty"`  // a picture in the program's folder
	Words       string `json:"words,omitempty"` // more words to find it with

	Translations map[string]Translation `json:"translations,omitempty"` // by language, such as "de"

	// What starting it does: exactly one of these.
	Window    *ProgramWindow `json:"window,omitempty"`
	Terminal  string         `json:"terminal,omitempty"`  // a command in a terminal window
	Graphical string         `json:"graphical,omitempty"` // a command that opens windows of its own, shown in the Viewer

	Packages  []string `json:"packages,omitempty"` // of Ubuntu, installed first
	Install   string   `json:"install,omitempty"`  // scripts in the program's folder
	Uninstall string   `json:"uninstall,omitempty"`
	Service   *Service `json:"service,omitempty"`
	Root      bool     `json:"root,omitempty"`  // scripts, service and commands run as root
	Users     string   `json:"users,omitempty"` // admin or all
}

type Translation struct {
	Name        string `json:"name,omitempty"`
	Description string `json:"description,omitempty"`
}

type ProgramWindow struct {
	Page   string `json:"page"`
	Width  int    `json:"width,omitempty"`
	Height int    `json:"height,omitempty"`
	Fixed  bool   `json:"fixed,omitempty"` // can't be resized
}

// Service is a command that keeps running and answers HTTP for the program's page.
type Service struct {
	Command string `json:"command"`
	Port    bool   `json:"port,omitempty"` // listens on $PORT instead of the socket $SOCKET
}

// UnmarshalJSON also takes just the command.
func (s *Service) UnmarshalJSON(raw []byte) error {
	if json.Unmarshal(raw, &s.Command) == nil {
		return nil
	}
	type plain Service
	return json.Unmarshal(raw, (*plain)(s))
}

// Program is an installed program. The manifest is kept here, where the
// program itself can't change what it was allowed to do.
type Program struct {
	Manifest
	Source    string    `json:"source"`
	Installed time.Time `json:"installed"`
}

var (
	programID   = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,29}$`)
	packageName = regexp.MustCompile(`^[a-z0-9][a-z0-9.+-]+$`)
)

// ParseManifest reads and checks a manifest.
func ParseManifest(raw []byte) (Manifest, error) {
	var m Manifest
	if err := json.Unmarshal(raw, &m); err != nil {
		return m, fmt.Errorf("%s can't be read: %w", ManifestFile, err)
	}
	return m, m.Check()
}

func plain(s string, most int) bool {
	return utf8.RuneCountInString(s) <= most && !strings.ContainsFunc(s, unicode.IsControl)
}

// Check refuses a manifest the desktop couldn't use.
func (m *Manifest) Check() error {
	if !programID.MatchString(m.ID) {
		return errors.New(`"id" must have 2 to 30 lower-case letters, digits or dashes`)
	}
	if m.Name == "" || !plain(m.Name, 40) {
		return errors.New(`"name" must have 1 to 40 characters`)
	}
	if m.Version == "" || !plain(m.Version, 30) {
		return errors.New(`"version" must have 1 to 30 characters`)
	}
	if !plain(m.Author, 80) || !plain(m.Words, 300) || utf8.RuneCountInString(m.Description) > 1000 {
		return errors.New(`"author", "words" or "description" is too long`)
	}
	if m.Website != "" && !strings.HasPrefix(m.Website, "https://") && !strings.HasPrefix(m.Website, "http://") {
		return errors.New(`"website" must start with https://`)
	}
	n := 0
	for _, on := range []bool{m.Window != nil, m.Terminal != "", m.Graphical != ""} {
		if on {
			n++
		}
	}
	if n != 1 {
		return errors.New(`it needs exactly one of "window", "terminal" and "graphical"`)
	}
	files := []string{m.Icon, m.Install, m.Uninstall}
	if m.Window != nil {
		if m.Window.Page == "" {
			return errors.New(`"window" needs a "page"`)
		}
		if w, h := m.Window.Width, m.Window.Height; w < 0 || w > 4000 || h < 0 || h > 4000 {
			return errors.New("the window can't be larger than 4000 pixels")
		}
		files = append(files, m.Window.Page)
	}
	for _, f := range files {
		if f != "" && (!fs.ValidPath(f) || path.Clean(f) == ".") {
			return fmt.Errorf("%q must be a file in the program's folder, without ./ in front", f)
		}
	}
	for _, p := range m.Packages {
		if !packageName.MatchString(p) {
			return fmt.Errorf("%q isn't the name of a package", p)
		}
	}
	if m.Service != nil && m.Service.Command == "" {
		return errors.New(`"service" needs a "command"`)
	}
	if !slices.Contains([]string{"", "admin", "all"}, m.Users) {
		return errors.New(`"users" must be "admin" or "all"`)
	}
	if m.Users == "all" && m.Window == nil {
		return errors.New(`only programs with a "window" can be for all users`)
	}
	return nil
}

// For reports whether a user may use the program. Terminals and the Viewer are for admins only.
func (m *Manifest) For(u *User) bool { return u.IsAdmin() || m.Users == "all" && m.Window != nil }
