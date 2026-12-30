package server_test

import (
	"io"
	"net"
	"os"
	"sort"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/pkg/sftp"
	"golang.org/x/crypto/ssh"
)

func dial(port any, user, password string) (*ssh.Client, *sftp.Client, error) {
	c, err := ssh.Dial("tcp", net.JoinHostPort("127.0.0.1", port.(string)), &ssh.ClientConfig{User: user, Auth: []ssh.AuthMethod{ssh.Password(password)}, HostKeyCallback: ssh.InsecureIgnoreHostKey()})
	if err != nil {
		return nil, nil, err
	}
	f, err := sftp.NewClient(c)
	return c, f, err
}

func TestInstantMountLinux(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := c.host.Root + "/srv/media"
	for _, d := range []string{"films/new", "private", "desk", files.Bin} {
		os.MkdirAll(dir+"/"+d, 0o755)
	}
	put := func(p, text string) { os.WriteFile(dir+"/"+p, []byte(text), 0o644) }
	put("films/new/a.txt", "film")
	put("private/secret.txt", "secret")
	c.add("Kid", store.Limited, obj{"folders": []obj{{"path": dir + "/films", "write": true}}})
	kid := c.as("Kid", "pw")
	mount := func(w *client, path string, want int) any {
		t.Helper()
		code, out := w.call("POST", "/api/shares/mount", obj{"path": path, "system": "linux"})
		if code != want {
			t.Fatal(path, code, out)
		}
		return out["port"]
	}
	mount(kid, dir+"/private", 403)
	if c.srv.SFTP.Port() != "" {
		t.Fatal("on without being asked")
	}
	port := mount(c, dir+"/desk", 200)
	if mount(kid, dir+"/films", 200) != port || !c.store.Get().SFTP {
		t.Fatal("not kept")
	}
	c.want(200, "POST", "/api/files/shortcut", obj{"dest": dir + "/desk", "shortcuts": []obj{{"to": dir + "/films/new", "name": "to new"}, {"to": dir + "/films/new/a.txt", "name": "to a"}, {"to": dir + "/private", "name": "to private"}}})
	if _, _, err := dial(port, "admin", "wrong"); err == nil {
		t.Fatal("a wrong password works")
	}
	ssh1, a, err := dial(port, "Olive", "correct horse")
	if err != nil {
		t.Fatal(err)
	}
	defer ssh1.Close()
	if s, err := ssh1.NewSession(); err != nil || s.Run("id") == nil {
		t.Error("commands can be run")
	}
	if _, err := ssh1.Dial("tcp", "127.0.0.1:"+port.(string)); err == nil {
		t.Error("it forwards connections")
	}
	no := func(what string, err error) {
		t.Helper()
		if err == nil {
			t.Error("allowed:", what)
		}
	}
	yes := func(what string, err error) {
		t.Helper()
		if err != nil {
			t.Error(what, err)
		}
	}
	names := func(f *sftp.Client, path string) string {
		t.Helper()
		l, err := f.ReadDir(path)
		if err != nil {
			t.Error(path, err)
		}
		out := []string{}
		for _, e := range l {
			n := e.Name()
			if e.Mode()&os.ModeSymlink != 0 {
				n += "@"
			}
			out = append(out, n)
		}
		sort.Strings(out)
		return strings.Join(out, " ")
	}
	read := func(f *sftp.Client, path string) string {
		h, err := f.Open(path)
		if err != nil {
			return err.Error()
		}
		defer h.Close()
		raw, _ := io.ReadAll(h)
		return string(raw)
	}
	// Shortcuts are links, and lead to the original.
	if got := names(a, dir+"/desk"); got != "to a@ to new@ to private@" {
		t.Error(got)
	}
	if to, err := a.ReadLink(dir + "/desk/to new"); to != dir+"/films/new" {
		t.Error(to, err)
	}
	if st, err := a.Stat(dir + "/desk/to new"); err != nil || !st.IsDir() {
		t.Error(st, err)
	}
	if got := read(a, dir+"/desk/to a") + read(a, dir+"/desk/to new/a.txt"); got != "filmfilm" {
		t.Error(got)
	}
	yes("rename shortcut", a.Rename(dir+"/desk/to new", dir+"/desk/New"))
	no("overwrite", a.Rename(dir+"/desk/to a", dir+"/desk/New"))
	yes("delete shortcut", a.Remove(dir+"/desk/New"))
	if raw, _ := os.ReadFile(dir + "/films/new/a.txt"); string(raw) != "film" {
		t.Fatal("the original is gone")
	}
	yes("make a link", a.Symlink("../films/new", dir+"/desk/made"))
	if e, _ := os.ReadFile(dir + "/desk/made" + files.ShortcutEnding); !strings.Contains(string(e), "URL=file://"+dir+"/films/new\n") {
		t.Errorf("%q", e)
	}
	if got := names(a, dir); got != "desk films private tv" {
		t.Error("the bin is shown:", got)
	}
	if _, err := a.Stat(dir + "/" + files.Bin); err == nil {
		t.Error("the bin can be reached")
	}
	// Files.
	f, err := a.Create(dir + "/desk/new.txt")
	yes("create", err)
	f.Write([]byte("hello"))
	f.Close()
	yes("chmod", a.Chmod(dir+"/desk/new.txt", 0o600))
	yes("cut off", a.Truncate(dir+"/desk/new.txt", 2))
	if raw, _ := os.ReadFile(dir + "/desk/new.txt"); string(raw) != "he" {
		t.Errorf("%q", raw)
	}
	yes("replace", a.PosixRename(dir+"/desk/new.txt", dir+"/desk/other.txt"))
	yes("folder", a.Mkdir(dir+"/desk/sub"))
	yes("folder", a.RemoveDirectory(dir+"/desk/sub"))
	no("system folder", a.RemoveDirectory("/usr"))
	if v, err := a.StatVFS(dir); err != nil || v.Blocks == 0 {
		t.Error(v, err)
	}
	// Limited users.
	os.Symlink(dir+"/private", dir+"/films/out")
	os.Link(dir+"/desk/to private"+files.ShortcutEnding, dir+"/films/sneaky"+files.ShortcutEnding)
	ssh2, k, err := dial(port, "Kid", "pw")
	if err != nil {
		t.Fatal(err)
	}
	defer ssh2.Close()
	if got := names(k, dir); got != "films" {
		t.Error("on the way:", got)
	}
	if got := read(k, dir+"/films/new/a.txt"); got != "film" {
		t.Error(got)
	}
	for _, p := range []string{"/private/secret.txt", "/films/out/secret.txt", "/films/sneaky/secret.txt", "/films/../private/secret.txt"} {
		if got := read(k, dir+p); got == "secret" {
			t.Error("a limited user reads", p)
		}
	}
	_, err = k.ReadDir(dir + "/films/sneaky")
	no("list through a shortcut", err)
	_, err = k.Create(dir + "/films/sneaky/x")
	no("write through a shortcut", err)
	_, err = k.Create(dir + "/desk/x")
	no("write elsewhere", err)
	no("link to elsewhere", k.Symlink(dir+"/private", dir+"/films/mine"))
	no("move out", k.Rename(dir+"/films/new", dir+"/desk/new"))
	no("delete elsewhere", k.Remove(dir+"/private/secret.txt"))
	no("delete the folder itself", k.RemoveDirectory(dir+"/films"))
	yes("write", k.Mkdir(dir+"/films/more"))
	// A user who is gone, and turning it off.
	conf := c.store.Get()
	c.want(200, "DELETE", "/api/users/"+conf.UserNamed("Kid").ID, nil)
	_, err = k.ReadDir(dir + "/films")
	no("deleted user", err)
	c.want(200, "POST", "/api/shares/linux-off", nil)
	if _, err = a.ReadDir(dir); err == nil || c.srv.SFTP.Port() != "" || c.store.Get().SFTP {
		t.Error("still on")
	}
	// The same key as before.
	key, _ := os.ReadFile(c.host.Root + "/sftp-key")
	mount(c, dir, 200)
	if now, _ := os.ReadFile(c.host.Root + "/sftp-key"); len(key) == 0 || string(now) != string(key) {
		t.Error("another key")
	}
}
