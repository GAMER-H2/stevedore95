package appview

import (
	"compress/gzip"
	"context"
	"io"
	"net/http"
	"regexp"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"
)

const tag = `<script src="/.stevedore95/history.js"></script>`

func TestScriptPlace(t *testing.T) {
	for page, want := range map[string]string{
		`<!DOCTYPE html><html lang="en"><head><title>x</title>`:                     `<!DOCTYPE html><html lang="en"><head>|<title>x</title>`,
		"\ufeff<!doctype html>\n<!-- a > b -->\n<HTML data-x='>'>\n<HEAD >\n<meta>": "\ufeff<!doctype html>\n<!-- a > b -->\n<HTML data-x='>'>\n<HEAD >|\n<meta>",
		`<!doctype html><title>x</title>`:                                           `<!doctype html>|<title>x</title>`,
		`<!doctype html><html><header>x`:                                            `<!doctype html><html>|<header>x`,
		`<body>hello`:                                                               `|<body>hello`,
		`hello`:                                                                     `|hello`,
		`<?xml version="1.0"?><!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Strict//EN" "x"><html xmlns="y"><head>`: `<?xml version="1.0"?><!DOCTYPE html PUBLIC "-//W3C//DTD XHTML 1.0 Strict//EN" "x"><html xmlns="y"><head>|`,
	} {
		for _, r := range []io.Reader{strings.NewReader(page), iotest.OneByteReader(strings.NewReader(page)), iotest.DataErrReader(strings.NewReader(page))} {
			res := &http.Response{StatusCode: 200, Header: http.Header{"Content-Type": {"text/html; charset=utf-8"}}, Body: io.NopCloser(r), ContentLength: int64(len(page))}
			addScript(res, "http://here")
			got, err := io.ReadAll(res.Body)
			if string(got) != strings.Replace(want, "|", tag, 1) || err != nil || res.ContentLength != int64(len(got)) || res.Header.Get("Content-Length") != strconv.Itoa(len(got)) {
				t.Errorf("%q: %q %v", page, got, err)
			}
		}
	}
}

func TestPermit(t *testing.T) {
	const s = "http://here/s.js"
	for policy, want := range map[string]string{
		"img-src *":                   "img-src *",
		"default-src 'none'":          "default-src 'none'; script-src " + s,
		"default-src 'self'; img-src": "default-src 'self'; img-src; script-src 'self' " + s,
		"default-src x; Script-Src 'self' 'unsafe-inline'": "default-src x; Script-Src 'self' 'unsafe-inline' " + s,
		"script-src 'none'; script-src-elem 'nonce-a'":     "script-src 'none'; script-src-elem 'nonce-a' " + s,
		"script-src 'nonce-a' 'strict-dynamic'":            "script-src 'nonce-a' 'strict-dynamic' 'nonce-?'",
	} {
		h := http.Header{"Content-Security-Policy": {policy}}
		attr := permit(h, s)
		got := h.Get("Content-Security-Policy")
		if m := regexp.MustCompile(`^ nonce="(\w+)"$`).FindStringSubmatch(attr); m != nil {
			got = strings.Replace(got, m[1], "?", 1)
		} else if attr != "" {
			t.Error(attr)
		}
		if got != want {
			t.Errorf("%s: %s", policy, got)
		}
	}
}

func TestScriptAdded(t *testing.T) {
	more := make(chan bool)
	u := app(t, false, func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("If-None-Match") != "" {
			w.WriteHeader(http.StatusNotModified)
			return
		}
		w.Header().Set("Content-Type", "text/html")
		switch r.URL.Path {
		case "/slow":
			io.WriteString(w, "<html><head><title>")
			w.(http.Flusher).Flush()
			<-more
			io.WriteString(w, "end")
		case "/packed":
			w.Header().Set("Content-Encoding", "gzip")
			z := gzip.NewWriter(w)
			io.WriteString(z, "<html><head>")
			z.Close()
		default:
			io.WriteString(w, "<html><head>")
		}
	})
	p, err := (&Service{}).Open(context.Background(), ask(u))
	if err != nil {
		t.Fatal(err)
	}
	get := func(path string, h ...string) *http.Response {
		r, _ := http.NewRequest("GET", "http://127.0.0.1:"+strconv.Itoa(p.Port)+path, nil)
		r.Header.Set("Accept", "text/html,*/*")
		for i := 0; i < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { res.Body.Close() })
		return res
	}
	read := func(res *http.Response) string { b, _ := io.ReadAll(res.Body); return string(b) }
	for _, c := range []struct {
		path string
		with bool
		h    []string
	}{
		{"/", true, nil}, {"/", true, []string{"Sec-Fetch-Dest", "iframe"}}, {"/", true, []string{"If-None-Match", "x"}}, {"/packed", true, []string{"Accept-Encoding", "gzip, br"}},
		{"/", false, []string{"Accept", "*/*"}}, {"/", false, []string{"Sec-Fetch-Dest", "empty"}}, {"/", false, []string{"Range", "bytes=0-"}},
	} {
		if got := read(get(c.path, c.h...)); strings.Contains(got, tag) != c.with || !strings.HasPrefix(got, "<html><head>") {
			t.Errorf("%+v: %q", c, got)
		}
	}
	res := get("/slow")
	buf := make([]byte, 100)
	done := time.AfterFunc(5*time.Second, func() { close(more) })
	if n, _ := res.Body.Read(buf); !strings.Contains(string(buf[:n]), "<head>") {
		t.Error("the beginning doesn't come at once", string(buf[:n]))
	}
	if done.Stop() {
		close(more)
	} else {
		t.Error("the beginning waits for the end")
	}
	if got := read(res); !strings.HasSuffix(got, "end") {
		t.Error(got)
	}
	if got := get("/.stevedore95/history.js"); !strings.HasPrefix(got.Header.Get("Content-Type"), "text/javascript") || read(got) != script {
		t.Error(got.Header)
	}
}
