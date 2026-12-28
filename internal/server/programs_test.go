package server_test

import (
	"archive/tar"
	"bytes"
	"compress/gzip"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// folder writes files, and returns where they are.
func folder(t *testing.T, files map[string]string) string {
	t.Helper()
	dir := t.TempDir()
	for name, text := range files {
		p := filepath.Join(dir, name)
		os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(text), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return dir
}

// add installs a program and returns how the job ended and its log.
func (c *client) program(source string) (string, string) {
	c.t.Helper()
	code, out := c.call("POST", "/api/programs/look", map[string]string{"source": source})
	if code != 200 {
		return "refused", out["error"].(string)
	}
	code, out = c.call("POST", "/api/programs/install", map[string]any{"token": out["token"]})
	if code != 200 {
		c.t.Fatal(code, out)
	}
	return c.ended(out["id"].(string))
}

func (c *client) ended(id string) (string, string) {
	c.t.Helper()
	for range 200 {
		_, out := c.call("GET", "/api/jobs/"+id, nil)
		if out["status"] != "running" {
			e, _ := out["error"].(string)
			return out["status"].(string), out["log"].(string) + e
		}
		time.Sleep(25 * time.Millisecond)
	}
	c.t.Fatal("the job didn't end")
	return "", ""
}

func page(version, more string) string {
	return `{"id":"hello","name":"Hello","version":"` + version + `","window":{"page":"www/index.html"}` + more + `}`
}

func (c *client) page(method, path string) (*http.Response, string) {
	c.t.Helper()
	req, _ := http.NewRequest(method, c.url+path, nil)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	raw, _ := io.ReadAll(res.Body)
	return res, string(raw)
}

func TestProgramLifecycle(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	src := folder(t, map[string]string{
		"stevedore95.json": page("1", `,"install":"make.sh","uninstall":"gone.sh"`),
		"make.sh":          "echo building $PROGRAM_ID; echo \"<p>built</p>\" > www/index.html; echo kept > $DATA_DIR/x\n",
		"gone.sh":          "echo cleaning\n",
		"www/index.html":   "old",
		"secret.txt":       "not for the page",
	})
	os.Symlink("/etc/passwd", filepath.Join(src, "www/outside"))
	os.Symlink("../secret.txt", filepath.Join(src, "www/up"))
	if status, log := c.program(src); status != "done" || !strings.Contains(log, "building hello") {
		t.Fatal(status, log)
	}
	_, out := c.call("POST", "/api/programs/hello/open", nil)
	at := out["url"].(string)
	res, text := c.page("GET", at)
	if res.StatusCode != 200 || text != "<p>built</p>\n" || !strings.HasPrefix(res.Header.Get("Content-Security-Policy"), "sandbox allow-scripts") || strings.Contains(res.Header.Get("Content-Security-Policy"), "allow-same-origin") {
		t.Fatal(res.StatusCode, text, res.Header)
	}
	base := strings.TrimSuffix(at, "index.html")
	for _, p := range []string{"outside", "up", "../secret.txt", "..%2fsecret.txt", "../../../config.json", "service/x", ""} {
		if res, text := c.page("GET", base+p); res.StatusCode == 200 && (strings.Contains(text, "not for") || strings.Contains(text, "root:") || strings.Contains(text, "passwordHash")) {
			t.Errorf("%s shows %q", p, text)
		}
	}
	// Each user has their own saved values.
	if code, out := c.call("PUT", "/api/programs/hello/saved", map[string]any{"a": 1}); code != 200 {
		t.Fatal(code, out)
	}
	if _, out := c.call("GET", "/api/programs/hello/saved", nil); out["a"] != 1.0 {
		t.Fatal(out)
	}

	// A failed update puts the old version back.
	os.WriteFile(filepath.Join(src, "stevedore95.json"), []byte(page("2", `,"install":"make.sh"`)), 0o644)
	os.WriteFile(filepath.Join(src, "make.sh"), []byte("exit 3"), 0o644)
	if status, log := c.program(src); status != "failed" || !strings.Contains(log, "Version 1 is back") {
		t.Fatal(status, log)
	}
	if _, text := c.page("GET", at); text != "<p>built</p>\n" {
		t.Fatal(text)
	}

	_, out = c.call("DELETE", "/api/programs/hello", nil)
	if status, log := c.ended(out["id"].(string)); status != "done" || !strings.Contains(log, "cleaning") {
		t.Fatal(status, log)
	}
	if res, _ := c.page("GET", at); res.StatusCode != 403 {
		t.Fatal("the page is still there")
	}
	if raw, err := os.ReadFile(filepath.Join(c.host.Root, "opt/programs/hello/data/x")); err != nil || string(raw) != "kept\n" {
		t.Fatal("what it saved is gone", err)
	}
}

func TestProgramAccess(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	files := map[string]string{"stevedore95.json": page("1", `,"users":"all"`), "www/index.html": "hi"}
	if status, log := c.program(folder(t, files)); status != "done" {
		t.Fatal(log)
	}
	if status, log := c.program(folder(t, map[string]string{"stevedore95.json": `{"id":"mine","name":"Mine","version":"1","terminal":"top"}`})); status != "done" {
		t.Fatal(log)
	}
	if code, out := c.call("POST", "/api/users", map[string]any{"name": "lou", "password": "x", "role": "user"}); code != 200 {
		t.Fatal(code, out)
	}
	_, out := c.call("POST", "/api/login", map[string]string{"name": "lou", "password": "x"})
	lou := &client{t: t, url: c.url, token: out["token"].(string), host: c.host}
	if code, out := lou.call("POST", "/api/programs/look", map[string]string{"source": "/etc"}); code != 403 {
		t.Fatal(code, out)
	}
	if code, _ := lou.call("POST", "/api/programs/mine/open", nil); code != 404 {
		t.Fatal(code)
	}
	code, out := lou.call("POST", "/api/programs/hello/open", nil)
	if code != 200 {
		t.Fatal(code, out)
	}
	at := out["url"].(string)
	if _, text := c.page("GET", at); text != "hi" {
		t.Fatal(text)
	}
	lou.call("POST", "/api/logout", nil)
	if res, _ := c.page("GET", at); res.StatusCode != 403 {
		t.Fatal("the page works after logging off")
	}
}

func TestProgramService(t *testing.T) {
	t.Parallel()
	if _, err := os.Stat("/usr/bin/python3"); err != nil {
		t.Skip("needs Python")
	}
	c := setup(t).login()
	src, _ := filepath.Abs("../../examples/programs/folder-sizes")
	if status, log := c.program(src); status != "done" || !strings.Contains(log, "Ready in") {
		t.Fatal(status, log)
	}
	_, out := c.call("POST", "/api/programs/folder-sizes/open", nil)
	base := strings.TrimSuffix(out["url"].(string), "index.html")
	os.MkdirAll(filepath.Join(c.host.Root, "sizes/a"), 0o755)
	res, text := c.page("GET", base+"service/sizes?path="+c.host.Root+"/sizes")
	var v struct {
		User    string
		Folders []struct{ Path string }
	}
	if err := json.Unmarshal([]byte(text), &v); err != nil || v.User != "Olive" || len(v.Folders) != 1 || res.Header.Get("Access-Control-Allow-Origin") != "*" || len(res.Header.Values("Content-Security-Policy")) != 1 {
		t.Fatal(text, res.Header)
	}
	if res, _ := c.page("OPTIONS", base+"service/x"); res.StatusCode != 204 {
		t.Fatal(res.Status)
	}
	if _, out := c.call("GET", "/api/programs/folder-sizes/log", nil); out["state"] != "running" {
		t.Fatal(out)
	}
	code, tool := c.tool()("programs", "remove", "folder-sizes", "--data")
	if code != 0 || !strings.Contains(tool, "was removed") {
		t.Fatal(code, tool)
	}
	if _, err := os.Stat(filepath.Join(c.host.Root, "opt/programs/folder-sizes")); err == nil {
		t.Fatal("its folder is still there")
	}
}

func TestProgramArchives(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	pack := func(files [][2]string) []byte {
		var b bytes.Buffer
		z := gzip.NewWriter(&b)
		a := tar.NewWriter(z)
		for _, f := range files {
			a.WriteHeader(&tar.Header{Name: f[0], Mode: 0o644, Size: int64(len(f[1])), Typeflag: tar.TypeReg})
			a.Write([]byte(f[1]))
		}
		a.Close()
		z.Close()
		return b.Bytes()
	}
	term := func(id string) string { return `{"id":"` + id + `","name":"X","version":"1","terminal":"top"}` }
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/one.tar.gz":
			w.Write(pack([][2]string{{"repo-main/stevedore95.json", term("one")}}))
		case "/two.tar.gz":
			w.Write(pack([][2]string{{"repo/a/stevedore95.json", term("aa")}, {"repo/b/stevedore95.json", term("bb")}}))
		case "/evil.tar.gz":
			w.Write(pack([][2]string{{"../../../evil", "x"}, {"stevedore95.json", term("evil")}}))
		case "/none.zip":
			w.Write([]byte("hello"))
		default:
			http.NotFound(w, r)
		}
	}))
	defer ts.Close()
	for _, x := range [][3]string{
		{"/one.tar.gz", "done", "installed"}, {"/two.tar.gz", "refused", "a, b"}, {"/two.tar.gz#b", "done", "installed"}, {"/two.tar.gz#../b", "refused", "isn't valid"},
		{"/evil.tar.gz", "refused", "escapes"}, {"/none.zip", "refused", "isn't a .tar.gz"}, {"/gone.zip", "refused", "nothing at this address"},
	} {
		if status, log := c.program(ts.URL + x[0]); status != x[1] || !strings.Contains(log, x[2]) {
			t.Errorf("%s: %s %s", x[0], status, log)
		}
	}
	if status, log := c.program("ftp://x/y"); status != "refused" || !strings.Contains(log, "enter a web address") {
		t.Error(log)
	}
	if code, tool := c.tool()("programs"); code != 0 || !strings.Contains(tool, "one") || !strings.Contains(tool, "bb") {
		t.Error(tool)
	}
}

func TestUpdatesOfPrograms(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	src := folder(t, map[string]string{"stevedore95.json": page("1.0", ""), "www/index.html": "hi"})
	if state, log := c.program(src); state != "done" {
		t.Fatal(state, log)
	}
	found := func() []any {
		t.Helper()
		c.want(200, "POST", "/api/updater/programs", nil)
		_, out := c.call("GET", "/api/updater", nil)
		return out["programs"].([]any)
	}
	if l := found(); len(l) != 0 {
		t.Fatal("nothing is new yet", l)
	}
	os.WriteFile(filepath.Join(src, "stevedore95.json"), []byte(page("1.1", "")), 0o644)
	if l := found(); len(l) != 1 || l[0].(map[string]any)["from"] != "1.0" || l[0].(map[string]any)["to"] != "1.1" {
		t.Fatal(l)
	}
	// Installed, it is gone from the list without another check.
	if state, log := c.program(src); state != "done" {
		t.Fatal(state, log)
	}
	if _, out := c.call("GET", "/api/updater", nil); len(out["programs"].([]any)) != 0 {
		t.Fatal(out["programs"])
	}
	os.RemoveAll(src)
	if code, out := c.call("POST", "/api/updater/programs", nil); code == 200 || !strings.Contains(out["error"].(string), "Hello: ") {
		t.Fatal(code, out)
	}
}
