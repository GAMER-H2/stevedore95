package server_test

import (
	"bytes"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/cli"
	"github.com/GAMER-H2/stevedore95/internal/server"
)

// tool runs the command line tool against the test server.
func (c *client) tool() func(args ...string) (int, string) {
	c.t.Helper()
	path := filepath.Join(c.host.Root, "c.sock")
	l, err := server.ListenControl(path)
	if err != nil {
		c.t.Fatal(err)
	}
	hs := &http.Server{Handler: c.srv.Handler(), ConnContext: server.ConnContext}
	go hs.Serve(l)
	c.t.Cleanup(func() { hs.Close() })
	return func(args ...string) (int, string) {
		var out bytes.Buffer
		t := cli.Tool{Socket: path, Version: "v0.1.0", Data: c.host.Root, Out: &out, Err: &out, In: os.Stdin}
		return t.Main(args), out.String()
	}
}

func TestCommandLine(t *testing.T) {
	t.Parallel()
	c := setup(t)
	c.host.AddContainer("uptime-kuma", "louislam/uptime-kuma:1", "running", "unhealthy", [2]int{3001, 3001})
	run := c.tool()
	if code, out := run("users"); code != 0 { // before the setup
		t.Fatal(code, out)
	}
	c.login()
	if code, out := c.call("POST", "/api/stacks", map[string]any{"name": "web", "compose": "services:\n  web:\n    image: nginx:1\n    ports: ['8081:80']\n"}); code != 200 {
		t.Fatal(code, out)
	}
	for _, x := range []struct {
		args string
		code int
		want string
	}{
		{"", 0, "Controls Stevedore95"},
		{"nonsense", 2, "there is no command"},
		{"apps --help", 0, "apps update --all"},
		{"status", 0, "Alerts"},
		{"apps", 0, "web"},
		{"apps stop web", 0, "Stopping"},
		{"apps start WEB", 0, "Starting"},
		{"apps stop nothing", 1, "no app called nothing"},
		{"apps fry web", 2, "I don't know that command"},
		{"containers", 0, "unhealthy"},
		{"containers --json", 0, `"image": "nginx:1"`},
		{"backups", 0, "No backups"},
		{"backups run x", 1, "no backup called x"},
		{"alerts", 0, "Nothing needs attention"},
		{"jobs", 0, "Starting"},
		{"users", 0, "Olive"},
		{"version", 0, "v0.1.0"},
		{"restart web", 1, "stevedore95 apps restart web"},
	} {
		if code, out := run(strings.Fields(x.args)...); code != x.code || !strings.Contains(out, x.want) {
			t.Errorf("%q = %d %s", x.args, code, out)
		}
	}
}

func TestCommandLineWithoutService(t *testing.T) {
	var out bytes.Buffer
	tool := cli.Tool{Socket: filepath.Join(t.TempDir(), "none"), Out: &out, Err: &out, In: os.Stdin}
	if code := tool.Main([]string{"status"}); code != 1 || !strings.Contains(out.String(), "isn't running") {
		t.Fatal(code, out.String())
	}
}
