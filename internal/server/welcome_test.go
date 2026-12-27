package server_test

import (
	"net/http"
	"os"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

func TestSetupWizard(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	if _, out := c.call("GET", "/api/welcome", nil); out["show"] != true {
		t.Fatal(out)
	}
	if code, _ := c.call("PUT", "/api/welcome", map[string]bool{"show": false}); code != 200 {
		t.Fatal(code)
	}
	if _, out := c.call("GET", "/api/welcome", nil); out["show"] != false {
		t.Fatal(out)
	}
	c.store.Update(func(s *store.Config) error { s.Settings.ServerName = "ubuntu"; return nil })
	if out := c.job("POST", "/api/basics", map[string]any{"items": []string{"name"}, "name": " HomeServer "}); out["status"] != "done" {
		t.Fatal(out)
	}
	if n := c.store.Get().Settings.ServerName; n != "homeserver" {
		t.Fatal(n)
	}
	if code, _ := c.call("POST", "/api/basics", map[string]any{"items": []string{"name"}, "name": "a b"}); code != 400 {
		t.Fatal(code)
	}

	code, out := c.call("POST", "/api/network/fix", map[string]any{"link": "eth0", "address": "10.0.0.50", "prefix": 24, "gateway": "10.0.0.1", "dns": []string{"10.0.0.1"}})
	if code != 200 {
		t.Fatal(code, out)
	}
	link := c.url + "/api/network/keep/" + out["token"].(string)
	for i := 0; ; i++ {
		_, out := c.call("GET", "/api/network", nil)
		if ch, _ := out["change"].(map[string]any); ch != nil && ch["applied"] == true {
			break
		}
		if i > 100 {
			t.Fatal(out)
		}
		time.Sleep(50 * time.Millisecond)
	}
	stay := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	for _, l := range []string{c.url + "/api/network/keep/wrong", link} {
		if _, out := c.call("GET", "/api/network", nil); out["change"] == nil {
			t.Fatal("confirmed too early")
		}
		res, err := stay.Get(l) // without logging in
		if err != nil || res.StatusCode != 303 || res.Header.Get("Location") != "/" {
			t.Fatal(res, err)
		}
	}
	if _, out := c.call("GET", "/api/network", nil); out["change"] != nil || out["undone"] != nil {
		t.Fatal(out)
	}
}

func TestSetupWizardOnlyOnNewServers(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/config.json", []byte(`{"settings":{"serverName":"old"}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if st, err := store.Open(dir, store.Settings{}); err != nil || st.Get().Welcome {
		t.Fatal("an update would open the wizard", err)
	}
}
