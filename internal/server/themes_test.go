package server_test

import (
	"io"
	"net/http"
	"strings"
	"testing"
)

const themeCSS = `:root { --face: #123456; }`

func TestThemes(t *testing.T) {
	c := setup(t).login()
	src := folder(t, map[string]string{
		"stevedore95.json": `{"id":"night","name":"Night","version":"1","theme":{"css":"look/theme.css","icons":"icons","base":"windows-xp","background":"#102030"}}`,
		"look/theme.css":   themeCSS, "icons/folder.png": "png", "icons/16/disk.svg": "<svg/>", "icons/readme.txt": "x", "secret.sh": "x",
	})
	if state, log := c.program(src); state != "done" {
		t.Fatal(state, log)
	}
	get := func(at string) (int, string, http.Header) {
		res, err := http.Get(c.url + at)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		raw, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(raw), res.Header
	}
	code, v := c.call("GET", "/api/themes/night", nil)
	if code != 200 {
		t.Fatal(code, v)
	}
	css, icons := v["css"].([]any), v["icons"].(map[string]any)
	if len(css) != 2 || !strings.HasPrefix(css[0].(string), "/themes/windows-xp/") || !strings.HasPrefix(css[1].(string), "/themes/night/") {
		t.Error("the base comes first:", css)
	}
	if !strings.HasPrefix(icons["folder"].(string), "/themes/night/") || !strings.HasPrefix(icons["user"].(string), "/themes/windows-xp/") || icons["16/disk"] == nil || icons["readme"] != nil {
		t.Error("wrong icons:", icons["folder"], icons["user"], icons["16/disk"], icons["readme"])
	}
	if v["background"] != "#102030" || v["startMenu"] != "xp" || v["windows"] != "xp" || v["source"] != "" {
		t.Error(v["background"], v["startMenu"], v["windows"], v["source"])
	}
	own := css[1].(string)
	if code, text, h := get(own); code != 200 || text != themeCSS || !strings.HasPrefix(h.Get("Content-Type"), "text/css") || !strings.Contains(h.Get("Cache-Control"), "immutable") || !strings.Contains(h.Get("Content-Security-Policy"), "sandbox") {
		t.Error(code, text, h)
	}
	dir := strings.TrimSuffix(own, "look/theme.css")
	for _, f := range []string{"stevedore95.json", "secret.sh", "icons/readme.txt", "icons", "look/none.css", "..%2f..%2fnight/app/look/theme.css"} {
		if code, _, _ := get(dir + f); code != 404 {
			t.Error(f, "is served:", code)
		}
	}
	if code, _, _ := get(strings.Replace(css[0].(string), "theme.css", "icons/user.svg", 1)); code != 200 {
		t.Error("built-in icon:", code)
	}

	// Everyone can pick it; it isn't lost with the settings, and gone when it is removed.
	_, set := c.call("GET", "/api/settings", nil)
	set["theme"] = "night"
	if code, out := c.call("PUT", "/api/settings", set); code != 200 || out["theme"] != "night" {
		t.Error(code, out)
	}
	set["theme"] = "../x"
	if code, _ := c.call("PUT", "/api/settings", set); code != 400 {
		t.Error("a wrong name is accepted")
	}
	_, job := c.call("DELETE", "/api/programs/night", nil)
	if state, log := c.ended(job["id"].(string)); state != "done" {
		t.Error(state, log)
	}
	if code, _ := c.call("GET", "/api/themes/night", nil); code != 404 {
		t.Error("still there:", code)
	}
	if code, _, _ := get(own); code != 404 {
		t.Error("its files are still served:", code)
	}
}

func TestWrongThemesAreRefused(t *testing.T) {
	c := setup(t).login()
	for want, theme := range map[string]string{
		"can't have packages":   `"install":"x.sh","theme":{"css":"a.css"}`,
		"exactly one of":        `"terminal":"top","theme":{"css":"a.css"}`,
		"is missing":            `"theme":{"css":"b.css"}`,
		`needs "css"`:           `"theme":{}`,
		`"base" must be`:        `"theme":{"base":"windows-98"}`,
		`"windows" must be`:     `"theme":{"css":"a.css","windows":"98"}`,
		"must be a colour":      `"theme":{"css":"a.css","background":"red"}`,
		"folder icons is":       `"theme":{"icons":"icons"}`,
		"isn't a picture":       `"theme":{"css":"a.css","preview":"a.txt"}`,
		"comes with Stevedore9": `"id":"windows-xp","theme":{"css":"a.css"}`,
	} {
		src := folder(t, map[string]string{"stevedore95.json": `{"id":"bad","name":"Bad","version":"1",` + theme + `}`, "a.css": "", "a.txt": "", "x.sh": ""})
		if state, msg := c.program(src); state != "refused" || !strings.Contains(msg, want) {
			t.Errorf("%s: %s %s", theme, state, msg)
		}
	}
}
