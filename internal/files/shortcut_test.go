package files_test

import (
	"crypto/md5"
	"fmt"
	"os"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/files"
)

func entries(t *testing.T, b *files.Browser, dir string) map[string]files.Entry {
	t.Helper()
	l, err := b.List(dir)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]files.Entry{}
	for _, e := range l.Entries {
		out[e.Name] = e
	}
	return out
}

func TestShortcuts(t *testing.T) {
	b, dir := setup(t)
	err := b.Link(dir+"/sub", []files.Shortcut{{To: dir + "/a.txt", Name: "Shortcut to a.txt", Mac: "/Volumes/x/a.txt"}, {To: dir + "/dest", Name: "dest", Mac: strings.Repeat("long", 300)}, {To: dir + "/dest", Name: "dest"}, {To: "https://example.com/?a=b#c", Name: "Example"}})
	if err != nil {
		t.Fatal(err)
	}
	os.Symlink("../dest", dir+"/sub/relative")
	os.Symlink("nowhere", dir+"/sub/broken")
	desk := func(name, text string) { os.WriteFile(dir+"/sub/"+name+".desktop", []byte(text), 0o644) }
	desk("kde", "[Desktop Entry]\nIcon=folder\nName=x\nType=Link\nURL[$e]=file://"+strings.ReplaceAll(dir, " ", "%20")+"/dest\n")
	desk("space", "[Desktop Entry]\r\nType=Link\r\nURL=file:///no%20such%20place\r\n")
	desk("app", "[Desktop Entry]\nType=Application\nExec=rm -rf /\nURL=/etc\n")
	desk("action", "[Desktop Action x]\nType=Link\nURL=/etc\n")
	desk("script", "[Desktop Entry]\nType=Link\nURL=javascript:alert(1)\n")
	desk("smb", "[Desktop Entry]\nType=Link\nURL=smb://pc/share\n")
	win := func(name, text string) { os.WriteFile(dir+"/sub/"+name, []byte(text), 0o644) }
	win("Windows.url", "\uFEFF[InternetShortcut]\r\nIDList=\r\nURL=https://example.com/a\\b\r\nIconIndex=0\r\n")
	win("Bad.URL", "[InternetShortcut]\r\nURL=file:///etc\r\n")
	win("README", "some text")
	win("program", "\x7fELF\x00\x01")
	win("unknown.xyz", "some text")
	os.Symlink("README", dir+"/sub/to-text")
	desk("binary", "\x00\xff\n=\n[\n")
	got := entries(t, b, dir+"/sub")
	for name, want := range map[string]files.Entry{
		"Shortcut to a.txt.desktop": {Link: dir + "/a.txt", Via: "file"},
		"dest.desktop":              {Link: dir + "/dest", Via: "folder"}, "dest (2).desktop": {Link: dir + "/dest", Via: "folder"},
		"relative":        {Link: dir + "/dest", Dir: true},
		"broken":          {Link: dir + "/sub/nowhere", Gone: true},
		"Example.desktop": {Link: "https://example.com/?a=b#c", Via: "web"},
		"kde.desktop":     {Link: dir + "/dest", Via: "folder"},
		"space.desktop":   {Link: "/no such place", Via: "file", Gone: true},
		"Windows.url":     {Link: `https://example.com/a\b`, Via: "web"}, "Bad.URL": {},
		"README": {Text: true}, "to-text": {Link: dir + "/sub/README", Text: true}, "program": {}, "unknown.xyz": {},
		"app.desktop": {}, "action.desktop": {}, "script.desktop": {}, "smb.desktop": {}, "binary.desktop": {},
	} {
		e, ok := got[name]
		if !ok || e.Link != want.Link || e.Dir != want.Dir || e.Via != want.Via || e.Gone != want.Gone || e.Text != want.Text {
			t.Errorf("%s: %+v, want %+v", name, e, want)
		}
	}
	// For a Mac it is a symbolic link: the size, the checksum and the path have to be right.
	if raw, _ := os.ReadFile(dir + "/sub/Shortcut to a.txt.desktop"); len(raw) != 1067 || !strings.HasPrefix(string(raw), fmt.Sprintf("XSym\n0016\n%x\n/Volumes/x/a.txt\n[Desktop Entry]\nType=Link\nIcon=text-x-generic\n", md5.Sum([]byte("/Volumes/x/a.txt")))) {
		t.Errorf("%d bytes: %q", len(raw), raw)
	}
	for _, bad := range []files.Shortcut{{To: dir + "/none", Name: "x"}, {To: dir + "/a.txt", Name: "../x"}, {To: "javascript:x", Name: "x"}, {To: "relative", Name: "x"}} {
		if b.Link(dir, []files.Shortcut{bad}) == nil {
			t.Errorf("made %+v", bad)
		}
	}
}
