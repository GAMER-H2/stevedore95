package appview

import (
	"context"
	"io"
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
	return Ask{Name: "app", URL: u, Bind: "127.0.0.1", Desktop: "http://server"}
}

func TestShownByItself(t *testing.T) {
	s := &Service{}
	u := app(t, false, func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Security-Policy", "default-src 'self'; frame-ancestors *")
	})
	if p, err := s.Open(context.Background(), ask(u)); err != nil || p.Port != 0 {
		t.Fatal(p, err)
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
