package server_test

import (
	"os"
	"path/filepath"
	"testing"
)

func TestShortcutsAndArchives(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	media := filepath.Join(owner.host.Root, "srv/media")
	secret := filepath.Join(owner.host.Root, "secret")
	for _, f := range []string{media + "/films/a", media + "/tv/b", secret} {
		if err := os.WriteFile(f, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	owner.add("sam", "user", obj{"folders": []obj{{"path": media + "/films", "write": true}, {"path": media + "/tv"}}})
	sam := owner.as("sam", "pw")
	films, tv := media+"/films", media+"/tv"

	link := func(to, dest string) obj { return obj{"dest": dest, "shortcuts": []obj{{"to": to, "name": "x"}}} }
	sam.want(200, "POST", "/api/files/shortcut", link(tv+"/b", films))
	sam.want(200, "POST", "/api/files/shortcut", link("https://example.com", films))
	sam.want(403, "POST", "/api/files/shortcut", link(secret, films))
	sam.want(403, "POST", "/api/files/shortcut", link(films+"/a", tv))

	// Those that lead out of the shared folders say nothing about what is there.
	os.Symlink(secret, films+"/out")
	os.WriteFile(films+"/deep.desktop", []byte("[Desktop Entry]\nType=Link\nURL="+owner.host.Root+"\n"), 0o644)
	_, l := sam.call("GET", "/api/files?path="+films, nil)
	seen := 0
	for _, x := range l["entries"].([]any) {
		e := x.(map[string]any)
		if n := e["name"]; n == "out" || n == "deep.desktop" {
			if seen++; e["gone"] != true || e["dir"] == true || n == "out" && e["size"] != 0.0 || e["via"] == "folder" {
				t.Error(e)
			}
		} else if e["gone"] == true {
			t.Error(e)
		}
	}
	if seen != 2 {
		t.Error(l)
	}
	sam.want(403, "GET", "/api/files/text?path="+films+"/out", nil)

	zip := obj{"paths": []string{films + "/a", tv + "/b"}, "dest": films, "name": "all", "format": "zip"}
	if j := sam.job("POST", "/api/files/compress", zip); j["status"] != "done" {
		t.Fatal(j)
	}
	sam.want(403, "POST", "/api/files/compress", obj{"paths": []string{secret}, "dest": films, "name": "all", "format": "zip"})
	sam.want(403, "POST", "/api/files/extract", obj{"path": films + "/all.zip", "dest": tv})
	sam.want(422, "POST", "/api/files/extract", obj{"path": films + "/a", "dest": films})
	if j := sam.job("POST", "/api/files/extract", obj{"path": films + "/all.zip", "dest": films}); j["status"] != "done" {
		t.Fatal(j)
	}
	if _, err := os.Stat(films + "/all/b"); err != nil {
		t.Error(err)
	}
	sam.want(403, "POST", "/api/jobs/x/stop", nil)
	owner.want(400, "GET", "/api/files/text?path="+films+"/a&at=-5", nil)
}
