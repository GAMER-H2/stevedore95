package server_test

import (
	"net/url"
	"os"
	"path/filepath"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

type obj = map[string]any

func (c *client) as(name, password string) *client {
	c.t.Helper()
	code, out := c.call("POST", "/api/login", obj{"name": name, "password": password})
	if code != 200 {
		c.t.Fatal(name, code, out)
	}
	n := *c
	n.token = out["token"].(string)
	return &n
}

func (c *client) add(name, role string, extra obj) string {
	c.t.Helper()
	in := obj{"name": name, "password": "pw", "role": role}
	for k, v := range extra {
		in[k] = v
	}
	if code, out := c.call("POST", "/api/users", in); code != 200 {
		c.t.Fatal(name, code, out)
	}
	_, me := c.as(name, "pw").call("GET", "/api/session", nil)
	return me["user"].(obj)["id"].(string)
}

func (c *client) want(status int, method, path string, in any) {
	c.t.Helper()
	if code, out := c.call(method, path, in); code != status {
		c.t.Errorf("%s %s = %d, want %d: %v", method, path, code, status, out)
	}
}

func TestLimitedUserIsKeptOut(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	owner.host.AddContainer("web", "nginx", "running", "", [2]int{8080, 80})
	owner.add("Lim", "user", nil)
	u := owner.as("lim", "pw")
	for _, r := range [][2]string{{"GET", "/api/users"}, {"POST", "/api/users"}, {"DELETE", "/api/users/x"}, {"GET", "/api/processes"}, {"POST", "/api/processes/99999/end"}, {"POST", "/api/power"},
		{"GET", "/api/disks"}, {"POST", "/api/disks/format"}, {"POST", "/api/stacks"}, {"GET", "/api/stacks/web"}, {"PUT", "/api/stacks/web"}, {"DELETE", "/api/stacks/web"}, {"POST", "/api/stacks/web/up"},
		{"POST", "/api/catalog/jellyfin"}, {"PUT", "/api/shortcuts/web"}, {"POST", "/api/updates"}, {"POST", "/api/prune"}, {"POST", "/api/tools/mergerfs"}, {"GET", "/api/jobs"}, {"GET", "/api/viewer"}, {"POST", "/api/viewer/run"}, {"DELETE", "/api/viewer/1"}, {"POST", "/api/programs/x/start"},
		{"GET", "/api/files?path=/"}, {"GET", "/api/files/text?path=/etc/passwd"}, {"POST", "/api/containers/web/stop"},
		{"GET", "/api/updater"}, {"PUT", "/api/updater"}, {"POST", "/api/updater/packages"}, {"POST", "/api/updater/install"}} {
		u.want(403, r[0], r[1], obj{})
	}
	for _, p := range []string{"/api/apps", "/api/stats", "/api/usage", "/api/settings", "/api/system"} {
		u.want(200, "GET", p, nil)
	}
	if _, out := u.call("GET", "/api/stats", nil); out["updates"] != nil {
		t.Error("sees the server's updates")
	}
	_, out := u.call("POST", "/api/ticket", nil)
	if code, _ := u.call("GET", "/api/terminal?kind=host&ticket="+out["ticket"].(string), nil); code != 403 {
		t.Error("terminal opened", code)
	}
	// Preferences are their own; server settings don't change.
	_, set := u.call("GET", "/api/settings", nil)
	set["background"], set["stacksDir"], set["terminalUser"] = "#123456", "/evil", "root"
	u.want(200, "PUT", "/api/settings", set)
	if _, now := owner.call("GET", "/api/settings", nil); now["stacksDir"] == "/evil" || now["terminalUser"] == "root" || now["background"] == "#123456" {
		t.Fatal("settings leaked", now)
	}
}

func TestLimitedUserFolders(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	root := owner.host.Root
	rw, ro := root+"/srv/media/tv", root+"/srv/media/films"
	os.WriteFile(ro+"/a.txt", []byte("a"), 0o644)
	os.WriteFile(root+"/secret", []byte("s"), 0o600)
	os.Symlink(root+"/secret", rw+"/link")
	os.Symlink(root, rw+"/up")
	os.Symlink(root+"/nothing", rw+"/broken")
	owner.add("Lim", "user", obj{"folders": []obj{{"path": rw, "write": true}, {"path": ro, "write": false}}})
	u := owner.as("lim", "pw")

	u.want(200, "GET", "/api/files?path="+rw, nil)
	u.want(200, "GET", "/api/files/text?path="+ro+"/a.txt", nil)
	u.want(200, "POST", "/api/files/mkdir", obj{"path": rw, "name": "new"})
	u.want(200, "PUT", "/api/files/text", obj{"path": rw + "/n.txt", "content": "x"})
	if v := u.job("POST", "/api/files/copy", obj{"paths": []string{ro + "/a.txt"}, "dest": rw}); v["status"] != "done" {
		t.Fatal(v)
	}
	for _, p := range []string{root + "/srv/media", root, rw + "/..", rw + "/up", "/etc", rw + "x"} {
		u.want(403, "GET", "/api/files?path="+url.QueryEscape(p), nil)
	}
	for _, p := range []string{rw + "/link", rw + "/up/secret", rw + "/../../../secret", root + "/secret"} {
		u.want(403, "GET", "/api/files/text?path="+url.QueryEscape(p), nil)
		u.want(403, "PUT", "/api/files/text", obj{"path": p, "content": "x"})
	}
	u.want(403, "PUT", "/api/files/text", obj{"path": rw + "/broken", "content": "x"})
	u.want(403, "PUT", "/api/files/text", obj{"path": ro + "/b.txt", "content": "x"})
	u.want(403, "POST", "/api/files/upload?name=x&dir="+ro, nil)
	u.want(403, "POST", "/api/files/upload?name=x&dir="+rw+"/up", nil)
	for op, in := range map[string]obj{
		"mkdir": {"path": ro, "name": "x"}, "rename": {"path": rw, "name": "x"}, "delete": {"paths": []string{rw + "/new", rw}},
		"copy": {"paths": []string{root + "/secret"}, "dest": rw}, "move": {"paths": []string{ro + "/a.txt"}, "dest": rw},
	} {
		u.want(403, "POST", "/api/files/"+op, in)
	}
	u.want(403, "POST", "/api/files/copy", obj{"paths": []string{rw + "/n.txt"}, "dest": ro})
	_, out := u.call("POST", "/api/ticket", nil)
	if code, _ := u.call("GET", "/api/files/download?path="+root+"/secret&ticket="+out["ticket"].(string), nil); code == 200 {
		t.Fatal("downloaded a file outside the folders")
	}
	if raw, _ := os.ReadFile(root + "/secret"); string(raw) != "s" {
		t.Fatal("secret changed")
	}
	for _, p := range []string{"/", "/etc", "/etc/ssh", "/root", "/var/lib", root + "/opt/stacks", root + "/opt", "relative"} {
		if code, _ := owner.call("POST", "/api/users", obj{"name": "x", "password": "p", "role": "user", "folders": []obj{{"path": p}}}); code == 200 {
			t.Errorf("shared %s", p)
		}
	}
}

func TestRolesAndHandover(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	owner.host.AddContainer("web", "nginx", "running", "")
	_, me := owner.call("GET", "/api/session", nil)
	oid := me["user"].(obj)["id"].(string)
	aid := owner.add("Ada", "admin", nil)
	uid := owner.add("Uma", "user", obj{"runApps": true})
	ada, uma := owner.as("ada", "pw"), owner.as("UMA", "pw")
	path := func(id string) string { return "/api/users/" + id }

	_, apps := uma.call("GET", "/api/apps", nil)
	uma.want(200, "POST", "/api/containers/"+apps["containers"].([]any)[0].(obj)["id"].(string)+"/stop", nil)
	uma.want(403, "POST", "/api/containers/web/remove", nil)

	owner.want(422, "POST", "/api/users", obj{"name": "ADA", "password": "x", "role": "user"}) // same name
	// Admins manage limited users only, and can't hand out admin.
	ada.want(200, "PUT", path(uid), obj{"name": "Uma", "role": "user"})
	ada.want(403, "PUT", path(uid), obj{"name": "Uma", "role": "admin"})
	ada.want(403, "POST", "/api/users", obj{"name": "z", "password": "z", "role": "admin"})
	ada.want(403, "PUT", path(oid), obj{"name": "x", "role": "owner", "password": "stolen"})
	ada.want(403, "PUT", path(aid), obj{"name": "Ada", "role": "user"})
	ada.want(403, "POST", path(aid)+"/transfer", obj{"password": "pw"})
	uma.want(403, "POST", path(uid)+"/transfer", obj{"password": "pw"})
	// The owner stays until handing over to an admin.
	if code, _ := owner.call("PUT", path(oid), obj{"name": "Olive", "role": "admin"}); code == 200 {
		t.Fatal("owner stepped down")
	}
	for _, c := range []*client{owner, ada} {
		if code, _ := c.call("DELETE", path(oid), nil); code == 200 {
			t.Fatal("owner deleted")
		}
	}
	for id, pw := range map[string]string{uid: "correct horse", aid: "wrong", oid: "correct horse"} {
		if code, _ := owner.call("POST", path(id)+"/transfer", obj{"password": pw}); code == 200 {
			t.Fatal("bad handover", id)
		}
	}
	owner.want(200, "POST", path(aid)+"/transfer", obj{"password": "correct horse"})
	_, me = owner.call("GET", "/api/session", nil)
	_, her := ada.call("GET", "/api/session", nil)
	if me["user"].(obj)["role"] != "admin" || her["user"].(obj)["role"] != "owner" {
		t.Fatal(me, her)
	}
	// Losing admin and being deleted take effect at once.
	ada.want(200, "PUT", path(oid), obj{"name": "Olive", "role": "user"})
	owner.want(403, "GET", "/api/users", nil)
	ada.want(200, "DELETE", path(oid), nil)
	owner.want(401, "GET", "/api/apps", nil)
}

func TestUpgradeFromSinglePassword(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	// Take the hash of a known password and write the old file format.
	st, err := store.Open(filepath.Join(c.host.Root, "data"), store.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	cfg := st.Get()
	file := filepath.Join(c.host.Root, "data", "config.json")
	old := `{"settings":{"serverName":"old","stacksDir":"/opt/stacks","background":"#112233","clock24":true},"positions":{"a":[1,2]},"passwordHash":"` + cfg.Users[0].PasswordHash + `","sessions":{"x":"2030-01-01T00:00:00Z"}}`
	os.WriteFile(file, []byte(old), 0o600)
	if _, err := store.Open(filepath.Dir(file), store.Settings{}); err != nil {
		t.Fatal(err)
	}
	// The running server picks the file up by itself.
	_, s := c.call("GET", "/api/session", nil)
	if s["setup"] != false || s["naming"] != true || s["loggedIn"] != false {
		t.Fatal(s)
	}
	c.want(422, "POST", "/api/login", obj{"name": "Harry", "password": "wrong"})
	c.want(422, "POST", "/api/login", obj{"name": " ", "password": "correct horse"})
	h := c.as("Harry", "correct horse")
	_, s = h.call("GET", "/api/session", nil)
	_, set := h.call("GET", "/api/settings", nil)
	if u := s["user"].(obj); u["name"] != "Harry" || u["role"] != "owner" || set["background"] != "#112233" || set["serverName"] != "old" {
		t.Fatal(s, set)
	}
	c.want(422, "POST", "/api/login", obj{"name": "Other", "password": "correct horse"}) // the name is fixed now
	if _, err := os.Stat(file + ".before-users"); err != nil {
		t.Fatal(err)
	}

	pw, err := server.ResetPassword(st, "harry", "")
	if err != nil {
		t.Fatal(err)
	}
	h.want(401, "GET", "/api/apps", nil)
	c.as("harry", pw)
}

func TestDesktopPreferences(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	owner.add("sam", "user", nil)
	u := owner.as("sam", "pw")
	_, set := u.call("GET", "/api/settings", nil)
	if set["windowDrag"] != "outline" || set["tiling"] != false || len(set["keys"].(obj)) != 0 {
		t.Fatal("defaults", set)
	}
	set["windowDrag"], set["tiling"], set["keys"] = "full", true, obj{"centre": "Ctrl+Alt+KeyC", "close": ""}
	u.want(200, "PUT", "/api/settings", set)
	_, now := u.call("GET", "/api/settings", nil)
	keys := now["keys"].(obj)
	if off, ok := keys["close"]; now["windowDrag"] != "full" || now["tiling"] != true || keys["centre"] != "Ctrl+Alt+KeyC" || !ok || off != "" {
		t.Fatal("not saved", now)
	}
	if _, other := owner.call("GET", "/api/settings", nil); other["windowDrag"] != "outline" || other["tiling"] != false || len(other["keys"].(obj)) != 0 {
		t.Fatal("leaked to another user", other)
	}
	set["windowDrag"] = "sideways"
	u.want(400, "PUT", "/api/settings", set)
}
