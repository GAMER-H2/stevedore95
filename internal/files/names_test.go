package files_test

import (
	"archive/zip"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/files"
)

// Everything that can be done with a file works with any name a disk can have.
func TestStrangeNames(t *testing.T) {
	ctx := context.Background()
	for _, name := range []string{
		"-rf", "--help", "a\nb", "a\tb", " before", "after ", "u\u0308.txt", "ü.txt", "%41%2F.txt", "a?b#c&d=e+f", `"q".txt`, "it's", `back\slash`, "$(id)", "*", "[a]", "~", "...", ".hidden", "日本語.txt",
		strings.Repeat("ä", 120) + ".txt", "Gr\xf6\xdfe.txt", "\xff\xfe", "a\u202eb.txt", "a:b", "CON",
	} {
		b, dir := setup(t)
		at := filepath.Join(dir, "x")
		os.Mkdir(at, 0o755)
		if err := os.WriteFile(filepath.Join(at, name), []byte("text"), 0o644); err != nil {
			t.Fatal(err)
		}
		check := func(what string, err error) {
			t.Helper()
			if err != nil {
				t.Errorf("%s %q: %v", what, name, err)
			}
		}
		// The name as the desktop gets it.
		names := func(dir string) []string {
			l, err := b.List(dir)
			check("list", err)
			raw, _ := json.Marshal(l)
			var back files.Listing
			json.Unmarshal(raw, &back)
			out := []string{}
			for _, e := range back.Entries {
				out = append(out, filepath.Join(dir, e.Name))
			}
			return out
		}
		have := names(at)
		if len(have) != 1 {
			t.Fatal(have)
		}
		doc, err := b.ReadAny(have[0], -1)
		check("read", err)
		doc.Content = "changed"
		_, err = b.WriteText(doc)
		check("write", err)
		check("copy", b.Transfer(ctx, io.Discard, have, dir+"/dest", false))
		check("copy here", b.Transfer(ctx, io.Discard, have, at, false))
		if n := names(at); len(n) != 2 {
			t.Errorf("%q", n)
		}
		check("shortcut", b.Link(at, []files.Shortcut{{To: have[0], Name: "link"}}))
		if e := entries(t, b, at)["link.desktop"]; e.Link != have[0] || e.Gone || e.Via != "file" {
			t.Errorf("shortcut to %q: %+v", name, e)
		}
		for _, format := range []string{"zip", "tar.gz"} {
			check("compress", b.Compress(ctx, io.Discard, have, at, "packed", format))
			check("extract", b.Extract(ctx, io.Discard, at+"/packed."+format, dir+"/sub"))
		}
		if n := names(dir + "/sub"); len(n) != 3 { // b.txt and two of it
			t.Errorf("%q: extracted %q", name, n)
		}
		var out bytes.Buffer
		check("zip", b.Zip(ctx, &out, at))
		if z, err := zip.NewReader(bytes.NewReader(out.Bytes()), int64(out.Len())); err != nil || len(z.File) < 4 {
			t.Errorf("zip of %q: %v", name, err)
		}
		disk := dir + "/pool/disk"
		check("move", b.Transfer(ctx, io.Discard, have, disk, true))
		moved := names(disk)
		check("move to where it is", b.Transfer(ctx, io.Discard, moved, disk, true))
		left, err := b.Recycle(moved, "u")
		check("recycle", err)
		gone, err := b.Recycled()
		if check("recycled", err); len(left) > 0 || len(gone) != 1 {
			t.Fatalf("%q: left %q, recycled %v", name, left, gone)
		}
		check("restore", b.Restore(gone[0]))
		if raw, err := os.ReadFile(filepath.Join(disk, name)); string(raw) != "changed" {
			t.Errorf("restored %q: %v", name, err)
		}
		check("rename", b.Rename(moved[0], "plain"))
		check("delete", b.Delete(io.Discard, []string{disk + "/plain"}))
	}
}
