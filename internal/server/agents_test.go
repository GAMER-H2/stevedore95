package server_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/fakehost"
)

func TestMain(m *testing.M) {
	fakehost.IfAgent()
	os.Exit(m.Run())
}

func git(t *testing.T, dir string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-c", "user.name=T", "-c", "user.email=t@localhost"}, args...)...)
	cmd.Dir = dir
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %s", args, out)
	}
	return strings.TrimSpace(string(out))
}

func (c *client) project() string {
	dir := filepath.Join(c.host.Root, "home/user/project")
	os.MkdirAll(dir, 0o755)
	os.WriteFile(filepath.Join(dir, "a.txt"), []byte("one\n"), 0o644)
	git(c.t, dir, "init", "-q", "-b", "main")
	git(c.t, dir, "config", "user.name", "T")
	git(c.t, dir, "config", "user.email", "t@localhost")
	git(c.t, dir, "add", ".")
	git(c.t, dir, "commit", "-qm", "first")
	return dir
}

func (c *client) agent(in obj) string {
	c.t.Helper()
	if in["agent"] == nil {
		in["agent"] = "claude"
	}
	code, out := c.call("POST", "/api/agents/threads", in)
	if code != 200 {
		c.t.Fatal(code, out)
	}
	return "/api/agents/threads/" + out["id"].(string)
}

// until follows a thread, as the desktop does, until it is in a state. It returns its items.
func (c *client) until(at string, states ...string) []obj {
	c.t.Helper()
	items, since := map[int]obj{}, -1
	last := ""
	for range 200 {
		code, v := c.call("GET", at+"?since="+strconv.Itoa(since), nil)
		if code != 200 {
			c.t.Fatal(code, v)
		}
		since = int(v["rev"].(float64))
		for _, x := range v["items"].([]any) {
			it := x.(obj)
			items[int(it["n"].(float64))] = it
		}
		for _, s := range states {
			if last = v["state"].(string); last == s {
				out := []obj{}
				for i := 1; i <= len(items); i++ {
					out = append(out, items[i])
				}
				return out
			}
		}
	}
	c.t.Fatal("the agent never got to", states, "but is", last, items)
	return nil
}

func TestAgentWorksOnACopy(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := c.project()
	for _, access := range []string{"sandbox", "full"} {
		at := c.agent(obj{"access": access, "folder": dir, "copy": true, "text": "write: " + access + ".txt hello\nsay: Done with it"})
		items := c.until(at, "idle", "failed")
		if len(items) != 3 || items[1]["tool"] != "edit" || items[1]["state"] != "done" || items[1]["output"] != "+hello\n" || items[2]["text"] != "Done with it" {
			t.Fatal(items)
		}
		if _, err := os.Stat(filepath.Join(dir, access+".txt")); err == nil {
			t.Fatal("it wrote into the project")
		}
		_, ch := c.call("GET", at+"/changes", nil)
		if ch["open"] != 1.0 || ch["commits"] != 0.0 || ch["into"] != "main" || !strings.Contains(ch["diff"].(string), "+++ b/"+access+".txt") {
			t.Fatal(ch)
		}
		if code, _ := c.call("POST", at+"/merge", obj{}); code == 200 {
			t.Fatal("there is nothing to merge")
		}
		c.want(200, "POST", at+"/commit", obj{"text": "Add a file"})
		c.want(200, "POST", at+"/merge", obj{})
		if raw, _ := os.ReadFile(filepath.Join(dir, access+".txt")); string(raw) != "hello\n" {
			t.Fatal("not merged")
		}
		if _, ch = c.call("GET", at+"/changes", nil); ch["commits"] != 1.0 || ch["open"] != 0.0 {
			t.Fatal(ch)
		}
		// Both sides change the same line.
		c.want(200, "POST", at+"/send", obj{"text": "write: a.txt " + access})
		c.until(at, "idle")
		os.WriteFile(filepath.Join(dir, "a.txt"), []byte("mine for "+access+"\n"), 0o644)
		git(t, dir, "commit", "-qam", "mine")
		c.want(200, "POST", at+"/commit", obj{"text": "Theirs"})
		if code, out := c.call("POST", at+"/merge", obj{}); code == 200 || !strings.Contains(out["error"].(string), "both sides") {
			t.Fatal(code, out)
		}
		if s := git(t, dir, "status", "--porcelain"); s != "" {
			t.Fatal("the merge was left half done:", s)
		}
		c.want(200, "DELETE", at, nil)
		c.want(404, "GET", at, nil)
	}
	if left, _ := os.ReadDir(filepath.Join(c.host.Root, "opt/agents/work")); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestAgentAsks(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	at := c.agent(obj{"access": "ask", "server": true, "text": "run: echo one\nrun: echo two\nrun: echo three"})
	items := c.until(at, "waiting")
	if items[1]["state"] != "ask" || items[1]["text"] != "echo one" {
		t.Fatal(items)
	}
	c.want(200, "POST", at+"/answer", obj{"item": 2, "allow": false})
	for items = c.until(at, "waiting"); len(items) < 3 || items[2]["state"] != "ask"; items = c.until(at, "waiting") {
	}
	c.want(422, "POST", at+"/answer", obj{"item": 2, "allow": true})
	c.want(200, "POST", at+"/answer", obj{"item": 3, "allow": true, "always": true})
	items = c.until(at, "idle")
	if items[1]["state"] != "refused" || items[2]["output"] != "two\n" || items[3]["output"] != "three\n" {
		t.Fatal(items)
	}
	at = c.agent(obj{"access": "full", "server": true, "text": "ask: Which colour?"})
	if items = c.until(at, "waiting"); items[1]["asked"] == nil {
		t.Fatal(items)
	}
	c.want(200, "POST", at+"/answer", obj{"item": 2, "allow": true, "answers": obj{"Which colour?": "Green"}})
	if items = c.until(at, "idle"); !strings.Contains(items[2]["text"].(string), `"Green"`) {
		t.Fatal(items)
	}
}

func TestAgentStopsAndGoesOn(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	at := c.agent(obj{"access": "sandbox", "text": "say: Start\nwait: 60000"})
	for len(c.until(at, "working")) < 2 {
	}
	c.want(200, "POST", at+"/send", obj{"text": "say: Later"})
	c.want(422, "POST", at+"/commit", obj{"text": "x"})
	began := time.Now()
	c.want(200, "POST", at+"/stop", obj{})
	if time.Since(began) > 10*time.Second {
		t.Fatal("stopping took too long")
	}
	c.until(at, "stopped")
	c.want(200, "POST", at+"/send", obj{"text": "fail: No more credit"})
	items := c.until(at, "failed")
	if last := items[len(items)-1]; last["kind"] != "error" || last["text"] != "No more credit" {
		t.Fatal(items)
	}
	// Everything is still there after a restart of the service.
	if err := c.srv.Agents.Start(t.Context()); err != nil {
		t.Fatal(err)
	}
	if again := c.until(at, "failed"); len(again) != len(items) || again[1]["text"] != "Start" {
		t.Fatal(again)
	}
}

func TestAgentRights(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := c.project()
	plain := filepath.Join(c.host.Root, "home/user/plain")
	os.Mkdir(plain, 0o755)
	in := obj{"agent": "claude", "access": "sandbox", "text": "say: hi", "folder": plain}
	mine := c.agent(obj{"access": "full", "text": "say: hi", "folder": plain})
	id := c.add("Lim", "user", obj{"folders": []obj{{"path": plain, "write": true}}})
	lim := c.as("Lim", "pw")
	lim.want(403, "GET", "/api/agents", nil)
	lim.want(403, "POST", "/api/agents/threads", in)
	c.want(200, "PUT", "/api/users/"+id, obj{"name": "Lim", "role": "user", "agents": true, "folders": []obj{{"path": plain, "write": true}}})
	lim.want(200, "POST", "/api/agents/threads", in)
	lim.want(404, "GET", mine, nil)
	in["folder"] = dir
	lim.want(403, "POST", "/api/agents/threads", in)
	in["folder"], in["access"] = plain, "full"
	lim.want(403, "POST", "/api/agents/threads", in)
	lim.want(403, "POST", "/api/agents/setup/claude", obj{})
	lim.want(403, "POST", mine+"/push", obj{})

	// Only admins can send an agent to another address, as it could be one in their network.
	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/models" {
			w.WriteHeader(404)
			return
		}
		io.WriteString(w, `{"data":[{"id":"small:7b"}]}`)
	}))
	defer models.Close()
	ask := "/api/agents/models?address=" + models.URL
	local := obj{"agent": "local", "model": "small:7b", "access": "sandbox", "text": "say: hi", "folder": plain, "modelServer": models.URL + "/v1/"}
	lim.want(403, "GET", ask, nil)
	lim.want(403, "POST", "/api/agents/threads", local)
	c.want(200, "GET", ask, nil)
	for _, bad := range []string{"", "ftp://a", models.URL + "/other"} {
		if code, out := c.call("GET", "/api/agents/models?address="+bad, nil); code == 200 {
			t.Error("models at", bad, out)
		}
	}
	at := c.agent(local)
	server := func() any { _, o := c.call("GET", at, nil); return o["modelServer"] }
	if server() != models.URL {
		t.Error("the thread uses", server())
	}
	if code, _ := c.call("PUT", at, obj{"modelServer": "nonsense"}); code == 200 || server() != models.URL {
		t.Error("a wrong address was taken")
	}
	if c.want(200, "PUT", at, obj{"modelServer": ""}); server() != nil {
		t.Error("the address stays:", server())
	}

	// Folders that would let an agent out.
	in["access"] = "sandbox"
	link := filepath.Join(c.host.Root, "home/user/link")
	os.Symlink("/etc", link)
	os.MkdirAll(filepath.Join(c.host.Root, "home/user/.ssh"), 0o700)
	for _, f := range []string{"/", "/etc", "/var", "/usr/local", link, filepath.Join(c.host.Root, "home/user"), filepath.Join(c.host.Root, "home/user/.ssh"), c.host.Root, filepath.Join(c.host.Root, "opt/stacks")} {
		in["folder"] = f
		if code, out := c.call("POST", "/api/agents/threads", in); code == 200 {
			t.Error("a sandbox can have", f, out)
		}
	}
	// Taking the right away counts at once.
	_, o := lim.call("GET", "/api/agents", nil)
	at = "/api/agents/threads/" + o["threads"].([]any)[0].(obj)["id"].(string)
	c.want(200, "PUT", "/api/users/"+id, obj{"name": "Lim", "role": "user", "agents": true, "folders": []obj{}})
	lim.want(403, "POST", at+"/send", obj{"text": "say: more"})
	// Nor does an admin who isn't one any more keep the server.
	c.want(200, "PUT", "/api/users/"+id, obj{"name": "Lim", "role": "admin"})
	was := lim.agent(obj{"access": "full", "text": "say: hi"})
	c.want(200, "PUT", "/api/users/"+id, obj{"name": "Lim", "role": "user", "agents": true, "folders": []obj{}})
	lim.want(403, "POST", was+"/send", obj{"text": "say: more"})
	lim.want(403, "PUT", was, obj{"access": "ask"})
	c.want(200, "DELETE", "/api/users/"+id, nil)
}

func TestSharedThreads(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := c.project()
	plain := filepath.Join(c.host.Root, "home/user/plain")
	os.Mkdir(plain, 0o755)
	ada := c.add("ada", "admin", nil)
	lim := c.add("lim", "user", obj{"agents": true, "folders": []obj{{"path": plain, "write": true}}})
	out := c.add("out", "user", nil) // may not use agents
	a, l, o := c.as("ada", "pw"), c.as("lim", "pw"), c.as("out", "pw")
	threads := func(who *client) []any {
		_, got := who.call("GET", "/api/agents", nil)
		x, _ := got["threads"].([]any)
		return x
	}
	at := c.agent(obj{"access": "full", "text": "say: hi", "folder": dir})
	c.until(at, "idle")
	if len(threads(a)) != 0 {
		t.Fatal("seen without being shared")
	}
	a.want(404, "GET", at, nil)
	a.want(404, "PUT", at+"/shared", obj{"people": []obj{{"user": ada, "part": true}}})
	if code, _ := c.call("PUT", at+"/shared", obj{"people": []obj{{"user": out}}}); code == 200 {
		t.Fatal("shared with somebody who can't use agents")
	}
	o.want(403, "GET", "/api/agents", nil)

	// Looking
	c.want(200, "PUT", at+"/shared", obj{"people": []obj{{"user": ada}, {"user": lim, "part": true}}})
	_, th := a.call("GET", at, nil)
	if th["mine"] == true || th["part"] == true || th["owner"] != "Olive" || th["shared"] != nil || len(threads(a)) != 1 {
		t.Fatal(th)
	}
	a.want(200, "GET", at+"/changes", nil)
	for _, r := range [][2]string{{"POST", "/send"}, {"POST", "/stop"}, {"PUT", ""}, {"DELETE", ""}, {"POST", "/push"}, {"POST", "/merge"}} {
		if code, got := a.call(r[0], at+r[1], obj{"text": "say: no"}); code == 200 {
			t.Error(r, got)
		}
	}
	// A limited user gets no say over an agent that works on the whole server, whatever was chosen.
	if _, th = l.call("GET", at, nil); th["part"] == true {
		t.Fatal(th)
	}
	if code, _ := l.call("POST", at+"/send", obj{"text": "say: no"}); code == 200 {
		t.Fatal("a limited user works on the server")
	}

	// Taking part
	c.want(200, "PUT", at+"/shared", obj{"people": []obj{{"user": ada, "part": true}}})
	l.want(404, "GET", at, nil)
	a.want(200, "POST", at+"/send", obj{"text": "say: from ada"})
	items := a.until(at, "idle")
	by := ""
	for _, i := range items {
		if i["by"] != nil {
			by = i["by"].(string)
			if i["text"] != "say: from ada" {
				t.Fatal(i)
			}
		}
	}
	if by != "ada" {
		t.Fatal(items)
	}
	a.want(404, "DELETE", at, nil)
	// Leaving it
	a.want(200, "DELETE", at+"/shared", nil)
	a.want(404, "GET", at, nil)
	c.want(200, "GET", at, nil)

	// In a folder that a limited user may change, with the sandbox, they can take part.
	sand := c.agent(obj{"access": "sandbox", "text": "say: hi", "folder": plain})
	c.until(sand, "idle")
	c.want(200, "PUT", sand+"/shared", obj{"people": []obj{{"user": lim, "part": true}}})
	l.want(200, "POST", sand+"/send", obj{"text": "say: me"})
	c.until(sand, "idle")
	// A deleted user leaves no trace, also not for a new one.
	c.want(200, "DELETE", "/api/users/"+lim, nil)
	if _, th = c.call("GET", sand, nil); th["shared"] != nil && len(th["shared"].([]any)) != 0 {
		t.Fatal(th)
	}
}
