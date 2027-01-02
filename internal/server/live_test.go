package server_test

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// tab is a desktop in a browser.
type tab struct {
	*client
	ws   *websocket.Conn
	got  chan obj
	seen []obj
	me   obj // the first message
}

func (c *client) dial(path string, q url.Values) *websocket.Conn {
	c.t.Helper()
	_, out := c.call("POST", "/api/ticket", obj{})
	q.Set("ticket", out["ticket"].(string))
	ws, r, err := websocket.Dial(c.t.Context(), c.url+path+"?"+q.Encode(), nil)
	if err != nil {
		c.t.Fatal(err, r)
	}
	ws.SetReadLimit(32 << 20)
	return ws
}

func (c *client) tab(machine, name string, more ...string) *tab {
	c.t.Helper()
	q := url.Values{"machine": {machine}, "tab": {name}, "name": {"Test"}}
	if len(more) > 0 {
		q.Set("again", "1")
	}
	x := &tab{client: c, ws: c.dial("/api/live", q), got: make(chan obj, 1000)}
	go func() {
		defer close(x.got)
		for {
			_, raw, err := x.ws.Read(context.Background())
			if err != nil {
				return
			}
			var m obj
			json.Unmarshal(raw, &m)
			x.got <- m
		}
	}()
	c.t.Cleanup(func() { x.ws.CloseNow() })
	x.me = x.next(func(m obj) bool { return m["t"] == "hello" || m["t"] == "taken" })
	return x
}

// next waits for a message. Those before it are skipped.
func (x *tab) next(ok func(obj) bool) obj {
	x.t.Helper()
	late := time.After(6 * time.Second)
	for {
		select {
		case m, open := <-x.got:
			if !open {
				x.t.Fatal("the connection is closed; before that came", x.seen)
			}
			x.seen = append(x.seen, m)
			if ok(m) {
				return m
			}
		case <-late:
			x.t.Fatal("never came; there was", x.seen)
		}
	}
}
func (x *tab) hear(t string) obj {
	x.t.Helper()
	return x.next(func(m obj) bool { return m["t"] == t })
}
func (x *tab) doc(op string) obj {
	x.t.Helper()
	return x.next(func(m obj) bool { return m["t"] == "doc" && m["op"] == op })
}

// quiet fails if something of a kind comes.
func (x *tab) quiet(t string) {
	x.t.Helper()
	for late := time.After(300 * time.Millisecond); ; {
		select {
		case m, open := <-x.got:
			if open && m["t"] == t {
				x.t.Fatal(m)
			}
			if !open {
				return
			}
		case <-late:
			return
		}
	}
}
func (x *tab) closed() {
	x.t.Helper()
	for late := time.After(6 * time.Second); ; {
		select {
		case _, open := <-x.got:
			if !open {
				return
			}
		case <-late:
			x.t.Fatal("still open")
		}
	}
}
func (x *tab) say(m obj) {
	x.t.Helper()
	raw, _ := json.Marshal(m)
	if err := x.ws.Write(x.t.Context(), websocket.MessageText, raw); err != nil {
		x.t.Fatal(err)
	}
}
func (x *tab) keep(rev int, state string, shells ...string) {
	x.t.Helper()
	x.say(obj{"t": "desk", "rev": rev, "state": obj{"w": state}, "shells": shells, "docs": []string{}})
}
func (x *tab) state() any {
	s, _ := x.me["state"].(map[string]any)
	return s["w"]
}

// soon waits for something that happens on the server.
func soon(t *testing.T, what string, ok func() bool) {
	t.Helper()
	for range 300 {
		if ok() {
			return
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatal("never: " + what)
}

func (c *client) sessions() []any {
	c.t.Helper()
	req, _ := http.NewRequest("GET", c.url+"/api/sessions", nil)
	req.Header.Set("Authorization", "Bearer "+c.token)
	r, err := http.DefaultClient.Do(req)
	if err != nil {
		c.t.Fatal(err)
	}
	defer r.Body.Close()
	var out []any
	if r.StatusCode != 200 || json.NewDecoder(r.Body).Decode(&out) != nil {
		c.t.Fatal(r.Status)
	}
	return out
}

func TestSessionsComeBack(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	a := c.tab("m1", "t1")
	if a.me["state"] != nil || a.me["keep"] != true {
		t.Fatal(a.me)
	}
	a.keep(1, "one")
	a.ws.Close(websocket.StatusNormalClosure, "")
	soon(t, "left", func() bool { return c.sessions()[0].(obj)["here"] == false })
	b := c.tab("m1", "t2")
	if b.state() != "one" || b.me["session"] != a.me["session"] || b.me["rev"] != 1.0 {
		t.Fatal(b.me)
	}
	// Another tab of the same browser takes over, with what the first one has just done.
	done := make(chan *tab)
	go func() { done <- c.tab("m1", "t3") }()
	b.hear("taken")
	b.keep(2, "two")
	b.say(obj{"t": "bye"})
	d := <-done
	if d.state() != "two" {
		t.Fatal(d.me)
	}
	b.closed()
	// The one before doesn't come back by itself, and one that hangs is not waited for for long.
	if x := c.tab("m1", "t2", "again"); x.me["t"] != "taken" {
		t.Fatal(x.me)
	}
	start := time.Now()
	e := c.tab("m1", "t4")
	if time.Since(start) > 4*time.Second || e.state() != "two" {
		t.Fatal("waited", time.Since(start), e.me)
	}
	// The same tab after a lost connection.
	f := c.tab("m1", "t4", "again")
	if f.me["t"] != "hello" {
		t.Fatal(f.me)
	}
	e.closed()
	// Another browser, and another user in the same one, have sessions of their own.
	if g := c.tab("m2", "t5"); g.me["state"] != nil {
		t.Fatal(g.me)
	}
	c.add("bob", "user", obj{})
	bob := c.as("bob", "pw")
	h := bob.tab("m1", "t6")
	if h.me["state"] != nil || len(bob.sessions()) != 1 || len(c.sessions()) != 3 {
		t.Fatal(h.me, c.sessions())
	}
	f.quiet("taken")
	// Nothing of a session without windows is kept.
	h.say(obj{"t": "desk", "rev": 1, "state": obj{}, "empty": true})
	h.say(obj{"t": "bye"})
	soon(t, "forgotten", func() bool { return len(bob.sessions()) == 0 })
	// After a restart they are there.
	c.srv.Flush()
	if n, _ := filepath.Glob(filepath.Join(c.host.Root, "sessions/*.json")); len(n) != 2 {
		t.Fatal(n)
	}
}

func TestSessionsEnd(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.add("ada", "admin", obj{})
	c.add("bob", "user", obj{})
	ada, bob := c.as("ada", "pw"), c.as("bob", "pw")
	a, b, o := ada.tab("a", "1"), bob.tab("b", "1"), c.tab("o", "1")
	id := func(x *tab) string { return "/api/sessions/" + x.me["session"].(string) }
	bob.want(404, "DELETE", id(a), nil)
	ada.want(403, "DELETE", id(o), nil)
	c.want(400, "DELETE", id(o), nil)
	ada.want(200, "DELETE", id(b), nil)
	b.hear("out")
	b.closed()
	bob.want(401, "GET", "/api/settings", nil)
	c.want(404, "DELETE", id(b), nil)
	// Logging off ends the session of that browser only.
	two := c.as("ada", "pw")
	w := two.tab("a2", "1")
	w.keep(1, "x")
	two.want(200, "POST", "/api/logout", obj{})
	w.closed()
	if x := ada.tab("a2", "2"); x.state() != nil {
		t.Fatal("still there")
	}
	// A new password logs out the others, but not this one.
	three := c.as("ada", "pw")
	y := three.tab("a3", "1")
	_, out := ada.call("POST", "/api/password", obj{"old": "pw", "password": "new"})
	ada.token = out["token"].(string)
	c.srv.Sweep(time.Now())
	y.hear("out")
	a.quiet("out")
	// Deleted users lose theirs.
	carl := c.add("carl", "user", obj{})
	z := c.as("carl", "pw").tab("z", "1")
	z.keep(1, "z")
	c.want(200, "DELETE", "/api/users/"+carl, nil)
	c.srv.Sweep(time.Now())
	z.hear("out")
	for _, s := range c.sessions() {
		if s.(obj)["name"] == "carl" {
			t.Fatal(s)
		}
	}
	// Those that nobody came back to go after a month, or when it is turned off.
	a.ws.Close(websocket.StatusNormalClosure, "")
	soon(t, "away", func() bool {
		n := 0
		for _, s := range c.sessions() {
			if s.(obj)["here"] == true {
				n++
			}
		}
		return n <= 2
	})
	before := len(c.sessions())
	c.srv.Sweep(time.Now().Add(29 * 24 * time.Hour))
	c.store.Update(func(x *store.Config) error { // logins run out as well, which isn't the question here
		for k, l := range x.Logins {
			l.Expires = time.Now().Add(1000 * time.Hour * 24)
			x.Logins[k] = l
		}
		return nil
	})
	if before == 0 {
		t.Fatal("nothing to end")
	}
	c.srv.Sweep(time.Now().Add(31 * 24 * time.Hour))
	for _, s := range c.sessions() {
		if s.(obj)["here"] == false {
			t.Fatal(s)
		}
	}
}

// Without the setting, each tab is on its own and everything ends with it, as before.
func TestSessionsOff(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.store.Update(func(x *store.Config) error { x.Settings.EndSessions = true; return nil })
	a := c.tab("m", "1")
	b := c.tab("m", "2")
	a.quiet("taken")
	if a.me["keep"] != false || a.me["session"] == b.me["session"] {
		t.Fatal(a.me, b.me)
	}
	sh := c.shell(b, "s", "")
	sh.Write(t.Context(), websocket.MessageBinary, []byte("echo $((40+2))\n"))
	if out := read(t, sh, "42"); out == "" {
		t.Fatal("no shell")
	}
	sh.Close(websocket.StatusNormalClosure, "")
	soon(t, "ended", func() bool {
		for _, s := range c.sessions() {
			if s.(obj)["shells"] != 0.0 {
				return false
			}
		}
		return true
	})
	b.keep(1, "x")
	b.ws.Close(websocket.StatusNormalClosure, "")
	soon(t, "left", func() bool { s := c.sessions(); return s[len(s)-1].(obj)["here"] == false })
	c.srv.Sweep(time.Now().Add(2 * time.Minute))
	if len(c.sessions()) != 1 {
		t.Fatal(c.sessions())
	}
}

// --- terminals

func (c *client) shell(x *tab, name, again string) *websocket.Conn {
	return c.dial("/api/terminal", url.Values{"kind": {"host"}, "session": {x.me["session"].(string)}, "shell": {name}, "again": {again}, "cols": {"80"}, "rows": {"24"}})
}

// read collects what a terminal prints until want was there.
func read(t *testing.T, ws *websocket.Conn, want string) string {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 6*time.Second)
	defer stop()
	out := ""
	for !strings.Contains(out, want) {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("no %q, only %q: %v", want, out, err)
		}
		out += string(raw)
	}
	return out
}

func TestTerminalsGoOn(t *testing.T) {
	t.Setenv("HISTFILE", "/dev/null")
	c := setup(t).login()
	a := c.tab("m", "1")
	sh := c.shell(a, "s1", "")
	sh.Write(t.Context(), websocket.MessageBinary, []byte("A=kept; echo ready$((1+1))\n"))
	read(t, sh, "ready2")
	sh.CloseNow()
	a.keep(1, "w", "s1")
	a.ws.Close(websocket.StatusNormalClosure, "")
	b := c.tab("m", "2")
	sh = c.shell(b, "s1", "1")
	if out := read(t, sh, `"live":true`); !strings.Contains(out, "ready2") || !strings.Contains(out, `"cols":80`) || strings.Contains(out, "anew") {
		t.Fatal(out)
	}
	sh.Write(t.Context(), websocket.MessageBinary, []byte("echo is-$A\n"))
	read(t, sh, "is-kept")
	// What runs in it is listed.
	if runtime.GOOS == "linux" {
		sh.Write(t.Context(), websocket.MessageBinary, []byte("sleep 300\n"))
		soon(t, "busy", func() bool {
			r := c.sessions()[0].(obj)["running"].([]any)
			return len(r) == 1 && r[0] == "sleep"
		})
		_, out := c.call("GET", "/api/affected", nil)
		if r := out["running"].([]any); len(r) != 1 || r[0].(obj)["mine"] != true {
			t.Fatal(out)
		}
	}
	// A closed window stops it.
	c.want(200, "DELETE", "/api/sessions/"+b.me["session"].(string)+"/terminals/s1", nil)
	read2 := func() string {
		ctx, stop := context.WithTimeout(t.Context(), 6*time.Second)
		defer stop()
		for {
			if _, _, err := sh.Read(ctx); err != nil {
				return err.Error()
			}
		}
	}
	if why := read2(); !strings.Contains(why, "ended") {
		t.Fatal(why)
	}
	// The window is there but its program isn't, as after an update.
	sh = c.shell(b, "s1", "1")
	read(t, sh, `"anew":true`)
	// Nobody else gets at it, and it goes with the rights of its user.
	c.add("ada", "admin", obj{})
	ada := c.as("ada", "pw")
	x := ada.shell(b, "s1", "1") // that is a new one of her own, which isn't kept
	x.Write(t.Context(), websocket.MessageBinary, []byte("echo v-$A-v\n"))
	read(t, x, "v--v")
	y := ada.tab("ada", "1")
	z := ada.shell(y, "s", "")
	z.Write(t.Context(), websocket.MessageBinary, []byte("echo hi$((1+1))\n"))
	read(t, z, "hi2")
	c.store.Update(func(x *store.Config) error { x.UserNamed("ada").Role = store.Limited; return nil })
	c.srv.Sweep(time.Now())
	soon(t, "taken away", func() bool {
		for _, s := range c.sessions() {
			if s.(obj)["userName"] == "ada" && s.(obj)["shells"] != 0.0 {
				return false
			}
		}
		return true
	})
}

// --- folders and texts

func TestFoldersLive(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := filepath.Join(c.host.Root, "srv/media/shared")
	secret := filepath.Join(c.host.Root, "srv/media/secret")
	os.MkdirAll(dir, 0o755)
	os.MkdirAll(secret, 0o755)
	c.add("bob", "user", obj{"folders": []obj{{"path": dir, "write": false}}})
	a, b := c.tab("a", "1"), c.as("bob", "pw").tab("b", "1")
	a.say(obj{"t": "dirs", "dirs": []string{dir}})
	b.say(obj{"t": "dirs", "dirs": []string{dir, secret}})
	time.Sleep(50 * time.Millisecond)
	os.WriteFile(filepath.Join(dir, "x"), nil, 0o644)
	if a.hear("dir")["path"] != dir || b.hear("dir")["path"] != dir {
		t.Fatal("not told")
	}
	os.WriteFile(filepath.Join(secret, "x"), nil, 0o644)
	b.quiet("dir")
	a.say(obj{"t": "dirs", "dirs": []string{}})
	time.Sleep(50 * time.Millisecond)
	os.WriteFile(filepath.Join(dir, "y"), nil, 0o644)
	b.hear("dir")
	a.quiet("dir")
}

func TestTextsTogether(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	dir := filepath.Join(c.host.Root, "srv/media/shared")
	os.MkdirAll(dir, 0o755)
	path := filepath.Join(dir, "a.txt")
	os.WriteFile(path, []byte("one"), 0o644)
	other := filepath.Join(c.host.Root, "srv/media/b.txt")
	os.WriteFile(other, []byte("secret"), 0o644)
	id := c.add("bob", "user", obj{"folders": []obj{{"path": dir, "write": true}}})
	bob := c.as("bob", "pw")
	a, b := c.tab("a", "1"), bob.tab("b", "1")
	a.say(obj{"t": "doc", "op": "open", "ref": "w1", "path": path})
	at := a.doc("open")["id"].(string)
	b.say(obj{"t": "doc", "op": "open", "ref": "w1", "path": other})
	if b.doc("failed")["error"] == "" {
		t.Fatal("no reason")
	}
	b.say(obj{"t": "doc", "op": "open", "ref": "w1", "path": path})
	b.doc("open")
	if p := a.doc("people")["people"].([]any); len(p) != 2 {
		t.Fatal(p)
	}
	b.say(obj{"t": "doc", "op": "push", "ref": "w1", "id": at, "version": 0, "changes": []any{[]any{3, []any{0, "!"}}}, "from": 4, "cursor": 4})
	if m := a.doc("more"); m["by"] != b.me["page"].(string)+".w1" || m["cursor"] != 4.0 {
		t.Fatal(m)
	}
	// Renaming it with the desktop goes along.
	c.want(200, "POST", "/api/files/rename", obj{"path": path, "name": "b.txt"})
	if m := b.next(func(m obj) bool { return m["op"] == "state" && m["path"] != path }); m["path"] != filepath.Join(dir, "b.txt") || m["dirty"] != true {
		t.Fatal(m)
	}
	// The browser closes, and another user finds the text; its session is the one that would lose it.
	b.ws.Close(websocket.StatusNormalClosure, "")
	a.next(func(m obj) bool {
		if m["op"] != "people" {
			return false
		}
		for _, p := range m["people"].([]any) {
			if p.(obj)["away"] == true {
				return true
			}
		}
		return false
	})
	b = bob.tab("b", "2")
	b.say(obj{"t": "doc", "op": "open", "ref": "w9", "id": at, "path": path})
	if m := b.doc("open"); m["lines"].([]any)[0] != "one!" {
		t.Fatal(m)
	}
	// Rights that are taken away count at once.
	c.want(200, "PUT", "/api/users/"+id, obj{"name": "bob", "role": "user", "folders": []obj{}})
	b.say(obj{"t": "doc", "op": "push", "ref": "w9", "id": at, "version": 1, "changes": []any{[]any{4, []any{0, "x"}}}})
	b.doc("failed")
	c.srv.Sweep(time.Now())
	b.doc("closed")
	a.say(obj{"t": "doc", "op": "save", "ref": "w1", "id": at})
	a.doc("saved")
	if raw, _ := os.ReadFile(filepath.Join(dir, "b.txt")); string(raw) != "one!" {
		t.Fatalf("%q", raw)
	}
}

// --- before everybody is cut off

func TestOthersAgree(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.add("ada", "admin", obj{})
	c.add("eve", "admin", obj{})
	c.add("bob", "user", obj{})
	ada, eve, bob := c.as("ada", "pw"), c.as("eve", "pw"), c.as("bob", "pw")
	reboot := func(who *client, more obj) int {
		in := obj{"action": "reboot"}
		for k, v := range more {
			in[k] = v
		}
		code, _ := who.call("POST", "/api/power", in)
		return code
	}
	bob.want(403, "GET", "/api/affected", nil)
	b, a := bob.tab("b", "1"), ada.tab("a", "1")
	_, out := ada.call("GET", "/api/affected", nil)
	if len(out["people"].([]any)) != 1 || len(out["ask"].([]any)) != 0 {
		t.Fatal(out)
	}
	if reboot(ada, nil) != 200 { // limited users are only told
		t.Fatal("blocked by a limited user")
	}
	o, e := c.tab("o", "1"), eve.tab("e", "1")
	if reboot(ada, nil) != 409 || reboot(ada, obj{"force": true}) != 409 || reboot(c, nil) != 409 || reboot(c, obj{"force": true}) != 200 {
		t.Fatal("the wrong ones decide")
	}
	a.say(obj{"t": "ask", "what": "reboot"})
	if w := a.hear("asking"); len(w["waiting"].([]any)) != 2 || w["ok"] == true {
		t.Fatal(w)
	}
	b.quiet("asked")
	q := o.hear("asked")
	if q["by"] != "ada" || q["what"] != "reboot" {
		t.Fatal(q)
	}
	o.say(obj{"t": "answer", "id": q["id"], "ok": true})
	if w := a.hear("asking"); len(w["waiting"].([]any)) != 1 {
		t.Fatal(w)
	}
	if o.hear("asked")["what"] != "" {
		t.Fatal("still asks")
	}
	b.say(obj{"t": "answer", "id": q["id"], "ok": true}) // has no say
	// The last one leaves instead of answering, which is fine as well.
	e.ws.Close(websocket.StatusNormalClosure, "")
	w := a.next(func(m obj) bool { return m["t"] == "asking" && m["ok"] == true })
	if reboot(ada, obj{"consent": "other"}) != 409 || reboot(ada, obj{"consent": w["id"]}) != 200 {
		t.Fatal("agreed for nothing")
	}
	if code, _ := ada.call("POST", "/api/power", obj{"action": "poweroff", "consent": w["id"]}); code != 409 {
		t.Fatal("agreed to something else", code)
	}
	// One who comes later has a say too.
	e = eve.tab("e", "2")
	if reboot(ada, obj{"consent": w["id"]}) != 409 {
		t.Fatal("nobody asked eve")
	}
	a.say(obj{"t": "ask", "what": "update"})
	q = e.next(func(m obj) bool { return m["t"] == "asked" && m["what"] == "update" })
	e.say(obj{"t": "answer", "id": q["id"], "ok": false})
	if w := a.next(func(m obj) bool { return m["t"] == "asking" && m["refused"] != "" }); w["refused"] != "eve" || w["ok"] == true {
		t.Fatal(w)
	}
	// Taking the question back closes it for the others.
	a.say(obj{"t": "ask", "what": "update"})
	o.next(func(m obj) bool { return m["t"] == "asked" && m["what"] == "update" && m["id"] != q["id"] })
	a.say(obj{"t": "ask", "what": ""})
	o.next(func(m obj) bool { return m["t"] == "asked" && m["what"] == "" })
}
