package desks

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/term"
)

func begin(t *testing.T, dir string) *Service {
	t.Helper()
	s := &Service{Dir: dir, Keep: func() bool { return true }, Days: func() int { return 30 }}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	return s
}

func TestKept(t *testing.T) {
	t.Parallel()
	dir := t.TempDir()
	s := begin(t, dir)
	d := s.Open("u", "m", "Firefox", "l")
	if err := s.Save(d.ID, 4, []byte(`{"a":"é"}`), nil); err != nil {
		t.Fatal(err)
	}
	if s.Save(d.ID, 5, []byte(`{"a"`), nil) == nil || s.Save(d.ID, 5, make([]byte, MaxState+1), nil) == nil || s.Save("no", 5, []byte(`1`), nil) != ErrNone {
		t.Fatal("kept nonsense")
	}
	s.Flush()
	os.WriteFile(filepath.Join(dir, "broken.json"), []byte("{"), 0o600)
	s = begin(t, dir)
	again := s.Open("u", "m", "Firefox", "l2")
	if again.ID != d.ID || string(again.State) != `{"a":"é"}` || again.Rev != 4 || len(s.List()) != 1 {
		t.Fatal(again)
	}
	s.End(d.ID)
	s.Flush()
	if s = begin(t, dir); len(s.List()) != 0 {
		t.Fatal("came back from the dead")
	}
}

// A browser that forgets who it is each time doesn't fill the disk.
func TestNotTooMany(t *testing.T) {
	t.Parallel()
	s := begin(t, t.TempDir())
	first := ""
	for i := range perUser + 10 {
		d := s.Open("u", fmt.Sprint(i), "", "")
		if i == 0 {
			first = d.ID
		}
		s.Save(d.ID, 1, []byte(`1`), nil)
		if i > 0 {
			s.Leave(d.ID, false)
		}
	}
	if n := len(s.List()); n > perUser+2 || !s.Of(first, "u") || s.Of(first, "other") {
		t.Fatal(n)
	}
}

func TestShells(t *testing.T) {
	t.Parallel()
	s := begin(t, t.TempDir())
	d := s.Open("u", "m", "", "")
	starts := 0
	sh := func(name string) *term.Shell {
		t.Helper()
		x, done, err := s.Shell(d.ID, name, "host", term.Size{Cols: 80, Rows: 24}, func() (*exec.Cmd, func(), error) {
			starts++
			return exec.Command("sleep", "100"), nil, nil
		})
		if err != nil {
			t.Fatal(err)
		}
		done()
		return x
	}
	a, b := sh("a"), sh("b")
	if sh("a") != a || starts != 2 {
		t.Fatal("started again")
	}
	if _, _, err := s.Shell(d.ID, "a", "agent", term.Size{}, nil); err == nil {
		t.Fatal("another kind got in")
	}
	// A window that only just opened isn't in the saved ones yet.
	s.Save(d.ID, 1, []byte(`1`), []string{"a"})
	if b.Done() {
		t.Fatal("too early")
	}
	s.mu.Lock()
	s.list[d.ID].shells["b"].left = time.Now().Add(-time.Minute)
	s.mu.Unlock()
	s.Save(d.ID, 2, []byte(`1`), []string{"a"})
	b.Wait()
	s.Leave(d.ID, true) // something still runs, so it stays
	if !s.Of(d.ID, "u") {
		t.Fatal("gone")
	}
	s.EndShells(func(Desk) bool { return true })
	a.Wait()
	s.Leave(d.ID, true)
	if s.Of(d.ID, "u") {
		t.Fatal("empty but kept")
	}
}
