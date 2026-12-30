package files

import (
	"cmp"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/disks"
)

// Bin is the hidden folder at the top of each disk with what was deleted from it. Staying on the disk makes deleting
// and restoring a rename, whatever the size. Each item has a folder with info.json and, under the name "item", itself.
const Bin = ".stevedore95-bin"

// Deleted is something in the Recycle Bin.
type Deleted struct {
	ID   string    `json:"id"`
	Path string    `json:"path"` // where it was, with linked parents resolved
	By   string    `json:"by"`   // user ID
	Time time.Time `json:"time"`
	Dir  bool      `json:"dir"`
	Size int64     `json:"size"` // of files

	folder string
}

func (d Deleted) item() string { return filepath.Join(d.folder, "item") }

var binID = regexp.MustCompile(`^[A-Z2-7]{26}$`)

// InBin reports whether path is a Recycle Bin or in one.
func InBin(path string) bool { return slices.Contains(strings.Split(path, "/"), Bin) }

// keeps reports whether a disk can have a Recycle Bin. Folders of other computers can't: they may not answer.
func keeps(m disks.Mount) bool {
	return m.Target == "/" || strings.HasPrefix(m.Source, "/dev/") && m.FSType != "squashfs" || slices.Contains([]string{"zfs", "bcachefs", "fuse.mergerfs"}, m.FSType)
}

func (b *Browser) mounts() ([]disks.Mount, error) {
	m, err := disks.ReadMounts(b.MountInfo)
	return append(m, b.Extra...), err
}

// binOf is the folder for things deleted from path, or "" if its disk can't have one.
func (b *Browser) binOf(path string) string {
	mounts, err := b.mounts()
	if err != nil {
		return ""
	}
	var on disks.Mount
	for _, m := range mounts { // of two at the same place, the later one is seen
		if disks.Under(path, m.Target) && len(m.Target) >= len(on.Target) {
			on = m
		}
	}
	if on.Target == "" || !keeps(on) {
		return ""
	}
	bin := filepath.Join(on.Target, Bin)
	if err := os.Mkdir(bin, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return ""
	}
	st, err := os.Lstat(bin)
	if err != nil || !st.IsDir() {
		return ""
	}
	if st.Mode().Perm() != 0o700 {
		os.Chmod(bin, 0o700) // made by somebody else; some disks don't have permissions
	}
	return bin
}

// Recycle puts items into the Recycle Bin. Those that can't go there are left where they are, and returned.
func (b *Browser) Recycle(paths []string, by string) (left []string, err error) {
	left = []string{}
	clean := make([]string, len(paths))
	for i, p := range paths {
		if clean[i], err = Clean(p); err == nil {
			err = b.Removable(clean[i])
		}
		if err == nil {
			_, err = os.Lstat(clean[i])
		}
		if err != nil {
			return left, err
		}
	}
	for _, p := range clean {
		if b.recycle(p, by) != nil {
			left = append(left, p)
		}
	}
	return left, nil
}

func (b *Browser) recycle(path, by string) error {
	dir, err := filepath.EvalSymlinks(filepath.Dir(path))
	if err != nil {
		return err
	}
	path = filepath.Join(dir, filepath.Base(path))
	st, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if InBin(path) {
		return errors.New("already in the Recycle Bin")
	}
	bin := b.binOf(path)
	if bin == "" {
		return errors.New("no Recycle Bin on this disk")
	}
	d := Deleted{ID: rand.Text(), Path: shown(path), By: by, Time: time.Now(), Dir: st.IsDir()}
	if st.Mode().IsRegular() {
		d.Size = st.Size()
	}
	d.folder = filepath.Join(bin, d.ID)
	raw, err := json.Marshal(d)
	if err == nil {
		err = os.Mkdir(d.folder, 0o700)
	}
	if err != nil {
		return err
	}
	if err = os.WriteFile(filepath.Join(d.folder, "info.json"), raw, 0o600); err == nil {
		err = os.Rename(path, d.item())
	}
	if err != nil {
		os.RemoveAll(d.folder) // the item isn't in it
	}
	return err
}

// bins finds the Recycle Bins of all disks, with where each disk is.
func (b *Browser) bins(see func(target, folder, id string)) error {
	mounts, err := b.mounts()
	if err != nil {
		return err
	}
	seen := map[string]bool{}
	for _, m := range mounts {
		bin := filepath.Join(m.Target, Bin)
		if seen[bin] || !keeps(m) {
			continue
		}
		seen[bin] = true
		if st, err := os.Lstat(bin); err != nil || !st.IsDir() {
			continue
		}
		des, _ := os.ReadDir(bin) // a disk that can't be read has nothing to show
		for _, de := range des {
			if de.IsDir() && binID.MatchString(de.Name()) {
				see(m.Target, filepath.Join(bin, de.Name()), de.Name())
			}
		}
	}
	return nil
}

// Recycled lists what is in the Recycle Bin, the newest first.
func (b *Browser) Recycled() ([]Deleted, error) {
	out := []Deleted{}
	err := b.bins(func(target, folder, id string) {
		var d Deleted
		raw, err := os.ReadFile(filepath.Join(folder, "info.json"))
		if err != nil || json.Unmarshal(raw, &d) != nil {
			return
		}
		d.ID, d.folder = id, folder
		// The bin of a disk in a merged drive is seen in both places, but belongs to the one it was deleted from.
		if p, err := Clean(d.Path); err != nil || filepath.Clean(d.Path) != d.Path || p == target || !disks.Under(p, target) || InBin(p) {
			return
		}
		if _, err := os.Lstat(d.item()); err == nil {
			out = append(out, d)
		}
	})
	slices.SortFunc(out, func(a, b Deleted) int { return cmp.Or(b.Time.Compare(a.Time), strings.Compare(a.Path, b.Path)) })
	return out, err
}

// Restore puts an item back where it was, next to anything that has its name now.
func (b *Browser) Restore(d Deleted) error {
	to, err := Clean(d.Path)
	if err == nil {
		err = remake(filepath.Dir(to))
	}
	if err != nil {
		return err
	}
	if _, err := os.Lstat(to); err == nil {
		to = freeCopy(to)
	}
	if err := os.Rename(d.item(), to); err != nil {
		return err
	}
	os.RemoveAll(d.folder)
	return nil
}

// remake makes the folders on the way to dir that are gone.
func remake(dir string) error {
	if st, err := os.Stat(dir); err == nil {
		if !st.IsDir() {
			return fmt.Errorf("%s isn't a folder", dir)
		}
		return nil
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	if err := remake(filepath.Dir(dir)); err != nil {
		return err
	}
	if err := os.Mkdir(dir, 0o775); err != nil {
		return err
	}
	adopt(dir)
	return nil
}

// Forget deletes items of the Recycle Bin for good.
func (b *Browser) Forget(w io.Writer, items []Deleted) error {
	for _, d := range items {
		fmt.Fprintf(w, "Deleting %s\n", d.Path)
		if err := errors.Join(os.RemoveAll(d.item()), os.RemoveAll(d.folder)); err != nil {
			return err
		}
	}
	return nil
}

// Expire deletes what has been in the Recycle Bin for longer than age, and the rest of anything interrupted.
func (b *Browser) Expire(age time.Duration, now time.Time) error {
	items, err := b.Recycled()
	if err != nil {
		return err
	}
	items = slices.DeleteFunc(items, func(d Deleted) bool { return now.Sub(d.Time) < age })
	err = b.Forget(io.Discard, items)
	return errors.Join(err, b.bins(func(_, folder, _ string) {
		_, gone := os.Lstat(filepath.Join(folder, "item"))
		if st, err := os.Stat(folder); errors.Is(gone, fs.ErrNotExist) && err == nil && now.Sub(st.ModTime()) > time.Hour {
			os.RemoveAll(folder)
		}
	}))
}
