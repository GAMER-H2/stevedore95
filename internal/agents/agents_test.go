package agents

import (
	"io"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"net/url"
	"strings"
	"testing"
)

func TestUnwrap(t *testing.T) {
	for in, want := range map[string]string{
		`/bin/bash -lc 'touch b'`:        "touch b",
		`/bin/bash -lc "echo code "'$?'`: "echo code $?",
		`/bin/bash -lc "a \"b\" c\d"`:    `a "b" c\d`,
		`bash -lc ls`:                    "ls",
		"git status":                     "git status",
		`/bin/zsh -lc 'it'\''s'`:         "it's",
	} {
		if got := unwrap(in); got != want {
			t.Errorf("%s = %q", in, got)
		}
	}
}

func TestOutside(t *testing.T) {
	own := []netip.Prefix{netip.MustParsePrefix("192.0.2.5/24"), netip.MustParsePrefix("2a00:1450:1::7/64")}
	for a, want := range map[string]bool{
		"1.1.1.1": true, "2606:4700::1111": true, "2a00:1450:2::1": true,
		"127.0.0.1": false, "::1": false, "10.0.0.1": false, "172.17.0.1": false, "192.168.1.1": false, "169.254.169.254": false, "100.100.100.100": false,
		"0.0.0.0": false, "0.1.2.3": false, "::": false, "fe80::1": false, "fd00::1": false, "::ffff:127.0.0.1": false, "::ffff:10.0.0.1": false, "64:ff9b::a00:1": false, "224.0.0.1": false,
		"192.0.2.9": false, "2a00:1450:1::99": false, // in the house, though the addresses are public
	} {
		if outside(netip.MustParseAddr(a), own) != want {
			t.Error(a, !want)
		}
	}
}

func TestRequestPage(t *testing.T) {
	for in, want := range map[string]string{
		"git@github.com:o/r.git":         "https://github.com/o/r/compare/agent/x-1?expand=1",
		"https://github.com/o/r":         "https://github.com/o/r/compare/agent/x-1?expand=1",
		"ssh://git@codeberg.org/o/r.git": "https://codeberg.org/o/r/compare/agent/x-1?expand=1",
		"https://gitlab.com/g/s/r.git":   "https://gitlab.com/g/s/r/-/merge_requests/new?merge_request%5Bsource_branch%5D=agent%2Fx-1",
		"/srv/git/r.git":                 "",
		"file:///srv/r.git":              "",
	} {
		if got := requestPage(in, "agent/x-1"); got != want {
			t.Error(in, got)
		}
	}
}

func TestBranchName(t *testing.T) {
	for in, want := range map[string]string{"Fix the Login, please!": "agent/fix-the-login-please-", "こんにちは": "agent/work-"} {
		if got := branchName(in); got[:len(got)-4] != want {
			t.Error(got)
		}
	}
}

func TestEgress(t *testing.T) {
	models := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, r.URL.Path+" "+r.Host) }))
	defer models.Close()
	proxy := httptest.NewServer(&egress{model: models.URL, own: ownNetworks})
	defer proxy.Close()
	at, _ := url.Parse(proxy.URL)
	c := &http.Client{Transport: &http.Transport{Proxy: http.ProxyURL(at)}}
	get := func(address string) (int, string) {
		r, err := c.Get(address)
		if err != nil {
			return 0, err.Error()
		}
		defer r.Body.Close()
		b, _ := io.ReadAll(r.Body)
		return r.StatusCode, string(b)
	}
	if code, text := get("http://" + modelHost + "/v1/models"); code != 200 || text != "/v1/models "+models.Listener.Addr().String() {
		t.Error(code, text)
	}
	if code, text := get(models.URL + "/v1/models"); code != 403 {
		t.Error("reached this server:", code, text)
	}
	if code, text := get("http://localhost:1/"); code != 403 {
		t.Error("reached this server by name:", code, text)
	}
	if _, text := get("https://localhost:1/"); !strings.Contains(text, "Forbidden") {
		t.Error("reached this server through a tunnel:", text)
	}
}
