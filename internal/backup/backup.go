// Package backup copies folders of the server to another disk or computer with rsync.
package backup

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

type Service struct {
	Run   run.Runner
	Disks *disks.Manager
	SSH   string // folder for the key used to reach other computers
	// Now is the clock; tests change it.
	Now func() time.Time
}

const (
	marker     = ".stevedore95-backup" // proves that a folder is this backup's
	unfinished = ".unfinished"
	stamp      = "2006-01-02_150405"
)

var (
	versionRe = regexp.MustCompile(`^\d{4}-\d\d-\d\d_\d{6}$`)
	hostRe    = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9.:_-]{0,250}$`)
	userRe    = regexp.MustCompile(`^[A-Za-z0-9_][A-Za-z0-9_.-]{0,31}$`)
	// plain filesystems have no owners, permissions or hard links.
	plain = []string{"vfat", "exfat", "msdos", "ntfs", "ntfs3", "fuseblk"}
)

// ErrWaiting means the destination isn't connected. The backup runs once it is.
var ErrWaiting = errors.New("the backup disk isn't connected")

// place is where a backup is kept: a folder here, or one on another computer.
type place interface {
	target(parts ...string) string // for rsync
	list(ctx context.Context) ([]string, error)
	mark(ctx context.Context, id string) error
	marked(ctx context.Context) (string, error) // the ID in the marker, "" without one
	rename(ctx context.Context, from, to string) error
	// settle waits until everything is really on the disk, so that a backup
	// that counts as finished survives a power cut.
	settle(ctx context.Context) error
	remove(ctx context.Context, name string) error
}

type local struct {
	run run.Runner
	dir string
}

func (l local) target(parts ...string) string {
	return filepath.Join(append([]string{l.dir}, parts...)...) + "/"
}

func (l local) list(context.Context) ([]string, error) {
	out := []string{}
	entries, err := os.ReadDir(l.dir)
	for _, e := range entries {
		if !strings.HasPrefix(e.Name(), ".stevedore95-") { // the marker, or what a power cut left of it
			out = append(out, e.Name())
		}
	}
	return out, err
}

func (l local) mark(_ context.Context, id string) error {
	if err := os.MkdirAll(l.dir, 0o755); err != nil {
		return err
	}
	return store.WriteFile(filepath.Join(l.dir, marker), []byte(id+"\n"), 0o644)
}

func (l local) marked(context.Context) (string, error) {
	raw, err := os.ReadFile(filepath.Join(l.dir, marker))
	if errors.Is(err, os.ErrNotExist) {
		return "", nil
	}
	return strings.TrimSpace(string(raw)), err
}

func (l local) rename(ctx context.Context, from, to string) error {
	if err := l.settle(ctx); err != nil {
		return err
	}
	return errors.Join(os.Rename(filepath.Join(l.dir, from), filepath.Join(l.dir, to)), l.settle(ctx))
}

func (l local) settle(context.Context) error {
	d, err := os.Open(l.dir)
	if err != nil {
		return err
	}
	defer d.Close()
	return syncfs(d)
}

func (l local) remove(ctx context.Context, name string) error {
	_, err := l.run.Output(ctx, "rm", "-rf", "--one-file-system", "--", filepath.Join(l.dir, name))
	return err
}

func (s *Service) place(b store.Backup) place {
	if b.Remote != nil {
		return remote{s, *b.Remote, b.Dest}
	}
	return local{s.Run, b.Dest}
}

func (s *Service) now() time.Time {
	if s.Now != nil {
		return s.Now()
	}
	return time.Now()
}

// Check validates a new or changed backup, creates its folder and remembers
// which disks have to be there. all are the saved backups.
func (s *Service) Check(ctx context.Context, b *store.Backup, all []store.Backup) error {
	b.Name = strings.TrimSpace(b.Name)
	if b.Name == "" || len(b.Name) > 60 {
		return errors.New("enter a name of up to 60 characters")
	}
	if len(b.Sources) == 0 {
		return errors.New("choose at least one folder to back up")
	}
	if !b.Schedule.OK() {
		return errors.New("choose when the backup runs")
	}
	if b.Keep < 0 || b.Keep > 1000 {
		return errors.New("keep between 1 and 1000 versions")
	}
	for i, src := range b.Sources {
		if !filepath.IsAbs(src) {
			return errors.New("folders must be full paths such as /mnt/disk1/Photos")
		}
		real, err := filepath.EvalSymlinks(src)
		if err != nil {
			return fmt.Errorf("there is no folder %s", src)
		}
		b.Sources[i] = real
	}
	slices.Sort(b.Sources)
	b.Sources = slices.Compact(b.Sources)
	for i, src := range b.Sources {
		for _, other := range b.Sources[:i] {
			if disks.Under(src, other) {
				return fmt.Errorf("%s is already part of %s", src, other)
			}
		}
	}
	b.Exclude = slices.DeleteFunc(b.Exclude, func(x string) bool { return strings.TrimSpace(x) == "" })
	if slices.ContainsFunc(b.Exclude, func(x string) bool { return strings.ContainsAny(x, "\r\n") || len(x) > 300 }) {
		return errors.New("a pattern to leave out is too long")
	}
	if !filepath.IsAbs(b.Dest) || filepath.Clean(b.Dest) == "/" || strings.ContainsAny(b.Dest, "\r\n") {
		return errors.New("choose a folder to keep the backup in")
	}
	b.Dest = filepath.Clean(b.Dest)
	if b.Remote != nil {
		if err := checkRemote(*b.Remote); err != nil {
			return err
		}
		b.Mount, b.Eject = "", false
	} else if err := s.checkLocal(b); err != nil {
		return err
	}
	b.Needs = nil
	for _, x := range all {
		if x.ID == b.ID {
			if slices.Equal(x.Sources, b.Sources) {
				b.Needs = x.Needs // the disks may be missing right now
			}
		} else if sameComputer(x.Remote, b.Remote) && (disks.Under(b.Dest, x.Dest) || disks.Under(x.Dest, b.Dest)) {
			return fmt.Errorf("the backup %s is already kept in %s; choose another folder", x.Name, x.Dest)
		}
	}
	if b.Needs == nil {
		b.Needs = []string{}
		for _, src := range b.Sources {
			m, err := s.Disks.Mounts(src)
			if err != nil {
				return err
			}
			for _, x := range m {
				if !slices.Contains(b.Needs, x) {
					b.Needs = append(b.Needs, x)
				}
			}
		}
	}
	p := s.place(*b)
	id, err := p.marked(ctx)
	if err != nil {
		return err
	}
	if id == "" {
		if have, err := p.list(ctx); err == nil && len(have) > 0 && slices.ContainsFunc(have, func(n string) bool { return n != "lost+found" && n != files.Bin }) {
			return fmt.Errorf("%s already contains other files; choose an empty or new folder", b.Dest)
		}
	}
	return p.mark(ctx, b.ID)
}

func sameComputer(a, b *store.Remote) bool {
	if a == nil || b == nil {
		return a == b
	}
	return *a == *b
}

func (s *Service) checkLocal(b *store.Backup) error {
	// The folder may not exist yet, so look at the closest one that does.
	dir := b.Dest
	for {
		real, err := filepath.EvalSymlinks(dir)
		if err == nil {
			b.Dest = filepath.Join(real, strings.TrimPrefix(b.Dest, dir))
			break
		}
		dir = filepath.Dir(dir)
	}
	mt, err := s.Disks.MountOf(b.Dest)
	if err != nil {
		return err
	}
	b.Mount = mt.Target
	if b.Mount == "/" {
		b.Mount = ""
	}
	for _, src := range b.Sources {
		if src == "/" && b.Mount == "" {
			return errors.New("a backup of the whole system has to go to another disk")
		}
		if src != "/" && disks.Under(b.Dest, src) || disks.Under(src, b.Dest) {
			return fmt.Errorf("the backup can't be kept inside %s, which is one of the folders it copies", src)
		}
	}
	if b.Versions && slices.Contains(plain, mt.FSType) {
		return fmt.Errorf("dated versions need a disk formatted as ext4 or xfs, and this one is %s; choose a plain copy instead", mt.FSType)
	}
	if b.Eject && b.Mount == "" {
		return errors.New("the system disk can't be disconnected")
	}
	return nil
}

// SameDisk reports whether a backup would be lost together with its originals.
func (s *Service) SameDisk(b store.Backup) bool {
	if b.Remote != nil {
		return false
	}
	if b.Mount != "" && slices.Contains(b.Needs, b.Mount) {
		return true
	}
	return b.Mount == "" && slices.ContainsFunc(b.Sources, func(src string) bool {
		mt, err := s.Disks.MountOf(src)
		return err == nil && mt.Target == "/"
	})
}

// quietly passes output on, but only one progress update every ten seconds.
type quietly struct {
	w    io.Writer
	buf  []byte
	last time.Time
	tail []string // the last complete lines
}

func (q *quietly) Write(p []byte) (int, error) {
	q.buf = append(q.buf, p...)
	for {
		i := bytes.IndexAny(q.buf, "\r\n")
		if i < 0 {
			return len(p), nil
		}
		line, progress := string(q.buf[:i]), q.buf[i] == '\r'
		q.buf = q.buf[i+1:]
		if progress {
			if time.Since(q.last) < 10*time.Second {
				continue
			}
			q.last = time.Now()
		} else if q.tail = append(q.tail, line); len(q.tail) > 60 {
			q.tail = q.tail[1:]
		}
		if strings.TrimSpace(line) != "" {
			fmt.Fprintln(q.w, line)
		}
	}
}

func exitCode(err error) int {
	var e *exec.ExitError
	if errors.As(err, &e) {
		return e.ExitCode()
	}
	return -1
}

// systemJunk is left out of a backup of the whole system.
var systemJunk = []string{"/proc/*", "/sys/*", "/dev/*", "/run/*", "/tmp/*", "/var/tmp/*", "/swap.img", "/swapfile"}

func (s *Service) args(b store.Backup) []string {
	// SELinux labels belong to a place, and rsync isn't allowed to remove them.
	args := []string{"-aHAX", "--numeric-ids", "--filter=-xrs security.selinux", "--filter=-xrs system.*"}
	if b.Remote != nil {
		args = append([]string{"-aH", "--numeric-ids", "--protect-args"}, s.sshArgs(*b.Remote)...)
	} else if mt, err := s.Disks.MountOf(b.Dest); err == nil && slices.Contains(plain, mt.FSType) {
		args = []string{"-rt", "--modify-window=2"}
	}
	return append(args, "--relative", "--info=progress2,stats1", "--human-readable")
}

// Do runs a backup. A partial result is reported as an error with that status.
func (s *Service) Do(ctx context.Context, w io.Writer, b store.Backup) error {
	if b.Mount != "" {
		if err := s.Disks.Attach(ctx, w, b.Mount); err != nil {
			return err
		}
		if gone, err := s.Disks.Missing([]string{b.Mount}); err != nil {
			return err
		} else if gone != "" {
			return ErrWaiting
		}
	}
	if gone, err := s.Disks.Missing(b.Needs); err != nil {
		return err
	} else if gone != "" {
		return fmt.Errorf("the disk at %s isn't mounted, so there is nothing to copy; the earlier backup was left alone", gone)
	}
	p := s.place(b)
	id, err := p.marked(ctx)
	if err != nil {
		if b.Remote != nil {
			return fmt.Errorf("%w: %w", ErrWaiting, err)
		}
		return err
	}
	if id != b.ID {
		return fmt.Errorf("%s doesn't look like the folder of this backup; was the disk replaced or erased? Open the backup's properties and press OK to start again there", b.Dest)
	}
	for _, src := range b.Sources {
		st, err := os.Stat(src)
		if err != nil {
			return fmt.Errorf("%s is gone; the earlier backup was left alone", src)
		}
		if !st.IsDir() {
			continue
		}
		entries, err := os.ReadDir(src)
		if err != nil {
			return err
		}
		if len(entries) == 0 {
			return fmt.Errorf("%s is empty, so the backup stopped to protect the earlier copy; if that is right, take the folder out of this backup", src)
		}
	}
	args := append(s.args(b), "--delete", "--delete-excluded", "--exclude="+files.Bin+"/")
	if slices.Contains(b.Sources, "/") {
		args = append(args, "--one-file-system")
		for _, x := range systemJunk {
			args = append(args, "--exclude="+x)
		}
	}
	for _, x := range b.Exclude {
		args = append(args, "--exclude="+strings.TrimSpace(x))
	}
	err = s.copy(ctx, w, b, p, args)
	if b.Eject && b.Mount != "" {
		if derr := s.Disks.Detach(ctx, w, b.Mount); derr != nil {
			fmt.Fprintln(w, "The disk is still in use, so it wasn't disconnected:", derr)
		} else {
			fmt.Fprintln(w, "The backup disk is disconnected and can be unplugged.")
		}
	}
	return err
}

// Partial is a backup that finished, but couldn't read or write some files.
type Partial struct{ Message string }

func (p Partial) Error() string { return p.Message }

func (s *Service) copy(ctx context.Context, w io.Writer, b store.Backup, p place, args []string) error {
	if !b.Versions {
		// The marker isn't in the sources, so --delete must be told to keep it.
		args = append(args, "--filter=protect /"+marker)
		return errors.Join(s.rsync(ctx, w, append(append(args, b.Sources...), p.target())), p.settle(ctx))
	}
	for {
		versions, err := s.versions(ctx, p)
		if err != nil {
			return err
		}
		all := slices.Clone(args)
		if len(versions) > 0 { // unchanged files are shared with the last version
			all = append(all, "--link-dest=../"+versions[len(versions)-1])
		}
		err = s.rsync(ctx, w, append(append(all, b.Sources...), p.target(unfinished)))
		var part Partial
		if errors.Is(err, errFull) && len(versions) > 1 {
			fmt.Fprintf(w, "The disk is full. Deleting the oldest version, %s, and trying again.\n", versions[0])
			if err := p.remove(ctx, versions[0]); err != nil {
				return err
			}
			continue
		}
		if err != nil && !errors.As(err, &part) {
			return err
		}
		name := s.now().Format(stamp)
		if rerr := p.rename(ctx, unfinished, name); rerr != nil {
			return rerr
		}
		fmt.Fprintln(w, "Saved as", name)
		for _, old := range surplus(append(versions, name), b.Keep, s.now()) {
			fmt.Fprintln(w, "Deleting old version", old)
			if rerr := p.remove(ctx, old); rerr != nil {
				return errors.Join(err, rerr)
			}
		}
		return err
	}
}

var errFull = errors.New("the backup disk is full")

func (s *Service) rsync(ctx context.Context, w io.Writer, args []string) error {
	q := &quietly{w: w}
	err := s.Run.Stream(ctx, q, "", "rsync", args...)
	if err == nil {
		return nil
	}
	if ctx.Err() != nil {
		return errors.New("the copy was stopped")
	}
	first := ""
	for _, l := range q.tail {
		if strings.Contains(l, "No space left on device") || strings.Contains(l, "Disk quota exceeded") {
			return errFull
		}
		if first == "" && strings.HasPrefix(l, "rsync: ") {
			first = strings.TrimPrefix(l, "rsync: ")
		}
	}
	switch exitCode(err) {
	case 24: // files vanished while copying, which is normal on a busy server
		return nil
	case 23:
		return Partial{"some files couldn't be copied; the first problem was: " + first}
	case 12, 30, 35, 255:
		if first == "" {
			first = err.Error()
		}
		return fmt.Errorf("the connection was lost: %s", first)
	}
	if first != "" {
		return errors.New(first)
	}
	return err
}

func (s *Service) versions(ctx context.Context, p place) ([]string, error) {
	names, err := p.list(ctx)
	names = slices.DeleteFunc(names, func(n string) bool { return !versionRe.MatchString(n) })
	slices.Sort(names)
	return names, err
}

// Versions lists the dated versions of a backup, oldest first.
func (s *Service) Versions(ctx context.Context, b store.Backup) ([]string, error) {
	return s.versions(ctx, s.place(b))
}

// surplus picks the versions to delete. With keep 0 they thin out with age:
// everything from the last day, then one a day for a week, one a week for a
// month and one a month for a year.
func surplus(versions []string, keep int, now time.Time) []string {
	if keep > 0 {
		return versions[:max(len(versions)-keep, 0)]
	}
	out := []string{}
	seen := map[string]bool{}
	for i := len(versions) - 1; i >= 0; i-- { // newest first, so the newest of each period stays
		t, err := time.ParseInLocation(stamp, versions[i], now.Location())
		if err != nil || i == len(versions)-1 {
			continue
		}
		age := now.Sub(t)
		const day = 24 * time.Hour
		var slot string
		y, week := t.ISOWeek()
		switch {
		case age < day:
			continue
		case age < 8*day:
			slot = t.Format("day 2006-01-02")
		case age < 35*day:
			slot = fmt.Sprintf("week %d-%d", y, week)
		case age < 370*day:
			slot = t.Format("month 2006-01")
		default:
			slot = "old"
			seen[slot] = true
		}
		if seen[slot] {
			out = append(out, versions[i])
		}
		seen[slot] = true
	}
	slices.Sort(out)
	return out
}

// Restore copies files back. path is one of the backed-up folders or something
// inside it, or "" for everything; to is "" for the original places.
func (s *Service) Restore(ctx context.Context, w io.Writer, b store.Backup, version, path, to string) error {
	if b.Mount != "" {
		if err := s.Disks.Attach(ctx, w, b.Mount); err != nil {
			return err
		}
		if gone, err := s.Disks.Missing([]string{b.Mount}); err != nil || gone != "" {
			return errors.Join(ErrWaiting, err)
		}
	}
	from := []string{}
	if b.Versions {
		all, err := s.Versions(ctx, b)
		if err != nil {
			return err
		}
		if !slices.Contains(all, version) {
			return errors.New("that version no longer exists")
		}
		from = append(from, version)
	}
	if path != "" {
		path = filepath.Clean(path)
		if !slices.ContainsFunc(b.Sources, func(src string) bool { return disks.Under(path, src) }) {
			return fmt.Errorf("%s isn't part of this backup", path)
		}
	}
	if to == "" {
		if gone, err := s.Disks.Missing(b.Needs); err != nil {
			return err
		} else if gone != "" {
			return fmt.Errorf("the disk at %s isn't mounted; mount it first, or restore to another folder", gone)
		}
		to = "/"
	} else if st, err := os.Stat(to); err != nil || !st.IsDir() {
		return fmt.Errorf("there is no folder %s", to)
	}
	wanted := []string{path}
	if path == "" {
		wanted = b.Sources
	}
	if to == "/" && slices.Contains(wanted, "/") {
		return errors.New("the whole system can't be restored over itself while it runs; choose a folder, or restore to another place")
	}
	args := append(s.args(b), "--exclude=/"+marker, "--exclude=/"+unfinished)
	if to == "/" {
		// Folders above the restored ones exist already and keep their settings.
		args = append(args, "--no-implied-dirs")
	}
	for _, x := range wanted {
		args = append(args, s.place(b).target(from...)+"./"+strings.TrimPrefix(x, "/"))
	}
	return s.rsync(ctx, w, append(args, to))
}

// Due reports whether a backup should start now. A run that was missed, because
// the server was off or the disk was away, is due as soon as it is possible.
func Due(sch store.Schedule, paused bool, added time.Time, last store.Run, now time.Time) bool {
	if paused || sch.Every == "never" || last.Status == "running" {
		return false
	}
	if last.Status == "interrupted" {
		return true
	}
	latest := sch.Latest(now)
	return latest.After(added) && latest.After(last.Started)
}
