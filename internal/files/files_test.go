package files_test

import (
	"archive/zip"
	"bytes"
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/run"
)

func setup(t *testing.T) (*files.Browser, string) {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	for p, s := range map[string]string{"a.txt": "one", "sub/b.txt": "two", "dest/a.txt": "other"} {
		os.MkdirAll(filepath.Join(dir, filepath.Dir(p)), 0o755)
		os.WriteFile(filepath.Join(dir, p), []byte(s), 0o640)
	}
	mounts := filepath.Join(dir, "mountinfo")
	os.WriteFile(mounts, []byte("30 1 0:30 / "+dir+"/pool/disk rw - ext4 /dev/sda1 rw\n"), 0o644)
	os.MkdirAll(filepath.Join(dir, "pool/disk"), 0o755)
	return &files.Browser{Run: run.Exec{}, MountInfo: mounts}, dir
}

func TestDeleteNeverCrossesMounts(t *testing.T) {
	b, dir := setup(t)
	os.Symlink(dir, filepath.Join(dir, "link"))
	for _, p := range []string{dir + "/pool", dir + "/pool/disk", dir + "/link/pool", "/", "/etc", "/home", "/usr/bin/env"} {
		if err := b.Delete(io.Discard, []string{dir + "/a.txt", p}); err == nil {
			t.Errorf("deleted %s", p)
		}
	}
	if _, err := os.Stat(dir + "/a.txt"); err != nil {
		t.Fatal("part of a refused delete went ahead")
	}
	if err := b.Delete(io.Discard, []string{dir + "/sub", dir + "/link"}); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir + "/a.txt"); err != nil {
		t.Fatal("deleting a link deleted its target")
	}
}

func TestTransfer(t *testing.T) {
	b, dir := setup(t)
	ctx := context.Background()
	if err := b.Transfer(ctx, io.Discard, []string{dir + "/sub", dir + "/a.txt"}, dir+"/dest", true); err == nil {
		t.Fatal("overwrote a.txt")
	}
	if _, err := os.Stat(dir + "/sub"); err != nil {
		t.Fatal("moved something before noticing the clash")
	}
	if err := b.Transfer(ctx, io.Discard, []string{dir + "/sub"}, dir+"/sub", false); err == nil {
		t.Fatal("copied a folder into itself")
	}
	if err := b.Transfer(ctx, io.Discard, []string{dir + "/a.txt"}, dir, false); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(dir + "/a (copy 1).txt"); string(raw) != "one" {
		t.Fatal("copy in the same folder")
	}
	if err := b.Transfer(ctx, io.Discard, []string{dir + "/sub"}, dir+"/dest", true); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(dir + "/dest/sub/b.txt"); string(raw) != "two" {
		t.Fatal("move")
	}
}

func TestTextConflict(t *testing.T) {
	b, dir := setup(t)
	doc, err := b.ReadText(dir + "/a.txt")
	if err != nil {
		t.Fatal(err)
	}
	stale := doc
	doc.Content = "changed"
	if _, err := b.WriteText(doc); err != nil {
		t.Fatal(err)
	}
	os.Link(dir+"/a.txt", dir+"/same.txt")
	if doc, err = b.ReadText(dir + "/a.txt"); err != nil {
		t.Fatal(err)
	}
	doc.Content = "in"
	if _, err := b.WriteText(doc); err != nil {
		t.Fatal(err)
	}
	if raw, _ := os.ReadFile(dir + "/same.txt"); string(raw) != "in" {
		t.Fatalf("the other link to the file has %q", raw)
	}
	if left, _ := filepath.Glob(dir + "/.sav*"); len(left) > 0 {
		t.Fatal(left)
	}
	stale.Content = "lost update"
	if _, err := b.WriteText(stale); err == nil {
		t.Fatal("overwrote a newer version")
	}
	if st, _ := os.Stat(dir + "/a.txt"); st.Mode().Perm() != 0o640 {
		t.Fatal("permissions changed")
	}
	if _, err := b.WriteText(files.Text{Path: dir + "/a.txt", Content: "x"}); err == nil {
		t.Fatal("a new file replaced an existing one")
	}
}

func TestUploadAndZip(t *testing.T) {
	b, dir := setup(t)
	if err := b.Upload(dir, "a.txt", strings.NewReader("x")); err == nil {
		t.Fatal("upload overwrote a file")
	}
	if err := b.Upload(dir, "../evil", strings.NewReader("x")); err == nil {
		t.Fatal("upload escaped its folder")
	}
	if err := b.Upload(dir+"/sub", "new.bin", strings.NewReader("data")); err != nil {
		t.Fatal(err)
	}
	var buf bytes.Buffer
	if err := b.Zip(context.Background(), &buf, dir+"/sub"); err != nil {
		t.Fatal(err)
	}
	z, err := zip.NewReader(bytes.NewReader(buf.Bytes()), int64(buf.Len()))
	if err != nil || len(z.File) != 3 { // the folder and two files; no temporary upload left over
		t.Fatalf("%v %d", err, len(z.File))
	}
}

func TestMkdirKeep(t *testing.T) {
	b, dir := &files.Browser{}, t.TempDir()
	os.WriteFile(filepath.Join(dir, "file"), nil, 0o644)
	if err := b.Mkdir(dir, "a", true); err != nil {
		t.Fatal(err)
	}
	if b.Mkdir(dir, "a", true) != nil || b.Mkdir(dir, "a", false) == nil || b.Mkdir(dir, "file", true) == nil {
		t.Fatal("only an existing folder may be kept, and only when asked")
	}
}
