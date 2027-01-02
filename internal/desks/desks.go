// Package desks keeps the sessions: the open windows of a user in one browser, and the terminals that belong to them. They
// go on when the browser is closed, and are there again when it comes back.
package desks

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/term"
)

// MaxState is how large the saved windows of a session can be.
const MaxState = 8 << 20

const perUser = 40

// Desk is one session.
type Desk struct {
	ID      string    `json:"id"`
	User    string    `json:"user"`
	Machine string    `json:"machine"` // what its browser calls itself
	Name    string    `json:"name"`    // of the browser, such as "Firefox on Linux"
	Login   string    `json:"login"`   // the last login that used it
	Created time.Time `json:"created"`
	Seen    time.Time `json:"seen"` // when its browser was there last
	// Rev counts the changes of State, which only the desktop understands.
	Rev   int64           `json:"rev"`
	State json.RawMessage `json:"state,omitempty"`
}

type desk struct {
	Desk
	here   bool
	shells map[string]*shell
	timer  *time.Timer
}

type shell struct {
	*term.Shell
	id, kind string
	started  time.Time
	shown    int // browsers that show it
	left     time.Time
}

type Service struct {
	Dir string
	// Keep reports whether sessions go on without their browser, and Days for how long.
	Keep func() bool
	Days func() int
	// Gone is called after a session ended.
	Gone func(id string)

	mu   sync.Mutex
	list map[string]*desk
}

var ErrNone = errors.New("this session doesn't exist any more")

// Start reads the sessions from before.
func (s *Service) Start() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.list = map[string]*desk{}
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	names, _ := filepath.Glob(filepath.Join(s.Dir, "*.json"))
	for _, name := range names {
		raw, err := os.ReadFile(name)
		d := &desk{shells: map[string]*shell{}}
		if err == nil {
			err = json.Unmarshal(raw, &d.Desk)
		}
		if err != nil || d.file(s.Dir) != name {
			log.Printf("A session can't be read: %s: %v", name, err)
			continue
		}
		s.list[d.ID] = d
	}
	return nil
}

func (d *desk) file(dir string) string { return filepath.Join(dir, d.ID+".json") }

// Open finds the session of a user in a browser, or makes one.
func (s *Service) Open(user, machine, name, login string) Desk {
	s.mu.Lock()
	defer s.mu.Unlock()
	var d *desk
	mine := []*desk{}
	for _, x := range s.list {
		if x.User != user {
			continue
		}
		if x.Machine == machine {
			d = x
		} else if !x.here {
			mine = append(mine, x)
		}
	}
	if d == nil {
		d = &desk{Desk: Desk{ID: rand.Text(), User: user, Machine: machine, Created: time.Now()}, shells: map[string]*shell{}}
		s.list[d.ID] = d
		if len(mine) >= perUser { // browsers that never keep anything come as a new one each time
			s.end(slices.MinFunc(mine, func(a, b *desk) int { return a.Seen.Compare(b.Seen) }))
		}
	}
	d.Name, d.Login, d.Seen, d.here = name, login, time.Now(), true
	s.write(d)
	return d.Desk
}

// write saves a session to the disk a little later. The caller holds the lock.
func (s *Service) write(d *desk) {
	if d.timer == nil {
		d.timer = time.AfterFunc(3*time.Second, func() {
			s.mu.Lock()
			defer s.mu.Unlock()
			if s.list[d.ID] == d {
				s.flush(d)
			}
		})
	}
}

func (s *Service) flush(d *desk) {
	if d.timer != nil {
		d.timer.Stop()
		d.timer = nil
	}
	if !s.Keep() {
		os.Remove(d.file(s.Dir))
		return
	}
	raw, err := json.Marshal(d.Desk)
	if err == nil {
		err = store.WriteFile(d.file(s.Dir), raw, 0o600)
	}
	if err != nil {
		log.Printf("A session can't be saved: %v", err)
	}
}

// Flush saves all sessions now, before Stevedore95 stops.
func (s *Service) Flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		if d.here {
			d.Seen = time.Now()
		}
		s.flush(d)
	}
}

// Save keeps the windows of a session. shells are the terminals in them: others that nobody looks at were closed.
func (s *Service) Save(id string, rev int64, state json.RawMessage, shells []string) error {
	if len(state) > MaxState || !json.Valid(state) {
		return errors.New("these windows can't be kept")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.list[id]
	if d == nil {
		return ErrNone
	}
	d.Rev, d.State, d.Seen = rev, slices.Clone(state), time.Now()
	s.write(d)
	for name, x := range d.shells {
		if !slices.Contains(shells, name) && x.shown == 0 && time.Since(x.left) > 10*time.Second {
			delete(d.shells, name)
			go x.End()
		}
	}
	return nil
}

// Leave is for when the browser of a session went away. One with nothing in it isn't kept.
func (s *Service) Leave(id string, empty bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.list[id]
	if d == nil {
		return
	}
	d.here, d.Seen = false, time.Now()
	if empty && len(d.shells) == 0 {
		s.end(d)
		return
	}
	s.write(d)
}

// end forgets a session and stops what runs in it. The caller holds the lock.
func (s *Service) end(d *desk) {
	delete(s.list, d.ID)
	if d.timer != nil {
		d.timer.Stop()
	}
	os.Remove(d.file(s.Dir))
	for _, x := range d.shells {
		go x.End()
	}
	d.shells = map[string]*shell{}
	if s.Gone != nil {
		go s.Gone(d.ID)
	}
}

// End closes a session for good.
func (s *Service) End(id string) (Desk, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.list[id]
	if d == nil {
		return Desk{}, ErrNone
	}
	s.end(d)
	return d.Desk, nil
}

// EndShells stops the terminals of sessions but keeps their windows.
func (s *Service) EndShells(which func(Desk) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		if which(d.Desk) {
			for name, x := range d.shells {
				delete(d.shells, name)
				go x.End()
			}
		}
	}
}

// Relogin follows a login that got another token.
func (s *Service) Relogin(old, now string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		if d.Login == old {
			d.Login = now
			s.write(d)
		}
	}
}

// Of finds the session with this ID, if it belongs to the user.
func (s *Service) Of(id, user string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.list[id]
	return d != nil && d.User == user
}

// View is a session as it is listed.
type View struct {
	Desk
	Here    bool     `json:"here"`
	Running []string `json:"running"` // programs in its terminals
	Shells  int      `json:"shells"`
}

// List has the newest first.
func (s *Service) List() []View {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []View{}
	for _, d := range s.list {
		v := View{Desk: d.Desk, Here: d.here, Running: []string{}}
		v.State = nil
		for _, x := range d.shells {
			if x.Done() {
				continue
			}
			v.Shells++
			if name := x.Busy(); name != "" {
				v.Running = append(v.Running, name)
			}
		}
		slices.Sort(v.Running)
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b View) int {
		if a.Here != b.Here {
			if a.Here {
				return -1
			}
			return 1
		}
		return cmp.Or(b.Seen.Compare(a.Seen), cmp.Compare(a.ID, b.ID))
	})
	return out
}

// Sweep ends sessions that were away for too long, and terminals of users who may not have them any more.
func (s *Service) Sweep(now time.Time, may func(d Desk, kind string) bool, exists func(user string) bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	keep, days := s.Keep(), s.Days()
	for _, d := range s.list {
		away := now.Sub(d.Seen)
		if !exists(d.User) || !d.here && (!keep && away > time.Minute || days > 0 && away > time.Duration(days)*24*time.Hour) {
			s.end(d)
			continue
		}
		for name, x := range d.shells {
			if !may(d.Desk, x.kind) {
				delete(d.shells, name)
				go x.End()
			}
		}
	}
}

// --- terminals

// Shell finds a terminal of a session, or starts one. kind says what it is for.
func (s *Service) Shell(id, name, kind string, size term.Size, start func() (*exec.Cmd, func(), error)) (sh *term.Shell, done func(), err error) {
	s.mu.Lock()
	d := s.list[id]
	if d == nil {
		s.mu.Unlock()
		return nil, nil, ErrNone
	}
	x := d.shells[name]
	if x != nil && x.kind != kind {
		s.mu.Unlock()
		return nil, nil, errors.New("bad terminal")
	}
	s.mu.Unlock()
	if x == nil {
		cmd, after, err := start()
		if err != nil {
			return nil, nil, err
		}
		t, err := term.Start(cmd, size)
		if err != nil {
			if after != nil {
				after()
			}
			return nil, nil, errors.New("could not start: " + err.Error())
		}
		if after != nil {
			go func() { t.Wait(); after() }()
		}
		x = &shell{Shell: t, id: name, kind: kind, started: time.Now()}
		s.mu.Lock()
		if s.list[id] != d || d.shells[name] != nil { // it ended in the meantime, or was started twice
			s.mu.Unlock()
			go t.End()
			return nil, nil, ErrNone
		}
		d.shells[name] = x
		s.mu.Unlock()
	}
	s.mu.Lock()
	x.shown++
	s.mu.Unlock()
	return x.Shell, func() {
		s.mu.Lock()
		defer s.mu.Unlock()
		x.shown--
		x.left = time.Now()
		if !s.Keep() && x.shown == 0 && d.shells[name] == x {
			delete(d.shells, name)
			go x.End()
		}
	}, nil
}

// EndShell stops one terminal, whose window was closed.
func (s *Service) EndShell(id, name string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if d := s.list[id]; d != nil && d.shells[name] != nil {
		go d.shells[name].End()
		delete(d.shells, name)
	}
}
