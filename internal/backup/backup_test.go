package backup

import (
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// These tests run the real rsync on temporary folders.
type world struct {
	t         *testing.T
	s         *Service
	src, dst  string
	mountinfo string
}

func newWorld(t *testing.T) *world {
	if !run.Has("rsync") {
		t.Skip("rsync isn't installed")
	}
	root, _ := filepath.EvalSymlinks(t.TempDir())
	w := &world{t: t, src: root + "/src", dst: root + "/disk/Backup", mountinfo: root + "/mountinfo"}
	os.MkdirAll(w.src+"/Photos/old", 0o755)
	os.MkdirAll(root+"/disk", 0o755)
	w.mounts("/", w.src, root+"/disk")
	paths := disks.Paths{Fstab: root + "/fstab", MountInfo: w.mountinfo, Swaps: root + "/swaps"}
	os.WriteFile(paths.Fstab, nil, 0o644)
	w.s = &Service{Run: run.Exec{}, SSH: root + "/ssh", Disks: &disks.Manager{Run: run.Exec{}, Paths: paths, Has: func(string) bool { return false }, Usage: disks.Statfs}}
	w.put("Photos/a.jpg", "one")
	w.put("Photos/old/b.jpg", "two")
	return w
}

func (w *world) mounts(at ...string) {
	var b strings.Builder
	for _, p := range at {
		b.WriteString("30 1 0:30 / " + p + " rw - ext4 /dev/x rw\n")
	}
	os.WriteFile(w.mountinfo, []byte(b.String()), 0o644)
}

func (w *world) put(name, text string) {
	if err := os.WriteFile(filepath.Join(w.src, name), []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

func (w *world) make(versions bool) store.Backup {
	b := store.Backup{ID: "abc", Name: "Photos", Sources: []string{w.src + "/Photos"}, Dest: w.dst, Versions: versions, Keep: 2, Schedule: store.Schedule{Every: "day"}}
	if err := w.s.Check(context.Background(), &b, nil); err != nil {
		w.t.Fatal(err)
	}
	return b
}

func read(p string) string { raw, _ := os.ReadFile(p); return string(raw) }

func TestPlainCopy(t *testing.T) {
	w := newWorld(t)
	b := w.make(false)
	do := func() error { return w.s.Do(context.Background(), io.Discard, b) }
	if err := do(); err != nil {
		t.Fatal(err)
	}
	if read(w.dst+w.src+"/Photos/old/b.jpg") != "two" {
		t.Fatal("not copied")
	}
	os.Remove(w.src + "/Photos/a.jpg")
	if err := do(); err != nil || read(w.dst+w.src+"/Photos/a.jpg") != "" || read(w.dst+"/"+marker) != "abc\n" {
		t.Fatal("deletion not followed, or the marker is gone:", err)
	}
	// An unmounted source looks empty. That must not empty the copy.
	w.mounts("/", filepath.Dir(w.dst))
	if err := do(); err == nil || !strings.Contains(err.Error(), "isn't mounted") {
		t.Fatal(err)
	}
	w.mounts("/", w.src, filepath.Dir(w.dst))
	os.RemoveAll(w.src + "/Photos/old")
	if err := do(); err == nil || !strings.Contains(err.Error(), "is empty") {
		t.Fatal(err)
	}
	if read(w.dst+w.src+"/Photos/old/b.jpg") != "two" {
		t.Fatal("the copy was emptied")
	}
	// The backup disk is away, or another one is in its place.
	w.mounts("/", w.src)
	if err := do(); !errors.Is(err, ErrWaiting) {
		t.Fatal(err)
	}
	w.mounts("/", w.src, filepath.Dir(w.dst))
	os.Remove(w.dst + "/" + marker)
	if err := do(); err == nil || !strings.Contains(err.Error(), "doesn't look like") {
		t.Fatal(err)
	}
}

func TestVersionsAndRestore(t *testing.T) {
	w := newWorld(t)
	b := w.make(true)
	now := time.Date(2027, 1, 1, 3, 0, 0, 0, time.Local)
	w.s.Now = func() time.Time { return now }
	ctx := context.Background()
	for i, text := range []string{"one", "changed", "again"} {
		w.put("Photos/a.jpg", text)
		os.Chtimes(w.src+"/Photos/a.jpg", now, now.Add(time.Duration(i)*time.Hour))
		if err := w.s.Do(ctx, io.Discard, b); err != nil {
			t.Fatal(err)
		}
		now = now.Add(24 * time.Hour)
	}
	v, err := w.s.Versions(ctx, b)
	if err != nil || !slices.Equal(v, []string{"2027-01-02_030000", "2027-01-03_030000"}) {
		t.Fatal(v, err)
	}
	at := func(v, f string) string { return filepath.Join(w.dst, v, w.src, "Photos", f) }
	if read(at(v[0], "a.jpg")) != "changed" || read(at(v[1], "a.jpg")) != "again" {
		t.Fatal("wrong contents")
	}
	x, _ := os.Stat(at(v[0], "old/b.jpg"))
	y, _ := os.Stat(at(v[1], "old/b.jpg"))
	if !os.SameFile(x, y) {
		t.Error("unchanged files should be stored once")
	}
	os.RemoveAll(w.src + "/Photos")
	os.Mkdir(w.src+"/Photos", 0o755)
	w.put("Photos/new.jpg", "new")
	if err := w.s.Restore(ctx, io.Discard, b, v[0], "", ""); err != nil {
		t.Fatal(err)
	}
	if read(w.src+"/Photos/a.jpg") != "changed" || read(w.src+"/Photos/old/b.jpg") != "two" || read(w.src+"/Photos/new.jpg") != "new" {
		t.Fatal("restore is wrong")
	}
	other := t.TempDir()
	if err := w.s.Restore(ctx, io.Discard, b, v[1], w.src+"/Photos/a.jpg", other); err != nil || read(other+w.src+"/Photos/a.jpg") != "again" {
		t.Fatal(err)
	}
	for _, bad := range [][2]string{{"2020-01-01_000000", ""}, {v[0], "/etc"}, {"../x", ""}} {
		if w.s.Restore(ctx, io.Discard, b, bad[0], bad[1], other) == nil {
			t.Error(bad, "was restored")
		}
	}
}

func TestCheckRefuses(t *testing.T) {
	w := newWorld(t)
	full := filepath.Dir(w.dst) + "/full"
	os.MkdirAll(full+"/x", 0o755)
	for name, change := range map[string]func(*store.Backup){
		"inside itself":    func(b *store.Backup) { b.Dest = w.src + "/Photos/backup" },
		"over a folder":    func(b *store.Backup) { b.Dest = full },
		"no such source":   func(b *store.Backup) { b.Sources = []string{"/nope"} },
		"nested sources":   func(b *store.Backup) { b.Sources = append(b.Sources, w.src) },
		"root as target":   func(b *store.Backup) { b.Dest = "/" },
		"no schedule":      func(b *store.Backup) { b.Schedule = store.Schedule{} },
		"option as host":   func(b *store.Backup) { b.Remote = &store.Remote{Host: "-oProxyCommand=x", Port: 22, User: "me"} },
		"command as user":  func(b *store.Backup) { b.Remote = &store.Remote{Host: "nas", Port: 22, User: "me;reboot"} },
		"another's folder": func(b *store.Backup) { b.Dest += "/taken" },
		"inside another's": func(b *store.Backup) { b.Dest += "/taken/x" },
	} {
		b := store.Backup{ID: "x", Name: "n", Sources: []string{w.src + "/Photos"}, Dest: w.dst, Schedule: store.Schedule{Every: "day"}}
		change(&b)
		if w.s.Check(context.Background(), &b, []store.Backup{{ID: "y", Name: "o", Dest: w.dst + "/taken"}}) == nil {
			t.Error(name, "was allowed")
		}
	}
}

func TestSurplus(t *testing.T) {
	now := time.Date(2027, 6, 1, 12, 0, 0, 0, time.UTC)
	var all []string
	for h := 24 * 500; h >= 0; h -= 12 {
		all = append(all, now.Add(-time.Duration(h)*time.Hour).Format(stamp))
	}
	gone := surplus(all, 0, now)
	left := len(all) - len(gone)
	if slices.Contains(gone, all[len(all)-1]) || left < 20 || left > 28 {
		t.Errorf("%d of %d left", left, len(all))
	}
	if kept := slices.DeleteFunc(slices.Clone(all), func(v string) bool { return slices.Contains(gone, v) }); len(surplus(kept, 0, now)) != 0 {
		t.Error("thinning again removes more:", surplus(kept, 0, now))
	}
	if n := len(surplus(all[:5], 3, now)); n != 2 {
		t.Error(n)
	}
}

func TestDue(t *testing.T) {
	now := time.Date(2027, 1, 6, 10, 0, 0, 0, time.UTC)
	daily := store.Schedule{Every: "day", Hour: 3}
	at := func(d, h int) time.Time { return time.Date(2027, 1, d, h, 0, 0, 0, time.UTC) }
	for i, c := range []struct {
		added time.Time
		last  store.Run
		want  bool
	}{
		{at(6, 9), store.Run{}, false},                     // set up after today's time
		{at(5, 9), store.Run{}, true},                      // never ran
		{at(1, 0), store.Run{Started: at(6, 3)}, false},    // ran today
		{at(1, 0), store.Run{Started: at(3, 3)}, true},     // the server was off
		{at(1, 0), store.Run{Status: "running"}, false},    //
		{at(6, 9), store.Run{Status: "interrupted"}, true}, // power cut
		{at(1, 0), store.Run{Started: at(5, 3), Status: "waiting"}, true},
	} {
		if Due(daily, false, c.added, c.last, now) != c.want {
			t.Errorf("case %d", i)
		}
	}
}
