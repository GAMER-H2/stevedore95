package server_test

import (
	"os"
	"strings"
	"testing"
)

func (c *client) container(name string) obj {
	_, out := c.call("GET", "/api/apps", nil)
	for _, x := range out["containers"].([]any) {
		if x := x.(obj); x["name"] == name {
			return x
		}
	}
	return nil
}

func TestHub(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	_, out := c.call("GET", "/api/hub/search?q=whale", nil)
	list := out["images"].([]any)
	if out["more"] != true || len(list) != 2 || list[1].(obj)["name"] != "minnow" {
		t.Error(out)
	}
	if _, out = c.call("GET", "/api/hub/by?who=library", nil); len(out["images"].([]any)) != 1 {
		t.Error("deprecated images are listed", out)
	}
	if _, out = c.call("GET", "/api/hub/image?name=acme/whale", nil); strings.Join(strs(out["tags"]), " ") != "latest 2.0" || out["publisher"] != "acme" {
		t.Error(out)
	}
	for _, bad := range []string{"image?name=acme/none", "image?name=../../etc", "by?who=a/b", "setup?name=acme/whale&tag=arm", "setup?name=acme/whale&tag=../x"} {
		if code, out := c.call("GET", "/api/hub/"+bad, nil); code == 200 {
			t.Error(bad, out)
		}
	}
	if code, _ := c.call("GET", "/api/hub/image?name=acme/none", nil); code != 404 {
		t.Error("an image that isn't there:", code)
	}

	// With an example in the description.
	_, out = c.call("GET", "/api/hub/setup?name=acme/whale&tag=latest", nil)
	s := out["setup"].(obj)
	if s["image"] != "acme/whale:latest" || out["web"] != 80.0 || !strings.Contains(out["compose"].(string), "postgres") {
		t.Error(out)
	}
	folders := []string{}
	for _, v := range s["volumes"].([]any) {
		folders = append(folders, v.(obj)["source"].(string)+":"+v.(obj)["target"].(string))
	}
	if got := strings.Join(folders, " "); got != "./data:/data /etc/localtime:/etc/localtime ./media:/media ./var-data:/var/data" {
		t.Error(got)
	}
	if env := s["env"].([]any); env[0].(obj)["value"] == "99" || len(env) != 2 {
		t.Error(env)
	}
	names := []string{}
	for _, v := range out["variables"].([]any) {
		if value := v.(obj)["value"].(string); v.(obj)["key"] == "WHALE_PASSWORD" {
			if len(value) != 20 {
				t.Error("the password everyone knows:", value)
			}
			continue
		}
		names = append(names, v.(obj)["key"].(string)+"="+v.(obj)["value"].(string))
	}
	if got := strings.Join(names, " "); got != "WHALE_NAME=moby WHALE_KEY= ALLOW_EMPTY_PASSWORD=yes WHALE_COLOUR=" {
		t.Error(got)
	}

	// Without one, and installed.
	_, out = c.call("GET", "/api/hub/setup?name=minnow&tag=latest", nil)
	s = out["setup"].(obj)
	for _, list := range []string{"ports", "volumes", "env", "devices", "capabilities"} {
		if s[list] == nil {
			t.Error("no list of", list)
		}
	}
	ports := s["ports"].([]any)
	if len(ports) != 2 || ports[1].(obj)["host"] == "" {
		t.Fatal(ports)
	}
	ports[1].(obj)["host"] = "18099"
	s["env"] = []obj{{"key": "MY_SECRET", "value": "hush"}, {"key": "SIZE", "value": "3"}}
	in := obj{"name": "minnow", "title": "Minnow", "web": 80, "setup": s}
	if v := c.job("POST", "/api/hub/install", in); v["status"] != "done" {
		t.Fatal(v)
	}
	app := c.container("minnow-minnow-1")
	if app["title"] != "Minnow" || app["web"].(obj)["port"] != 18099.0 {
		t.Error(app)
	}
	dir := c.host.Root + "/opt/stacks/minnow"
	raw, _ := os.ReadFile(dir + "/compose.yaml")
	if strings.Contains(string(raw), "hush") || !strings.Contains(string(raw), `SIZE: "3"`) {
		t.Error(string(raw))
	}
	if _, err := os.Stat(dir + "/data"); err != nil {
		t.Error(err)
	}
	in["name"] = "second"
	if code, out := c.call("POST", "/api/hub/install", in); code == 200 || !strings.Contains(out["error"].(string), "18099") {
		t.Error("the port is taken twice", out)
	}
	c.add("Lim", "user", obj{})
	c.as("Lim", "pw").want(403, "GET", "/api/hub/search?q=a", nil)
}

func strs(v any) []string {
	out := []string{}
	for _, x := range v.([]any) {
		out = append(out, x.(string))
	}
	return out
}

func TestAppSettings(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	if v := c.job("POST", "/api/catalog/navidrome", obj{"values": map[string]string{"WEB_PORT": "4999"}}); v["status"] != "done" {
		t.Fatal(v)
	}
	at := "/api/apps/navidrome-navidrome-1/"
	file := c.host.Root + "/opt/stacks/navidrome/compose.yaml"
	read := func() (obj, any) { _, out := c.call("GET", at+"setup", nil); return out["setup"].(obj), out["stamp"] }
	s, stamp := read()
	port := s["ports"].([]any)[0].(obj)
	if port["host"] != "4999" {
		t.Fatal(s)
	}
	port["host"] = "5999"
	s["env"] = append(s["env"].([]any), obj{"key": "ND_BASEURL", "value": "/music"})
	if v := c.job("PUT", at+"setup", obj{"setup": s, "stamp": stamp}); v["status"] != "done" {
		t.Fatal(v)
	}
	if app := c.container("navidrome-navidrome-1"); app["web"].(obj)["port"] != 5999.0 {
		t.Error(app)
	}
	if code, out := c.call("PUT", at+"setup", obj{"setup": s, "stamp": stamp}); code == 200 {
		t.Error("an old window overwrites the file", out)
	}
	s, stamp = read()
	if code, out := c.call("PUT", at+"setup", obj{"setup": s, "stamp": stamp}); code != 200 || out["id"] != nil {
		t.Error("nothing to do", out)
	}

	// What doesn't work is taken back.
	before, _ := os.ReadFile(file)
	s["privileged"] = true
	dir := c.host.Root + "/opt/stacks/navidrome"
	c.host.Fail["docker compose --ansi never --progress plain -p navidrome --project-directory "+dir+" -f "+file+" up"] = os.ErrInvalid
	v := c.job("PUT", at+"setup", obj{"setup": s, "stamp": stamp})
	if after, _ := os.ReadFile(file); v["status"] != "failed" || string(before) != string(after) {
		t.Error(v, string(after))
	}
	c.host.Fail = map[string]error{}

	// A stopped app stays stopped.
	c.want(200, "POST", "/api/containers/"+c.container("navidrome-navidrome-1")["id"].(string)+"/stop", nil)
	if v := c.job("PUT", at+"setup", obj{"setup": s, "stamp": stamp}); v["status"] != "done" || c.container("navidrome-navidrome-1")["state"] != "exited" {
		t.Error(v)
	}

	// Starting with the server.
	auto := func(path string) any { _, out := c.call("GET", path+"setup", nil); return out["autostart"] }
	if auto(at) != true {
		t.Error("new apps should start with the server")
	}
	c.want(200, "PUT", at+"autostart", obj{"on": false})
	if raw, _ := os.ReadFile(file); auto(at) != false || !strings.Contains(string(raw), `restart: "no"`) {
		t.Error(string(raw))
	}
	c.want(200, "PUT", at+"autostart", obj{"on": true})
	if auto(at) != true {
		t.Error("it can't be turned on again")
	}
	c.host.AddContainer("plain", "nginx", "running", "")
	c.want(200, "PUT", "/api/apps/plain/autostart", obj{"on": false})
	if _, out := c.call("GET", "/api/apps/plain/setup", nil); out["autostart"] != false || out["setup"] != nil || out["why"] == "" {
		t.Error(out)
	}
	c.want(404, "GET", "/api/apps/none/setup", nil)
}
