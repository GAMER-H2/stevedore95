package server_test

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

func TestUpdater(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	if code, _ := c.call("PUT", "/api/updater", map[string]string{"manager": "nala"}); code != 200 {
		t.Fatal(code)
	}
	if code, _ := c.call("PUT", "/api/updater", map[string]string{"manager": "aptitude"}); code != 400 {
		t.Fatal("chose a package manager that isn't there")
	}
	if code, out := c.call("POST", "/api/updater/packages", nil); code != 200 {
		t.Fatal(code, out)
	}
	code, out := c.call("GET", "/api/updater", nil)
	if code != 200 || out["manager"] != "nala" || out["command"] != "nala full-upgrade" || len(out["packages"].([]any)) != 3 {
		t.Fatal(code, out)
	}
	if code, _ := c.call("POST", "/api/updater/install", nil); code == 200 {
		t.Fatal("installed without a newer version")
	}
	if code, out := c.call("POST", "/api/updater/release", nil); code == 200 || !strings.Contains(out["error"].(string), "reach GitHub") {
		t.Fatal(code, out)
	}
}

// open starts or joins the upgrade in a terminal.
func (c *client) open(ctx context.Context) *websocket.Conn {
	c.t.Helper()
	_, out := c.call("POST", "/api/ticket", nil)
	ws, _, err := websocket.Dial(ctx, c.url+"/api/terminal?kind=upgrade&cols=80&rows=24&ticket="+out["ticket"].(string), nil)
	if err != nil {
		c.t.Fatal(err)
	}
	return ws
}

func TestUpgradeSurvivesClosedWindow(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	until := func(ws *websocket.Conn, want string) {
		t.Helper()
		for got := ""; !strings.Contains(got, want); {
			_, msg, err := ws.Read(ctx)
			if err != nil {
				t.Fatalf("%v, after %q", err, got)
			}
			got += string(msg)
		}
	}
	running := func() any { _, out := c.call("GET", "/api/updater", nil); return out["upgrading"] }

	ws := c.open(ctx)
	until(ws, "ready")
	ws.CloseNow()
	if running() != true {
		t.Fatal("closing the window ended the upgrade")
	}
	if code, _ := c.call("POST", "/api/updater/packages", nil); code == 200 {
		t.Fatal("checked during an upgrade")
	}
	ws = c.open(ctx)
	until(ws, "ready") // shows what happened before
	ws.Write(ctx, websocket.MessageBinary, []byte("yes\n"))
	until(ws, "got yes")
	if _, _, err := ws.Read(ctx); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatal(err)
	}
	if running() != false {
		t.Fatal("still running")
	}
}
