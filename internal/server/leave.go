package server

import (
	"crypto/rand"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// An update of Stevedore95 and a restart of the server end what everybody is doing. Other admins who have the desktop open
// have to agree, except when the owner decides.

const (
	askFor   = 2 * time.Minute
	agreedTo = 5 * time.Minute
)

type ask struct {
	id, what string
	by       string // a user
	page     *visitor
	agreed   map[string]bool
	refused  string // the name of who did
	until    time.Time
	timer    *time.Timer
}

var stops = []string{"update", "reboot", "poweroff"}

// admins are the others with the desktop open who have a say.
func (s *Server) admins(but string) []string {
	c, out := s.Store.Get(), []string{}
	s.each(func(p *visitor) {
		if u := c.User(p.user); u != nil && u.IsAdmin() && u.ID != but && !slices.Contains(out, u.ID) {
			out = append(out, u.ID)
		}
	})
	return out
}

func (s *Server) names(ids []string) []string {
	c, out := s.Store.Get(), []string{}
	for _, id := range ids {
		if u := c.User(id); u != nil {
			out = append(out, u.Name)
		}
	}
	slices.Sort(out)
	return out
}

type onNow struct {
	Name  string `json:"name"`
	Role  string `json:"role"`
	Where string `json:"where"`
}
type runningNow struct {
	Name  string   `json:"name"`
	Where string   `json:"where"`
	What  []string `json:"what"`
	Mine  bool     `json:"mine"`
}

// affected tells who would be cut off.
func (s *Server) affected(_ http.ResponseWriter, r *http.Request) (any, error) {
	c, me := s.Store.Get(), who(r)
	people, running := []onNow{}, []runningNow{}
	s.each(func(p *visitor) {
		if u := c.User(p.user); u != nil && u.ID != me.ID {
			people = append(people, onNow{u.Name, u.Role, p.name})
		}
	})
	slices.SortFunc(people, func(a, b onNow) int { return strings.Compare(a.Name+a.Where, b.Name+b.Where) })
	for _, v := range s.Desks.List() {
		if u := c.User(v.User); u != nil && len(v.Running) > 0 {
			running = append(running, runningNow{u.Name, v.Name, v.Running, u.ID == me.ID})
		}
	}
	return map[string]any{"people": people, "running": running, "ask": s.names(s.admins(me.ID))}, nil
}

// view is what the page that asked gets. The caller holds the lock.
func (s *Server) view(a *ask, waiting []string) note {
	return note{"t": "asking", "id": a.id, "waiting": s.names(waiting), "refused": a.refused, "ok": a.refused == "" && len(waiting) == 0, "until": time.Until(a.until).Milliseconds()}
}

// ask starts asking the other admins, or stops it if what is empty.
func (s *Server) ask(p *visitor, what string) {
	s.unask(func(a *ask) bool { return a.page == p })
	u := s.user(p.user)
	if u == nil || !u.IsAdmin() || !slices.Contains(stops, what) {
		return
	}
	a := &ask{id: rand.Text(), what: what, by: p.user, page: p, agreed: map[string]bool{}, until: time.Now().Add(askFor)}
	s.live.mu.Lock()
	s.live.asks[a.id] = a
	a.timer = time.AfterFunc(askFor, func() { s.decide(a, "", "", false) })
	s.live.mu.Unlock()
	s.each(func(x *visitor) { s.askOf(x, a) })
	s.decide(a, "", "", true)
}

func (s *Server) askOf(p *visitor, a *ask) {
	s.live.mu.Lock()
	over := a.agreed[p.user] || a.refused != ""
	s.live.mu.Unlock()
	by, u := s.user(a.by), s.user(p.user)
	if by == nil || u == nil || !u.IsAdmin() || p.user == a.by || over {
		return
	}
	p.send(note{"t": "asked", "id": a.id, "what": a.what, "by": by.Name, "until": time.Until(a.until).Milliseconds()})
}

// decide looks at where a question stands, after an answer or when somebody came or left. At the end of the time, those who
// said nothing are taken to refuse.
func (s *Server) decide(a *ask, user, name string, ok bool) {
	waiting := s.admins(a.by)
	s.live.mu.Lock()
	if s.live.asks[a.id] != a || a.refused != "" {
		s.live.mu.Unlock()
		return
	}
	if user != "" && ok {
		a.agreed[user] = true
	}
	waiting = slices.DeleteFunc(waiting, func(id string) bool { return a.agreed[id] })
	switch {
	case user != "" && !ok:
		a.refused = name
	case user == "" && !ok && len(waiting) > 0:
		a.refused = strings.Join(s.names(waiting), ", ")
	}
	out := s.view(a, waiting)
	over := a.refused != "" || len(waiting) == 0
	if over {
		a.timer.Stop()
		a.until = time.Now().Add(agreedTo)
	}
	s.live.mu.Unlock()
	a.page.send(out)
	s.each(func(p *visitor) {
		if p.user != a.by && (over || p.user == user) {
			p.send(note{"t": "asked", "id": a.id, "what": ""})
		}
	})
}

func (s *Server) answer(p *visitor, id string, ok bool) {
	u := s.user(p.user)
	s.live.mu.Lock()
	a := s.live.asks[id]
	s.live.mu.Unlock()
	if a != nil && u != nil && u.IsAdmin() && u.ID != a.by {
		s.decide(a, u.ID, u.Name, ok)
	}
}

func (s *Server) unask(which func(*ask) bool) {
	s.live.mu.Lock()
	gone := []*ask{}
	for id, a := range s.live.asks {
		if which(a) {
			a.timer.Stop()
			delete(s.live.asks, id)
			gone = append(gone, a)
		}
	}
	s.live.mu.Unlock()
	for _, a := range gone {
		s.each(func(p *visitor) {
			if p.user != a.by {
				p.send(note{"t": "asked", "id": a.id, "what": ""})
			}
		})
	}
}

func (s *Server) open() []*ask {
	s.live.mu.Lock()
	defer s.live.mu.Unlock()
	out := []*ask{}
	for _, a := range s.live.asks {
		if a.refused == "" {
			out = append(out, a)
		}
	}
	return out
}

// joined and left are called when a page comes or goes: an admin who just came has a say as well.
func (s *Server) joined(p *visitor) {
	for _, a := range s.open() {
		s.askOf(p, a)
		s.decide(a, "", "", true)
	}
}
func (s *Server) left(p *visitor) {
	s.unask(func(a *ask) bool { return a.page == p })
	for _, a := range s.open() {
		s.decide(a, "", "", true)
	}
}

// consent is part of a request that stops everything.
type consent struct {
	Consent string // the question that the others said yes to
	Force   bool   // only the owner
}

func (s *Server) mayStop(r *http.Request, what string, in consent) error {
	me := who(r)
	if _, local := r.Context().Value(peerKey{}).(int); local || in.Force && me.Role == store.Owner {
		return nil
	}
	waiting := s.admins(me.ID)
	s.live.mu.Lock()
	if a := s.live.asks[in.Consent]; a != nil && a.by == me.ID && a.what == what && a.refused == "" && time.Now().Before(a.until) {
		waiting = slices.DeleteFunc(waiting, func(id string) bool { return a.agreed[id] })
	}
	s.live.mu.Unlock()
	if len(waiting) > 0 {
		return apiError{http.StatusConflict, "these admins have to agree first: " + strings.Join(s.names(waiting), ", ")}
	}
	return nil
}

// optional reads a body that may be empty.
func optional[T any](r *http.Request) T {
	var v T
	json.NewDecoder(http.MaxBytesReader(nil, r.Body, 1<<20)).Decode(&v)
	return v
}
