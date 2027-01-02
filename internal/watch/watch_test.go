package watch

import (
	"os"
	"path/filepath"
	"sync/atomic"
	"testing"
	"time"
)

func wait(t *testing.T, n *atomic.Int32, want int32) {
	t.Helper()
	for range 200 {
		if n.Load() >= want {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	t.Fatalf("%d reports instead of %d", n.Load(), want)
}

func write(t *testing.T, path string) {
	t.Helper()
	if err := os.WriteFile(path, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestDir(t *testing.T) {
	s := &Service{Quiet: 20 * time.Millisecond, Pause: 60 * time.Millisecond, Every: 30 * time.Millisecond}
	root := t.TempDir()
	dir := filepath.Join(root, "a")
	os.Mkdir(dir, 0o700)
	var n, m atomic.Int32
	stop, other := s.Dir(dir, func() { n.Add(1) }), s.Dir(dir+"/", func() { m.Add(1) })
	for range 50 { // a storm is one or two reports
		write(t, filepath.Join(dir, "file"))
	}
	wait(t, &n, 1)
	time.Sleep(150 * time.Millisecond)
	if n.Load() > 3 || m.Load() != n.Load() {
		t.Fatal(n.Load(), m.Load())
	}
	before := n.Load()
	write(t, filepath.Join(dir, ".saving-1"))
	time.Sleep(100 * time.Millisecond)
	if n.Load() != before {
		t.Fatal("the copy of Notepad was reported")
	}
	// It goes away and comes back, and both are noticed, as is what happens then.
	os.RemoveAll(dir)
	wait(t, &n, before+1)
	time.Sleep(120 * time.Millisecond)
	before = n.Load()
	os.Mkdir(dir, 0o700)
	wait(t, &n, before+1)
	time.Sleep(120 * time.Millisecond)
	before = n.Load()
	write(t, filepath.Join(dir, "again"))
	wait(t, &n, before+1)
	s.mu.Lock()
	if s.tick != nil {
		t.Error("still looks at a folder that the kernel watches")
	}
	s.mu.Unlock()
	stop()
	stop() // twice does no harm
	time.Sleep(100 * time.Millisecond)
	before, all := n.Load(), m.Load()
	os.Remove(filepath.Join(dir, "again"))
	wait(t, &m, all+1)
	if n.Load() != before {
		t.Error("reported after it was stopped")
	}
	other()
	if len(s.dirs) != 0 {
		t.Error("something is left")
	}
	s.Dir("/proc", func() {})()
}
