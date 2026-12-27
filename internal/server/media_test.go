package server_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func (c *client) upload(name, content string) (int, string) {
	c.t.Helper()
	return c.send("wallpapers", name, content)
}

func (c *client) send(to, name, content string) (int, string) {
	c.t.Helper()
	req, _ := http.NewRequest("POST", c.url+"/api/"+to+"?name="+name, strings.NewReader(content))
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func (c *client) fetch(path, span string) (*http.Response, string) {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.url+path, nil)
	if span != "" {
		req.Header.Set("Range", span)
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res, string(b)
}

func TestWallpapers(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	id := owner.add("sam", "user", nil)
	u := owner.as("sam", "pw")
	if code, out := u.upload("beach.mp4", "0123456789"); code != 200 || !strings.Contains(out, `"beach.mp4"`) {
		t.Fatal(code, out)
	}
	if _, out := u.upload("beach.mp4", "again"); !strings.Contains(out, "beach (2).mp4") {
		t.Fatal("same name", out)
	}
	for _, n := range []string{"evil.html", "book.pdf", "..%2F..%2Fx.png", ".hidden.png", "", "a%00.png"} {
		if code, _ := u.upload(n, "x"); code != 400 {
			t.Error(n, code)
		}
	}
	_, link := u.call("POST", "/api/media", obj{"wallpaper": "beach.mp4"})
	url := link["url"].(string)
	res, b := u.fetch(url, "bytes=2-4")
	if res.StatusCode != 206 || b != "234" || res.Header.Get("Content-Type") != "video/mp4" || !strings.Contains(res.Header.Get("Content-Security-Policy"), "sandbox") {
		t.Fatal(res.StatusCode, b, res.Header)
	}
	// Everyone has their own.
	owner.want(404, "POST", "/api/media", obj{"wallpaper": "beach.mp4"})

	_, set := u.call("GET", "/api/settings", nil)
	if set["wallpaperFit"] != "fill" || set["saver"] != "none" || set["saverMinutes"] != 5.0 {
		t.Fatal("defaults", set)
	}
	set["wallpaper"], set["saver"] = "beach.mp4", "dvd"
	u.want(200, "PUT", "/api/settings", set)
	u.want(200, "DELETE", "/api/wallpapers/beach.mp4", nil)
	if _, set = u.call("GET", "/api/settings", nil); set["wallpaper"] != "" || set["saver"] != "dvd" {
		t.Fatal("deleted wallpaper still set", set)
	}
	set["saver"] = "nope"
	u.want(400, "PUT", "/api/settings", set)

	dir := filepath.Join(owner.host.Root, "wallpapers", id)
	if _, err := os.Stat(dir); err != nil {
		t.Fatal(err)
	}
	owner.want(200, "DELETE", "/api/users/"+id, nil)
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("wallpapers of a deleted user are still there", err)
	}
}

func TestMediaLinksFollowAccess(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	dir := t.TempDir()
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out")
	for _, d := range []string{in, out} {
		os.Mkdir(d, 0o755)
		os.WriteFile(d+"/pic.png", []byte("png"), 0o644)
		os.WriteFile(d+"/page.html", []byte("<script>"), 0o644)
	}
	os.Symlink(out+"/pic.png", in+"/link.png")
	id := owner.add("sam", "user", obj{"folders": []obj{{"path": in}}})
	u := owner.as("sam", "pw")
	u.want(403, "POST", "/api/media", obj{"path": out + "/pic.png"})
	u.want(403, "POST", "/api/media", obj{"path": in + "/link.png"})
	u.want(403, "POST", "/api/wallpapers/copy", obj{"path": out + "/pic.png"})
	u.want(400, "POST", "/api/media", obj{"path": in + "/page.html"})
	u.want(400, "POST", "/api/wallpapers/copy", obj{"path": in + "/page.html"})
	u.want(200, "POST", "/api/wallpapers/copy", obj{"path": in + "/pic.png"})
	_, link := u.call("POST", "/api/media", obj{"path": in + "/pic.png"})
	url := link["url"].(string)
	if res, b := u.fetch(url, ""); res.StatusCode != 200 || b != "png" {
		t.Fatal(res.StatusCode, b)
	}
	// Losing the folder closes links that were already made; so does logging off.
	owner.want(200, "PUT", "/api/users/"+id, obj{"name": "sam", "role": "user", "folders": []obj{}})
	if res, _ := u.fetch(url, ""); res.StatusCode != 403 {
		t.Fatal("still readable", res.StatusCode)
	}
	_, link = owner.call("POST", "/api/media", obj{"path": in + "/pic.png"})
	url = link["url"].(string)
	owner.want(200, "POST", "/api/logout", nil)
	if res, _ := owner.fetch(url, ""); res.StatusCode != 403 {
		t.Fatal("works after logging off", res.StatusCode)
	}
	if res, _ := owner.fetch("/api/media/nope", ""); res.StatusCode != 403 {
		t.Fatal(res.StatusCode)
	}
}

func TestMinesweeperTimes(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	id := owner.add("sam", "user", nil)
	u := owner.as("sam", "pw")
	owner.want(200, "POST", "/api/mines", obj{"level": "beginner", "time": 9000})
	u.want(200, "POST", "/api/mines", obj{"level": "beginner", "time": 8000})
	u.want(200, "POST", "/api/mines", obj{"level": "beginner", "time": 8500}) // slower: ignored
	u.want(400, "POST", "/api/mines", obj{"level": "beginner", "time": 0})
	u.want(400, "POST", "/api/mines", obj{"level": "easy", "time": 5})
	_, best := owner.call("GET", "/api/mines", nil)
	l := best["beginner"].([]any)
	if len(l) != 2 || l[0].(obj)["name"] != "sam" || l[0].(obj)["time"] != 8000.0 || l[1].(obj)["mine"] != true {
		t.Fatal(best)
	}
	owner.want(200, "DELETE", "/api/users/"+id, nil)
	if _, best = owner.call("GET", "/api/mines", nil); len(best["beginner"].([]any)) != 1 {
		t.Fatal(best)
	}
}
