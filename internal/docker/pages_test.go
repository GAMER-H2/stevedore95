package docker

import (
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

func web(kind, body string, status int) http.HandlerFunc {
	return func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", kind)
		w.WriteHeader(status)
		io.WriteString(w, body)
	}
}

func portOf(l net.Listener) int { return l.Addr().(*net.TCPAddr).Port }

func TestOtherPagesAreFound(t *testing.T) {
	serve := func(h http.Handler) int {
		s := httptest.NewServer(h)
		t.Cleanup(s.Close)
		return portOf(s.Listener)
	}
	main := serve(web("text/html", "<title>Main</title>", 200))
	admin := serve(web("text/html; charset=utf-8", "<html><head><TITLE lang=en>\n Admin &amp; more </TITLE>", 200))
	api := serve(web("application/json", "{}", 200))
	missing := serve(web("text/html", "<title>404</title>", 404))
	away := serve(http.RedirectHandler("https://elsewhere.example/", 302))
	login := serve(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("WWW-Authenticate", "Basic")
		w.WriteHeader(401)
	}))
	secure := httptest.NewTLSServer(web("text/html", "<title>Safe</title>", 200))
	t.Cleanup(secure.Close)
	c := engineContainer{ID: "x", State: "running", Names: []string{"/x"}}
	for i, p := range []int{main, admin, api, missing, away, login, portOf(secure.Listener)} {
		port := []int{80, 9001, 9002, 9003, 9004, 9005, 9006}[i]
		c.Ports = append(c.Ports, Port{"0.0.0.0", port, p, "tcp"}, Port{"::", port, p, "tcp"})
	}
	s := &Service{}
	get := func(sc store.Shortcut) Container {
		s.mu.Lock()
		defer s.mu.Unlock()
		return view(c, nil, sc, s.others)
	}
	var v Container
	for end := time.Now().Add(10 * time.Second); time.Now().Before(end); time.Sleep(20 * time.Millisecond) {
		if v = get(store.Shortcut{}); len(v.Pages) == 4 && v.Pages[0].Name != "" {
			break
		}
	}
	got := ""
	for _, p := range v.Pages {
		got += p.Key + "=" + p.Name + "," + p.Scheme + ";"
	}
	if got != "main=Main,http;9001=Admin & more,http;9005=,http;9006=Safe,https;" || v.Page != "main" || v.Web.Port != main {
		t.Fatal(got, v.Page, v.Web)
	}
	v = get(store.Shortcut{Page: "9001", Pages: []store.Page{{Key: "9005", Hidden: true}, {Key: "9006", Name: "Mine"}, {Key: "own1", URL: "https://a.example"}}})
	if v.Page != "9001" || v.Web.Port != admin || len(v.Pages) != 4 || v.Pages[2].Name != "Mine" || v.Link("own1").URL != "https://a.example" || v.Link("9005") != nil {
		t.Fatalf("%+v", v)
	}
	c.State, c.Ports = "exited", nil
	if v = get(store.Shortcut{Page: "9001"}); v.Web != nil || len(v.Pages) != 0 || len(s.probes) != 0 {
		t.Fatalf("stopped: %+v", v)
	}
}

func TestOneOfThePagesIsTheDefault(t *testing.T) {
	main := []Page{{Key: "main", WebLink: WebLink{Port: 80}}}
	own := store.Page{Key: "own1", URL: "https://a.example"}
	for _, c := range []struct {
		found []Page
		sc    store.Shortcut
		want  string
		n     int
	}{
		{nil, store.Shortcut{}, "", 0},
		{main, store.Shortcut{}, "main", 1},
		{main, store.Shortcut{Page: "9001"}, "main", 1}, // no longer there
		{main, store.Shortcut{Page: "own1", Pages: []store.Page{own}}, "own1", 2},
		{nil, store.Shortcut{Pages: []store.Page{own}}, "own1", 1},
		{nil, store.Shortcut{Pages: []store.Page{own, {Key: "main", URL: "https://b.example"}}}, "main", 2},
	} {
		if pages, page := resolve(c.found, c.sc); page != c.want || len(pages) != c.n {
			t.Errorf("%+v: %q %+v", c.sc, page, pages)
		}
	}
}

func TestPortsWithoutPagesAreLeftAlone(t *testing.T) {
	ports := []Port{{"0.0.0.0", 80, 8080, "tcp"}, {"0.0.0.0", 80, 8081, "tcp"}, {"0.0.0.0", 25565, 25565, "tcp"}, {"127.0.0.1", 9000, 9000, "tcp"}, {"0.0.0.0", 9001, 9001, "udp"}}
	if got := candidates(ports, 8080); len(got) != 0 {
		t.Fatal(got)
	}
	for i := range 200 {
		ports = append(ports, Port{"0.0.0.0", 10000 + i, 10000 + i, "tcp"})
	}
	if got := candidates(ports, 8080); len(got) != 10 {
		t.Fatal(len(got))
	}
}

// An app that is still starting is asked again, but not for ever.
func TestAskingEnds(t *testing.T) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	port := portOf(l)
	l.Close()
	s, p := &Service{}, Port{"0.0.0.0", 1, port, "tcp"}
	ask := func() probe { s.mu.Lock(); defer s.mu.Unlock(); return s.probe("x", p) }
	for i := range probeTries {
		for end := time.Now().Add(5 * time.Second); ask().tries <= i && time.Now().Before(end); time.Sleep(5 * time.Millisecond) {
		}
		s.mu.Lock()
		for k, x := range s.probes {
			if x.tries != i+1 || !strings.HasPrefix(k, "x:") || x.next.Before(time.Now().Add(10*time.Second)) {
				t.Fatalf("%+v", x)
			}
			x.next = time.Time{}
		}
		s.mu.Unlock()
	}
	if x := ask(); !x.done || x.page || x.busy {
		t.Fatalf("%+v", x)
	}
}
