package server_test

import (
	"bytes"
	"encoding/json"
	"image"
	"image/png"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

const general = "/api/messages/channels/general"

func (c *client) said(at string) []map[string]any {
	c.t.Helper()
	_, page := c.call("GET", at, nil)
	out := []map[string]any{}
	list, _ := page["messages"].([]any)
	for _, m := range list {
		out = append(out, m.(map[string]any))
	}
	return out
}

// hears waits for the last message to be as it should.
func (c *client) hears(at string, ok func(m map[string]any) bool) map[string]any {
	c.t.Helper()
	for range 100 {
		if l := c.said(at); len(l) > 0 && ok(l[len(l)-1]) {
			return l[len(l)-1]
		}
		time.Sleep(50 * time.Millisecond)
	}
	raw, _ := json.Marshal(c.said(at))
	c.t.Fatal("it never came: ", string(raw))
	return nil
}

func TestMessages(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.add("Kid", store.Limited, nil)
	c.add("Kid Two", store.Limited, nil)
	kid, two := c.as("Kid", "pw"), c.as("Kid Two", "pw")
	news := func(w *client) map[string]any {
		_, v := w.call("GET", "/api/messages", nil)
		return v["channels"].([]any)[0].(map[string]any)
	}
	news(c)
	_, before := c.call("GET", "/api/messages", nil)
	_, m := kid.call("POST", general, obj{"text": "Hello @kid two, see `@Olive` and a@olive"})
	if names := m["mentions"].([]any); len(names) != 1 || names[0].(obj)["name"] != "Kid Two" {
		t.Error(m)
	}
	if n := news(c); n["unread"] != 1.0 || n["news"] != 1.0 {
		t.Error(n)
	}
	_, prefs := c.call("GET", "/api/settings", nil)
	prefs["messagesForMe"], prefs["nameColour"] = true, "#ff0000"
	c.want(200, "PUT", "/api/settings", prefs)
	if n := news(c); n["unread"] != 1.0 || n["news"] != 0.0 {
		t.Error("it isn't for me:", n)
	}
	prefs["nameColour"] = "red;"
	if code, _ := c.call("PUT", "/api/settings", prefs); code == 200 {
		t.Error("a strange colour")
	}
	if _, now := c.call("GET", "/api/messages", nil); now["people"] == before["people"] || now["rev"] == before["rev"] {
		t.Error("nobody hears of the new colour")
	}
	var pic bytes.Buffer
	png.Encode(&pic, image.NewRGBA(image.Rect(0, 0, 500, 10)))
	_, m = c.call("POST", general, obj{"picture": pic.Bytes(), "thread": 1})
	if _, got := two.call("GET", "/api/messages/pictures/"+m["image"].(string), nil); !strings.HasPrefix(got["data"].(string), "data:image/jpeg;base64,") {
		t.Error(got)
	}
	if code, _ := two.call("GET", "/api/messages/pictures/..%2f..%2fconfig.json", nil); code != 404 {
		t.Error("files outside can be read", code)
	}
	two.want(200, "POST", general+"/1/pin", nil)
	if _, p := two.call("GET", general, nil); len(p["pinned"].([]any)) != 1 || len(p["threads"].([]any)) != 1 {
		t.Error(p)
	}
	two.want(422, "DELETE", general+"/1", nil)
	kid.want(200, "DELETE", general+"/1", nil)
	kid.want(200, "POST", "/api/messages/channels", obj{"name": "Films and TV"})
	two.want(422, "DELETE", "/api/messages/channels/films-and-tv", nil)
	c.want(200, "DELETE", "/api/messages/channels/films-and-tv", nil)
	if code, _ := (&client{t: t, url: c.url}).call("GET", "/api/messages", nil); code != 401 {
		t.Error("anybody can read", code)
	}
	if _, p := kid.call("GET", "/api/messages/people", nil); len(p["people"].([]any)) != 3 || len(p["agents"].([]any)) != 0 {
		t.Error(p)
	}
}

func TestAgentsInMessages(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	c.add("Kid", store.Limited, nil)
	kid := c.as("Kid", "pw")
	kid.want(200, "POST", general, obj{"text": "@claude say: hi"})
	time.Sleep(100 * time.Millisecond)
	if l := c.said(general); len(l) != 1 || l[0]["mentions"] != nil {
		t.Fatal("somebody without agents can call one", l)
	}
	c.call("POST", general, obj{"text": "Look, @claude: say: just a word"})
	m := c.hears(general, func(m map[string]any) bool { return m["text"] == "just a word" })
	if a := m["agent"].(obj); a["kind"] != "claude" || a["model"] != "" {
		t.Error(m)
	}
	// It has to ask, and only the one who called it can say yes.
	c.call("POST", general, obj{"text": "@opus run: echo one\nsay: done one"})
	ask := func(m map[string]any) bool { a, ok := m["asked"].(map[string]any); return ok && a["state"] == "ask" }
	m = c.hears(general, ask)
	n := strconv.Itoa(int(m["n"].(float64)))
	if a := m["asked"].(obj); a["tool"] != "command" || a["text"] != "echo one" || m["agent"].(obj)["model"] != "opus" {
		t.Error(m)
	}
	kid.want(400, "POST", general+"/"+n+"/allow", nil)
	kid.call("POST", general, obj{"text": "yes"})
	if m := c.said(general); m[len(m)-2]["asked"].(obj)["state"] != "ask" {
		t.Error("somebody else said yes")
	}
	c.call("POST", general, obj{"text": "Yes!"})
	c.hears(general, func(m map[string]any) bool { return m["text"] == "done one" })
	c.call("POST", general, obj{"text": "@opus run: echo two\nsay: done two"})
	c.hears(general, ask)
	c.call("POST", general, obj{"text": "no."})
	c.hears(general, func(m map[string]any) bool { return m["text"] == "done two" })
	states := ""
	for _, m := range c.said(general) {
		if a, ok := m["asked"].(obj); ok {
			states += a["state"].(string) + " "
		}
	}
	if states != "allowed refused " {
		t.Error(states)
	}
	// A question that is deleted is a no.
	c.call("POST", general, obj{"text": "@opus run: echo three\nsay: done three"})
	m = c.hears(general, ask)
	c.want(200, "DELETE", general+"/"+strconv.Itoa(int(m["n"].(float64))), nil)
	c.hears(general, func(m map[string]any) bool { return m["text"] == "done three" })
	// In a thread, with something longer for Agents.
	c.call("POST", general, obj{"thread": 1, "text": `@sonnet say: Here you are. <agents-thread title="A plan">First this. Then that.</agents-thread>`})
	m = c.hears(general+"?thread=1", func(m map[string]any) bool { return m["opened"] != nil })
	if m["text"] != "Here you are." {
		t.Error(m)
	}
	_, o := c.call("GET", "/api/agents", nil)
	if l := o["threads"].([]any); len(l) != 1 || l[0].(obj)["title"] != "A plan" {
		t.Fatal("only what was asked for is in Agents:", l)
	}
	_, x := c.call("GET", "/api/agents/threads/"+m["opened"].(string), nil)
	if l := x["items"].([]any); len(l) != 1 || l[0].(obj)["text"] != "First this. Then that." {
		t.Error(x)
	}
	c.call("POST", general, obj{"text": "@claude fail: broken"})
	c.hears(general, func(m map[string]any) bool {
		return m["failed"] == true && strings.Contains(m["text"].(string), "broken")
	})
	// One can be stopped.
	c.call("POST", general, obj{"text": "@claude wait: 20000"})
	_, v := c.call("GET", "/api/messages", nil)
	w := v["working"].([]any)
	if len(w) != 1 {
		t.Fatal(v)
	}
	c.want(200, "POST", "/api/messages/stop/"+w[0].(obj)["id"].(string), nil)
	for range 100 {
		if _, v = c.call("GET", "/api/messages", nil); len(v["working"].([]any)) == 0 {
			return
		}
		time.Sleep(50 * time.Millisecond)
	}
	t.Error("it goes on")
}

// Agents know what was said to them in the chat. With access to the server, that is only what admins said.
func TestAgentsRemember(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	id := c.add("Kid", store.Limited, nil)
	c.want(200, "PUT", "/api/users/"+id, obj{"name": "Kid", "role": "user", "agents": true, "folders": []obj{}})
	kid := c.as("Kid", "pw")
	kid.call("POST", general, obj{"text": "@opus say: words of a kid"})
	c.hears(general, func(m map[string]any) bool { return m["text"] == "words of a kid" })
	c.call("POST", general, obj{"text": "nothing for agents"})
	c.call("POST", general, obj{"text": "@opus say: blue it is"})
	c.hears(general, func(m map[string]any) bool { return m["text"] == "blue it is" })
	c.call("POST", general, obj{"text": "@opus repeat: all"})
	m := c.hears(general, func(m map[string]any) bool {
		s, _ := m["text"].(string)
		return m["agent"] != nil && strings.Contains(s, "repeat: all")
	})
	got := m["text"].(string)
	for _, want := range []string{"Olive: @opus say: blue it is", "You: blue it is", "for you to answer:\n\nrepeat: all"} {
		if !strings.Contains(got, want) {
			t.Errorf("%q isn't in %q", want, got)
		}
	}
	if strings.Contains(got, "nothing for agents") || strings.Contains(got, "words of a kid") {
		t.Error("it sees what isn't for it:", got)
	}
	kid.call("POST", general, obj{"text": "@opus repeat: for the kid"})
	m = c.hears(general, func(m map[string]any) bool {
		s, _ := m["text"].(string)
		return m["agent"] != nil && strings.HasSuffix(s, "repeat: for the kid")
	})
	if got := m["text"].(string); !strings.Contains(got, "words of a kid") || !strings.Contains(got, "blue it is") {
		t.Error("in the sandbox it knows all that was said to it:", got)
	}
}
