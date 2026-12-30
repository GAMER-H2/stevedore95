package store

import (
	"crypto/rand"
	"errors"
	"fmt"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"
)

// Roles. There is always exactly one owner: the first account, until it hands over.
const (
	Owner   = "owner"
	Admin   = "admin"
	Limited = "user"
)

// Prefs are personal to each user.
type Prefs struct {
	HideNonWeb   bool   `json:"hideNonWeb"`
	Theme        string `json:"theme"` // the ID of a theme; empty is Windows 95
	Background   string `json:"background"`
	Pattern      string `json:"pattern"`
	Clock24      bool   `json:"clock24"`
	ClockSeconds bool   `json:"clockSeconds"`
	ClockDate    string `json:"clockDate"`
	OtherZone    string `json:"otherZone"`  // shown next to the server's time in the Calendar
	WindowDrag   string `json:"windowDrag"` // theme (as the theme does it), frame (only an outline) or full
	Language     string `json:"language"`   // empty follows the browser
	Tiling       bool   `json:"tiling"`
	KeepProgress bool   `json:"keepProgress"` // the window of copying, moving and deleting stays open when all went well
	// Keys holds changed keyboard shortcuts by action; "" turns one off.
	Keys map[string]string `json:"keys"`

	Wallpaper      string `json:"wallpaper"` // a file in the user's wallpaper folder
	WallpaperFit   string `json:"wallpaperFit"`
	WallpaperSound bool   `json:"wallpaperSound"`
	Saver          string `json:"saver"`
	SaverWhen      string `json:"saverWhen"` // always or idle
	SaverMinutes   int    `json:"saverMinutes"`

	Mute   bool `json:"mute"` // system sounds
	Volume int  `json:"volume"`
	// Messages: no icon in the taskbar, also notifications of the browser, and only for messages with an @ and the user's
	// name, or none for messages from and to agents.
	MessagesOff      bool `json:"messagesOff"`
	MessagesPush     bool `json:"messagesPush"`
	MessagesForMe    bool `json:"messagesForMe"`
	MessagesNoAgents bool `json:"messagesNoAgents"`
	// MessagesCompact puts names beside messages. MessagesDays is how far agents called by the user look back in the chat.
	MessagesCompact bool `json:"messagesCompact"`
	MessagesDays    int  `json:"messagesDays"`
	// NameColour is #rrggbb, or empty for one that is chosen by itself.
	NameColour string `json:"nameColour"`
	// Pins are the programs next to the Start button.
	Pins []string `json:"pins"`
	// HiddenIcons are the icons of the desktop's own programs that aren't on it.
	HiddenIcons []string `json:"hiddenIcons"`
	// OpenWith is the program for files with an ending, such as "txt": one that comes with the desktop, or p: and the ID of another.
	OpenWith map[string]string `json:"openWith"`
}

var DefaultPrefs = Prefs{Background: "#008080", Pattern: "none", Clock24: true, WindowDrag: "theme"}.Fill()

var (
	fits      = []string{"fill", "fit", "stretch", "tile", "centre"}
	dates     = []string{"none", "day", "numbers", "date", "dayNumbers", "dayDate", "dayDateYear", "full"} // next to the clock
	ownIcons  = []string{"computer", "ie", "bin"}                                                          // web/src/desktop/Desktop.svelte
	languages = []string{"", "en-GB", "en-US", "de", "es", "fr", "ja", "ko", "zh", "wingdings"}            // web/src/lib/i18n/index.ts
	savers    = []string{"none", "bubbles", "dvd", "stars", "toasters", "mystify", "pipes"}
)

var colourRe = regexp.MustCompile(`^#[0-9a-f]{6}$`)

// Folder is a place a limited user may open.
type Folder struct {
	Path  string `json:"path"`
	Write bool   `json:"write"`
}

type User struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Role         string            `json:"role"`
	PasswordHash string            `json:"passwordHash"`
	Folders      []Folder          `json:"folders"`          // limited users only
	RunApps      bool              `json:"runApps"`          // limited users only: start, stop and restart
	Agents       bool              `json:"agents,omitempty"` // limited users only: AI agents, in a sandbox
	Prefs        Prefs             `json:"prefs"`
	Positions    map[string][2]int `json:"positions"`
}

// Fill adds values for preferences newer than the user's last save.
func (p Prefs) Fill() Prefs {
	if p.WindowDrag == "" || p.WindowDrag == "outline" { // the default before themes had a say
		p.WindowDrag = "theme"
	}
	if p.ClockDate == "" {
		p.ClockDate = "none"
	}
	if p.Keys == nil {
		p.Keys = map[string]string{}
	}
	if p.WallpaperFit == "" {
		p.WallpaperFit = "fill"
	}
	if p.Saver == "" {
		p.Saver = "none"
	}
	if p.SaverWhen == "" {
		p.SaverWhen = "always"
	}
	if p.SaverMinutes == 0 {
		p.SaverMinutes = 5
	}
	if p.Volume == 0 {
		p.Volume = 70
	}
	if p.MessagesDays == 0 {
		p.MessagesDays = 3
	}
	if p.Pins == nil {
		p.Pins = []string{}
	}
	if p.HiddenIcons == nil {
		p.HiddenIcons = []string{}
	}
	if p.OpenWith == nil {
		p.OpenWith = map[string]string{}
	}
	return p
}

// Check refuses values the desktop couldn't use.
func (p Prefs) Check() error {
	if p.Theme != "" && !programID.MatchString(p.Theme) {
		return errors.New("unknown theme")
	}
	if !slices.Contains([]string{"theme", "frame", "full"}, p.WindowDrag) {
		return errors.New("unknown way of moving windows")
	}
	if !slices.Contains(dates, p.ClockDate) {
		return errors.New("unknown way of showing the date")
	}
	if !slices.Contains(languages, p.Language) {
		return errors.New("unknown language")
	}
	if len(p.OtherZone) > 64 {
		return errors.New("unknown time zone")
	}
	if len(p.Wallpaper) > 200 || !slices.Contains(fits, p.WallpaperFit) {
		return errors.New("unknown wallpaper setting")
	}
	if !slices.Contains(savers, p.Saver) || p.SaverWhen != "always" && p.SaverWhen != "idle" {
		return errors.New("unknown screen saver")
	}
	if p.SaverMinutes < 1 || p.SaverMinutes > 999 {
		return errors.New("the screen saver can wait from 1 to 999 minutes")
	}
	if p.MessagesDays < 1 || p.MessagesDays > 30 {
		return errors.New("agents can remember from 1 to 30 days")
	}
	if p.Volume < 1 || p.Volume > 100 {
		return errors.New("the volume can be from 1 to 100")
	}
	if p.NameColour != "" && !colourRe.MatchString(p.NameColour) {
		return errors.New("a colour is # and six digits or letters from a to f, such as #008080")
	}
	if len(p.Pins) > 30 || slices.ContainsFunc(p.Pins, func(s string) bool { return s == "" || len(s) > 40 }) {
		return errors.New("too many programs on the taskbar")
	}
	if len(p.HiddenIcons) > len(ownIcons) || slices.ContainsFunc(p.HiddenIcons, func(s string) bool { return !slices.Contains(ownIcons, s) }) {
		return errors.New("unknown icon of the desktop")
	}
	if len(p.OpenWith) > 500 {
		return errors.New("too many kinds of files with a program of their own")
	}
	for k, v := range p.OpenWith {
		if k == "" || len(k) > 40 || len(v) > 40 {
			return errors.New("that ending of files is too long")
		}
	}
	if len(p.Keys) > 100 {
		return errors.New("too many keyboard shortcuts")
	}
	for k, v := range p.Keys {
		if len(k) > 40 || len(v) > 60 {
			return errors.New("that keyboard shortcut is too long")
		}
	}
	return nil
}

func (u *User) IsAdmin() bool { return u.Role == Owner || u.Role == Admin }

type Login struct {
	User    string    `json:"user"`
	Expires time.Time `json:"expires"`
}

func NewUser(name, role, hash string) User {
	return User{ID: rand.Text()[:12], Name: name, Role: role, PasswordHash: hash, Folders: []Folder{}, Prefs: DefaultPrefs, Positions: map[string][2]int{}}
}

func (c *Config) find(ok func(User) bool) *User {
	if i := slices.IndexFunc(c.Users, ok); i >= 0 {
		return &c.Users[i]
	}
	return nil
}

func (c *Config) User(id string) *User { return c.find(func(u User) bool { return u.ID == id }) }

func (c *Config) TheOwner() *User { return c.find(func(u User) bool { return u.Role == Owner }) }

// UserNamed ignores upper and lower case.
func (c *Config) UserNamed(name string) *User {
	name = strings.TrimSpace(name)
	return c.find(func(u User) bool { return name != "" && strings.EqualFold(u.Name, name) })
}

// FreeName checks a new user name. except is the account being renamed.
func (c *Config) FreeName(name, except string) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("enter a user name")
	}
	if utf8.RuneCountInString(name) > 32 || strings.ContainsFunc(name, unicode.IsControl) {
		return "", errors.New("user names can have up to 32 characters")
	}
	if u := c.UserNamed(name); u != nil && u.ID != except {
		return "", fmt.Errorf("there already is a user called %s", u.Name)
	}
	return name, nil
}

func (c *Config) EndSessions(id string) {
	for k, l := range c.Logins {
		if l.User == id {
			delete(c.Logins, k)
		}
	}
}
