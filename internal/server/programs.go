package server

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"io"
	"io/fs"
	"log"
	"net/http"
	"net/http/httputil"
	"net/url"
	"path"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/programs"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

// The page of a program runs in a frame without access to the desktop: the
// browser gives it an origin of its own ("sandbox"), so it can't read the login
// token. Its files come from an address that only this user's desktop knows.

const pageCSP = "sandbox allow-scripts allow-forms allow-modals allow-popups allow-popups-to-escape-sandbox allow-downloads allow-pointer-lock; frame-ancestors 'self'; object-src 'none'"

type pagePass struct {
	user, login, program string
}

type pagePasses struct {
	mu   sync.Mutex
	list map[string]pagePass
}

// programView is what the desktop needs to know about a program.
type programView struct {
	store.Manifest
	Source    string    `json:"source"`
	Installed time.Time `json:"installed"`
	State     string    `json:"state"` // of its service
}

func (s *Server) programViews(u *store.User) []programView {
	out := []programView{}
	for _, p := range s.Store.Get().Programs {
		if !p.For(u) {
			continue
		}
		v := programView{Manifest: p.Manifest, Source: p.Source, Installed: p.Installed}
		v.State, _ = s.Programs.State(p.ID)
		if !u.IsAdmin() {
			v.Source, v.Service, v.Install, v.Uninstall = "", nil, "", ""
		}
		out = append(out, v)
	}
	slices.SortFunc(out, func(a, b programView) int { return strings.Compare(strings.ToLower(a.Name), strings.ToLower(b.Name)) })
	return out
}

// program finds an installed program that the user may use.
func (s *Server) program(u *store.User, id string) (store.Program, error) {
	p, ok := s.Store.Get().Programs[id]
	if !ok || !p.For(u) {
		return p, apiError{http.StatusNotFound, programs.ErrNone.Error()}
	}
	return p, nil
}

func (s *Server) lookProgram(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Source string }](r)
	if err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Minute)
	defer cancel()
	return s.Programs.Look(ctx, in.Source)
}

func (s *Server) installProgram(_ http.ResponseWriter, r *http.Request) (any, error) {
	in, err := body[struct{ Token string }](r)
	if err != nil {
		return nil, err
	}
	m, install, err := s.Programs.Take(in.Token)
	if err != nil {
		return nil, err
	}
	log.Printf("program %s %s is installed by %s", m.ID, m.Version, who(r).Name)
	key := "program:" + m.ID
	if len(m.Packages) > 0 {
		key = "packages"
	}
	return s.Jobs.Start("Installing "+m.Name, key, install)
}

func (s *Server) removeProgram(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := s.program(who(r), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	log.Printf("program %s is removed by %s", p.ID, who(r).Name)
	return s.Jobs.Start("Removing "+p.Name, "program:"+p.ID, func(ctx context.Context, w io.Writer) error {
		return s.Programs.Remove(ctx, w, p.ID, r.FormValue("data") == "1")
	})
}

func (s *Server) programLog(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := s.program(who(r), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	state, text := s.Programs.State(p.ID)
	return map[string]string{"state": state, "log": text}, nil
}

// openProgram makes the address for the program's window.
func (s *Server) openProgram(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := s.program(who(r), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	if p.Window == nil {
		return nil, bad("this program has no window of its own")
	}
	s.pages.mu.Lock()
	defer s.pages.mu.Unlock()
	pass := pagePass{who(r).ID, digest(bearer(r)), p.ID}
	for t, x := range s.pages.list {
		if x == pass {
			return pageAddress(t, p), nil
		}
	}
	if s.pages.list == nil || len(s.pages.list) > 5000 {
		s.pages.list = map[string]pagePass{}
	}
	t := rand.Text()
	s.pages.list[t] = pass
	return pageAddress(t, p), nil
}

func pageAddress(token string, p store.Program) map[string]string {
	return map[string]string{"url": "/program/" + token + "/" + (&url.URL{Path: path.Base(p.Window.Page)}).EscapedPath()}
}

// opened finds who a page belongs to. It stops working when the user logs off,
// loses access, or the program is removed.
func (s *Server) opened(token string) (*store.User, store.Program, bool) {
	s.pages.mu.Lock()
	x, ok := s.pages.list[token]
	s.pages.mu.Unlock()
	if !ok {
		return nil, store.Program{}, false
	}
	c := s.Store.Get()
	u := c.User(x.user)
	l, in := c.Logins[x.login]
	p, ok := c.Programs[x.program]
	return u, p, ok && u != nil && in && time.Now().Before(l.Expires) && p.Window != nil && p.For(u)
}

func (s *Server) programPage(w http.ResponseWriter, r *http.Request) {
	h := w.Header()
	guard := func(h http.Header) {
		h.Set("Content-Security-Policy", pageCSP)
		h.Set("Access-Control-Allow-Origin", "*") // its origin has no name; the address is the secret
		h.Set("Access-Control-Expose-Headers", "*")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("X-Content-Type-Options", "nosniff")
		for _, x := range []string{"Set-Cookie", "Clear-Site-Data", "Access-Control-Allow-Credentials", "X-Frame-Options"} {
			h.Del(x)
		}
	}
	guard(h)
	u, p, ok := s.opened(r.PathValue("token"))
	if !ok {
		http.Error(w, "This window is out of date. Close it and open the program again.", http.StatusForbidden)
		return
	}
	if r.Method == http.MethodOptions {
		h.Set("Access-Control-Allow-Methods", "GET, HEAD, POST, PUT, PATCH, DELETE")
		h.Set("Access-Control-Allow-Headers", r.Header.Get("Access-Control-Request-Headers"))
		h.Set("Access-Control-Max-Age", "600")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	name := r.PathValue("path")
	if rest, ok := strings.CutPrefix(name, "service/"); ok || name == "service" {
		if p.Service == nil {
			http.Error(w, "this program has no service", http.StatusNotFound)
			return
		}
		proxy := httputil.ReverseProxy{
			Rewrite: func(x *httputil.ProxyRequest) {
				x.Out.URL.Scheme, x.Out.URL.Host, x.Out.Host = "http", "program", "program"
				x.Out.URL.Path, x.Out.URL.RawPath = "/"+rest, ""
				for k := range x.Out.Header {
					if strings.HasPrefix(k, "X-Stevedore95-") || k == "Authorization" || k == "Cookie" {
						x.Out.Header.Del(k)
					}
				}
				x.Out.Header.Set("X-Stevedore95-User", url.PathEscape(u.Name))
				x.Out.Header.Set("X-Stevedore95-User-Id", u.ID)
				x.Out.Header.Set("X-Stevedore95-Admin", map[bool]string{true: "yes", false: "no"}[u.IsAdmin()])
			},
			Transport:      s.Programs.Transport(p.ID),
			FlushInterval:  -1,
			ModifyResponse: func(res *http.Response) error { guard(res.Header); return nil },
			ErrorHandler: func(w http.ResponseWriter, _ *http.Request, err error) {
				guard(w.Header())
				http.Error(w, "the program's service doesn't answer: "+err.Error(), http.StatusBadGateway)
			},
			ErrorLog: log.New(io.Discard, "", 0),
		}
		for k := range h { // the answer has its own
			if strings.HasPrefix(k, "Access-Control-") || k == "Content-Security-Policy" || k == "Referrer-Policy" || k == "X-Content-Type-Options" {
				h.Del(k)
			}
		}
		proxy.ServeHTTP(w, r)
		return
	}
	if r.Method != http.MethodGet && r.Method != http.MethodHead {
		http.Error(w, "only the program's service can do that", http.StatusMethodNotAllowed)
		return
	}
	f, err := s.Programs.File(p, filepath.FromSlash(path.Clean(name)))
	if err == nil {
		defer f.Close()
		var st fs.FileInfo
		if st, err = f.Stat(); err == nil && st.Mode().IsRegular() {
			h.Set("Cache-Control", "no-cache")
			http.ServeContent(w, r, path.Base(name), st.ModTime(), f)
			return
		}
	}
	http.Error(w, "there is no such file in this program", http.StatusNotFound)
}

func (s *Server) programSaved(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := s.program(who(r), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	raw, err := s.Programs.Saved(p.ID, who(r).ID)
	return json.RawMessage(raw), err
}

func (s *Server) saveProgram(_ http.ResponseWriter, r *http.Request) (any, error) {
	p, err := s.program(who(r), r.PathValue("id"))
	if err != nil {
		return nil, err
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var v map[string]json.RawMessage
	if err := json.Unmarshal(raw, &v); err != nil || v == nil {
		return nil, bad("bad request: this must be an object")
	}
	return nil, s.Programs.Save(p.ID, who(r).ID, raw)
}

// programCommand is what runs in the terminal window of a program.
func (s *Server) programTerminal(u *store.User, id string) (store.Program, error) {
	p, err := s.program(u, id)
	if err == nil && p.Terminal == "" {
		err = errors.New("this program doesn't run in a terminal")
	}
	return p, err
}
