package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

func TestStorageIsForAdmins(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.add("Kid", store.Limited, nil)
	c.add("Ann", store.Admin, nil)
	kid, ann := c.as("Kid", "pw"), c.as("Ann", "pw")
	for _, r := range [][2]string{{"PUT", "/api/shares"}, {"DELETE", "/api/shares/x"}, {"POST", "/api/shares/install"}, {"GET", "/api/computers"}, {"POST", "/api/computers"}, {"GET", "/api/backups"}, {"PUT", "/api/backups"},
		{"POST", "/api/backups/connect"}, {"GET", "/api/parity"}, {"POST", "/api/parity/sync"}, {"GET", "/api/alerts"}, {"PUT", "/api/alerts/notify"}, {"PUT", "/api/disks/erasing"}, {"POST", "/api/disks/plan"}, {"POST", "/api/jobs/x/stop"}} {
		kid.want(403, r[0], r[1], obj{})
	}
	ann.want(403, "PUT", "/api/disks/erasing", obj{"on": true})
	c.want(200, "PUT", "/api/disks/erasing", obj{"on": true})
	if !c.store.Get().Erasing {
		t.Fatal("still locked")
	}
}

func TestShares(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := c.host.Root + "/srv/media"
	for _, d := range []string{"films", "private"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c.add("Kid", store.Limited, obj{"folders": []obj{{"path": dir + "/films", "write": false}}})
	kid := c.as("Kid", "pw")
	c.want(200, "PUT", "/api/shares", obj{"name": "Films", "path": dir + "/films"})
	c.want(200, "PUT", "/api/shares", obj{"name": "Private", "path": dir + "/private"})
	for _, in := range []obj{{"name": "films", "path": dir}, {"name": "x/y", "path": dir}, {"name": "Gone", "path": dir + "/nothing"}, {"name": "All", "path": "/", "guest": "read"}} {
		if code, out := c.call("PUT", "/api/shares", in); code == 200 {
			t.Error(in, out)
		}
	}
	_, all := c.call("GET", "/api/shares", nil)
	_, few := kid.call("GET", "/api/shares", nil)
	if l := all["shares"].([]any); len(l) != 2 {
		t.Fatal(all)
	}
	l := few["shares"].([]any)
	if len(l) != 1 || l[0].(obj)["name"] != "Films" || l[0].(obj)["access"] != "read" || l[0].(obj)["path"] != dir+"/films" || len(l[0].(obj)["users"].([]any)) != 0 {
		t.Fatal("a limited user sees", few)
	}
	kid.want(403, "DELETE", "/api/shares/Films", nil)
	c.want(200, "DELETE", "/api/shares/Films", nil)
	if n := len(c.store.Get().Shares); n != 1 {
		t.Fatal(n)
	}
}

func TestInstantMount(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := c.host.Root + "/srv/media"
	for _, d := range []string{"films/new ones", "private"} {
		if err := os.MkdirAll(filepath.Join(dir, d), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	c.add("Kid", store.Limited, obj{"folders": []obj{{"path": dir + "/films", "write": true}}})
	kid := c.as("Kid", "pw")
	mount := func(w *client, path, share, rest string) {
		t.Helper()
		if code, out := w.call("POST", "/api/shares/mount", obj{"path": path}); code != 200 || out["share"] != share || out["rest"] != rest {
			t.Error(path, code, out)
		}
	}
	mount(c, dir+"/films/new ones", "new ones", "")
	mount(c, dir+"/films/new ones", "new ones", "")
	mount(c, "/", "test", "")
	mount(kid, dir+"/films/new ones", "films", "new ones")
	mount(kid, dir+"/films", "films", "")
	mount(c, dir+"/films", "films 2", "")
	kid.want(403, "POST", "/api/shares/mount", obj{"path": dir + "/private"})
	kid.want(403, "POST", "/api/shares/mount", obj{"path": "/"})
	list := c.store.Get().Shares
	if len(list) != 4 || !list[1].ReadOnly || list[0].ReadOnly {
		t.Fatal(list)
	}
	if _, few := kid.call("GET", "/api/shares", nil); len(few["shares"].([]any)) != 1 {
		t.Error("a limited user sees", few)
	}
	// A Mac opens the whole disk, and shortcuts say where things are then.
	code, out := c.call("POST", "/api/shares/mount", obj{"path": dir + "/films", "system": "mac"})
	share, _ := out["share"].(string)
	base := c.store.Get().Shares[len(list)].Path
	if code != 200 || filepath.Join(base, out["rest"].(string)) != dir+"/films" || len(base) >= len(dir) {
		t.Error(code, out, base)
	}
	c.want(200, "DELETE", "/api/shares/"+share, nil)
	for who, want := range map[*client]string{c: filepath.Join("/Volumes", share, out["rest"].(string), "new ones"), kid: "/Volumes/films/new ones"} {
		who.want(200, "POST", "/api/files/shortcut", obj{"dest": dir + "/films", "shortcuts": []obj{{"to": dir + "/films/new ones", "name": "to new"}}})
		if raw, _ := os.ReadFile(dir + "/films/to new.desktop"); !strings.Contains(string(raw), "\n"+want+"\n[Desktop Entry]") {
			t.Errorf("%q, want %s", raw, want)
		}
		os.Remove(dir + "/films/to new.desktop")
	}
	kid.want(403, "DELETE", "/api/shares/films 2", nil)
	kid.want(200, "DELETE", "/api/shares/films", nil)
	mount(kid, dir+"/films", "films", "")
	conf := c.store.Get()
	c.want(200, "DELETE", "/api/users/"+conf.UserNamed("Kid").ID, nil)
	if n := len(c.store.Get().Shares); n != 3 {
		t.Error("the shares of a deleted user stay", n)
	}
}

func TestBackupRuns(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	src, dest := c.host.Root+"/srv/media/photos", c.host.Root+"/backup"
	os.MkdirAll(src, 0o755)
	os.WriteFile(src+"/a.jpg", []byte("one"), 0o644)
	code, b := c.call("PUT", "/api/backups", obj{"name": "Photos", "sources": []string{src}, "dest": dest, "versions": true, "schedule": obj{"every": "day", "hour": 3}})
	if code != 200 || b["sameDisk"] != true {
		t.Fatal(code, b)
	}
	id := b["id"].(string)
	if j := c.job("POST", "/api/backups/"+id+"/run", obj{}); j["status"] != "done" {
		t.Skip("no rsync here: ", j["error"])
	}
	got := c.store.Get().Backups[0]
	if got.Last.Status != "done" || got.Success.IsZero() {
		t.Fatalf("%+v", got)
	}
	os.WriteFile(src+"/a.jpg", []byte("broken"), 0o644)
	found, _ := filepath.Glob(dest + "/2*")
	if len(found) != 1 {
		t.Fatal(found)
	}
	if j := c.job("POST", "/api/backups/"+id+"/restore", obj{"version": filepath.Base(found[0]), "path": src + "/a.jpg"}); j["status"] != "done" {
		t.Fatal(j)
	}
	if raw, _ := os.ReadFile(src + "/a.jpg"); string(raw) != "one" {
		t.Fatalf("restored %q", raw)
	}
	c.want(200, "DELETE", "/api/backups/"+id, nil)
	if _, err := os.Stat(found[0]); err != nil {
		t.Fatal("removing a backup deleted its files")
	}
	if len(c.store.Get().Backups) != 0 {
		t.Fatal("not removed")
	}
}

// An update while a replaced disk is still being filled would write the missing
// files off as deleted.
func TestNoUpdateOfHalfFilledDisk(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.store.Update(func(s *store.Config) error {
		s.Parity = &store.Parity{Data: []store.ParityDisk{{Name: "d1", Path: "/mnt/new", Was: "/mnt/disk1"}}, Parity: []store.ParityDisk{{Name: "parity", Path: "/mnt/disk2"}}, MaxGone: 50}
		return nil
	})
	for _, op := range []string{"sync", "check"} {
		if j := c.job("POST", "/api/parity/"+op, obj{"force": true}); j["status"] != "failed" || !strings.Contains(j["error"].(string), "filled") {
			t.Error(op, j)
		}
	}
	c.want(400, "POST", "/api/parity/rebuild", obj{"disks": []obj{{"name": "d9", "path": "/mnt/new"}}})
}

func TestForgetMissingDisk(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	fstab := c.host.Paths().Fstab
	raw, _ := os.ReadFile(fstab)
	os.WriteFile(fstab, append(raw, "UUID=dead-uuid /mnt/dead ext4 defaults,nofail 0 2\n"...), 0o644)
	_, o := c.call("GET", "/api/disks", nil)
	if l := o["missing"].([]any); len(l) != 1 || l[0] != "/mnt/dead" {
		t.Fatal(l)
	}
	for _, at := range []string{"/mnt/disk1", "/", "/boot/efi", "/mnt/never"} {
		if j := c.job("POST", "/api/disks/forget", obj{"device": at}); j["status"] != "failed" {
			t.Error(at, j)
		}
	}
	if j := c.job("POST", "/api/disks/attach", obj{"device": "/mnt/dead"}); j["status"] != "failed" {
		t.Error(j)
	}
	if j := c.job("POST", "/api/disks/forget", obj{"device": "/mnt/dead"}); j["status"] != "done" {
		t.Fatal(j)
	}
	now, _ := os.ReadFile(fstab)
	if strings.Contains(string(now), "dead") || !strings.Contains(string(now), "sda-uuid") {
		t.Fatalf("%s", now)
	}
}

func TestAlertsAreSentOnce(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	got := make(chan string, 10)
	phone := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		text, _ := io.ReadAll(r.Body)
		got <- r.Header.Get("Title") + "|" + string(text)
	}))
	defer phone.Close()
	for _, bad := range []obj{{"ntfy": "ntfy.sh"}, {"ntfy": "https://ntfy.sh"}, {"smtpHost": "mail", "smtpPort": 25, "from": "nobody", "to": "a@b.c"}} {
		c.want(400, "PUT", "/api/alerts/notify", bad)
	}
	c.want(200, "PUT", "/api/alerts/notify", obj{"ntfy": phone.URL + "/topic"})
	c.store.Update(func(s *store.Config) error {
		s.Backups = []store.Backup{{ID: "b1", Name: "Photos", Added: time.Now(), Success: time.Now(), Schedule: store.Schedule{Every: "never"}, Last: store.Run{Status: "failed", Message: "the disk is broken"}}}
		return nil
	})
	ids := func() (string, []any) {
		_, out := c.call("POST", "/api/alerts/check", obj{})
		s := ""
		for _, a := range out["alerts"].([]any) {
			s += a.(obj)["id"].(string) + " "
		}
		return s, out["alerts"].([]any)
	}
	if s, l := ids(); !strings.Contains(s, "backup:b1") {
		t.Fatal(l)
	}
	ids()
	seen := 0
	for len(got) > 0 {
		if m := <-got; strings.Contains(m, "Photos") {
			seen++
			if !strings.Contains(m, "the disk is broken") {
				t.Error(m)
			}
		}
	}
	if seen != 1 {
		t.Fatal("sent", seen, "times")
	}
	c.want(200, "POST", "/api/alerts/dismiss", obj{"id": "backup:b1"})
	c.store.Update(func(s *store.Config) error { s.Backups[0].Last.Status = "done"; return nil })
	if s, _ := ids(); strings.Contains(s, "backup:b1") {
		t.Fatal(s)
	}
	if m := <-got; !strings.Contains(m, "Solved") {
		t.Fatal(m)
	}
}
