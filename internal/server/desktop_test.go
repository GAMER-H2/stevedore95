package server_test

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

func TestDesktopFolder(t *testing.T) {
	t.Parallel()
	c := setup(t).login()
	home := filepath.Join(c.host.Root, "home")
	c.srv.Home = func(account string) (string, error) { return filepath.Join(home, account), nil }
	for _, a := range []string{"ann", "bob"} {
		if err := os.MkdirAll(filepath.Join(home, a), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	as := func(account string) string {
		t.Helper()
		c.store.Update(func(cfg *store.Config) error { cfg.Settings.TerminalUser = account; return nil })
		code, out := c.call("GET", "/api/desktop", nil)
		if code != 200 || out["write"] != true {
			t.Fatal(code, out)
		}
		if st, err := os.Stat(out["path"].(string)); err != nil || !st.IsDir() {
			t.Fatal(out, err)
		}
		return out["path"].(string)
	}
	// Bob has a desktop of another program, which stays as it is.
	os.Mkdir(filepath.Join(home, "bob/Desktop"), 0o755)
	if got := as("bob"); got != filepath.Join(home, "bob/Desktop_stevedore95") {
		t.Fatal(got)
	}
	ours := filepath.Join(home, "ann/Desktop")
	if got := as("ann"); got != ours {
		t.Fatal(got)
	}
	// It is remembered as ours, also after it was deleted.
	if got := as("ann"); got != ours {
		t.Fatal(got)
	}
	os.Remove(ours)
	if got := as("ann"); got != ours {
		t.Fatal(got)
	}
	os.WriteFile(filepath.Join(ours, "a.txt"), []byte("a"), 0o644)
	if _, out := c.call("GET", "/api/desktop", nil); len(out["entries"].([]any)) != 1 {
		t.Fatal(out)
	}

	// Limited users only see it if they were given the folder.
	c.add("kid", "user", obj{})
	kid := c.as("kid", "pw")
	if code, out := kid.call("GET", "/api/desktop", nil); code != 200 || out["path"] != "" || len(out["entries"].([]any)) != 0 {
		t.Fatal(code, out)
	}
	if code, _ := kid.call("GET", "/api/files/disk?path="+ours, nil); code != 403 {
		t.Fatal(code)
	}
	c.store.Update(func(cfg *store.Config) error {
		for i := range cfg.Users {
			if cfg.Users[i].Name == "kid" {
				cfg.Users[i].Folders = []store.Folder{{Path: ours}}
			}
		}
		return nil
	})
	if code, out := kid.call("GET", "/api/desktop", nil); code != 200 || out["path"] != ours || out["write"] != false {
		t.Fatal(code, out)
	}
}
