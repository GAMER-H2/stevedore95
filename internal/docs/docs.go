// Package docs keeps the texts that are open in Notepad. Everybody who has the same file open works on the same text, and
// what isn't saved yet stays here while its writers are away.
//
// The editors send their changes together with the version they were made for. This package takes only those for the
// newest version and passes them on; an editor that is behind first gets what it missed, fits its changes to that, and
// sends them again.
package docs

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/watch"
)

const (
	maxLog = 20_000
	grace  = time.Minute
)

type Service struct {
	Files *files.Browser
	Watch *watch.Service
	// Dir is for the texts that aren't saved yet.
	Dir string
	// Keep reports whether texts stay for users who closed the browser.
	Keep func() bool
	// Who finds the name of a user, and the colour of it if they chose one.
	Who func(user string) (name, colour string)

	mu   sync.Mutex // before the lock of a text, if both are needed
	list map[string]*doc
}

// Member is one editor in a browser.
type Member struct {
	ID string
	// Desk is the session it belongs to.
	Desk, User string
	// May checks the rights of the user for a file.
	May func(path string, write bool) error
	// Send mustn't wait for anything.
	Send func(any)

	from, to int // the selection; to is where the cursor is
	write    bool
}

type update struct {
	By      string          `json:"clientID"`
	Changes json.RawMessage `json:"changes"`
}

type holder struct {
	User string
	left time.Time // since when nobody of that session looks; zero if somebody does
}

type doc struct {
	s  *Service
	id string

	mu       sync.Mutex
	path     string // as it was opened; empty for a new one
	real     string // without links
	sep      string
	encoding string
	text     []uint16
	saved    []uint16
	epoch    string // another one means that versions can't be compared
	version  int
	log      []update // that led to this version
	file     string   // version of the file that saved is
	conflict bool     // the file was changed by something else, and so was the text
	gone     bool     // the file was deleted
	members  map[string]*Member
	holders  map[string]*holder
	stop     func() // watching
	timer    *time.Timer
	closed   bool
}

// Open is what an editor asks for: a text it had before, or a file, or with neither an empty one.
type Open struct {
	ID, Path, Epoch string
	Version         int
	// Text is what a new one starts with.
	Text string
}

// State is what everybody with the text knows about it.
type State struct {
	Path     string `json:"path"`
	Encoding string `json:"encoding"`
	Dirty    bool   `json:"dirty"`
	Conflict bool   `json:"conflict"`
	Gone     bool   `json:"gone"`
}

// Person has the text open, or left it unsaved.
type Person struct {
	ID     string `json:"id"` // of the editor; empty for those who are away
	User   string `json:"user"`
	Name   string `json:"name"`
	Colour string `json:"colour"`
	Away   bool   `json:"away"`
	Write  bool   `json:"write"`
	From   int    `json:"from"`
	To     int    `json:"to"`
}

// Message goes to an editor.
type Message struct {
	T       string   `json:"t"`
	To      string   `json:"to"` // the editor
	ID      string   `json:"id"`
	Op      string   `json:"op"`
	Version int      `json:"version"`
	Epoch   string   `json:"epoch,omitempty"`
	Lines   []string `json:"lines,omitempty"`   // all of the text
	Windows bool     `json:"windows,omitempty"` // how its lines end
	Updates []update `json:"updates,omitempty"`
	*State
	People []Person `json:"people,omitempty"`
	By     string   `json:"by,omitempty"`
	From   int      `json:"from"`
	Cursor int      `json:"cursor"`
	Error  string   `json:"error,omitempty"`
}

// ErrNone is the answer for a text that isn't open any more.
var ErrNone = errors.New("this text isn't open any more")

// keyOf finds the file behind links. One that doesn't exist has a key as well.
func keyOf(path string) string {
	if real, err := filepath.EvalSymlinks(path); err == nil {
		return real
	}
	if dir, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		return filepath.Join(dir, filepath.Base(path))
	}
	return path
}

func (s *Service) find(ok func(*doc) bool) *doc {
	for _, d := range s.list {
		if ok(d) {
			return d
		}
	}
	return nil
}

// at is the file a text belongs to.
func (d *doc) at() string {
	d.mu.Lock()
	defer d.mu.Unlock()
	return d.real
}

// Join opens a text for an editor.
func (s *Service) Join(m *Member, o Open) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.list == nil {
		s.list = map[string]*doc{}
	}
	path := ""
	if o.Path != "" {
		var err error
		if path, err = files.Clean(o.Path); err != nil {
			return err
		}
	}
	d := s.list[o.ID]
	if d != nil && d.at() == "" {
		d.mu.Lock()
		if d.holders[m.Desk] == nil { // a text without a name belongs to its session
			d.mu.Unlock()
			return ErrNone
		}
		d.mu.Unlock()
	}
	if d == nil && path != "" {
		real := keyOf(path)
		d = s.find(func(d *doc) bool { return d.at() == real })
	}
	at := path
	if d != nil && d.at() != "" {
		at = d.at()
	}
	if at != "" {
		if err := m.May(at, false); err != nil {
			return err
		}
	}
	if d == nil {
		d = &doc{s: s, id: cmp.Or(o.ID, rand.Text()), sep: "\n", epoch: rand.Text(), members: map[string]*Member{}, holders: map[string]*holder{}}
		if path != "" {
			t, err := s.Files.ReadText(path)
			if err != nil {
				return err
			}
			d.id = rand.Text()
			d.path, d.real, d.encoding, d.file, d.sep = t.Path, keyOf(path), t.Encoding, t.Version, breakOf(t.Content)
			d.text = units(t.Content, d.sep)
			d.saved = d.text
		} else if len(d.id) > 64 {
			return errors.New("bad text")
		} else {
			d.text = units(o.Text, "\n")
		}
		s.list[d.id] = d
		d.watch()
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	m.write = d.real == "" || m.May(d.real, true) == nil
	d.members[m.ID] = m
	if h := d.holders[m.Desk]; h != nil {
		h.left = time.Time{}
	} else {
		d.holders[m.Desk] = &holder{User: m.User}
	}
	out := d.message("open")
	out.To, out.Epoch, out.State, out.People, out.Windows = m.ID, d.epoch, d.state(), d.people(), d.sep != "\n"
	if base := d.version - len(d.log); o.Epoch == d.epoch && o.Version >= base && o.Version <= d.version {
		out.Updates = append([]update{}, d.log[o.Version-base:]...)
	} else {
		out.Lines = lines(d.text)
	}
	m.Send(out)
	d.tell(d.about("people"), m.ID)
	d.keep()
	return nil
}

func (d *doc) message(op string) Message {
	return Message{T: "doc", ID: d.id, Op: op, Version: d.version}
}
func (d *doc) about(op string) Message {
	m := d.message(op)
	m.State, m.People = d.state(), d.people()
	return m
}

func (d *doc) dirty() bool { return !slices.Equal(d.text, d.saved) }

func (d *doc) state() *State {
	return &State{d.path, d.encoding, d.dirty(), d.conflict, d.gone}
}

func (d *doc) people() []Person {
	out := []Person{}
	for _, m := range d.members {
		name, colour := d.s.Who(m.User)
		out = append(out, Person{m.ID, m.User, name, colour, false, m.write, m.from, m.to})
	}
	for _, h := range d.holders {
		if !h.left.IsZero() {
			name, colour := d.s.Who(h.User)
			out = append(out, Person{User: h.User, Name: name, Colour: colour, Away: true})
		}
	}
	slices.SortFunc(out, func(a, b Person) int { return cmp.Or(cmp.Compare(a.Name, b.Name), cmp.Compare(a.ID, b.ID)) })
	return out
}

func (d *doc) tell(m Message, except string) {
	for id, x := range d.members {
		if id != except {
			m.To = id
			x.Send(m)
		}
	}
}

// with finds a text and the editor that wants something from it, and locks the text.
func (s *Service) with(id, member string, fn func(*doc, *Member) error) error {
	s.mu.Lock()
	d := s.list[id]
	s.mu.Unlock()
	if d == nil {
		return ErrNone
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	m := d.members[member]
	if m == nil || d.closed {
		return ErrNone
	}
	return fn(d, m)
}

func (d *doc) writes(m *Member) error {
	if d.real == "" {
		return nil
	}
	err := m.May(d.real, true)
	if m.write != (err == nil) {
		m.write = err == nil
		d.tell(d.about("people"), "")
	}
	return err
}

// Push takes changes of an editor. If they are for an older version, it has to send them again.
func (s *Service) Push(id, member string, version int, changes []json.RawMessage, from, cursor int) error {
	return s.with(id, member, func(d *doc, m *Member) error {
		if err := d.writes(m); err != nil {
			return err
		}
		if version != d.version {
			out := d.message("behind")
			out.To = m.ID
			m.Send(out)
			return nil
		}
		text, list := d.text, []update{}
		for _, c := range changes {
			var err error
			if text, err = apply(text, c); err != nil {
				return err
			}
			list = append(list, update{m.ID, c})
		}
		for _, x := range d.members {
			for _, u := range list {
				x.from, x.to = moved(x.from, u.Changes), moved(x.to, u.Changes)
			}
		}
		if from >= 0 && from <= len(text) && cursor >= 0 && cursor <= len(text) {
			m.from, m.to = from, cursor
		}
		d.add(text, list, m)
		return nil
	})
}

// add makes a new version and tells everybody.
func (d *doc) add(text []uint16, list []update, by *Member) {
	d.text = text
	if d.log = append(d.log, list...); len(d.log) > maxLog {
		d.log = slices.Clone(d.log[len(d.log)-maxLog/2:])
	}
	out := d.message("more") // the version before
	d.version += len(list)
	out.Updates, out.State = list, d.state()
	if by != nil {
		out.By, out.From, out.Cursor = by.ID, by.from, by.to
	}
	d.tell(out, "")
	d.keep()
}

// Select says where the cursor of an editor is.
func (s *Service) Select(id, member string, version, from, cursor int) error {
	return s.with(id, member, func(d *doc, m *Member) error {
		base := d.version - len(d.log)
		if version < base || version > d.version || from < 0 || cursor < 0 {
			return nil // it will say so again
		}
		for _, u := range d.log[version-base:] {
			from, cursor = moved(from, u.Changes), moved(cursor, u.Changes)
		}
		if m.from, m.to = from, cursor; max(from, cursor) > len(d.text) {
			m.from, m.to = 0, 0
		}
		out := d.message("cursor")
		out.By, out.From, out.Cursor = m.ID, m.from, m.to
		d.tell(out, m.ID)
		return nil
	})
}

// Save writes the text into its file. path is for a text that has none yet.
func (s *Service) Save(id, member, path string) error {
	return s.with(id, member, func(d *doc, m *Member) error {
		to := d.path
		if d.real == "" {
			var err error
			if to, err = files.Clean(path); err != nil {
				return err
			}
		}
		if err := m.May(to, true); err != nil {
			return err
		}
		if d.conflict {
			d.look() // it may be gone by now
		}
		version := d.file
		if d.conflict {
			return files.ErrChanged
		}
		t, err := s.Files.WriteText(files.Text{Path: to, Content: plain(d.text, d.sep), Version: version, Encoding: d.encoding})
		if errors.Is(err, files.ErrChanged) {
			d.look()
			if d.conflict {
				return err
			}
			// It has the same text, or there was nothing to save.
			t, err = s.Files.WriteText(files.Text{Path: to, Content: plain(d.text, d.sep), Version: d.file, Encoding: d.encoding})
		}
		if err != nil {
			return err
		}
		fresh := d.real == ""
		d.path, d.saved, d.file, d.gone = t.Path, d.text, t.Version, false
		if fresh {
			d.real = keyOf(to)
			d.watch()
		}
		out := d.about("saved")
		out.By = m.ID
		d.tell(out, "")
		if !slices.Equal(units(t.Content, breakOf(t.Content)), d.saved) { // something else wrote to it at the same moment
			d.file = ""
			d.look()
		}
		d.keep()
		return nil
	})
}

// Load takes the text from the file again, for everybody. What wasn't saved is lost.
func (s *Service) Load(id, member string) error {
	return s.with(id, member, func(d *doc, m *Member) error {
		if err := d.writes(m); err != nil {
			return err
		}
		t, err := s.Files.ReadText(d.path)
		if err != nil {
			return err
		}
		d.take(t)
		return nil
	})
}

// Mine keeps the text although the file was changed. The next save writes over that.
func (s *Service) Mine(id, member string) error {
	return s.with(id, member, func(d *doc, m *Member) error {
		if err := d.writes(m); err != nil {
			return err
		}
		t, err := s.Files.ReadText(d.path)
		if err != nil { // it can't be shown, but it can be written over
			if t.Version, err = files.VersionOf(d.path); err != nil {
				return err
			}
			d.saved = []uint16{}
		} else {
			d.saved = units(t.Content, d.sep)
		}
		d.file, d.conflict = t.Version, false
		d.tell(d.about("state"), "")
		d.keep()
		return nil
	})
}

// take puts what is in the file into the text.
func (d *doc) take(t files.Text) {
	sep := breakOf(t.Content)
	now := units(t.Content, sep)
	d.sep, d.encoding, d.file, d.conflict, d.gone, d.saved = sep, t.Encoding, t.Version, false, false, now
	if slices.Equal(now, d.text) {
		d.tell(d.about("state"), "")
		d.keep()
		return
	}
	c := difference(d.text, now)
	for _, x := range d.members {
		x.from, x.to = moved(x.from, c), moved(x.to, c)
	}
	d.add(now, []update{{"file", c}}, nil)
}

// watch follows the file of a text.
func (d *doc) watch() {
	if d.stop != nil {
		d.stop()
		d.stop = nil
	}
	if d.real != "" && d.s.Watch != nil {
		d.stop = d.s.Watch.Dir(filepath.Dir(d.real), func() {
			d.mu.Lock()
			defer d.mu.Unlock()
			if !d.closed {
				d.look()
			}
		})
	}
}

// look finds out whether something else changed the file.
func (d *doc) look() {
	v, err := files.VersionOf(d.real)
	if errors.Is(err, fs.ErrNotExist) {
		if !d.gone {
			d.gone, d.conflict = true, false
			d.tell(d.about("state"), "")
			d.keep()
		}
		return
	}
	if err != nil || v == d.file && !d.gone {
		return
	}
	t, err := d.s.Files.ReadText(d.real)
	now := units(t.Content, breakOf(t.Content))
	switch {
	case err == nil && slices.Equal(now, d.text):
		t.Path = d.path
		d.take(t)
	case err == nil && slices.Equal(now, d.saved): // only its time is new, or it is back
		d.file = t.Version
		if d.gone || d.conflict {
			d.gone, d.conflict = false, false
			d.tell(d.about("state"), "")
		}
		d.keep()
	case err == nil && slices.Equal(d.text, d.saved):
		d.take(t)
	case !d.conflict || d.gone:
		d.conflict, d.gone = true, false
		d.tell(d.about("state"), "")
		d.keep()
	}
}

// Moved follows files that got another name or place.
func (s *Service) Moved(from, to string) {
	from, err := files.Clean(from)
	if err != nil {
		return
	}
	if to, err = files.Clean(to); err != nil {
		return
	}
	dir, _ := filepath.EvalSymlinks(filepath.Dir(from))
	old, real := filepath.Join(dir, filepath.Base(from)), keyOf(to)
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		d.mu.Lock()
		if rest, ok := strings.CutPrefix(d.real, old); ok && d.real != "" && (rest == "" || rest[0] == '/') {
			d.real = real + rest
			if after, ok := strings.CutPrefix(d.path, from); ok {
				d.path = to + after
			} else {
				d.path = d.real
			}
			d.gone = false
			d.watch()
			d.look()
			d.tell(d.about("state"), "")
			d.keep()
		}
		d.mu.Unlock()
	}
}

// --- leaving

// Leave is for an editor that was closed. Its session doesn't need the text any more.
func (s *Service) Leave(id, member string) {
	s.out(id, member, true)
}

// Away is for editors that lost their connection, or whose browser was closed: all with IDs that start like this.
func (s *Service) Away(start string) {
	s.mu.Lock()
	gone := [][2]string{}
	for id, d := range s.list {
		d.mu.Lock()
		for m := range d.members {
			if strings.HasPrefix(m, start) {
				gone = append(gone, [2]string{id, m})
			}
		}
		d.mu.Unlock()
	}
	s.mu.Unlock()
	for _, x := range gone {
		s.out(x[0], x[1], false)
	}
}

func (s *Service) out(id, member string, closed bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	d := s.list[id]
	if d == nil {
		return
	}
	d.mu.Lock()
	defer d.mu.Unlock()
	m := d.members[member]
	if m == nil {
		return
	}
	delete(d.members, member)
	if !slices.ContainsFunc(d.editors(), func(x *Member) bool { return x.Desk == m.Desk }) {
		if h := d.holders[m.Desk]; closed {
			delete(d.holders, m.Desk)
		} else if h != nil {
			h.left = time.Now()
		}
	}
	d.tell(d.about("people"), "")
	d.keep()
	s.settle(d)
}

func (d *doc) editors() []*Member {
	out := []*Member{}
	for _, m := range d.members {
		out = append(out, m)
	}
	return out
}

// settle forgets a text that nobody needs. Both locks are held.
func (s *Service) settle(d *doc) {
	if len(d.members) > 0 || len(d.holders) > 0 && d.dirty() {
		return
	}
	d.closed = true
	if d.stop != nil {
		d.stop()
	}
	if d.timer != nil {
		d.timer.Stop()
	}
	os.Remove(s.fileOf(d.id))
	delete(s.list, d.id)
}

// Drop takes a session out of all texts, except out of those that it still has open.
func (s *Service) Drop(desk string, open []string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		if slices.Contains(open, d.id) {
			continue
		}
		d.mu.Lock()
		h := d.holders[desk]
		if h != nil && !h.left.IsZero() && time.Since(h.left) > 10*time.Second {
			delete(d.holders, desk)
			d.tell(d.about("people"), "")
			d.keep()
			s.settle(d)
		}
		d.mu.Unlock()
	}
}

// End takes a session that is over out of all texts.
func (s *Service) End(desk string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		d.mu.Lock()
		for id, m := range d.members {
			if m.Desk == desk {
				delete(d.members, id)
			}
		}
		if d.holders[desk] != nil {
			delete(d.holders, desk)
			d.tell(d.about("people"), "")
			d.keep()
			s.settle(d)
		}
		d.mu.Unlock()
	}
}

// Check is for now and then: rights can be taken away, and without Keep, texts go soon after their browsers.
func (s *Service) Check() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		d.mu.Lock()
		for id, m := range d.members {
			if d.real == "" {
				continue
			}
			if err := m.May(d.real, false); err != nil {
				out := d.message("closed")
				out.To, out.Error = id, err.Error()
				m.Send(out)
				delete(d.members, id)
				delete(d.holders, m.Desk)
				d.tell(d.about("people"), "")
			} else {
				d.writes(m)
			}
		}
		n := len(d.holders)
		for desk, h := range d.holders {
			if !s.Keep() && !h.left.IsZero() && time.Since(h.left) > grace {
				delete(d.holders, desk)
				d.tell(d.about("people"), "")
			}
		}
		if len(d.holders) != n || len(d.members) == 0 && n == 0 {
			s.settle(d)
		}
		d.mu.Unlock()
	}
}

// Unsaved are the names of the texts that only this session has and that would be lost with it.
func (s *Service) Unsaved(desk string) []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := []string{}
	for _, d := range s.list {
		d.mu.Lock()
		if d.holders[desk] != nil && len(d.holders) == 1 && d.dirty() {
			out = append(out, d.path)
		}
		d.mu.Unlock()
	}
	slices.Sort(out)
	return out
}

// --- on the disk

type kept struct {
	ID, Path, Real, Sep, Encoding, Epoch, File string
	Version                                    int
	Text, Saved                                []string
	Conflict                                   bool
	Holders                                    map[string]string // users by session
}

func (s *Service) fileOf(id string) string {
	name := strings.Map(func(r rune) rune {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			return r
		}
		return '_'
	}, id)
	return filepath.Join(s.Dir, name+".json")
}

// keep writes the text to the disk a little later. The lock of the text is held.
func (d *doc) keep() {
	if d.timer == nil && !d.closed {
		d.timer = time.AfterFunc(time.Second, func() {
			d.mu.Lock()
			defer d.mu.Unlock()
			d.write()
		})
	}
}

func (d *doc) write() {
	d.timer = nil
	if d.closed {
		return
	}
	name := d.s.fileOf(d.id)
	if !d.dirty() {
		os.Remove(name)
		return
	}
	k := kept{d.id, d.path, d.real, d.sep, d.encoding, d.epoch, d.file, d.version, lines(d.text), lines(d.saved), d.conflict, map[string]string{}}
	for desk, h := range d.holders {
		k.Holders[desk] = h.User
	}
	raw, err := json.Marshal(k)
	if err == nil {
		err = store.WriteFile(name, raw, 0o600)
	}
	if err != nil {
		log.Printf("An unsaved text can't be kept: %v", err)
	}
}

// Start reads the texts that weren't saved.
func (s *Service) Start() error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.list == nil {
		s.list = map[string]*doc{}
	}
	names, _ := filepath.Glob(filepath.Join(s.Dir, "*.json"))
	for _, name := range names {
		raw, err := os.ReadFile(name)
		var k kept
		if err == nil {
			err = json.Unmarshal(raw, &k)
		}
		if err != nil || k.ID == "" {
			log.Printf("An unsaved text can't be read: %s: %v", name, err)
			continue
		}
		d := &doc{s: s, id: k.ID, path: k.Path, real: k.Real, sep: k.Sep, encoding: k.Encoding, epoch: rand.Text(), // the last changes may be missing
			file: k.File, version: k.Version,
			text: joined(k.Text), saved: joined(k.Saved), conflict: k.Conflict,
			members: map[string]*Member{}, holders: map[string]*holder{}}
		for desk, user := range k.Holders {
			d.holders[desk] = &holder{User: user, left: time.Now()}
		}
		if len(d.holders) == 0 {
			os.Remove(name)
			continue
		}
		s.list[d.id] = d
		d.mu.Lock()
		d.watch()
		if d.real != "" {
			d.look()
		}
		d.mu.Unlock()
	}
	return nil
}

// Flush writes everything now, before Stevedore95 stops.
func (s *Service) Flush() {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, d := range s.list {
		d.mu.Lock()
		if d.timer != nil {
			d.timer.Stop()
		}
		d.write()
		d.mu.Unlock()
	}
}
