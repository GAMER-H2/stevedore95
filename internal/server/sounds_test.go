package server_test

import (
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/server"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func TestSounds(t *testing.T) {
	t.Parallel()
	owner := setup(t).login()
	owner.add("sam", "user", nil)
	u := owner.as("sam", "pw")

	from := t.TempDir()
	for _, n := range []string{"STARTUP.wav", "DING.WAV", "CHORD.WAV", "notes.txt", ".hidden.wav"} {
		if err := os.WriteFile(filepath.Join(from, n), []byte("sound "+n), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	u.want(403, "POST", "/api/sounds/copy", obj{"path": from})
	if code, _ := u.send("sounds", "a.wav", "x"); code != 403 {
		t.Fatal("limited user added a sound", code)
	}
	owner.want(400, "POST", "/api/sounds/copy", obj{"path": t.TempDir()})
	owner.want(400, "POST", "/api/sounds/copy", obj{"path": from + "/notes.txt"})
	_, r := owner.call("POST", "/api/sounds/copy", obj{"path": from})
	m := r["sounds"].(map[string]any)
	if m["startup"] != "STARTUP.wav" || m["error"] != "CHORD.WAV" || m["beep"] != "DING.WAV" || m["done"] != nil || len(m) != 7 {
		t.Fatal(m)
	}

	// Everyone hears them.
	req, _ := http.NewRequest("GET", u.url+"/api/sounds/STARTUP.wav", nil)
	req.Header.Set("Authorization", "Bearer "+u.token)
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	if b, _ := io.ReadAll(res.Body); string(b) != "sound STARTUP.wav" || res.Header.Get("Content-Type") != "audio/wav" {
		t.Fatal(string(b), res.Header)
	}
	u.want(404, "GET", "/api/sounds/nope.wav", nil)
	u.want(400, "GET", "/api/sounds/..%2Fconfig.json", nil)

	_, set := owner.call("GET", "/api/settings", nil)
	if set["volume"] != 70.0 || set["mute"] != false || len(set["pins"].([]any)) != 0 {
		t.Fatal("defaults", set)
	}
	set["sounds"] = obj{"startup": "", "error": "DING.WAV"}
	owner.want(200, "PUT", "/api/settings", set)
	// A silenced event stays silent; the others are matched again. A new file replaces one of the same name.
	if code, out := owner.send("sounds", "STARTUP.wav", "new"); code != 200 || !strings.Contains(out, `"startup":""`) || !strings.Contains(out, `"warning":"CHORD.WAV"`) || strings.Contains(out, "(2)") {
		t.Fatal(code, out)
	}
	for _, bad := range []obj{{"nope": "DING.WAV"}, {"error": "gone.wav"}, {"error": "../config.json"}} {
		set["sounds"] = bad
		owner.want(400, "PUT", "/api/settings", set)
	}
	delete(set, "sounds") // an older browser tab
	set["pins"], set["volume"] = []string{"terminal"}, 30
	owner.want(200, "PUT", "/api/settings", set)
	if _, set = owner.call("GET", "/api/settings", nil); set["sounds"].(map[string]any)["error"] != "DING.WAV" || set["volume"] != 30.0 {
		t.Fatal(set)
	}
	set["volume"] = 101
	owner.want(400, "PUT", "/api/settings", set)

	_, r = owner.call("DELETE", "/api/sounds/DING.WAV", nil)
	if _, ok := r["sounds"].(map[string]any)["error"]; ok {
		t.Fatal("a deleted sound is still used", r)
	}
}

func TestAddSoundsFromTheCommandLine(t *testing.T) {
	t.Parallel()
	dir, from := t.TempDir(), t.TempDir()
	st, err := store.Open(dir, store.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	os.WriteFile(filepath.Join(from, "TADA.WAV"), []byte("x"), 0o600)
	for range 2 { // twice changes nothing
		added, err := server.AddSounds(st, dir+"/sounds", from)
		if err != nil || len(added) != 1 || st.Get().Settings.Sounds["won"] != "TADA.WAV" {
			t.Fatal(added, err, st.Get().Settings.Sounds)
		}
	}
	if list, _ := os.ReadDir(dir + "/sounds"); len(list) != 1 {
		t.Fatal(list)
	}
}
