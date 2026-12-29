package store

import (
	"time"
)

// Share is a folder other computers can open over SMB. Who may open it follows
// from the folders each user was given.
type Share struct {
	Name     string `json:"name"`
	Path     string `json:"path"`
	ReadOnly bool   `json:"readOnly"`
	Guest    string `json:"guest"` // "", read or write: what works without a password
	// For is the user who made it with Instant Mount. Nobody else can open it.
	For string `json:"for,omitempty"`
}

// Computer is a machine that backs itself up to a private space on this server.
type Computer struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	System   string `json:"system"` // mac, windows or linux
	Path     string `json:"path"`
	LimitGB  int    `json:"limitGB"` // 0 is no limit
	Login    string `json:"login"`
	Password string `json:"password"` // made here, shown in the setup instructions
	WarnDays int    `json:"warnDays"`

	Added time.Time `json:"added"`
	Used  int64     `json:"used"` // bytes at the last look
	Last  time.Time `json:"last"` // when the computer last wrote something
}

// Schedule says when something runs, in the server's time zone.
type Schedule struct {
	Every   string `json:"every"` // hour, day, week, month or never
	Hour    int    `json:"hour"`
	Minute  int    `json:"minute"`
	Weekday int    `json:"weekday"` // 0 is Sunday
	Day     int    `json:"day"`     // of the month, 1 to 28
}

func (s Schedule) OK() bool {
	switch s.Every {
	case "hour", "day", "week", "month", "never":
	default:
		return false
	}
	return s.Hour >= 0 && s.Hour < 24 && s.Minute >= 0 && s.Minute < 60 && s.Weekday >= 0 && s.Weekday < 7 &&
		(s.Every != "month" || s.Day >= 1 && s.Day <= 28)
}

// Latest is the last planned moment that isn't after now.
func (s Schedule) Latest(now time.Time) time.Time {
	y, mo, d := now.Date()
	at := func(day int) time.Time { return time.Date(y, mo, day, s.Hour, s.Minute, 0, 0, now.Location()) }
	switch s.Every {
	case "hour":
		t := time.Date(y, mo, d, now.Hour(), s.Minute, 0, 0, now.Location())
		if t.After(now) {
			t = t.Add(-time.Hour)
		}
		return t
	case "day":
		if t := at(d); !t.After(now) {
			return t
		}
		return at(d - 1)
	case "week":
		back := (int(now.Weekday()) - s.Weekday + 7) % 7
		if t := at(d - back); !t.After(now) {
			return t
		}
		return at(d - back - 7)
	case "month":
		if t := at(s.Day); !t.After(now) {
			return t
		}
		return time.Date(y, mo-1, s.Day, s.Hour, s.Minute, 0, 0, now.Location())
	}
	return time.Time{}
}

// Period is roughly how long there is between two runs.
func (s Schedule) Period() time.Duration {
	const day = 24 * time.Hour
	return map[string]time.Duration{"hour": time.Hour, "day": day, "week": 7 * day, "month": 31 * day}[s.Every]
}

// Run is the outcome of one backup, update or check.
type Run struct {
	Started  time.Time `json:"started"`
	Finished time.Time `json:"finished"`
	Status   string    `json:"status"` // running, done, partial, failed, waiting or ""
	Message  string    `json:"message"`
}

// Remote is another computer reached over SSH.
type Remote struct {
	Host string `json:"host"`
	Port int    `json:"port"`
	User string `json:"user"`
}

// Backup copies folders of this server somewhere else on a schedule.
type Backup struct {
	ID       string   `json:"id"`
	Name     string   `json:"name"`
	Sources  []string `json:"sources"`
	Exclude  []string `json:"exclude"`
	Dest     string   `json:"dest"`
	Remote   *Remote  `json:"remote,omitempty"`
	Versions bool     `json:"versions"` // dated versions instead of one copy
	Keep     int      `json:"keep"`     // versions; 0 thins them out by age
	Schedule Schedule `json:"schedule"`
	Paused   bool     `json:"paused"`
	Eject    bool     `json:"eject"` // unmount the disk afterwards

	// Needs are the mounts the sources had when the backup was set up. Without
	// them a source looks empty, and the copy would be emptied too.
	Needs []string `json:"needs"`
	// Mount is where the destination's disk is mounted, "" for the system disk.
	Mount string `json:"mount"`

	Added   time.Time `json:"added"`
	Last    Run       `json:"last"`
	Success time.Time `json:"success"` // start of the last run that worked
}

// ParityDisk is a disk in the SnapRAID setup.
type ParityDisk struct {
	Name string `json:"name"` // d1, d2, ... for data; parity, 2-parity, ... for parity
	Path string `json:"path"`
	// Was is the folder of the lost disk that this one is being filled for.
	Was string `json:"was,omitempty"`
}

// Parity is the SnapRAID setup.
type Parity struct {
	Data     []ParityDisk `json:"data"`
	Parity   []ParityDisk `json:"parity"`
	Schedule Schedule     `json:"schedule"`
	// MaxGone stops the nightly update when more files than this were deleted
	// or changed, as that may be an accident the old parity can still undo.
	MaxGone int  `json:"maxGone"`
	Scrub   bool `json:"scrub"` // also re-check part of the disks every week

	Added    time.Time `json:"added"`
	Sync     Run       `json:"sync"`
	Scrubbed Run       `json:"scrubbed"`
	Success  time.Time `json:"success"`
	Damaged  bool      `json:"damaged"` // the last check found errors
}

// Notify is where alerts go besides the desktop.
type Notify struct {
	Ntfy string `json:"ntfy"` // the address of an ntfy topic

	SMTPHost     string `json:"smtpHost"`
	SMTPPort     int    `json:"smtpPort"`
	SMTPUser     string `json:"smtpUser"`
	SMTPPassword string `json:"smtpPassword"`
	From         string `json:"from"`
	To           string `json:"to"`

	Quiet bool `json:"quiet"` // leave warnings on the desktop, send only errors
}

// Known is an alert that was already reported.
type Known struct {
	Since     time.Time `json:"since"`
	Title     string    `json:"title"`
	Sent      bool      `json:"sent"`
	Dismissed bool      `json:"dismissed"`
}
