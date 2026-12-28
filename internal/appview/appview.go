// Package appview lets the web page of a Docker app appear in a window of the desktop.
//
// Many apps forbid other pages to show them in a frame. Those are passed on through a port of their own, which allows
// it for the desktop and nobody else. The port is not the desktop's, so the page can't reach the desktop.
package appview

import (
	"context"
	"crypto/tls"
	"errors"
	"hash/fnv"
	"io"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	firstPort = 9600
	ports     = 400
	unused    = 3 * time.Minute // the windows ask again more often than that
)

// ErrRefused is the answer for a page elsewhere that doesn't want to be in a window.
var ErrRefused = errors.New("this page doesn't allow to be shown in a window")

type Service struct {
	mu    sync.Mutex
	doors map[string]*door // by the address of the app
}

// Page is where a window finds the app. Port is 0 if that is the app's own address.
type Page struct {
	Port    int  `json:"port"`
	Reached bool `json:"reached"` // something has connected to the port
}

// Ask is what a window wants to show.
type Ask struct {
	Name      string   // of the app, for a port that stays the same
	URL       *url.URL // as this server reaches it
	Elsewhere bool     // not an app of this server: it is only looked at
	Bind      string   // the address of this server to listen on
	Desktop   string   // origin of the desktop
	Cert      *tls.Config
}

// allows reports whether every page may show this one in a frame.
func allows(h http.Header) bool {
	if h.Get("X-Frame-Options") != "" {
		return false
	}
	for _, v := range h.Values("Content-Security-Policy") {
		for d := range strings.SplitSeq(v, ";") {
			if name, value, _ := strings.Cut(strings.TrimSpace(d), " "); strings.EqualFold(name, "frame-ancestors") && strings.TrimSpace(value) != "*" {
				return false
			}
		}
	}
	return true
}

// open reports whether the browser can show the page by itself.
func open(ctx context.Context, u *url.URL) (bool, error) {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	free := true
	c := &http.Client{Transport: &http.Transport{DisableKeepAlives: true}, CheckRedirect: func(r *http.Request, via []*http.Request) error {
		free = free && allows(r.Response.Header)
		if len(via) > 5 || r.URL.Port() != u.Port() || r.URL.Hostname() != u.Hostname() {
			return http.ErrUseLastResponse
		}
		return nil
	}}
	r, err := http.NewRequestWithContext(ctx, "GET", u.String(), nil)
	if err != nil {
		return false, err
	}
	res, err := c.Do(r)
	if err != nil {
		return false, err
	}
	res.Body.Close()
	return free && allows(res.Header), nil
}

// Open finds out how a window can show an app, and opens a port for it if needed.
func (s *Service) Open(ctx context.Context, a Ask) (Page, error) {
	s.mu.Lock()
	d := s.doors[a.URL.String()+a.Bind]
	s.mu.Unlock()
	if d == nil {
		free, err := open(ctx, a.URL)
		var cert *tls.CertificateVerificationError
		switch {
		case free:
			return Page{Reached: true}, nil
		case a.Elsewhere && err != nil:
			return Page{}, err
		case a.Elsewhere:
			return Page{}, ErrRefused
		case err != nil && !errors.As(err, &cert): // a certificate of its own can't be accepted in a frame
			return Page{}, errors.New("the app doesn't answer yet; try again in a moment")
		}
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if d = s.doors[a.URL.String()+a.Bind]; d == nil {
		var err error
		if d, err = s.listen(a); err != nil {
			return Page{}, err
		}
	}
	return d.asked(a.Desktop), nil
}

// door passes on what comes to one port.
type door struct {
	port   int
	secure bool

	mu       sync.Mutex
	desktops []string // their origins
	reached  bool
	last     time.Time
}

func (d *door) asked(desktop string) Page {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Contains(d.desktops, desktop) {
		d.desktops = append(d.desktops, desktop)
	}
	d.last = time.Now()
	return Page{Port: d.port, Reached: d.reached}
}

// listen opens a port that depends on the name, so that the page finds again what it saved in the browser.
func (s *Service) listen(a Ask) (*door, error) {
	h := fnv.New32a()
	io.WriteString(h, a.Name)
	start := int(h.Sum32() % ports)
	for i := range ports {
		port := firstPort + (start+i)%ports
		l, err := net.Listen("tcp", net.JoinHostPort(a.Bind, strconv.Itoa(port)))
		if err != nil {
			continue
		}
		if a.Cert != nil {
			l = tls.NewListener(l, a.Cert)
		}
		d := &door{port: port, secure: a.Cert != nil, last: time.Now()}
		srv := &http.Server{Handler: d.handler(a.URL), ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
		key := a.URL.String() + a.Bind
		if s.doors == nil {
			s.doors = map[string]*door{}
		}
		s.doors[key] = d
		go srv.Serve(l)
		go func() {
			for range time.Tick(unused / 6) {
				s.mu.Lock()
				d.mu.Lock()
				old := time.Since(d.last) > unused
				d.mu.Unlock()
				if old {
					delete(s.doors, key)
				}
				s.mu.Unlock()
				if old {
					srv.Close()
					return
				}
			}
		}()
		return d, nil
	}
	return nil, errors.New("no port is free for this window")
}

func (d *door) handler(app *url.URL) http.Handler {
	root := &url.URL{Scheme: app.Scheme, Host: app.Host}
	p := &httputil.ReverseProxy{
		FlushInterval: -1,
		ErrorLog:      log.New(io.Discard, "", 0),
		// It is this server, so nothing comes in between that a certificate would protect from.
		Transport: &http.Transport{TLSClientConfig: &tls.Config{InsecureSkipVerify: true}, MaxIdleConnsPerHost: 16, IdleConnTimeout: time.Minute},
		Rewrite: func(r *httputil.ProxyRequest) {
			r.SetURL(root)
			r.SetXForwarded()
			r.Out.Host = r.In.Host // so that the app makes links that lead here
		},
		ModifyResponse: func(res *http.Response) error {
			d.adapt(res.Header, res.Request.Host, app.Port())
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			http.Error(w, "The app doesn't answer: "+err.Error(), http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		d.mu.Lock()
		d.reached = true
		d.mu.Unlock()
		p.ServeHTTP(w, r)
	})
}

// adapt changes what would keep the page from working in the window. here is the address the browser used.
func (d *door) adapt(h http.Header, here, port string) {
	h.Del("X-Frame-Options")
	h.Del("Strict-Transport-Security") // it would be for every port of this server
	policies := h.Values("Content-Security-Policy")
	h.Del("Content-Security-Policy")
	for _, v := range policies {
		var keep []string
		for part := range strings.SplitSeq(v, ";") {
			name, _, _ := strings.Cut(strings.TrimSpace(part), " ")
			if name != "" && !strings.EqualFold(name, "frame-ancestors") && (d.secure || !strings.EqualFold(name, "upgrade-insecure-requests")) {
				keep = append(keep, strings.TrimSpace(part))
			}
		}
		if len(keep) > 0 {
			h.Add("Content-Security-Policy", strings.Join(keep, "; "))
		}
	}
	d.mu.Lock()
	h.Add("Content-Security-Policy", "frame-ancestors 'self' "+strings.Join(d.desktops, " "))
	d.mu.Unlock()
	if to, err := url.Parse(h.Get("Location")); err == nil && to.Host != "" && to.Port() == port && to.Host != here {
		to.Host, to.Scheme = here, "http"
		if d.secure {
			to.Scheme = "https"
		}
		h.Set("Location", to.String())
	}
	if !d.secure {
		cookies := h.Values("Set-Cookie")
		h.Del("Set-Cookie")
		for _, c := range cookies {
			parts := slices.DeleteFunc(strings.Split(c, ";"), func(p string) bool {
				p = strings.ToLower(strings.TrimSpace(p))
				return p == "secure" || p == "samesite=none" || p == "partitioned"
			})
			h.Add("Set-Cookie", strings.Join(parts, ";"))
		}
	}
}
