package store

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"maps"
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
	Opens     []string       `json:"opens,omitempty"`     // endings of files that can be added to the command, or "*"
	Theme     *Theme         `json:"theme,omitempty"`     // or it is a look for the desktop, see docs/themes.md

	Packages  Packages `json:"packages,omitempty"` // installed first
	Install   string   `json:"install,omitempty"`  // scripts in the program's folder
	Uninstall string   `json:"uninstall,omitempty"`
	Service   *Service `json:"service,omitempty"`
	Root      bool     `json:"root,omitempty"`  // scripts, service and commands run as root
	Users     string   `json:"users,omitempty"` // admin or all
}

// Packages are lists by package manager (apt, dnf, zypper, pacman), or under "" one list for all.
type Packages map[string][]string

func (p *Packages) UnmarshalJSON(raw []byte) error {
	var all []string
	if json.Unmarshal(raw, &all) == nil {
		*p = Packages{"": all}
		return nil
	}
	var each map[string][]string
	if err := json.Unmarshal(raw, &each); err != nil {
		return errors.New(`"packages" must be a list, or have lists by package manager, such as {"apt": [], "dnf": []}`)
	}
	*p = each
	return nil
}

func (p Packages) MarshalJSON() ([]byte, error) {
	if all, ok := p[""]; ok {
		return json.Marshal(all)
	}
	return json.Marshal(map[string][]string(p))
}

func (p Packages) String() string {
	var out []string
	for _, manager := range slices.Sorted(maps.Keys(p)) {
		names := strings.Join(p[manager], ", ")
		if manager != "" {
			names = manager + ": " + names
		}
		out = append(out, names)
	}
	return strings.Join(out, "; ")
}

// For lists the packages for one package manager. It is not ok if there are packages, but none for this one.
func (p Packages) For(manager string) (names []string, ok bool) {
	if all, ok := p[""]; ok {
		return all, true
	}
	names, ok = p[manager]
	return names, ok || len(p) == 0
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

// Theme changes the look of the desktop. It has no commands of its own. All
// names are of files or folders in the theme.
type Theme struct {
	CSS        string `json:"css,omitempty"`
	Icons      string `json:"icons,omitempty"`      // folder with pictures named like the icons they replace
	Title      string `json:"title,omitempty"`      // the lettering of the logo
	Preview    string `json:"preview,omitempty"`    // for the list in Settings
	Background string `json:"background,omitempty"` // colour of an empty desktop
	StartMenu  string `json:"startMenu,omitempty"`  // 95, xp or 7
	Windows    string `json:"windows,omitempty"`    // how windows move, open and close: 95, xp or 7
	Base       string `json:"base,omitempty"`       // a built-in theme that this one changes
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
	themeColour = regexp.MustCompile(`^#[0-9a-fA-F]{6}$`)
	fileEnding  = regexp.MustCompile(`^[a-z0-9][a-z0-9_+-]{0,39}$`)
	packageName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._+-]+$`)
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
	if len(m.Opens) > 0 && m.Terminal == "" && m.Graphical == "" {
		return errors.New(`only programs with a "terminal" or "graphical" command can have "opens"`)
	}
	if len(m.Opens) > 100 {
		return errors.New(`"opens" has too many endings`)
	}
	for _, x := range m.Opens {
		if x != "*" && !fileEnding.MatchString(x) {
			return errors.New(`"opens" must be a list of endings in lower case without a dot, such as ["png", "jpg"], or ["*"]`)
		}
	}
	n := 0
	for _, on := range []bool{m.Window != nil, m.Terminal != "", m.Graphical != "", m.Theme != nil} {
		if on {
			n++
		}
	}
	if n != 1 {
		return errors.New(`it needs exactly one of "window", "terminal", "graphical" and "theme"`)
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
	if t := m.Theme; t != nil {
		if len(m.Packages) > 0 || m.Install != "" || m.Uninstall != "" || m.Service != nil || m.Root {
			return errors.New("a theme can't have packages, scripts or a service")
		}
		if t.CSS == "" && t.Icons == "" && t.Base == "" {
			return errors.New(`"theme" needs "css" or "icons"`)
		}
		if t.Background != "" && !themeColour.MatchString(t.Background) {
			return errors.New(`"background" must be a colour such as #008080`)
		}
		if !slices.Contains([]string{"", "95", "xp", "7"}, t.StartMenu) {
			return errors.New(`"startMenu" must be "95", "xp" or "7"`)
		}
		if !slices.Contains([]string{"", "95", "xp", "7"}, t.Windows) {
			return errors.New(`"windows" must be "95", "xp" or "7"`)
		}
		files = append(files, t.CSS, t.Icons, t.Title, t.Preview)
	}
	for _, f := range files {
		if f != "" && (!fs.ValidPath(f) || path.Clean(f) == ".") {
			return fmt.Errorf("%q must be a file in the program's folder, without ./ in front", f)
		}
	}
	for manager, names := range m.Packages {
		if !slices.Contains([]string{"", "apt", "dnf", "zypper", "pacman"}, manager) {
			return fmt.Errorf("\"packages\" can have apt, dnf, zypper and pacman, not %q", manager)
		}
		for _, p := range names {
			if !packageName.MatchString(p) {
				return fmt.Errorf("%q isn't the name of a package", p)
			}
		}
	}
	if m.Service != nil && m.Service.Command == "" {
		return errors.New(`"service" needs a "command"`)
	}
	if !slices.Contains([]string{"", "admin", "all"}, m.Users) {
		return errors.New(`"users" must be "admin" or "all"`)
	}
	if m.Users == "all" && m.Window == nil && m.Theme == nil {
		return errors.New(`only programs with a "window" can be for all users`)
	}
	return nil
}

// For reports whether a user may use the program. Themes are for everyone; terminals and the Viewer are for admins only.
func (m *Manifest) For(u *User) bool {
	return u.IsAdmin() || m.Theme != nil || m.Users == "all" && m.Window != nil
}
