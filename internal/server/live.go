package server

import (
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"log"
	"net/http"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/GAMER-H2/stevedore95/internal/desks"
	"github.com/GAMER-H2/stevedore95/internal/docs"
	"github.com/GAMER-H2/stevedore95/internal/files"
	"github.com/GAMER-H2/stevedore95/internal/store"
	"github.com/GAMER-H2/stevedore95/internal/watch"
)

// Each open desktop has one connection for everything that happens while it is open: it keeps its windows here, shares the
// texts in Notepad, hears about changes in folders, and is asked before the server goes away.

const (
	handover = 1500 * time.Millisecond // for the windows of a tab whose place another one takes
	maxQueue = 5000
)

// live is everybody who has the desktop open.
type live struct {
	mu    sync.Mutex
	pages map[*visitor]bool
	last  map[string]string      // the tab that had a session last
	turns map[string]*sync.Mutex // one tab at a time can take a session over
	next  int
	asks  map[string]*ask
}

// visitor is a desktop in a browser.
type visitor struct {
	s                         *Server
	id, user, login, tab, key string
	desk, name                string
	end                       func()
	over                      chan struct{}

	mu       sync.Mutex
	queue    [][]byte
	wake     chan struct{}
	empty    bool
	replaced bool
	watching map[string]func()
}

// send never waits. A page that doesn't take anything any more is cut off, and comes back for the rest.
func (p *visitor) send(v any) {
	raw, err := json.Marshal(v)
	if err != nil {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.queue = append(p.queue, raw); len(p.queue) > maxQueue {
		p.end()
	}
	select {
	case p.wake <- struct{}{}:
	default:
	}
}

type note map[string]any

// startLive prepares what the connections share.
func (s *Server) startLive() {
	s.live.pages, s.live.last, s.live.turns, s.live.asks = map[*visitor]bool{}, map[string]string{}, map[string]*sync.Mutex{}, map[string]*ask{}
	keep := func() bool { return !s.Store.Get().Settings.EndSessions }
	s.Watch = &watch.Service{}
	s.Docs = &docs.Service{Files: s.Files, Watch: s.Watch, Dir: filepath.Join(s.Data, "texts"), Keep: keep, Who: func(id string) (string, string) {
		c := s.Store.Get()
		if u := c.User(id); u != nil {
			return u.Name, u.Prefs.NameColour
		}
		return "", ""
	}}
	s.Desks = &desks.Service{Dir: filepath.Join(s.Data, "sessions"), Keep: keep, Days: func() int { return s.Store.Get().Settings.Fill().SessionDays }, Gone: s.Docs.End}
	if err := errors.Join(s.Desks.Start(), s.Docs.Start()); err != nil {
		log.Printf("Sessions can't be kept: %v", err)
	}
	raw, _ := fs.ReadFile(s.Assets, "build.txt")
	s.build = strings.TrimSpace(string(raw))
}

// Flush saves sessions and unsaved texts before Stevedore95 stops.
func (s *Server) Flush() {
	s.Desks.Flush()
	s.Docs.Flush()
}

func (s *Server) user(id string) *store.User {
	c := s.Store.Get()
	return c.User(id)
}

// said is what a page sends. T tells which of these fields count.
type said struct {
	T string
	// desk: the windows, and the terminals and texts in them
	Rev          int64
	State        json.RawMessage
	Shells, Docs []string
	Empty        bool
	// dirs: the folders it shows
	Dirs []string
	// doc
	Op, Ref, ID, Path, Epoch, Text string
	Version, From, Cursor          int
	Changes                        []json.RawMessage
	// ask and answer
	What string
	OK   bool
}

func (s *Server) goLive(w http.ResponseWriter, r *http.Request) {
	u, login := s.auth.redeemed(r.FormValue("ticket"))
	if u == nil {
		http.Error(w, "please log in", http.StatusForbidden)
		return
	}
	machine, tab, name := r.FormValue("machine"), r.FormValue("tab"), r.FormValue("name")
	if machine == "" || tab == "" || len(machine) > 64 || len(tab) > 64 || len(name) > 100 {
		http.Error(w, "bad request", http.StatusBadRequest)
		return
	}
	ws, err := websocket.Accept(w, r, nil) // rejects other origins
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(desks.MaxState + 4<<20)
	keep := s.Desks.Keep()
	if !keep {
		machine += ":" + tab
	}
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()
	p := &visitor{s: s, user: u.ID, login: login, tab: tab, key: u.ID + "\n" + machine, name: name, end: cancel, over: make(chan struct{}), wake: make(chan struct{}, 1), watching: map[string]func(){}, empty: true}

	l := &s.live
	l.mu.Lock()
	turn := l.turns[p.key]
	if turn == nil {
		turn = &sync.Mutex{}
		l.turns[p.key] = turn
	}
	l.mu.Unlock()
	turn.Lock()
	l.mu.Lock()
	var old *visitor
	for x := range l.pages {
		if x.key == p.key {
			old = x
		}
	}
	last := l.last[p.key]
	l.mu.Unlock()
	if r.FormValue("again") == "1" && last != "" && last != tab {
		turn.Unlock()
		raw, _ := json.Marshal(note{"t": "taken"}) // while it was away, another tab took its place
		ws.Write(ctx, websocket.MessageText, raw)
		ws.Close(websocket.StatusNormalClosure, "taken")
		return
	}
	if old != nil {
		old.mu.Lock()
		old.replaced = true
		old.mu.Unlock()
		if old.tab != tab {
			old.send(note{"t": "taken"}) // it answers with its windows, and leaves
			select {
			case <-old.over:
			case <-time.After(handover):
			}
		}
		old.end()
		<-old.over
	}
	d := s.Desks.Open(u.ID, machine, name, login)
	p.desk = d.ID
	l.mu.Lock()
	l.next++
	p.id = "p" + strconv.Itoa(l.next)
	l.pages[p], l.last[p.key] = true, tab
	l.mu.Unlock()
	turn.Unlock()
	p.send(note{"t": "hello", "page": p.id, "session": d.ID, "rev": d.Rev, "state": d.State, "keep": keep, "build": s.build, "started": s.started})
	s.joined(p)

	defer func() {
		l.mu.Lock()
		delete(l.pages, p)
		l.mu.Unlock()
		p.mu.Lock()
		for _, stop := range p.watching {
			stop()
		}
		replaced, empty := p.replaced, p.empty
		p.mu.Unlock()
		s.Docs.Away(p.id + ".")
		if !replaced {
			s.Desks.Leave(p.desk, empty)
		}
		close(p.over)
		s.left(p)
	}()
	go func() {
		defer cancel()
		for {
			_, raw, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var m said
			if json.Unmarshal(raw, &m) == nil && !p.hear(m) {
				return
			}
		}
	}()
	go func() {
		defer cancel()
		for {
			p.mu.Lock()
			list := p.queue
			p.queue = nil
			p.mu.Unlock()
			for _, raw := range list {
				wctx, stop := context.WithTimeout(ctx, 30*time.Second)
				err := ws.Write(wctx, websocket.MessageText, raw)
				stop()
				if err != nil {
					return
				}
			}
			select {
			case <-p.wake:
			case <-ctx.Done():
				return
			}
		}
	}()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ping.C:
			pctx, stop := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			stop()
			if err != nil {
				return
			}
		}
	}
}

// hear does what a page asks for. It returns false when the page is done.
func (p *visitor) hear(m said) bool {
	s := p.s
	switch m.T {
	case "bye":
		return false
	case "desk":
		p.mu.Lock()
		p.empty = m.Empty
		p.mu.Unlock()
		if err := s.Desks.Save(p.desk, m.Rev, m.State, m.Shells); err != nil {
			p.send(note{"t": "unkept", "error": err.Error()})
		}
		s.Docs.Drop(p.desk, m.Docs)
	case "dirs":
		p.follow(m.Dirs)
	case "doc":
		if err := p.doc(m); err != nil {
			p.send(note{"t": "doc", "to": p.id + "." + m.Ref, "id": m.ID, "op": "failed", "what": m.Op, "error": err.Error()})
		}
	case "ask":
		s.ask(p, m.What)
	case "answer":
		s.answer(p, m.ID, m.OK)
	}
	return true
}

// follow reports changes in the folders that the page shows now.
func (p *visitor) follow(dirs []string) {
	u := p.s.user(p.user)
	if u == nil || len(dirs) > 300 {
		return
	}
	p.mu.Lock()
	defer p.mu.Unlock()
	for dir, stop := range p.watching {
		if !slices.Contains(dirs, dir) {
			stop()
			delete(p.watching, dir)
		}
	}
	for _, dir := range dirs {
		path, err := files.Clean(dir)
		if p.watching[dir] != nil || err != nil || allow(u, path, read) != nil {
			continue
		}
		p.watching[dir] = p.s.Watch.Dir(path, func() { p.send(note{"t": "dir", "path": dir}) })
	}
}

func (p *visitor) doc(m said) error {
	d, me := p.s.Docs, p.id+"."+m.Ref
	switch m.Op {
	case "open":
		return d.Join(&docs.Member{ID: me, Desk: p.desk, User: p.user, Send: p.send, May: func(path string, w bool) error {
			u := p.s.user(p.user)
			if u == nil {
				return errNoAccess
			}
			if w {
				return allow(u, path, write)
			}
			return allow(u, path, read)
		}}, docs.Open{ID: m.ID, Path: m.Path, Epoch: m.Epoch, Version: m.Version, Text: m.Text})
	case "push":
		return d.Push(m.ID, me, m.Version, m.Changes, m.From, m.Cursor)
	case "cursor":
		return d.Select(m.ID, me, m.Version, m.From, m.Cursor)
	case "save":
		return d.Save(m.ID, me, m.Path)
	case "load":
		return d.Load(m.ID, me)
	case "mine":
		return d.Mine(m.ID, me)
	case "leave":
		d.Leave(m.ID, me)
		return nil
	}
	return bad("unknown operation")
}

// each calls fn for every page, without the lock.
func (s *Server) each(fn func(*visitor)) {
	s.live.mu.Lock()
	all := []*visitor{}
	for p := range s.live.pages {
		all = append(all, p)
	}
	s.live.mu.Unlock()
	for _, p := range all {
		fn(p)
	}
}

// Sweep looks every few seconds at what isn't allowed any more or has run out.
func (s *Server) Sweep(now time.Time) {
	c := s.Store.Get()
	s.each(func(p *visitor) {
		if l, ok := c.Logins[p.loginNow()]; !ok || l.User != p.user || now.After(l.Expires) {
			p.send(note{"t": "out"})
			time.AfterFunc(time.Second, p.end)
		}
	})
	s.Docs.Check()
	s.Desks.Sweep(now, func(d desks.Desk, kind string) bool {
		u := c.User(d.User)
		return u != nil && (u.IsAdmin() || kind == "agent" && u.Agents)
	}, func(id string) bool { return c.User(id) != nil })
}

func (p *visitor) loginNow() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.login
}

// --- the list of sessions

type sessionView struct {
	desks.View
	UserName string   `json:"userName"`
	Current  bool     `json:"current"`
	May      bool     `json:"may"` // end it
	Unsaved  []string `json:"unsaved"`
}

// sessions are the user's own; admins see everybody's.
func (s *Server) sessions(_ http.ResponseWriter, r *http.Request) (any, error) {
	me, c, login := who(r), s.Store.Get(), digest(bearer(r))
	out := []sessionView{}
	for _, v := range s.Desks.List() {
		u := c.User(v.User)
		if u == nil || u.ID != me.ID && !me.IsAdmin() {
			continue
		}
		x := sessionView{View: v, UserName: u.Name, Current: v.Login == login, May: u.ID == me.ID || mayManage(me, u) == nil, Unsaved: []string{}}
		if u.ID == me.ID {
			x.Unsaved = s.Docs.Unsaved(v.ID)
		}
		x.Login, x.Machine = "", ""
		out = append(out, x)
	}
	return out, nil
}

// endSession logs a browser out and closes everything in it.
func (s *Server) endSession(_ http.ResponseWriter, r *http.Request) (any, error) {
	id, me := r.PathValue("id"), who(r)
	c := s.Store.Get()
	for _, v := range s.Desks.List() {
		if v.ID != id {
			continue
		}
		u := c.User(v.User)
		if u != nil && u.ID != me.ID {
			if !me.IsAdmin() {
				break // it doesn't exist for them
			}
			if err := mayManage(me, u); err != nil {
				return nil, err
			}
		}
		if v.Login == digest(bearer(r)) {
			return nil, bad("this is the session you are using; log off instead")
		}
		d, err := s.Desks.End(id)
		if err != nil {
			return nil, err
		}
		if err := s.Store.Update(func(c *store.Config) error { delete(c.Logins, d.Login); return nil }); err != nil {
			return nil, err
		}
		s.shut(func(p *visitor) bool { return p.desk == id })
		return nil, nil
	}
	return nil, apiError{http.StatusNotFound, desks.ErrNone.Error()}
}

// shut closes pages that were logged out.
func (s *Server) shut(which func(*visitor) bool) {
	s.each(func(p *visitor) {
		if which(p) {
			p.send(note{"t": "out"})
			time.AfterFunc(time.Second, p.end)
		}
	})
}

// logout ends the session with everything in it.
func (s *Server) logout(_ http.ResponseWriter, r *http.Request) (any, error) {
	login := digest(bearer(r))
	for _, v := range s.Desks.List() {
		if v.Login == login {
			s.Desks.End(v.ID)
		}
	}
	err := s.auth.logout(bearer(r))
	s.shut(func(p *visitor) bool { return p.loginNow() == login })
	return nil, err
}

// relogin is for a new password: this browser goes on, and others lose their terminals with their logins.
func (s *Server) relogin(user, old, now string) {
	s.each(func(p *visitor) {
		p.mu.Lock()
		if p.login == old {
			p.login = now
		}
		p.mu.Unlock()
	})
	s.Desks.Relogin(old, now)
	s.Desks.EndShells(func(d desks.Desk) bool { return d.User == user && d.Login != now })
}
