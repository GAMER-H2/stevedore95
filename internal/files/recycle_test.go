package files_test

import (
	"io"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/files"
)

// withDisks is setup with a server disk at dir, a data disk below it, and one of another computer.
func withDisks(t *testing.T) (*files.Browser, string) {
	b, dir := setup(t)
	os.MkdirAll(dir+"/nas", 0o755)
	os.WriteFile(b.MountInfo, []byte("29 1 0:29 / "+dir+" rw - ext4 /dev/sdb1 rw\n30 1 0:30 / "+dir+"/pool/disk rw - ext4 /dev/sda1 rw\n31 1 0:31 / "+dir+"/nas rw - cifs //nas/x rw\n"), 0o644)
	return b, dir
}

func write(t *testing.T, path string) {
	t.Helper()
	os.MkdirAll(filepath.Dir(path), 0o755)
	if err := os.WriteFile(path, []byte(path), 0o640); err != nil {
		t.Fatal(err)
	}
}

func exists(path string) bool { _, err := os.Lstat(path); return err == nil }

func recycled(t *testing.T, b *files.Browser) []files.Deleted {
	t.Helper()
	l, err := b.Recycled()
	if err != nil {
		t.Fatal(err)
	}
	return l
}

func TestRecycle(t *testing.T) {
	b, dir := withDisks(t)
	film := dir + "/pool/disk/films/a.mkv"
	write(t, film)
	write(t, dir+"/nas/b.txt")
	os.Symlink(dir+"/sub", dir+"/link")
	left, err := b.Recycle([]string{dir + "/a.txt", film, dir + "/nas/b.txt", dir + "/link/b.txt", dir + "/link"}, "me")
	if err != nil || len(left) != 1 || left[0] != dir+"/nas/b.txt" || !exists(left[0]) {
		t.Fatal(left, err)
	}
	if exists(dir+"/a.txt") || exists(film) || exists(dir+"/sub/b.txt") || exists(dir+"/link") || !exists(dir+"/sub") {
		t.Fatal("not everything was moved")
	}
	for _, bin := range []string{dir, dir + "/pool/disk"} { // each on its own disk
		if st, err := os.Stat(filepath.Join(bin, files.Bin)); err != nil || st.Mode().Perm() != 0o700 {
			t.Fatal(st, err)
		}
	}
	list := recycled(t, b)
	if len(list) != 4 || list[0].Path != dir+"/link" || list[1].Path != dir+"/sub/b.txt" || list[1].Size != 3 || list[1].By != "me" {
		t.Fatalf("%+v", list)
	}
	// Its folder is gone, and something else has the name of another one.
	os.RemoveAll(dir + "/pool/disk/films")
	write(t, dir+"/a.txt")
	for _, d := range list {
		if err := b.Restore(d); err != nil {
			t.Fatal(err)
		}
	}
	if raw, _ := os.ReadFile(dir + "/a (copy 1).txt"); string(raw) != "one" || !exists(film) || !exists(dir+"/link/b.txt") {
		t.Fatal("not everything came back")
	}
	if raw, _ := os.ReadFile(dir + "/a.txt"); string(raw) != dir+"/a.txt" {
		t.Fatal("overwritten")
	}
	if left := recycled(t, b); len(left) != 0 {
		t.Fatal(left)
	}
	if err := b.Restore(list[0]); err == nil {
		t.Fatal("restored twice")
	}
}

func TestRecycleRefuses(t *testing.T) {
	b, dir := withDisks(t)
	for _, p := range []string{"/etc", dir + "/pool", dir + "/pool/disk", dir + "/missing"} {
		if _, err := b.Recycle([]string{dir + "/a.txt", p}, "me"); err == nil {
			t.Error("recycled", p)
		}
	}
	if !exists(dir + "/a.txt") {
		t.Fatal("part of a refused delete went ahead")
	}
	// A bin that isn't a folder of its own, but a way to another place.
	os.Symlink(dir+"/dest", dir+"/pool/disk/"+files.Bin)
	write(t, dir+"/pool/disk/x")
	if left, err := b.Recycle([]string{dir + "/pool/disk/x"}, "me"); err != nil || len(left) != 1 {
		t.Fatal(left, err)
	}
	// What is in the bin can only be deleted for good.
	b.Recycle([]string{dir + "/a.txt"}, "me")
	in := filepath.Join(dir, files.Bin, recycled(t, b)[0].ID, "item")
	if left, err := b.Recycle([]string{in}, "me"); err != nil || len(left) != 1 || !exists(in) {
		t.Fatal(left, err)
	}
}

// The bin of a disk in a merged drive is also seen through the merged drive.
func TestRecycleMerged(t *testing.T) {
	b, dir := withDisks(t)
	write(t, dir+"/pool/disk/x")
	b.Recycle([]string{dir + "/pool/disk/x"}, "me")
	os.Rename(dir+"/pool/disk/"+files.Bin, dir+"/merged")
	os.MkdirAll(dir+"/both", 0o755)
	os.Rename(dir+"/merged", dir+"/both/"+files.Bin)
	b.Extra = append(b.Extra, disks.Mount{Target: dir + "/both", FSType: "fuse.mergerfs", Source: "sda1:sdb1"})
	if l := recycled(t, b); len(l) != 0 {
		t.Fatal(l)
	}
}

func TestExpire(t *testing.T) {
	b, dir := withDisks(t)
	b.Recycle([]string{dir + "/a.txt", dir + "/sub"}, "me")
	old := filepath.Join(dir, files.Bin, "AAAAAAAAAAAAAAAAAAAAAAAAAA")
	os.Mkdir(old, 0o700) // interrupted
	now := time.Now()
	if err := b.Expire(24*time.Hour, now.Add(30*time.Minute)); err != nil || len(recycled(t, b)) != 2 || !exists(old) {
		t.Fatal(err, "deleted too early")
	}
	if err := b.Expire(24*time.Hour, now.Add(25*time.Hour)); err != nil || len(recycled(t, b)) != 0 || exists(old) {
		t.Fatal(err, "still there")
	}
	b.Recycle([]string{dir + "/dest"}, "me")
	if err := b.Forget(io.Discard, recycled(t, b)); err != nil {
		t.Fatal(err)
	}
	if des, _ := os.ReadDir(filepath.Join(dir, files.Bin)); len(des) != 0 {
		t.Fatal(des)
	}
}

// Copying a whole disk leaves its bin out, but a link to a disk leaves the disk alone.
func TestCopyWithoutBin(t *testing.T) {
	b, dir := withDisks(t)
	write(t, dir+"/pool/disk/x")
	b.Recycle([]string{dir + "/pool/disk/x"}, "me")
	os.Symlink(dir+"/pool/disk", dir+"/link")
	if err := b.Transfer(t.Context(), io.Discard, []string{dir + "/pool/disk", dir + "/link"}, dir+"/dest", false); err != nil {
		t.Fatal(err)
	}
	if exists(dir+"/dest/disk/"+files.Bin) || len(recycled(t, b)) != 1 {
		t.Fatal("wrong bin deleted")
	}
}
