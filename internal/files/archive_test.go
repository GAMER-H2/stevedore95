package files_test

import (
	"archive/tar"
	"archive/zip"
	"bytes"
	"compress/gzip"
	"context"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/run"
)

func tree(t *testing.T, dir string) string {
	t.Helper()
	var out []string
	filepath.WalkDir(dir, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			t.Fatal(err)
		}
		name, _ := filepath.Rel(dir, p)
		if info, _ := d.Info(); d.IsDir() {
			name += "/"
		} else if info.Mode()&os.ModeSymlink != 0 {
			to, _ := os.Readlink(p)
			name += "->" + to
		} else {
			raw, _ := os.ReadFile(p)
			name += "=" + string(raw)
		}
		out = append(out, name)
		return nil
	})
	return strings.Join(out[1:], " ")
}

type part struct {
	name, body, link string
	kind             byte
	mode             int64
}

func tarOf(t *testing.T, parts ...part) []byte {
	t.Helper()
	var b bytes.Buffer
	z := gzip.NewWriter(&b)
	w := tar.NewWriter(z)
	for _, p := range parts {
		if p.kind == 0 {
			p.kind = tar.TypeReg
			if strings.HasSuffix(p.name, "/") {
				p.kind = tar.TypeDir
			}
		}
		if p.mode == 0 {
			p.mode = 0o644
		}
		if err := w.WriteHeader(&tar.Header{Name: p.name, Typeflag: p.kind, Linkname: p.link, Size: int64(len(p.body)), Mode: p.mode, ModTime: time.Unix(1e9, 0)}); err != nil {
			t.Fatal(err)
		}
		io.WriteString(w, p.body)
	}
	w.Close()
	z.Close()
	return b.Bytes()
}

func zipOf(t *testing.T, change func(*zip.FileHeader), parts ...part) []byte {
	t.Helper()
	var b bytes.Buffer
	w := zip.NewWriter(&b)
	for _, p := range parts {
		h := &zip.FileHeader{Name: p.name, Method: zip.Deflate}
		if change != nil {
			change(h)
		}
		x, err := w.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		io.WriteString(x, p.body)
	}
	w.Close()
	return b.Bytes()
}

func TestCompressAndExtract(t *testing.T) {
	b, dir := setup(t)
	ctx := context.Background()
	os.MkdirAll(dir+"/in/deep/.hidden/empty", 0o755)
	os.WriteFile(dir+"/in/run.sh", []byte("#!"), 0o755)
	os.WriteFile(dir+"/in/deep/größe 大.txt", []byte("x"), 0o600)
	os.Symlink("run.sh", dir+"/in/link")
	os.MkdirAll(dir+"/in/"+files.Bin, 0o755)
	then := time.Unix(1_000_000_000, 0)
	os.Chtimes(dir+"/in/deep", then, then)
	want := "deep/ deep/.hidden/ deep/.hidden/empty/ deep/größe 大.txt=x link->run.sh run.sh=#!"
	for _, format := range []string{"zip", "tar.gz", "tar.xz", "tar.zst", "7z"} {
		if tool, _ := files.FormatNeeds(format); tool != "" {
			t.Logf("no %s here, so %s isn't tested", tool, format)
			continue
		}
		out := filepath.Join(dir, "out-"+format)
		os.Mkdir(out, 0o755)
		for range 2 { // the second one gets a number
			if err := b.Compress(ctx, io.Discard, []string{dir + "/in", dir + "/a.txt"}, out, "My things", format); err != nil {
				t.Fatal(format, err)
			}
		}
		if _, err := os.Stat(out + "/My things (2)." + format); err != nil {
			t.Error(err)
		}
		os.Remove(out + "/My things (2)." + format)
		for range 2 {
			if err := b.Extract(ctx, io.Discard, out+"/My things."+format, out); err != nil {
				t.Fatal(format, err)
			}
		}
		os.Remove(out + "/My things." + format)
		if des, _ := os.ReadDir(out); len(des) != 2 || des[0].Name() != "My things" || des[1].Name() != "My things (2)" {
			t.Errorf("%s: %v", format, des)
		}
		if got := tree(t, out+"/My things/in"); got != want {
			t.Errorf("%s:\n%s\n%s", format, got, want)
		}
		if st, err := os.Stat(out + "/My things/in/run.sh"); err != nil || st.Mode().Perm()&0o100 == 0 {
			t.Errorf("%s: %v %v", format, st, err)
		}
		if st, err := os.Stat(out + "/My things/in/deep"); err != nil || st.ModTime().Unix() != then.Unix() {
			t.Errorf("%s: %v %v", format, st.ModTime(), err)
		}
	}
	if err := b.Compress(ctx, io.Discard, []string{dir + "/a.txt", dir + "/dest/a.txt"}, dir, "x", "zip"); err == nil {
		t.Error("two files of the same name in one archive")
	}
	if err := b.Compress(ctx, io.Discard, []string{dir + "/a.txt"}, dir, "../x", "zip"); err == nil {
		t.Error("an archive outside of its folder")
	}
}

func TestExtract(t *testing.T) {
	good := []part{{name: "one/"}, {name: "one/a", body: "1"}}
	for name, x := range map[string]struct {
		file string
		raw  []byte
		want string // what is there afterwards; "!" and a part of the message for a mistake
	}{
		"one folder":  {"x.zip", zipOf(t, nil, good...), "one/ one/a=1"},
		"many":        {"x.tar.gz", tarOf(t, part{name: "a", body: "1"}, part{name: "b", body: "2"}), "x/ x/a=1 x/b=2"},
		"wrong name":  {"x.rar", tarOf(t, part{name: "a", body: "1"}), "a=1"},
		"hidden name": {".zip", zipOf(t, nil, part{name: "a"}, part{name: "b"}), ".zip/ .zip/a= .zip/b="},
		"single": {"notes.txt.gz", func() []byte {
			var b bytes.Buffer
			z := gzip.NewWriter(&b)
			io.WriteString(z, "hi")
			z.Close()
			return b.Bytes()
		}(), "notes.txt=hi"},
		"up and away":      {"x.tgz", tarOf(t, part{name: "../../a", body: "1"}, part{name: "/etc/b", body: "2"}), "x/ x/a=1 x/etc/ x/etc/b=2"},
		"through a link":   {"x.tgz", tarOf(t, part{name: "l", link: "/tmp", kind: tar.TypeSymlink}, part{name: "l/evil", body: "1"}), "!outside"},
		"up through links": {"x.tgz", tarOf(t, part{name: "l", link: "..", kind: tar.TypeSymlink}, part{name: "l/evil", body: "1"}), "!outside"},
		"over a link":      {"x.tgz", tarOf(t, part{name: "d/l", link: "/etc/passwd", kind: tar.TypeSymlink}, part{name: "d/l", body: "1"}), "d/ d/l=1"},
		"hard link":        {"x.tgz", tarOf(t, part{name: "d/a", body: "1"}, part{name: "d/b", link: "d/a", kind: tar.TypeLink}), "d/ d/a=1 d/b=1"},
		"hard link away":   {"x.tgz", tarOf(t, part{name: "d/b", link: "../../a.txt", kind: tar.TypeLink}), "!"},
		"twice":            {"x.tgz", tarOf(t, part{name: "a", body: "1"}, part{name: "a", body: "2"}), "a=2"},
		"device":           {"x.tgz", tarOf(t, part{name: "d/n", kind: tar.TypeChar}, part{name: "d/a", body: "1"}), "d/ d/a=1"},
		"closed folder":    {"x.tgz", tarOf(t, part{name: "d/", kind: tar.TypeDir, mode: 0o500}, part{name: "d/a", body: "1"}), "d/ d/a=1"},
		"from a Mac":       {"x.zip", zipOf(t, nil, part{name: "a", body: "1"}, part{name: "__MACOSX/._a", body: "x"}), "a=1"},
		"from DOS":         {"x.zip", zipOf(t, func(h *zip.FileHeader) { h.NonUTF8 = true }, part{name: "gr\x94\xe1e", body: "1"}), "größe=1"},
		"backslashes":      {"x.zip", zipOf(t, nil, part{name: `d\a`, body: "1"}), "d/ d/a=1"},
		"file and folder":  {"x.zip", zipOf(t, nil, part{name: "d/a", body: "1"}, part{name: "d", body: "1"}), "!both a file and a folder"},
		"empty":            {"x.zip", zipOf(t, nil), "!empty"},
		"cut off":          {"x.tgz", tarOf(t, good...)[:60], "!damaged"},
		"half a zip":       {"x.zip", zipOf(t, nil, good...)[:80], "!damaged"},
		"no archive":       {"x.zip", []byte("hello"), "!isn't an archive"},
		"not a tar":        {"x.tar", []byte(strings.Repeat("hello", 300)), "!isn't an archive"},
		"nothing":          {"x.tar", nil, "!empty"},
		"password": {"x.zip", func() []byte {
			raw := zipOf(t, nil, part{name: "a", body: "1"})
			raw[bytes.Index(raw, []byte("PK\x01\x02"))+8] |= 1
			return raw
		}(), "!password"},
	} {
		t.Run(name, func(t *testing.T) {
			b, dir := setup(t)
			src, out := t.TempDir(), t.TempDir()
			os.WriteFile(filepath.Join(src, x.file), x.raw, 0o644)
			err := b.Extract(context.Background(), io.Discard, filepath.Join(src, x.file), out)
			got := ""
			if err == nil {
				got = tree(t, out)
			} else {
				if tree := tree2(out); len(tree) > 0 {
					t.Errorf("left behind: %v", tree)
				}
				got = "!" + err.Error()
			}
			if x.want[0] == '!' && (err == nil || !strings.Contains(got, x.want[1:])) || x.want[0] != '!' && got != x.want {
				t.Errorf("got %s, want %s", got, x.want)
			}
			if _, err := os.Stat("/tmp/evil"); err == nil {
				t.Error("something got out")
			}
			_ = dir
		})
	}
}

func tree2(dir string) []string {
	des, _ := os.ReadDir(dir)
	return slices.Collect(func(yield func(string) bool) {
		for _, d := range des {
			if !yield(d.Name()) {
				return
			}
		}
	})
}

func TestStopExtract(t *testing.T) {
	b := &files.Browser{Run: run.Exec{}}
	out := t.TempDir()
	os.WriteFile(out+"/x.tgz", tarOf(t, part{name: "a", body: "1"}), 0o644)
	ctx, stop := context.WithCancel(context.Background())
	stop()
	if err := b.Extract(ctx, io.Discard, out+"/x.tgz", out); err == nil {
		t.Error("it went on")
	}
	if err := b.Compress(ctx, io.Discard, []string{out + "/x.tgz"}, out, "y", "zip"); err == nil {
		t.Error("it went on")
	}
	if got := tree2(out); len(got) != 1 {
		t.Error(got)
	}
}
