package appview

import (
	"context"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strconv"
	"strings"
	"testing"

	"github.com/coder/websocket"
)

func app(t *testing.T, secure bool, h http.HandlerFunc) *url.URL {
	s := httptest.NewUnstartedServer(h)
	s.Config.ErrorLog = nil
	if secure {
		s.StartTLS()
	} else {
		s.Start()
	}
	t.Cleanup(s.Close)
	u, _ := url.Parse(s.URL + "/")
	return u
}

func ask(u *url.URL) Ask {
	return Ask{Name: "app", URL: u, Bind: "127.0.0.1", Desktop: "http://server", From: "127.0.0.1"}
}

func TestShownByItself(t *testing.T) {
	s := &Service{}
	u := app(t, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors *")
	})
	if p, err := s.Open(context.Background(), ask(u)); err != nil || p.Port < firstPort || !p.Direct || p.Reached {
		t.Fatal(p, err)
	}
	a := ask(u)
	a.Elsewhere = true
	if p, err := s.Open(context.Background(), a); err != nil || p.Port != 0 && !p.Direct {
		t.Fatal(p, err)
	}
}

// Some apps refuse what was passed on, others addresses they don't know. The door asks them in another way.
func TestManners(t *testing.T) {
	refuse := func(w http.ResponseWriter) { http.Error(w, "no", http.StatusBadRequest) }
	for _, c := range []struct {
		want manner
		app  func(*url.URL) http.HandlerFunc
	}{
		{manner{}, func(*url.URL) http.HandlerFunc { return func(http.ResponseWriter, *http.Request) {} }},
		{manner{}, func(*url.URL) http.HandlerFunc { return func(w http.ResponseWriter, _ *http.Request) { refuse(w) } }},
		{manner{plain: true}, func(*url.URL) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				if r.Header.Get("X-Forwarded-For") != "" {
					refuse(w)
				}
			}
		}},
		{manner{plain: true, own: true}, func(u *url.URL) http.HandlerFunc {
			return func(w http.ResponseWriter, r *http.Request) {
				if _, port, _ := net.SplitHostPort(r.Host); port != u.Port() || (r.Header.Get("Origin") != "" && r.Header.Get("Origin") != "http://"+r.Host) {
					refuse(w)
				}
				http.SetCookie(w, &http.Cookie{Name: "a", Value: "b"})
				w.Header().Set("Location", "http://"+r.Host+"/x")
			}
		}},
	} {
		var h http.HandlerFunc
		u := app(t, false, func(w http.ResponseWriter, r *http.Request) { h(w, r) })
		h = c.app(u)
		if got := probe(context.Background(), ask(u)); got != c.want {
			t.Errorf("%+v, want %+v", got, c.want)
		}
		if !c.want.own {
			continue
		}
		s := &Service{}
		p, err := s.Open(context.Background(), ask(u))
		if err != nil {
			t.Fatal(err)
		}
		here := "http://127.0.0.1:" + strconv.Itoa(p.Port)
		r, _ := http.NewRequest("POST", here+"/", nil)
		r.Header.Set("Origin", here)
		if res, err := http.DefaultClient.Do(r); err != nil || res.StatusCode != 200 || res.Header.Get("Location") != here+"/x" {
			t.Error(err, res)
		}
	}
}

func TestPassedOn(t *testing.T) {
	for _, secure := range []bool{false, true} {
		s := &Service{}
		var u *url.URL
		u = app(t, secure, func(w http.ResponseWriter, r *http.Request) {
			h := w.Header()
			h.Set("X-Frame-Options", "DENY")
			switch r.URL.Path {
			case "/":
				h.Set("Content-Security-Policy", "script-src 'self'; frame-ancestors 'none'; upgrade-insecure-requests")
				h.Add("Set-Cookie", "a=b; Path=/; Secure; SameSite=None; HttpOnly")
				io.WriteString(w, r.Host)
			case "/away":
				http.Redirect(w, r, u.String()+"login", http.StatusFound)
			case "/ws":
				c, err := websocket.Accept(w, r, nil)
				if err == nil {
					c.Write(r.Context(), websocket.MessageText, []byte("hi"))
					c.Close(websocket.StatusNormalClosure, "")
				}
			}
		})
		p, err := s.Open(context.Background(), ask(u))
		if err != nil || p.Port < firstPort || p.Reached {
			t.Fatal(p, err)
		}
		here := "127.0.0.1:" + strconv.Itoa(p.Port)
		res, err := http.Get("http://" + here + "/")
		if err != nil {
			t.Fatal(err)
		}
		body, _ := io.ReadAll(res.Body)
		if string(body) != here || res.Header.Get("X-Frame-Options") != "" {
			t.Error(string(body), res.Header)
		}
		if csp := strings.Join(res.Header.Values("Content-Security-Policy"), " | "); csp != "script-src 'self' | frame-ancestors 'self' http://server" {
			t.Error(csp)
		}
		if c := res.Header.Get("Set-Cookie"); c != "a=b; Path=/; HttpOnly" {
			t.Error(c)
		}
		no := http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
		if res, err = no.Get("http://" + here + "/away"); err != nil || res.Header.Get("Location") != "http://"+here+"/login" {
			t.Error(err, res.Header)
		}
		ws, _, err := websocket.Dial(context.Background(), "ws://"+here+"/ws", &websocket.DialOptions{HTTPHeader: http.Header{"Origin": {"http://" + here}}})
		if err != nil {
			t.Fatal(err)
		}
		if _, m, err := ws.Read(context.Background()); string(m) != "hi" {
			t.Error(err)
		}
		if again, _ := s.Open(context.Background(), ask(u)); again.Port != p.Port || !again.Reached {
			t.Error("the port changed", again)
		}
	}
}

func TestElsewhere(t *testing.T) {
	a := ask(app(t, false, func(w http.ResponseWriter, _ *http.Request) { w.Header().Set("X-Frame-Options", "SAMEORIGIN") }))
	a.Elsewhere = true
	if _, err := (&Service{}).Open(context.Background(), a); err != ErrRefused {
		t.Fatal(err)
	}
}
