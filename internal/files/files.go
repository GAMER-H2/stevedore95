// Package files is the file browser's view of the server.
package files

import (
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
	"unicode/utf8"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/run"
)

type Browser struct {
	Run       run.Runner
	MountInfo string
	Extra     []disks.Mount // disks that only simulated servers have
}

type Entry struct {
	Name    string    `json:"name"`
	Dir     bool      `json:"dir"`
	Link    string    `json:"link,omitempty"` // where a shortcut leads: a full path, or a web address
	Via     string    `json:"via,omitempty"`  // folder, file or web, if the shortcut is a .desktop file
	Gone    bool      `json:"gone,omitempty"` // a shortcut to something that isn't there
	Text    bool      `json:"text,omitempty"` // a file whose name has no ending to tell its kind, but which holds text
	Size    int64     `json:"size"`
	Mode    string    `json:"mode"`
	Owner   string    `json:"owner"`
	ModTime time.Time `json:"modTime"`
}

type Listing struct {
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
	Total   uint64  `json:"total"`
	Free    uint64  `json:"free"`
}

func Clean(p string) (string, error) {
	if !filepath.IsAbs(p) || strings.ContainsRune(p, 0) {
		return "", errors.New("paths must start with /")
	}
	return actual(filepath.Clean(p)), nil
}

// JSON can't hold names that aren't UTF-8, such as those from an old zip file. On their way to the desktop, each byte
// that makes no sense becomes a character that nobody uses, and Clean turns it back.
const odd = 0x10ff00

func shown(p string) string {
	if utf8.ValidString(p) {
		return p
	}
	var b strings.Builder
	for i, r := range p {
		if r == utf8.RuneError && p[i] >= 0x80 && !strings.HasPrefix(p[i:], "\uFFFD") {
			r = odd + rune(p[i])
		}
		b.WriteRune(r)
	}
	return b.String()
}

func actual(p string) string {
	if !strings.ContainsFunc(p, func(r rune) bool { return r >= odd+0x80 }) {
		return p
	}
	var b strings.Builder
	for _, r := range p {
		if r >= odd+0x80 {
			b.WriteByte(byte(r - odd))
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

func checkName(n string) error {
	if n == "" || n == "." || n == ".." || strings.ContainsAny(n, "/\x00") || len(n) > 255 {
		return fmt.Errorf("%q isn't a valid name", n)
	}
	return nil
}

func (b *Browser) List(path string) (Listing, error) {
	path, err := Clean(path)
	if err != nil {
		return Listing{}, err
	}
	des, err := os.ReadDir(path)
	if err != nil {
		return Listing{}, err
	}
	l := Listing{Path: shown(path), Entries: make([]Entry, 0, len(des))}
	owners := map[uint32]string{}
	peek := peeker(path)
	for _, de := range des {
		info, err := de.Info()
		if err != nil {
			continue // deleted while listing
		}
		e := Entry{Name: de.Name(), Dir: de.IsDir(), Size: info.Size(), Mode: info.Mode().String(), ModTime: info.ModTime()}
		e.look(path, info.Mode()&fs.ModeSymlink != 0)
		e.Text = peek(e)
		e.Name, e.Link = shown(e.Name), shown(e.Link)
		if st, ok := info.Sys().(*syscall.Stat_t); ok {
			if _, ok := owners[st.Uid]; !ok {
				id := strconv.Itoa(int(st.Uid))
				owners[st.Uid] = id
				if u, err := user.LookupId(id); err == nil {
					owners[st.Uid] = u.Username
				}
			}
			e.Owner = owners[st.Uid]
		}
		l.Entries = append(l.Entries, e)
	}
	var s syscall.Statfs_t
	if syscall.Statfs(path, &s) == nil {
		l.Total, l.Free = uint64(s.Blocks)*uint64(s.Bsize), uint64(s.Bavail)*uint64(s.Bsize)
	}
	return l, nil
}

// Removable refuses paths whose loss would break the server. Deleting a folder
// with a disk mounted somewhere inside would erase that disk, so that is refused too.
func (b *Browser) Removable(path string) error {
	if real, err := filepath.EvalSymlinks(filepath.Dir(path)); err == nil {
		path = filepath.Join(real, filepath.Base(path)) // see through linked parents
	}
	if strings.Count(path, "/") == 1 {
		return fmt.Errorf("%s is a system folder", path)
	}
	for _, sys := range []string{"/bin", "/boot", "/dev", "/etc/systemd", "/lib", "/lib64", "/proc", "/sbin", "/sys", "/usr", "/var/lib/docker"} {
		if disks.Under(path, sys) && !disks.Under(path, "/usr/local") || path == "/usr/local" {
			return fmt.Errorf("%s is part of the system; use the terminal if you're sure", path)
		}
	}
	mounts, err := b.mounts()
	if err != nil {
		return fmt.Errorf("can't check for mounted disks: %w", err)
	}
	for _, m := range mounts {
		if disks.Under(m.Target, path) {
			return fmt.Errorf("a disk is mounted at %s", m.Target)
		}
	}
	return nil
}

// adopt gives something we created the same owner as the folder it is in,
// because the service itself runs as root.
func adopt(path string) {
	if os.Geteuid() != 0 {
		return
	}
	if st, err := os.Stat(filepath.Dir(path)); err == nil {
		if s, ok := st.Sys().(*syscall.Stat_t); ok {
			os.Lchown(path, int(s.Uid), int(s.Gid))
		}
	}
}

// Mkdir makes a folder. With keep, a folder that is already there is fine.
func (b *Browser) Mkdir(dir, name string, keep bool) error {
	dir, err := Clean(dir)
	if err == nil {
		err = checkName(name)
	}
	if err != nil {
		return err
	}
	p := filepath.Join(dir, name)
	if err := os.Mkdir(p, 0o775); err != nil {
		if st, serr := os.Stat(p); keep && serr == nil && st.IsDir() {
			return nil
		}
		return err
	}
	adopt(p)
	return nil
}

func (b *Browser) Rename(path, name string) error {
	path, err := Clean(path)
	if err == nil {
		err = checkName(name)
	}
	if err == nil {
		err = b.Removable(path)
	}
	if err != nil {
		return err
	}
	to := filepath.Join(filepath.Dir(path), actual(name))
	if there, err := os.Lstat(to); err == nil {
		// Some disks don't tell a.txt from A.TXT.
		if st, err := os.Lstat(path); err != nil || !strings.EqualFold(filepath.Base(path), name) || !os.SameFile(st, there) {
			return fmt.Errorf("%s already exists", name)
		}
	}
	return os.Rename(path, to)
}

func (b *Browser) Delete(w io.Writer, paths []string) error {
	clean := make([]string, len(paths))
	for i, p := range paths {
		c, err := Clean(p)
		if err != nil {
			return err
		}
		if err := b.Removable(c); err != nil {
			return err
		}
		clean[i] = c
	}
	for _, p := range clean {
		fmt.Fprintf(w, "Deleting %s\n", p)
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

// Transfer copies or moves items into a folder. It never overwrites.
func (b *Browser) Transfer(ctx context.Context, w io.Writer, paths []string, dest string, move bool) error {
	dest, err := Clean(dest)
	if err != nil {
		return err
	}
	if st, err := os.Stat(dest); err != nil {
		return err
	} else if !st.IsDir() {
		return fmt.Errorf("%s isn't a folder", dest)
	}
	type step struct{ from, to string }
	var steps []step
	targets := []string{}
	for _, p := range paths {
		from, err := Clean(p)
		if err != nil {
			return err
		}
		if move {
			if err := b.Removable(from); err != nil {
				return err
			}
		}
		if move && filepath.Dir(from) == dest {
			continue // it is there already
		}
		if disks.Under(dest, from) {
			return fmt.Errorf("can't put %s inside itself", from)
		}
		to := filepath.Join(dest, filepath.Base(from))
		if !move && filepath.Dir(from) == dest {
			to = freeCopy(to)
		}
		if _, err := os.Lstat(to); err == nil || slices.Contains(targets, to) {
			return fmt.Errorf("%s already exists in %s", filepath.Base(to), dest)
		}
		targets = append(targets, to)
		steps = append(steps, step{from, to})
	}
	for _, s := range steps {
		// cp and mv handle sparse files, attributes and crossing disks properly.
		cmd := []string{"cp", "-a"}
		if move {
			cmd = []string{"mv"}
		}
		err := b.Run.Stream(ctx, w, "", cmd[0], append(cmd[1:], "--", s.from, s.to)...)
		if st, lerr := os.Lstat(s.to); lerr == nil && st.IsDir() && !move {
			os.RemoveAll(filepath.Join(s.to, Bin)) // of a whole disk
		}
		if err != nil {
			return err
		}
	}
	return nil
}

// Upload stores a file under a temporary name until it has fully arrived.
func (b *Browser) Upload(dir, name string, body io.Reader) error {
	dir, err := Clean(dir)
	if err == nil {
		err = checkName(name)
	}
	if err != nil {
		return err
	}
	to := filepath.Join(dir, name)
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("%s already exists", name)
	}
	f, err := os.CreateTemp(dir, ".upload-*")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = io.Copy(f, body)
	if err = errors.Join(err, f.Chmod(0o664), f.Close()); err != nil {
		return err
	}
	adopt(f.Name())
	// Link fails if the name was taken during the upload; Rename would overwrite.
	if err := os.Link(f.Name(), to); errors.Is(err, fs.ErrExist) {
		return fmt.Errorf("%s already exists", name)
	} else if err != nil {
		return os.Rename(f.Name(), to) // filesystems without hard links
	}
	return nil
}
