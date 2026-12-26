package disks

import (
	"fmt"
	"os"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

const marker = "# Managed by Stevedore95"

type fstabEntry struct {
	Source, Target, FSType, Options string
	Pass                            int
	Managed                         bool
	line                            int
}

func (e fstabEntry) String() string {
	return fmt.Sprintf("%s %s %s %s 0 %d", e.Source, e.Target, e.FSType, e.Options, e.Pass)
}

// fstab keeps every original line, so comments and other entries are never touched.
type fstab struct{ lines []string }

func parseFstab(raw string) *fstab {
	return &fstab{strings.Split(strings.TrimRight(raw, "\n"), "\n")}
}

func (f *fstab) String() string { return strings.Join(f.lines, "\n") + "\n" }

func (f *fstab) entries() []fstabEntry {
	var out []fstabEntry
	for i, l := range f.lines {
		p := strings.Fields(l)
		if len(p) < 3 || strings.HasPrefix(p[0], "#") {
			continue
		}
		e := fstabEntry{Source: unescaper.Replace(p[0]), Target: unescaper.Replace(p[1]), FSType: p[2], line: i,
			Managed: i > 0 && strings.TrimSpace(f.lines[i-1]) == marker}
		if len(p) > 3 {
			e.Options = p[3]
		}
		out = append(out, e)
	}
	return out
}

func (f *fstab) find(target string) *fstabEntry {
	for _, e := range f.entries() {
		if e.Target == target {
			return &e
		}
	}
	return nil
}

// set replaces the entry for the same mount point, or adds one at the end.
func (f *fstab) set(e fstabEntry) {
	if old := f.find(e.Target); old != nil {
		f.lines[old.line] = e.String()
		return
	}
	f.lines = append(f.lines, marker, e.String())
}

func (f *fstab) remove(target string) {
	e := f.find(target)
	if e == nil {
		return
	}
	from := e.line
	if e.Managed {
		from--
	}
	f.lines = append(f.lines[:from:from], f.lines[e.line+1:]...)
}

func (m *Manager) readFstab() (*fstab, error) {
	raw, err := os.ReadFile(m.Paths.Fstab)
	if err != nil {
		return nil, err
	}
	return parseFstab(string(raw)), nil
}

// writeFstab saves the new table and returns a function that puts the old one back.
func (m *Manager) writeFstab(f *fstab) (undo func() error, err error) {
	old, err := os.ReadFile(m.Paths.Fstab)
	if err != nil {
		return nil, err
	}
	// The first backup is kept for good; the second always holds the previous version.
	original := m.Paths.Fstab + ".before-stevedore95"
	if _, err := os.Stat(original); os.IsNotExist(err) {
		if err := store.WriteFile(original, old, 0o644); err != nil {
			return nil, err
		}
	}
	if err := store.WriteFile(m.Paths.Fstab+".bak", old, 0o644); err != nil {
		return nil, err
	}
	if err := store.WriteFile(m.Paths.Fstab, []byte(f.String()), 0o644); err != nil {
		return nil, err
	}
	return func() error { return store.WriteFile(m.Paths.Fstab, old, 0o644) }, nil
}
