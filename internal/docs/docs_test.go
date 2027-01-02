package docs

import (
	"encoding/json"
	"errors"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/watch"
)

func TestChanges(t *testing.T) {
	for _, x := range []struct{ from, changes, to string }{
		{"abc", `[1,[1,"x"],1]`, "axc"}, {"abc", `[3,[0,"","d"]]`, "abc\nd"}, {"a\nb", `[1,[1],1]`, "ab"}, {"", `[[0,"ä😀"]]`, "ä😀"}, {"😀b", `[2,[1,"c"]]`, "😀c"},
	} {
		got, err := apply(units(x.from, "\n"), json.RawMessage(x.changes))
		if err != nil || plain(got, "\n") != x.to {
			t.Errorf("%q with %s is %q, %v", x.from, x.changes, plain(got, "\n"), err)
		}
	}
	for _, bad := range []string{`[2]`, `[4]`, `[-1,4]`, `[[4,"a"]]`, `["a"]`, `{}`, `[[]]`, `[1.5,2]`, `null`, `[3,[0,1]]`} {
		if _, err := apply(units("abc", "\n"), json.RawMessage(bad)); err == nil {
			t.Errorf("%s was taken", bad)
		}
	}
	letters := []rune("ab\n😀😁é")
	word := func() string {
		out := []rune{}
		for range rand.IntN(8) {
			out = append(out, letters[rand.IntN(len(letters))])
		}
		return string(out)
	}
	for range 3000 {
		a, b := word(), word()
		c := difference(units(a, "\n"), units(b, "\n"))
		if got, err := apply(units(a, "\n"), c); err != nil || plain(got, "\n") != b {
			t.Fatalf("%q to %q with %s is %q, %v", a, b, c, plain(got, "\n"), err)
		}
		if n := len(units(a, "\n")); moved(n, c) != len(units(b, "\n")) || moved(0, c) > len(units(b, "\n")) {
			t.Fatal("a place got lost", a, b, string(c))
		}
	}
	if s := "a\r\nb\r\n"; breakOf(s) != "\r\n" || plain(units(s, "\r\n"), "\r\n") != s {
		t.Error("Windows")
	}
	if s := "a\r\nb\n\r"; breakOf(s) != "\n" || plain(units(s, "\n"), "\n") != s {
		t.Error("mixed")
	}
}

type desk struct {
	t    *testing.T
	s    *Service
	m    *Member
	got  []Message
	id   string
	deny bool // writing
	hide bool // reading
}

func service(t *testing.T) (*Service, string) {
	dir := t.TempDir()
	keep := true
	s := &Service{Files: &files.Browser{}, Dir: filepath.Join(dir, "docs"), Watch: &watch.Service{Quiet: 10 * time.Millisecond, Pause: 20 * time.Millisecond, Every: 20 * time.Millisecond}, Keep: func() bool { return keep }, Who: func(u string) (string, string) { return "name of " + u, "" }}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	return s, dir
}

func (s *Service) desk(t *testing.T, name string) *desk {
	d := &desk{t: t, s: s}
	d.m = &Member{ID: name + "1", Desk: name, User: name, Send: func(v any) { d.got = append(d.got, v.(Message)) }, May: func(_ string, w bool) error {
		if w && d.deny || d.hide {
			return errors.New("no")
		}
		return nil
	}}
	return d
}
func (d *desk) open(o Open) {
	d.t.Helper()
	if err := d.s.Join(d.m, o); err != nil {
		d.t.Fatal(err)
	}
	for _, m := range slices.Backward(d.got) {
		if m.Op == "open" {
			d.id = m.ID
			return
		}
	}
}

// last is the newest message of a kind, once it is there.
func (d *desk) last(op string) Message {
	d.t.Helper()
	for range 200 {
		x := d.s.list[d.id]
		if x != nil {
			x.mu.Lock()
		}
		got := slices.Clone(d.got)
		if x != nil {
			x.mu.Unlock()
		}
		for _, m := range slices.Backward(got) {
			if m.Op == op {
				return m
			}
		}
		time.Sleep(5 * time.Millisecond)
	}
	d.t.Fatalf("no %q", op)
	return Message{}
}
func (d *desk) push(v int, c string) {
	d.t.Helper()
	if err := d.s.Push(d.id, d.m.ID, v, []json.RawMessage{json.RawMessage(c)}, 0, 1); err != nil {
		d.t.Fatal(err)
	}
}
func (d *desk) text() string { return plain(d.s.list[d.id].text, "\n") }

func put(t *testing.T, path, text string) {
	t.Helper()
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
}
func until(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 400 {
		if ok() {
			return
		}
		time.Sleep(5 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

func TestTogether(t *testing.T) {
	s, dir := service(t)
	path := filepath.Join(dir, "a.txt")
	put(t, path, "one\r\ntwo\r\n")
	link := filepath.Join(dir, "link")
	os.Symlink(path, link)
	a, b := s.desk(t, "ann"), s.desk(t, "bob")
	a.open(Open{Path: path})
	b.open(Open{Path: link})
	if a.id != b.id || !slices.Equal(a.got[0].Lines, []string{"one", "two", ""}) || !a.got[0].Windows {
		t.Fatal("not the same text", a.got)
	}
	if p := a.last("people").People; len(p) != 2 || p[1].Name != "name of bob" || p[1].Away {
		t.Fatal(p)
	}
	a.push(0, `[10,[0,"x"]]`[:1]+`8,[0,"x"]]`)
	if m := b.last("more"); m.Version != 0 || len(m.Updates) != 1 || !m.Dirty || m.By != "ann1" || m.Cursor != 1 {
		t.Fatal(m)
	}
	b.push(0, `[[0,"late"],8]`) // for the version before
	if b.last("behind").Version != 1 || a.text() != "one\ntwo\nx" {
		t.Fatal(a.text())
	}
	b.push(1, `[[0,"b"],9]`)
	// A cursor of an older version goes to where it is now.
	s.Select(a.id, "ann1", 1, 9, 9)
	if m := b.last("cursor"); m.Cursor != 10 {
		t.Fatal(m)
	}
	if err := s.Save(b.id, "bob1", ""); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(path)
	if st, _ := os.Lstat(link); string(raw) != "bone\r\ntwo\r\nx" || st.Mode()&os.ModeSymlink == 0 {
		t.Fatalf("%q", raw)
	}
	if m := a.last("saved"); m.Dirty || m.By != "bob1" {
		t.Fatal(m)
	}
	// Somebody who may only read.
	c := s.desk(t, "cat")
	c.deny = true
	c.open(Open{Path: path})
	if s.Push(c.id, "cat1", 2, []json.RawMessage{json.RawMessage(`[10]`)}, 0, 0) == nil || s.Save(c.id, "cat1", "") == nil || s.Load(c.id, "cat1") == nil {
		t.Fatal("wrote")
	}
	c.hide = true
	s.Check()
	if c.last("closed").Error == "" || len(s.list[a.id].members) != 2 {
		t.Fatal("still reads")
	}
	// One goes with something unsaved, and the text waits.
	a.push(2, `[[10]]`)
	s.Away("bob1")
	if p := a.last("people").People; len(p) != 2 || !p[1].Away {
		t.Fatal(p)
	}
	s.Leave(a.id, "ann1")
	if len(s.list) != 1 || len(s.Unsaved("bob")) != 1 || len(s.Unsaved("ann")) != 0 {
		t.Fatal("the text is gone")
	}
	s.Check()
	s.Flush()
	// After a restart it is there, and the version goes on.
	n := &Service{Files: s.Files, Dir: s.Dir, Watch: s.Watch, Keep: s.Keep, Who: s.Who}
	if err := n.Start(); err != nil {
		t.Fatal(err)
	}
	e := n.desk(t, "eve")
	e.open(Open{Path: path})
	if m := e.got[0]; m.ID != a.id || m.Version != 3 || !m.Dirty || !m.People[0].Away && !m.People[1].Away || e.text() != "" {
		t.Fatal(m)
	}
	n.End("bob")
	n.Leave(e.id, "eve1")
	if left, _ := filepath.Glob(s.Dir + "/*"); len(n.list) != 0 || len(left) != 0 {
		t.Fatal("something is left", left)
	}
}

func TestOutside(t *testing.T) {
	s, dir := service(t)
	path := filepath.Join(dir, "a.txt")
	put(t, path, "one\n")
	a := s.desk(t, "ann")
	a.open(Open{Path: path})
	time.Sleep(5 * time.Millisecond)
	put(t, path, "one\ntwo\n") // nothing unsaved: it is just shown
	until(t, "loaded", func() bool { m := a.last("more"); return len(m.Updates) == 1 && m.Updates[0].By == "file" && !m.Dirty })
	if a.text() != "one\ntwo\n" {
		t.Fatal(a.text())
	}
	a.push(1, `[8,[0,"mine"]]`)
	put(t, path, "theirs\n")
	until(t, "conflict", func() bool { return a.last("state").Conflict })
	if err := s.Save(a.id, "ann1", ""); !errors.Is(err, files.ErrChanged) {
		t.Fatal(err)
	}
	if s.Mine(a.id, "ann1") != nil || a.last("state").Conflict || s.Save(a.id, "ann1", "") != nil {
		t.Fatal("can't keep mine")
	}
	if raw, _ := os.ReadFile(path); string(raw) != "one\ntwo\nmine" {
		t.Fatalf("%q", raw)
	}
	a.push(2, `[12,[0,"!"]]`)
	put(t, path, "theirs\n")
	until(t, "conflict again", func() bool { return a.last("state").Conflict })
	if s.Load(a.id, "ann1") != nil || a.text() != "theirs\n" || a.last("more").Conflict {
		t.Fatal("can't load theirs")
	}
	// Deleted, and back again.
	os.Remove(path)
	until(t, "gone", func() bool { return a.last("state").Gone })
	if a.last("state").Dirty {
		t.Fatal("a deleted file isn't an unsaved one")
	}
	if err := s.Save(a.id, "ann1", ""); err != nil {
		t.Fatal(err)
	}
	until(t, "saved", func() bool { return !a.last("saved").Gone })
	// Renamed with Stevedore95, while something is unsaved.
	a.push(4, `[7,[0,"z"]]`)
	os.Mkdir(filepath.Join(dir, "sub"), 0o700)
	to := filepath.Join(dir, "sub", "b.txt")
	os.Rename(path, to)
	s.Moved(path, to)
	until(t, "renamed", func() bool { m := a.last("state"); return m.Path == to && !m.Gone && m.Dirty })
	os.Rename(filepath.Join(dir, "sub"), filepath.Join(dir, "new"))
	s.Moved(filepath.Join(dir, "sub"), filepath.Join(dir, "new"))
	if s.Save(a.id, "ann1", "") != nil || a.last("saved").Path != filepath.Join(dir, "new", "b.txt") {
		t.Fatal(a.last("saved"))
	}
	if raw, _ := os.ReadFile(filepath.Join(dir, "new", "b.txt")); string(raw) != "theirs\nz" {
		t.Fatalf("%q", raw)
	}
}

func TestNew(t *testing.T) {
	s, dir := service(t)
	a, b := s.desk(t, "ann"), s.desk(t, "bob")
	a.open(Open{ID: "mine", Text: "hi"})
	if s.Join(b.m, Open{ID: "mine"}) == nil {
		t.Fatal("somebody else's unsaved text can be opened")
	}
	if !a.got[0].Dirty || a.got[0].Path != "" {
		t.Fatal(a.got[0])
	}
	put(t, filepath.Join(dir, "there"), "x")
	if s.Save("mine", "ann1", filepath.Join(dir, "there")) == nil || s.Save("mine", "ann1", "nowhere") == nil {
		t.Fatal("wrote over a file")
	}
	to := filepath.Join(dir, "new.txt")
	if err := s.Save("mine", "ann1", to); err != nil {
		t.Fatal(err)
	}
	b.open(Open{Path: to})
	if b.id != "mine" {
		t.Fatal("two texts for one file")
	}
	// A session that says it has the text open keeps it; one that doesn't loses it.
	a.push(0, `[2,[0,"!"]]`)
	s.Away("ann1")
	s.list["mine"].holders["ann"].left = time.Now().Add(-time.Minute)
	s.Drop("ann", []string{"mine"})
	if s.list["mine"].holders["ann"] == nil {
		t.Fatal("dropped")
	}
	s.Drop("ann", nil)
	if s.list["mine"].holders["ann"] != nil {
		t.Fatal("not dropped")
	}
	if s.Join(b.m, Open{Path: dir}) == nil || s.Join(b.m, Open{Path: filepath.Join(dir, "none")}) == nil {
		t.Fatal("opened what isn't a file")
	}
}

// Editors that type at the same time, with slow connections, end up with the same text.
func TestConverge(t *testing.T) {
	s, dir := service(t)
	path := filepath.Join(dir, "a.txt")
	put(t, path, strings.Repeat("line\n", 20))
	type editor struct {
		*desk
		base    []uint16
		version int
		read    int
	}
	all := []*editor{}
	for i := range 3 {
		e := &editor{desk: s.desk(t, fmt.Sprint("u", i))}
		e.open(Open{Path: path})
		e.base = joined(e.got[0].Lines)
		all = append(all, e)
	}
	catch := func(e *editor) {
		for ; e.read < len(e.got); e.read++ {
			for _, u := range e.got[e.read].Updates {
				var err error
				if e.base, err = apply(e.base, u.Changes); err != nil {
					t.Fatal(err)
				}
				e.version++
			}
		}
	}
	for range 2000 {
		e := all[rand.IntN(3)]
		if rand.IntN(3) > 0 {
			catch(e)
		}
		n := len(e.base)
		at := rand.IntN(n + 1)
		cut := rand.IntN(min(4, n-at+1))
		to := slices.Concat(e.base[:at], units([]string{"x", "\n", "yy\nz", ""}[rand.IntN(4)], "\n"), e.base[at+cut:])
		e.push(e.version, string(difference(e.base, to)))
	}
	for _, e := range all {
		catch(e)
		if !slices.Equal(e.base, s.list[e.id].text) || e.version != s.list[e.id].version {
			t.Fatal("out of step")
		}
	}
}
