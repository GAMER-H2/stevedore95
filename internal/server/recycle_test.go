package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/files"
)

func (c *client) bin() map[string]string {
	c.t.Helper()
	code, out := c.call("GET", "/api/recycle", nil)
	if code != 200 {
		c.t.Fatal(code, out)
	}
	ids := map[string]string{}
	for _, x := range out["items"].([]any) {
		m := x.(map[string]any)
		ids[filepath.Base(m["path"].(string))] = m["id"].(string)
	}
	return ids
}

func TestRecycleBin(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	media := filepath.Join(owner.host.Root, "srv/media")
	for _, f := range []string{"films/a", "films/b", "tv/c"} {
		if err := os.WriteFile(filepath.Join(media, f), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	owner.srv.Files.Extra = append(owner.srv.Files.Extra, disks.Mount{Target: media, FSType: "ext4", Source: "/dev/sda1"})
	// This one may change the whole disk, and still sees nothing of the bin.
	owner.add("sam", "user", obj{"folders": []obj{{"path": media, "write": true}}})
	owner.add("kim", "user", obj{"folders": []obj{{"path": media + "/tv"}}})
	sam, kim := owner.as("sam", "pw"), owner.as("kim", "pw")
	owner.want(200, "POST", "/api/recycle", obj{"paths": []string{media + "/films/a"}})
	sam.want(200, "POST", "/api/recycle", obj{"paths": []string{media + "/films/b"}})
	kim.want(403, "POST", "/api/recycle", obj{"paths": []string{media + "/tv/c"}})
	if a, b, c := owner.bin(), sam.bin(), kim.bin(); len(a) != 2 || len(b) != 1 || b["b"] == "" || len(c) != 0 {
		t.Fatal(a, b, c)
	}
	bin := filepath.Join(media, files.Bin)
	sam.want(403, "GET", "/api/files?path="+bin, nil)
	sam.want(403, "POST", "/api/files/copy", obj{"paths": []string{filepath.Join(bin, owner.bin()["a"], "item")}, "dest": media})
	sam.want(403, "POST", "/api/files/mkdir", obj{"path": bin, "name": "x"})
	// Items of others are left alone.
	sam.want(200, "POST", "/api/recycle/restore", obj{"ids": []string{owner.bin()["a"]}})
	if len(owner.bin()) != 2 {
		t.Fatal("restored something of another user")
	}
	// A folder deleted after what was in it comes back once, with everything.
	sam.want(200, "POST", "/api/recycle", obj{"paths": []string{media + "/films"}})
	all := sam.bin()
	if code, out := sam.call("POST", "/api/recycle/restore", obj{"ids": []string{all["b"], all["films"]}}); code != 200 {
		t.Fatal(code, out)
	}
	if _, err := os.Stat(media + "/films/b"); err != nil {
		t.Fatal(err)
	}
	if j := owner.job("POST", "/api/recycle/delete", obj{"ids": []string{owner.bin()["a"]}}); j["status"] != "done" || len(owner.bin()) != 0 {
		t.Fatal(j)
	}
}

func TestRecycleDays(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	_, s := c.call("GET", "/api/settings", nil)
	if s["recycleDays"] != 30.0 || s["keepProgress"] != false {
		t.Fatal(s["recycleDays"], s["keepProgress"])
	}
	for days, want := range map[int]int{-1: 200, 7: 200, 0: 200, 400: 400, -2: 400} {
		s["recycleDays"] = days
		c.want(want, "PUT", "/api/settings", s)
	}
}
