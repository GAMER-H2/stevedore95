package server_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"testing/fstest"
	"time"

	catalogfiles "github.com/GAMER-H2/stevedore95/catalog"
	"github.com/GAMER-H2/stevedore95/internal/catalog"
	"github.com/GAMER-H2/stevedore95/internal/docker"
	"github.com/GAMER-H2/stevedore95/internal/fakehost"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/jobs"
	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/sftp"
	"github.com/GAMER-H2/stevedore95/internal/stats"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"golang.org/x/crypto/bcrypt"
)

type client struct {
	t     *testing.T
	url   string
	token string
	host  *fakehost.Host
	code  string
	srv   *server.Server
	store *store.Store
	fresh *fakehost.Fresh
}

func setup(t *testing.T) *client {
	t.Helper()
	root, err := os.MkdirTemp("/tmp", "s95t-") // short, for the socket path
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	h, err := fakehost.New(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	t.Cleanup(cancel)
	if err := h.ServeDocker(ctx); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(h.Root, "data"), store.Settings{ServerName: "test", StacksDir: h.Root + "/opt/stacks", MediaDir: h.Root + "/srv/media"})
	if err != nil {
		t.Fatal(err)
	}
	code, err := server.EnsureSetupCode(st)
	if err != nil {
		t.Fatal(err)
	}
	apps, err := catalog.Load(catalogfiles.Files)
	if err != nil {
		t.Fatal(err)
	}
	manager := h.Disks()
	share, back, par := h.Storage(st, manager)
	srv := &server.Server{Store: st, Shares: share, Backups: back, Parity: par, Docker: &docker.Service{Engine: docker.NewEngine(h.Socket), Run: h, Store: st}, Disks: manager,
		Files: &files.Browser{Run: h, MountInfo: h.Paths().MountInfo, Extra: h.Here()}, Jobs: jobs.New(), Stats: &stats.Sampler{}, Run: h, Catalog: apps,
		Assets: fstest.MapFS{"index.html": {Data: []byte("hi")}}, Data: h.Root, HashCost: bcrypt.MinCost}
	srv.Version = "v0.1.0"
	srv.SFTP = &sftp.Service{Addr: "127.0.0.1:0", Key: filepath.Join(h.Root, "sftp-key")}
	t.Cleanup(srv.SFTP.Stop)
	srv.Tailscale, _ = h.Tailscale(ctx)
	c := &client{t: t, host: h, code: code, srv: srv, store: st}
	if c.fresh, srv.Network, srv.Basics, err = h.Fresh(); err != nil {
		t.Fatal(err)
	}
	srv.Packages, srv.Hub = h.Packages(nil), fakehost.Hub(t.Context())
	srv.Updater = h.Updater(srv.Version)
	srv.Updater.API = "http://127.0.0.1:1"
	srv.Updater.Demo = `echo ready; read x; echo "got $x"`
	srv.Programs = h.Programs(st, srv.Version)
	srv.Agents = h.Agents(st, srv.AgentsMay)
	if err := srv.Agents.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	srv.Programs.Start(ctx)
	ts := httptest.NewServer(srv.Handler())
	t.Cleanup(ts.Close)
	c.url = ts.URL
	return c
}

func TestErasingIsLockedByDefault(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	before, _ := os.ReadFile(c.host.Paths().Fstab)
	for _, op := range []string{"format", "raid-create", "raid-replace", "raid-remove", "raid-drop", "raid-forget"} {
		if code, _ := c.call("POST", "/api/disks/"+op, map[string]string{"device": "/dev/sdd", "mountpoint": "/mnt/x"}); code != 403 {
			t.Errorf("%s = %d", op, code)
		}
	}
	if after, _ := os.ReadFile(c.host.Paths().Fstab); !bytes.Equal(before, after) {
		t.Fatal("fstab changed")
	}
	if code, out := c.call("GET", "/api/disks", nil); code != 200 || out["erasing"] != false || len(out["disks"].([]any)) != 5 {
		t.Fatal(code, out)
	}
}

func TestInstallRefusesPortUsedOutsideDocker(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	l, err := net.Listen("tcp", ":0")
	if err != nil {
		t.Fatal(err)
	}
	defer l.Close()
	_, port, _ := net.SplitHostPort(l.Addr().String())
	code, out := c.call("POST", "/api/catalog/navidrome", map[string]any{"values": map[string]string{"WEB_PORT": port}})
	if code == 200 || !strings.Contains(out["error"].(string), "another program") {
		t.Fatal(code, out)
	}
}

func (c *client) call(method, path string, in any) (int, map[string]any) {
	c.t.Helper()
	raw, _ := json.Marshal(in)
	req, _ := http.NewRequest(method, c.url+path, bytes.NewReader(raw))
	req.Header.Set("Authorization", "Bearer "+c.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer res.Body.Close()
	out := map[string]any{}
	json.NewDecoder(res.Body).Decode(&out)
	return res.StatusCode, out
}

func (c *client) login() *client {
	c.t.Helper()
	code, out := c.call("POST", "/api/setup", map[string]string{"code": c.code, "name": "Olive", "password": "correct horse"})
	if code != 200 {
		c.t.Fatal(code, out)
	}
	c.token = out["token"].(string)
	return c
}

func (c *client) job(method, path string, in any) map[string]any {
	c.t.Helper()
	code, out := c.call(method, path, in)
	if code != 200 {
		c.t.Fatal(path, code, out)
	}
	for range 2000 {
		_, v := c.call("GET", "/api/jobs/"+out["id"].(string), nil)
		if v["status"] != "running" {
			return v
		}
		time.Sleep(10 * time.Millisecond)
	}
	c.t.Fatal("job never finished")
	return nil
}

func TestSetupNeedsCode(t *testing.T) {
	t.Parallel()
	c := setup(t)
	if code, _ := c.call("POST", "/api/setup", map[string]string{"code": "WRONG", "name": "a", "password": "correct horse"}); code == 200 {
		t.Fatal("setup without the code")
	}
	c.login()
	if code, _ := c.call("POST", "/api/setup", map[string]string{"code": c.code, "name": "b", "password": "another one"}); code == 200 {
		t.Fatal("setup ran twice")
	}
}

func TestEverythingNeedsLogin(t *testing.T) {
	t.Parallel()
	c := setup(t)
	for _, r := range [][2]string{{"GET", "/api/apps"}, {"GET", "/api/files?path=/"}, {"PUT", "/api/files/text"}, {"POST", "/api/files/upload"}, {"GET", "/api/disks"}, {"POST", "/api/disks/format"},
		{"POST", "/api/power"}, {"POST", "/api/stacks"}, {"POST", "/api/catalog/jellyfin"}, {"POST", "/api/ticket"}, {"PUT", "/api/settings"}, {"GET", "/api/jobs"}, {"GET", "/api/icon?src=x"}, {"POST", "/api/tools/mergerfs"}, {"GET", "/api/users"}, {"GET", "/api/processes"}, {"GET", "/api/usage"}, {"GET", "/api/wallpapers"}, {"POST", "/api/wallpapers?name=a.png"}, {"POST", "/api/media"}, {"GET", "/api/sounds"}, {"GET", "/api/sounds/a.wav"}, {"POST", "/api/sounds?name=a.wav"}, {"POST", "/api/sounds/copy"}, {"DELETE", "/api/sounds/a.wav"}, {"GET", "/api/mines"},
		{"GET", "/api/shares"}, {"PUT", "/api/shares"}, {"DELETE", "/api/shares/x"}, {"POST", "/api/shares/password"}, {"POST", "/api/shares/install"}, {"GET", "/api/computers"}, {"POST", "/api/computers"}, {"PUT", "/api/computers/x"}, {"DELETE", "/api/computers/x"},
		{"GET", "/api/backups"}, {"PUT", "/api/backups"}, {"POST", "/api/backups/connect"}, {"DELETE", "/api/backups/x"}, {"GET", "/api/backups/x/versions"}, {"POST", "/api/backups/x/run"}, {"PUT", "/api/disks/erasing"}, {"POST", "/api/disks/forget"},
		{"GET", "/api/parity"}, {"PUT", "/api/parity"}, {"DELETE", "/api/parity"}, {"GET", "/api/parity/changes"}, {"POST", "/api/parity/sync"}, {"GET", "/api/alerts"}, {"PUT", "/api/alerts/notify"}, {"POST", "/api/alerts/test"}, {"POST", "/api/jobs/x/stop"},
		{"GET", "/api/updater"}, {"PUT", "/api/updater"}, {"POST", "/api/updater/release"}, {"POST", "/api/updater/packages"}, {"POST", "/api/updater/install"}} {
		if code, _ := c.call(r[0], r[1], nil); code != 401 {
			t.Errorf("%s %s = %d", r[0], r[1], code)
		}
	}
	for _, p := range []string{"/api/terminal?kind=host", "/api/files/download?path=/etc/passwd"} {
		if code, _ := c.call("GET", p, nil); code != 403 {
			t.Errorf("%s = %d", p, code)
		}
	}
}

func TestLoginThrottle(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	for range 8 {
		c.call("POST", "/api/login", map[string]string{"name": "olive", "password": "guess"})
	}
	if code, _ := c.call("POST", "/api/login", map[string]string{"name": "olive", "password": "correct horse"}); code != 429 {
		t.Fatal(code)
	}
}

func TestPasswordChangeEndsOtherSessions(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	old := c.token
	_, out := c.call("POST", "/api/password", map[string]string{"old": "correct horse", "password": "battery staple"})
	if code, _ := c.call("GET", "/api/apps", nil); code != 401 {
		t.Fatal("old session still works")
	}
	c.token = out["token"].(string)
	if code, _ := c.call("GET", "/api/apps", nil); code != 200 || c.token == old {
		t.Fatal("new session doesn't work")
	}
}

func TestAnyPasswordIsAllowed(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	old := "correct horse"
	for _, p := range []string{"1", strings.Repeat("long ", 40)} {
		code, out := c.call("POST", "/api/password", map[string]string{"old": old, "password": p})
		if code != 200 {
			t.Fatal(code, out)
		}
		c.token, old = out["token"].(string), p
		if code, _ := c.call("POST", "/api/login", map[string]string{"name": "olive", "password": p}); code != 200 {
			t.Fatalf("can't log in with %d characters", len(p))
		}
		if code, _ := c.call("POST", "/api/login", map[string]string{"name": "olive", "password": p + "x"}); code == 200 {
			t.Fatal("wrong password accepted")
		}
	}
}

func TestDownloadTicketWorksOnce(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	page := c.host.Root + "/srv/media/evil page.html"
	os.WriteFile(page, []byte("<script>"), 0o644)
	_, out := c.call("POST", "/api/ticket", nil)
	link := c.url + "/api/files/download?path=" + url.QueryEscape(page) + "&ticket=" + out["ticket"].(string)
	res, err := http.Get(link)
	if err != nil {
		t.Fatal(err)
	}
	raw, _ := io.ReadAll(res.Body)
	if string(raw) != "<script>" || res.Header.Get("Content-Type") != "application/octet-stream" || res.Header.Get("Content-Disposition") != "attachment; filename*=UTF-8''evil%20page.html" {
		t.Fatalf("%q %v", raw, res.Header)
	}
	if res, _ := http.Get(link); res.StatusCode != 403 {
		t.Fatal("ticket worked twice")
	}
}

func TestStoreInstallToRemoval(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	if v := c.job("POST", "/api/catalog/navidrome", map[string]any{"values": map[string]string{"WEB_PORT": "4999"}}); v["status"] != "done" {
		t.Fatal(v)
	}
	_, out := c.call("GET", "/api/apps", nil)
	app := out["containers"].([]any)[0].(map[string]any)
	if app["title"] != "Navidrome" || app["web"].(map[string]any)["port"] != 4999.0 {
		t.Fatal(app)
	}
	if _, err := os.Stat(c.host.Root + "/srv/media/music"); err != nil {
		t.Fatal("media folder wasn't created", err)
	}
	dir := c.host.Root + "/opt/stacks/navidrome"
	if st, err := os.Stat(dir + "/.env"); err != nil || st.Mode().Perm() != 0o600 {
		t.Fatal(".env must be private", err)
	}
	if code, out := c.call("POST", "/api/catalog/navidrome", map[string]any{"name": "second", "values": map[string]string{"WEB_PORT": "4999"}}); code == 200 || !strings.Contains(out["error"].(string), "4999") {
		t.Fatal("port clash", code, out)
	}
	if v := c.job("DELETE", "/api/stacks/navidrome", nil); v["status"] != "done" {
		t.Fatal(v)
	}
	if _, err := os.Stat(dir); err != nil {
		t.Fatal("files were deleted without asking")
	}
	if v := c.job("DELETE", "/api/stacks/navidrome?files=1", nil); v["status"] != "done" {
		t.Fatal(v)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatal("files are still there")
	}
}

func TestAppsOpenWhereTheyShould(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	_, set := c.call("GET", "/api/settings", nil)
	if set["appWindows"] != false {
		t.Error("windows aren't the default:", set["appWindows"])
	}
	set["appWindows"] = true
	c.want(200, "PUT", "/api/settings", set)
	if _, set = c.call("GET", "/api/settings", nil); set["appWindows"] != true {
		t.Error("the setting wasn't kept")
	}
	if v := c.job("POST", "/api/catalog/navidrome", map[string]any{}); v["status"] != "done" {
		t.Fatal(v)
	}
	app := func() map[string]any {
		_, out := c.call("GET", "/api/apps", nil)
		return out["containers"].([]any)[0].(map[string]any)
	}
	at := "/api/shortcuts/" + app()["name"].(string)
	for _, x := range []struct{ set, want any }{{"tab", "tab"}, {"window", "window"}, {"", nil}} {
		c.want(200, "PUT", at, map[string]any{"open": x.set})
		if got := app()["open"]; got != x.want {
			t.Errorf("opens in %v, want %v", got, x.want)
		}
	}
	c.want(400, "PUT", at, map[string]any{"open": "elsewhere"})
}

func TestAppsHaveOneDefaultPage(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.host.AddContainer("wiki", "wiki:1", "running", "", [2]int{8123, 80})
	app := func() map[string]any {
		_, out := c.call("GET", "/api/apps", nil)
		return out["containers"].([]any)[0].(map[string]any)
	}
	at, own := "/api/shortcuts/wiki", obj{"key": "own1", "name": "Admin", "url": "https://admin.example"}
	c.want(200, "PUT", at, obj{"title": "Wiki", "page": "own1", "pages": []obj{own}})
	if a := app(); a["page"] != "own1" || a["web"].(map[string]any)["url"] != "https://admin.example" || len(a["pages"].([]any)) != 2 {
		t.Fatal(a)
	}
	if _, out := c.call("GET", "/api/apps/wiki/setup", nil); len(out["found"].([]any)) != 1 || out["shortcut"].(map[string]any)["page"] != "own1" {
		t.Fatal(out)
	}
	c.want(200, "PUT", at, obj{"page": "own1"}) // it was removed
	if a := app(); a["page"] != "main" || a["web"].(map[string]any)["port"] != 8123.0 {
		t.Fatal(a)
	}
	c.want(404, "POST", "/api/apps/wiki/window?page=own1", nil)
	for _, bad := range []obj{{"key": "own1", "url": "javascript:alert(1)"}, {"key": "own1", "url": "http://"}, {"key": "../x"}, {"key": ""}} {
		c.want(400, "PUT", at, obj{"pages": []obj{bad}})
	}
	c.want(400, "PUT", at, obj{"pages": []obj{own, own}})
	// As versions before 1.3.2 saved it.
	c.store.Update(func(cfg *store.Config) error {
		cfg.Shortcuts["wiki"] = store.Shortcut{URL: "https://old.example"}
		return nil
	})
	if a := app(); a["page"] != "main" || a["web"].(map[string]any)["url"] != "https://old.example" || len(a["pages"].([]any)) != 1 {
		t.Fatal(a)
	}
}

func TestIconsOfTheDesktopCanBeHidden(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	_, set := c.call("GET", "/api/settings", nil)
	if got, ok := set["hiddenIcons"].([]any); !ok || len(got) != 0 {
		t.Fatal(set["hiddenIcons"])
	}
	set["hiddenIcons"] = []string{"bin", "ie"}
	c.want(200, "PUT", "/api/settings", set)
	if _, set = c.call("GET", "/api/settings", nil); len(set["hiddenIcons"].([]any)) != 2 {
		t.Fatal(set["hiddenIcons"])
	}
	set["hiddenIcons"] = []string{"taskbar"}
	if code, _ := c.call("PUT", "/api/settings", set); code == 200 {
		t.Fatal("unknown icon accepted")
	}
}

func TestInvalidComposeLeavesNothingBehind(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	good := map[string]any{"name": "app", "compose": "services: {a: {image: x}}\n", "env": "A=1\n"}
	if v := c.job("POST", "/api/stacks", good); v["status"] != "done" {
		t.Fatal(v)
	}
	c.host.Fail["docker compose"] = errors.New("exit status 15")
	if code, _ := c.call("POST", "/api/stacks", map[string]any{"name": "bad", "compose": "services: {a: {image: x}}"}); code == 200 {
		t.Fatal("invalid file accepted")
	}
	if _, err := os.Stat(c.host.Root + "/opt/stacks/bad"); !os.IsNotExist(err) {
		t.Fatal("folder left behind")
	}
	if code, _ := c.call("PUT", "/api/stacks/app", map[string]any{"compose": "broken", "env": "B=2"}); code == 200 {
		t.Fatal("invalid edit accepted")
	}
	if _, out := c.call("GET", "/api/stacks/app", nil); out["compose"] != good["compose"] || out["env"] != good["env"] {
		t.Fatal("original not restored", out)
	}
	for _, name := range []string{"../x", "", "A", "-p"} {
		if code, _ := c.call("POST", "/api/stacks", map[string]any{"name": name, "compose": "services: {a: {image: x}}"}); code == 200 {
			t.Errorf("name %q accepted", name)
		}
	}
}

func TestUpdateCheck(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.host.AddContainer("sonarr", "lscr.io/linuxserver/sonarr:latest", "running", "")
	c.host.AddContainer("radarr", "lscr.io/linuxserver/radarr:latest", "running", "")
	c.host.AddContainer("pinned", "x@sha256:abc", "running", "")
	c.call("POST", "/api/updates", nil)
	_, out := c.call("GET", "/api/apps", nil)
	for _, v := range out["containers"].([]any) {
		m := v.(map[string]any)
		if m["update"] != (m["name"] == "sonarr") {
			t.Errorf("%s update = %v", m["name"], m["update"])
		}
	}
}
