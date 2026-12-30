package appview

import (
	"bytes"
	"crypto/rand"
	_ "embed"
	"io"
	"mime"
	"net/http"
	"regexp"
	"strconv"
	"strings"
)

// script tells the window whether the page can go back and forward, and does it when a button is pressed.
//
//go:embed history.js
var script string

const (
	scriptPath = "/.stevedore95/history.js"
	headLimit  = 64 << 10
)

// isPage reports whether the browser goes to a page, rather than a script that loads a part of one.
func isPage(r *http.Request) bool {
	dest := r.Header.Get("Sec-Fetch-Dest") // only sent with HTTPS
	return r.Method == http.MethodGet && r.Header.Get("Range") == "" && strings.Contains(r.Header.Get("Accept"), "text/html") && (dest == "" || dest == "iframe" || dest == "document")
}

// start is what may come before the first thing in the head of a page.
var start = regexp.MustCompile(`(?i)^(?:\x{FEFF}|\s|<\?[^>]*>|<!--(?s:.*?)-->|<!doctype[^>]*>)*(?:<html(?:\s(?:"[^"]*"|'[^']*'|[^>"'])*)?>)?(?:\s|<!--(?s:.*?)-->)*(<head(?:\s(?:"[^"]*"|'[^']*'|[^>"'])*)?>)?`)

// unfinished is something of the above whose end isn't there yet.
var unfinished = regexp.MustCompile(`(?i)^<(?:!--|(?:html|head)\s)`)

// place finds where the script goes, and reports whether more of the page could change that.
func place(page []byte) (at int, sure bool) {
	m := start.FindSubmatchIndex(page)
	if m == nil {
		return 0, true
	}
	rest := page[m[1]:]
	return m[1], m[2] >= 0 || (!unfinished.Match(rest) && bytes.IndexByte(rest, '>') >= 0)
}

// addScript puts the script into a page. What follows its beginning is passed on as it comes.
func addScript(res *http.Response, origin string) {
	kind, _, _ := mime.ParseMediaType(res.Header.Get("Content-Type"))
	if kind != "text/html" || res.Header.Get("Content-Encoding") != "" || res.StatusCode == http.StatusPartialContent || res.StatusCode == http.StatusNoContent {
		return
	}
	var (
		page []byte
		at   int
		err  error
		buf  = make([]byte, 4096)
	)
	for sure := false; !sure && err == nil && len(page) < headLimit; {
		var n int
		n, err = res.Body.Read(buf)
		page = append(page, buf[:n]...)
		at, sure = place(page)
	}
	if len(page) == 0 {
		return
	}
	nonce := permit(res.Header, origin+scriptPath)
	tag := `<script src="` + scriptPath + `"` + nonce + `></script>`
	rest := io.Reader(res.Body)
	if err != nil {
		rest = failed{err}
	}
	res.Body = struct {
		io.Reader
		io.Closer
	}{io.MultiReader(bytes.NewReader(page[:at]), strings.NewReader(tag), bytes.NewReader(page[at:]), rest), res.Body}
	if res.ContentLength >= 0 {
		res.ContentLength += int64(len(tag))
		res.Header.Set("Content-Length", strconv.FormatInt(res.ContentLength, 10))
	}
}

// failed gives the error that ended reading, also the usual one at the end.
type failed struct{ err error }

func (f failed) Read([]byte) (int, error) { return 0, f.err }

// permit lets the rules of a page load the script, and returns what its tag needs for that.
func permit(h http.Header, script string) (attr string) {
	policies := h.Values("Content-Security-Policy")
	for i, policy := range policies {
		parts := strings.Split(policy, ";")
		at := -1
		for _, want := range []string{"default-src", "script-src", "script-src-elem"} { // the last one counts
			for j, p := range parts {
				if name, _, _ := strings.Cut(strings.TrimSpace(p), " "); strings.EqualFold(name, want) {
					at = j
					break
				}
			}
		}
		if at < 0 {
			continue
		}
		name, sources, _ := strings.Cut(strings.TrimSpace(parts[at]), " ")
		if strings.EqualFold(strings.TrimSpace(sources), "'none'") {
			sources = ""
		}
		add := script
		if strings.Contains(strings.ToLower(sources), "'strict-dynamic'") { // addresses don't count then
			if attr == "" {
				attr = rand.Text()
			}
			add = "'nonce-" + attr + "'"
		}
		sources = strings.TrimSpace(sources + " " + add)
		if strings.EqualFold(name, "default-src") {
			at, name, parts = len(parts), "script-src", append(parts, "")
		}
		parts[at] = " " + name + " " + sources
		policies[i] = strings.TrimSpace(strings.Join(parts, ";"))
	}
	if attr != "" {
		attr = ` nonce="` + attr + `"`
	}
	return attr
}
