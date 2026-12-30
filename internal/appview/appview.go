// Package appview lets the web page of a Docker app appear in a window of the desktop.
//
// Apps of this server are passed on through a port of their own. Many apps forbid other pages to show them in a frame;
// that port allows it for the desktop and nobody else. It also adds the script to their pages that the Back and Forward
// buttons of the window need, see history.go. The port is not the desktop's, so the page can't reach the desktop.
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
	doors map[string]*door // by the address of the app, see Ask.key
}

// Page is where a window finds the app. Port is 0 if that is the app's own address.
type Page struct {
	Port    int  `json:"port"`
	Reached bool `json:"reached"` // the browser has connected to the port
	Direct  bool `json:"direct"`  // the app's own address would do too, if a firewall blocks the port
}

// Ask is what a window wants to show.
type Ask struct {
	Name      string   // of the app, for a port that stays the same
	URL       *url.URL // as this server reaches it
	Elsewhere bool     // not an app of this server: it is only looked at
	Bind      string   // the address of this server to listen on
	Desktop   string   // origin of the desktop
	From      string   // address of the browser
	Cert      *tls.Config
}

func (a Ask) key() string { return a.URL.Scheme + "://" + a.URL.Host + " " + a.Bind }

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

// Open finds out how a window can show an app, and opens a port for it.
func (s *Service) Open(ctx context.Context, a Ask) (Page, error) {
	s.mu.Lock()
	d := s.doors[a.key()]
	s.mu.Unlock()
	if d != nil {
		return d.asked(a), nil
	}
	how := make(chan manner, 1)
	if !a.Elsewhere {
		go func() { how <- probe(ctx, a) }()
	}
	free, err := open(ctx, a.URL)
	var cert *tls.CertificateVerificationError
	switch {
	case a.Elsewhere && err != nil:
		return Page{}, err
	case a.Elsewhere && !free:
		return Page{}, ErrRefused
	case a.Elsewhere:
		return Page{Reached: true}, nil
	case err != nil && !errors.As(err, &cert): // a certificate of its own can't be accepted in a frame
		return Page{}, errors.New("the app doesn't answer yet; try again in a moment")
	}
	m := <-how
	s.mu.Lock()
	defer s.mu.Unlock()
	if d = s.doors[a.key()]; d == nil {
		if d, err = s.listen(a, m, free); err != nil {
			if free {
				return Page{Reached: true}, nil
			}
			return Page{}, err
		}
	}
	return d.asked(a), nil
}

// manner is how an app wants to be asked. Some refuse requests that were passed on, or addresses they don't know.
type manner struct {
	plain bool // without saying that it was passed on
	own   bool // with the address of the app rather than the one of the door
}

// probe looks for a manner that the app accepts, if it would accept the browser itself.
func probe(ctx context.Context, a Ask) manner {
	ctx, cancel := context.WithTimeout(ctx, 8*time.Second)
	defer cancel()
	desktop, err := url.Parse(a.Desktop)
	if err != nil {
		return manner{}
	}
	c := &http.Client{Transport: &http.Transport{DisableKeepAlives: true, TLSClientConfig: &tls.Config{InsecureSkipVerify: true}},
		CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	accepts := func(m manner) bool {
		r, err := http.NewRequestWithContext(ctx, "GET", a.URL.String(), nil)
		if err != nil {
			return false
		}
		r.Header.Set("Accept", "text/html,*/*")
		r.Host = net.JoinHostPort(desktop.Hostname(), strconv.Itoa(firstPort))
		if m.own {
			r.Host = own(r.Host, a.URL)
		}
		if !m.plain {
			r.Header.Set("X-Forwarded-For", "127.0.0.1")
			r.Header.Set("X-Forwarded-Host", r.Host)
			r.Header.Set("X-Forwarded-Proto", desktop.Scheme)
		}
		res, err := c.Do(r)
		if err != nil {
			return false
		}
		res.Body.Close()
		return res.StatusCode < 400
	}
	if accepts(manner{}) {
		return manner{}
	}
	for _, m := range []manner{{plain: true}, {plain: true, own: true}} {
		if accepts(m) {
			return m
		}
	}
	return manner{}
}

// own is the address of the app for someone who found the door at here.
func own(here string, app *url.URL) string {
	host, _, err := net.SplitHostPort(here)
	if err != nil {
		host = here
	}
	if app.Port() == "" {
		return host
	}
	return net.JoinHostPort(host, app.Port())
}

// door passes on what comes to one port.
type door struct {
	port   int
	secure bool
	direct bool
	manner manner

	mu       sync.Mutex
	desktops []string        // their origins
	reached  map[string]bool // by the addresses of browsers
	last     time.Time
}

func (d *door) asked(a Ask) Page {
	d.mu.Lock()
	defer d.mu.Unlock()
	if !slices.Contains(d.desktops, a.Desktop) {
		d.desktops = append(d.desktops, a.Desktop)
	}
	d.last = time.Now()
	// A computer can have several addresses, so only where there is another way is it worth being exact.
	return Page{Port: d.port, Reached: d.reached[a.From] || (!d.direct && len(d.reached) > 0), Direct: d.direct}
}

// listen opens a port that depends on the name, so that the page finds again what it saved in the browser.
func (s *Service) listen(a Ask, how manner, direct bool) (*door, error) {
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
		d := &door{port: port, secure: a.Cert != nil, direct: direct, manner: how, reached: map[string]bool{}, last: time.Now()}
		srv := &http.Server{Handler: d.handler(a.URL), ReadHeaderTimeout: 10 * time.Second, ErrorLog: log.New(io.Discard, "", 0)}
		key := a.key()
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

// hereKey has the address the browser used, in the context of a request.
type hereKey struct{}

func (d *door) origin(host string) string {
	if d.secure {
		return "https://" + host
	}
	return "http://" + host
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
			if !d.manner.plain {
				r.SetXForwarded()
			}
			r.Out.Host = r.In.Host // so that the app makes links that lead here
			if d.manner.own {
				r.Out.Host = own(r.In.Host, app)
				for _, k := range []string{"Origin", "Referer"} {
					if v, ok := strings.CutPrefix(r.In.Header.Get(k), d.origin(r.In.Host)); ok {
						r.Out.Header.Set(k, app.Scheme+"://"+r.Out.Host+v)
					}
				}
			}
			if isPage(r.In) {
				// Always the whole page and unpacked, as the script is put into it.
				for _, k := range []string{"Accept-Encoding", "If-None-Match", "If-Modified-Since"} {
					r.Out.Header.Del(k)
				}
			}
		},
		ModifyResponse: func(res *http.Response) error {
			here := res.Request.Context().Value(hereKey{}).(string)
			d.adapt(res.Header, here, app.Port())
			if isPage(res.Request) {
				addScript(res, d.origin(here))
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
			http.Error(w, "The app doesn't answer: "+err.Error(), http.StatusBadGateway)
		},
	}
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		from, _, _ := net.SplitHostPort(r.RemoteAddr)
		d.mu.Lock()
		d.reached[from] = true
		d.mu.Unlock()
		if r.URL.Path == scriptPath {
			w.Header().Set("Content-Type", "text/javascript; charset=utf-8")
			w.Header().Set("Cache-Control", "max-age=3600")
			io.WriteString(w, script)
			return
		}
		p.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), hereKey{}, r.Host)))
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
