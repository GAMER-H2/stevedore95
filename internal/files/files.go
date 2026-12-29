// Package files is the file browser's view of the server.
package files

import (
	"archive/zip"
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
	"github.com/GAMER-H2/stevedore95/internal/store"
)

const maxText = 2 << 20

type Browser struct {
	Run       run.Runner
	MountInfo string
	Extra     []disks.Mount // disks that only simulated servers have
}

type Entry struct {
	Name    string    `json:"name"`
	Dir     bool      `json:"dir"`
	Link    string    `json:"link,omitempty"`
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
	return filepath.Clean(p), nil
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
	l := Listing{Path: path, Entries: make([]Entry, 0, len(des))}
	owners := map[uint32]string{}
	for _, de := range des {
		info, err := de.Info()
		if err != nil {
			continue // deleted while listing
		}
		e := Entry{Name: de.Name(), Dir: de.IsDir(), Size: info.Size(), Mode: info.Mode().String(), ModTime: info.ModTime()}
		if info.Mode()&fs.ModeSymlink != 0 {
			full := filepath.Join(path, e.Name)
			e.Link, _ = os.Readlink(full)
			if t, err := os.Stat(full); err == nil {
				e.Dir, e.Size = t.IsDir(), t.Size()
			}
		}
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
	to := filepath.Join(filepath.Dir(path), name)
	if _, err := os.Lstat(to); err == nil {
		return fmt.Errorf("%s already exists", name)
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
		if disks.Under(dest, from) {
			return fmt.Errorf("can't put %s inside itself", from)
		}
		to := filepath.Join(dest, filepath.Base(from))
		if !move && filepath.Dir(from) == dest {
			to = freeName(to)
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

func freeName(p string) string {
	ext := filepath.Ext(p)
	stem := strings.TrimSuffix(p, ext)
	for i := 1; ; i++ {
		c := fmt.Sprintf("%s (copy %d)%s", stem, i, ext)
		if _, err := os.Lstat(c); err != nil {
			return c
		}
	}
}

// Text is a small text file, with a version so edits can't overwrite newer ones.
type Text struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Version string `json:"version"`
}

func version(st os.FileInfo) string { return fmt.Sprintf("%d-%d", st.ModTime().UnixNano(), st.Size()) }

func (b *Browser) ReadText(path string) (Text, error) {
	path, err := Clean(path)
	if err != nil {
		return Text{}, err
	}
	st, err := os.Stat(path)
	if err != nil {
		return Text{}, err
	}
	if !st.Mode().IsRegular() {
		return Text{}, errors.New("this isn't a regular file")
	}
	if st.Size() > maxText {
		return Text{}, errors.New("this file is too large for Notepad (over 2 MB)")
	}
	f, err := os.Open(path)
	if err != nil {
		return Text{}, err
	}
	defer f.Close()
	raw, err := io.ReadAll(io.LimitReader(f, maxText+1)) // /proc files report size 0
	if err != nil {
		return Text{}, err
	}
	if !utf8.Valid(raw) || slices.Contains(raw, 0) {
		return Text{}, errors.New("this isn't a text file")
	}
	return Text{path, string(raw), version(st)}, nil
}

func (b *Browser) WriteText(t Text) (Text, error) {
	path, err := Clean(t.Path)
	if err != nil {
		return t, err
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // save through links instead of replacing them
	}
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) && t.Version == "" {
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
		if err != nil {
			return t, err
		}
		_, err = f.WriteString(t.Content)
		if err = errors.Join(err, f.Close()); err != nil {
			return t, err
		}
		adopt(path)
		return b.ReadText(path)
	}
	if err != nil {
		return t, err
	}
	if t.Version != version(st) {
		return t, errors.New("this file was changed by something else since you opened it")
	}
	if err := store.WriteFile(path, []byte(t.Content), st.Mode().Perm()); err != nil {
		return t, err
	}
	if s, ok := st.Sys().(*syscall.Stat_t); ok && os.Geteuid() == 0 {
		os.Chown(path, int(s.Uid), int(s.Gid))
	}
	return b.ReadText(path)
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

// Zip streams a folder as a zip file.
func (b *Browser) Zip(w io.Writer, dir string) error {
	z := zip.NewWriter(w)
	root := filepath.Dir(dir)
	err := filepath.WalkDir(dir, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() && d.Name() == Bin {
			return filepath.SkipDir
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		if !d.IsDir() && !info.Mode().IsRegular() {
			return nil // skip links, sockets and devices
		}
		h, err := zip.FileInfoHeader(info)
		if err != nil {
			return err
		}
		h.Name, _ = filepath.Rel(root, p)
		if d.IsDir() {
			h.Name += "/"
			_, err := z.CreateHeader(h)
			return err
		}
		h.Method = zip.Deflate
		out, err := z.CreateHeader(h)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		_, err = io.Copy(out, f)
		return err
	})
	return errors.Join(err, z.Close())
}
