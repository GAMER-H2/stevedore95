// Package parity protects data disks with SnapRAID: one or more extra disks
// hold parity, from which a failed disk can be rebuilt as of the last update.
package parity

import (
	"bufio"
	"compress/gzip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

type Service struct {
	Run   run.Runner
	Disks *disks.Manager
	Dir   string // for the settings, the main content file and file owners
}

const content = ".snapraid.content"

func parityName(i int) string {
	if i == 0 {
		return "parity"
	}
	return strconv.Itoa(i+1) + "-parity"
}

func (s *Service) conf() string { return filepath.Join(s.Dir, "snapraid.conf") }

// file is the parity file on a parity disk.
func file(p store.ParityDisk) string { return filepath.Join(p.Path, "snapraid."+p.Name) }

func (s *Service) config(p store.Parity) string {
	var b strings.Builder
	b.WriteString("# Written by Stevedore95. Changes made here are lost.\n")
	for _, x := range p.Parity {
		fmt.Fprintf(&b, "%s %s\n", x.Name, file(x))
	}
	fmt.Fprintf(&b, "content %s\n", filepath.Join(s.Dir, "snapraid.content"))
	for _, x := range p.Data {
		fmt.Fprintf(&b, "content %s\n", filepath.Join(x.Path, content))
	}
	for _, x := range p.Data {
		fmt.Fprintf(&b, "data %s %s/\n", x.Name, x.Path)
	}
	b.WriteString("exclude /lost+found/\nexclude /.Trash-*/\nexclude *.unrecoverable\nexclude *.!sync\nexclude *.part\nautosave 500\n")
	return b.String()
}

// Check validates a setup against the disks that are mounted now, and names the disks.
func (s *Service) Check(ctx context.Context, p *store.Parity, old *store.Parity) error {
	if len(p.Data) == 0 || len(p.Parity) == 0 {
		return errors.New("choose at least one disk to protect and one for parity")
	}
	if len(p.Parity) > 6 || len(p.Parity) > len(p.Data) {
		return errors.New("there can't be more parity disks than protected disks")
	}
	if !p.Schedule.OK() {
		return errors.New("choose when parity is updated")
	}
	if p.MaxGone < 1 || p.MaxGone > 1_000_000 {
		return errors.New("the number of deleted files must be from 1 to 1000000")
	}
	o, err := s.Disks.Overview(ctx)
	if err != nil {
		return err
	}
	seen := map[string]string{}
	var biggest, smallest uint64
	add := func(x *store.ParityDisk, parity bool) error {
		x.Path = filepath.Clean(x.Path)
		if strings.ContainsAny(x.Path, "\r\n#") || strings.TrimSpace(x.Path) != x.Path {
			return fmt.Errorf("%s has characters that SnapRAID can't use", x.Path)
		}
		if st, err := os.Stat(s.Disks.Paths.Prefix + x.Path); err != nil || !st.IsDir() {
			return fmt.Errorf("there is no folder %s", x.Path)
		}
		mt, err := s.Disks.MountOf(x.Path)
		if err != nil {
			return err
		}
		switch {
		case slices.Contains(o.Missing, x.Path):
			return fmt.Errorf("the disk at %s isn't connected; if several disks failed, replace them together", x.Path)
		case mt.Target == "/" || mt.Target == "":
			return fmt.Errorf("%s is on the system disk; choose folders on data disks", x.Path)
		case strings.Contains(mt.FSType, "mergerfs"):
			return fmt.Errorf("%s is a merged drive; choose the disks in it instead", x.Path)
		case seen[mt.Target] != "":
			return fmt.Errorf("%s and %s are on the same disk", x.Path, seen[mt.Target])
		case parity && x.Path != mt.Target:
			return fmt.Errorf("a parity disk is used as a whole; choose %s", mt.Target)
		}
		if parity {
			for _, pool := range o.Pools {
				if slices.ContainsFunc(pool.Branches, func(b disks.Branch) bool { return disks.Under(b.Path, mt.Target) }) {
					return fmt.Errorf("%s is part of the merged drive %s, so it can't hold parity", mt.Target, pool.Mountpoint)
				}
			}
		}
		seen[mt.Target] = x.Path
		total, _, _ := s.Disks.Usage(mt.Target)
		if !parity {
			biggest = max(biggest, total)
		} else if smallest == 0 || total < smallest {
			smallest = total
		}
		return nil
	}
	for i := range p.Data {
		if err := add(&p.Data[i], false); err != nil {
			return err
		}
	}
	for i := range p.Parity {
		if err := add(&p.Parity[i], true); err != nil {
			return err
		}
	}
	// Two disks of the same model can differ by a hair once formatted.
	if smallest < biggest-biggest/100 {
		return errors.New("a parity disk must be at least as big as the biggest disk it protects")
	}
	// A disk keeps its name for good, because SnapRAID knows its files by it.
	used := map[string]bool{}
	if old != nil {
		for i := range p.Data {
			p.Data[i].Name = ""
			for _, x := range old.Data {
				if x.Path == p.Data[i].Path {
					p.Data[i].Name, used[x.Name] = x.Name, true
				}
			}
		}
		for _, x := range old.Data {
			if !used[x.Name] {
				return fmt.Errorf("%s can't be taken out while it is protected; turn protection off and set it up again without it", x.Path)
			}
		}
		if len(p.Parity) < len(old.Parity) || !slices.EqualFunc(p.Parity[:len(old.Parity)], old.Parity, func(a, b store.ParityDisk) bool { return a.Path == b.Path }) {
			return errors.New("parity disks can be added, but not taken out or moved; to swap a broken one, use Rebuild")
		}
	} else {
		for i := range p.Data {
			p.Data[i].Name = ""
		}
	}
	n := 1
	for i := range p.Data {
		if p.Data[i].Name != "" {
			continue
		}
		for used["d"+strconv.Itoa(n)] {
			n++
		}
		p.Data[i].Name = "d" + strconv.Itoa(n)
		used[p.Data[i].Name] = true
	}
	for i := range p.Parity {
		p.Parity[i].Name = parityName(i)
	}
	return nil
}

// Save writes SnapRAID's settings.
func (s *Service) Save(p store.Parity) error {
	if err := os.MkdirAll(s.Dir, 0o700); err != nil {
		return err
	}
	return store.WriteFile(s.conf(), []byte(s.config(p)), 0o644)
}

// Remove deletes the parity and content files. The protected files stay.
func (s *Service) Remove(p store.Parity) error {
	var errs []error
	rm := func(path string) {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			errs = append(errs, err)
		}
	}
	for _, x := range p.Parity {
		if gone, _ := s.Disks.Missing([]string{x.Path}); gone == "" {
			rm(s.Disks.Paths.Prefix + file(x))
		}
	}
	for _, x := range p.Data {
		rm(filepath.Join(s.Disks.Paths.Prefix+x.Path, content))
	}
	rm(filepath.Join(s.Dir, "snapraid.content"))
	rm(s.conf())
	for _, x := range p.Data {
		rm(s.owners(x.Name))
	}
	return errors.Join(errs...)
}

// Mounts lists the places that have to be mounted.
func (s *Service) Mounts(p store.Parity) []string {
	out := []string{}
	for _, x := range append(slices.Clone(p.Parity), p.Data...) {
		if m, err := s.Disks.MountOf(x.Path); err == nil && m.Target != "/" {
			out = append(out, m.Target)
		} else {
			out = append(out, x.Path) // the disk is gone, so this is reported as missing
		}
	}
	return out
}

// Changes is what happened to the files since parity was last updated.
type Changes struct {
	Added    int `json:"added"`
	Removed  int `json:"removed"`
	Updated  int `json:"updated"`
	Moved    int `json:"moved"`
	Copied   int `json:"copied"`
	Restored int `json:"restored"`
}

// Gone counts what the old parity could still bring back.
func (c Changes) Gone() int { return c.Removed + c.Updated }

func (c Changes) Any() bool { return c != Changes{} }

// tags reads the machine-readable lines SnapRAID adds to its log.
type tags struct {
	w      io.Writer
	buf    []byte
	values map[string]string
	fatal  []string
}

func (t *tags) Write(p []byte) (int, error) {
	t.buf = append(t.buf, p...)
	for {
		i := slices.IndexFunc(t.buf, func(b byte) bool { return b == '\n' || b == '\r' })
		if i < 0 {
			return len(p), nil
		}
		line := string(t.buf[:i])
		t.buf = t.buf[i+1:]
		if rest, ok := strings.CutPrefix(line, "summary:"); ok {
			k, v, _ := strings.Cut(rest, ":")
			t.values[k] = v
		} else if rest, ok := strings.CutPrefix(line, "msg:fatal: "); ok {
			t.fatal = append(t.fatal, rest)
		} else if tag, _, ok := strings.Cut(line, ":"); ok && isTag(tag) {
			continue
		} else if strings.TrimSpace(line) != "" {
			fmt.Fprintln(t.w, line)
		}
	}
}

func isTag(s string) bool {
	switch s {
	case "msg", "argv", "conf", "uuid", "summary", "version", "unixtime", "command", "blocksize", "data", "mode", "parity", "2-parity",
		"3-parity", "4-parity", "5-parity", "6-parity", "content", "content_info", "autosave", "filter", "scan", "pool", "share", "hash",
		"run", "thermal", "block", "status", "entry", "unrecoverable", "recovered", "memory", "selftest", "size", "time", "statfs", "error", "strategy_error", "recover_sync", "recover_unsync":
		return true
	}
	return false
}

func (t *tags) n(key string) int { v, _ := strconv.Atoi(t.values[key]); return v }

func (s *Service) snapraid(ctx context.Context, w io.Writer, args ...string) (*tags, error) {
	t := &tags{w: w, values: map[string]string{}}
	err := s.Run.Stream(ctx, t, "", "snapraid", append([]string{"-c", s.conf(), "-l", ">&1"}, args...)...)
	if err != nil && ctx.Err() != nil {
		return t, errors.New("SnapRAID was stopped")
	}
	if err != nil && len(t.fatal) > 0 {
		err = errors.New(strings.Join(t.fatal[max(0, len(t.fatal)-4):], " "))
	}
	return t, err
}

func (s *Service) ready(p store.Parity) error {
	gone, err := s.Disks.Missing(s.Mounts(p))
	if err != nil {
		return err
	}
	if gone != "" {
		return fmt.Errorf("the disk at %s isn't mounted", gone)
	}
	return nil
}

// Diff compares the disks with the last update.
func (s *Service) Diff(ctx context.Context, w io.Writer, p store.Parity) (Changes, error) {
	if err := s.ready(p); err != nil {
		return Changes{}, err
	}
	t, err := s.snapraid(ctx, w, "diff")
	c := Changes{t.n("added"), t.n("removed"), t.n("updated"), t.n("moved"), t.n("copied"), t.n("restored")}
	if x := t.values["exit"]; x == "diff" || x == "equal" { // differences count as an error exit
		return c, nil
	}
	if err == nil {
		err = errors.New("SnapRAID gave an unexpected answer")
	}
	return c, err
}

// TooMany stops an update that would make lost files unrecoverable.
type TooMany struct {
	Changes
	Limit int
}

func (e TooMany) Error() string {
	return fmt.Sprintf("%d files were deleted and %d changed since the last update, more than the limit of %d. If that is right, choose Update Now. If it was an accident, choose Bring Back Deleted Files before anything else changes", e.Removed, e.Updated, e.Limit)
}

// Sync updates parity. Unless force is set, it stops if a lot has gone missing.
func (s *Service) Sync(ctx context.Context, w io.Writer, p store.Parity, force bool) error {
	first := false
	if _, err := os.Stat(filepath.Join(s.Dir, "snapraid.content")); errors.Is(err, fs.ErrNotExist) {
		first = true
	}
	c, err := s.Diff(ctx, w, p)
	if err != nil && !first {
		return err
	}
	if !first && !force && c.Gone() > p.MaxGone {
		return TooMany{c, p.MaxGone}
	}
	args := []string{"sync"}
	if force { // a disk that was emptied on purpose
		args = []string{"--force-empty", "sync"}
	}
	t, err := s.snapraid(ctx, w, args...)
	if err != nil {
		return err
	}
	if n := t.n("error_io") + t.n("error_data"); n > 0 {
		return fmt.Errorf("the update found %d damaged places; choose Repair", n)
	}
	if n := t.n("error_file"); n > 0 {
		fmt.Fprintf(w, "%d files changed during the update. They are protected from the next one.\n", n)
	}
	for _, x := range p.Data {
		if err := s.saveOwners(x); err != nil {
			fmt.Fprintf(w, "Note: couldn't note down who owns the files on %s: %v\n", x.Path, err)
		}
	}
	return nil
}

// Scrub reads part of the disks to find damage. all reads everything.
func (s *Service) Scrub(ctx context.Context, w io.Writer, p store.Parity, all bool) error {
	if err := s.ready(p); err != nil {
		return err
	}
	args := []string{"-p", "8", "-o", "10", "scrub"}
	if all {
		args = []string{"-p", "full", "scrub"}
	}
	t, err := s.snapraid(ctx, w, args...)
	if n := t.n("error_io") + t.n("error_data"); n > 0 {
		return ErrDamaged
	}
	return err
}

var ErrDamaged = errors.New("some files or parity are damaged; choose Repair to fix them from the parity")

// Repair fixes the damage that Scrub found.
func (s *Service) Repair(ctx context.Context, w io.Writer, p store.Parity) error {
	if err := s.ready(p); err != nil {
		return err
	}
	t, err := s.snapraid(ctx, w, "-e", "fix")
	return s.fixed(t, err)
}

// ErrIncomplete means that a repair finished, but not for every file.
var ErrIncomplete = errors.New("some files couldn't be recovered, because too much changed on the disks since the last update; the log lists them, and what is left of them ends in .unrecoverable")

func (s *Service) fixed(t *tags, err error) error {
	if n := t.n("error_unrecoverable"); n > 0 {
		return ErrIncomplete
	}
	return err
}

// Undelete brings back files that were deleted since the last update.
func (s *Service) Undelete(ctx context.Context, w io.Writer, p store.Parity) error {
	if err := s.ready(p); err != nil {
		return err
	}
	t, err := s.snapraid(ctx, w, "-m", "fix")
	if err = s.fixed(t, err); err != nil && !errors.Is(err, ErrIncomplete) {
		return err
	}
	for _, x := range p.Data {
		err = errors.Join(err, s.restoreOwners(x))
	}
	return err
}

// Rebuild fills empty disks with everything the lost ones held. The disks were
// already given their new paths in p. Files that can't be recovered are reported
// as ErrIncomplete once everything else is in place.
func (s *Service) Rebuild(ctx context.Context, w io.Writer, p store.Parity, names []string) error {
	args := []string{}
	for _, n := range names {
		args = append(args, "-d", n)
	}
	if err := s.ready(p); err != nil {
		return err
	}
	t, err := s.snapraid(ctx, w, append(args, "fix")...)
	if err = s.fixed(t, err); err != nil && !errors.Is(err, ErrIncomplete) {
		return err
	}
	for _, x := range p.Data {
		if slices.Contains(names, x.Name) {
			err = errors.Join(err, s.restoreOwners(x))
		}
	}
	return err
}

// --- owners and permissions

// SnapRAID doesn't keep who owns a file, and rebuilt files would be closed to
// every app. So each update also notes that down.

func (s *Service) owners(name string) string { return filepath.Join(s.Dir, "owners-"+name+".gz") }

func (s *Service) saveOwners(d store.ParityDisk) error {
	f, err := os.CreateTemp(s.Dir, ".owners-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	z := gzip.NewWriter(f)
	b := bufio.NewWriter(z)
	root := s.Disks.Paths.Prefix + d.Path
	err = filepath.WalkDir(root, func(path string, e fs.DirEntry, err error) error {
		if err != nil {
			return nil // unreadable or just deleted
		}
		info, err := e.Info()
		if err != nil {
			return nil
		}
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			fmt.Fprintf(b, "%o %d %d %q\n", st.Mode&0o7777, st.Uid, st.Gid, strings.TrimPrefix(path, root))
		}
		return nil
	})
	err = errors.Join(err, b.Flush(), z.Close(), f.Sync(), f.Close())
	if err != nil {
		return err
	}
	return os.Rename(f.Name(), s.owners(d.Name))
}

func (s *Service) restoreOwners(d store.ParityDisk) error {
	f, err := os.Open(s.owners(d.Name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	defer f.Close()
	z, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	root := s.Disks.Paths.Prefix + d.Path
	sc := bufio.NewScanner(z)
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		var mode uint32
		var uid, gid int
		var rel string
		if n, _ := fmt.Sscanf(sc.Text(), "%o %d %d %q", &mode, &uid, &gid, &rel); n != 4 {
			continue
		}
		path := root + rel
		info, err := os.Lstat(path)
		if err != nil {
			continue // deleted since
		}
		os.Lchown(path, uid, gid)
		if info.Mode()&fs.ModeSymlink == 0 {
			syscall.Chmod(path, mode)
		}
	}
	return sc.Err()
}
