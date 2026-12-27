package server

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// Sessions use a bearer token kept in the browser's localStorage, not a cookie.
// Browsers send cookies to every port on a host, so with cookies each container
// app opened from the desktop would receive a token that grants root here.
// localStorage is separate for each port.

const (
	sessionLife = 30 * 24 * time.Hour
	ticketLife  = 30 * time.Second
	maxFailures = 8
	failWindow  = 5 * time.Minute
)

type pass struct {
	user    string
	expires time.Time
}

type auth struct {
	store *store.Store
	cost  int

	mu       sync.Mutex
	tickets  map[string]pass
	failures map[string][]time.Time
	hashing  sync.Mutex // bcrypt is slow on purpose; run one at a time
}

func newAuth(s *store.Store, cost int) *auth {
	if cost == 0 {
		cost = 12
	}
	return &auth{store: s, cost: cost, tickets: map[string]pass{}, failures: map[string][]time.Time{}}
}

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

// user finds who a session token belongs to. Roles are read fresh every time,
// so taking away admin works at once.
func (a *auth) user(token string) *store.User {
	if token == "" {
		return nil
	}
	c := a.store.Get()
	l, ok := c.Logins[digest(token)]
	if !ok || time.Now().After(l.Expires) {
		return nil
	}
	return c.User(l.User)
}

func bearer(r *http.Request) string {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return t
}

type userKey struct{}

func withUser(r *http.Request, u *store.User) *http.Request {
	return r.WithContext(context.WithValue(r.Context(), userKey{}, u))
}

// who returns the logged-in user of a request that passed the login check.
func who(r *http.Request) *store.User { return r.Context().Value(userKey{}).(*store.User) }

func (a *auth) blocked(r *http.Request) bool {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	a.mu.Lock()
	defer a.mu.Unlock()
	recent := a.failures[ip][:0]
	for _, t := range a.failures[ip] {
		if time.Since(t) < failWindow {
			recent = append(recent, t)
		}
	}
	if len(recent) == 0 {
		delete(a.failures, ip)
	} else {
		a.failures[ip] = recent
	}
	return len(recent) >= maxFailures
}

func (a *auth) failed(r *http.Request) {
	ip, _, _ := net.SplitHostPort(r.RemoteAddr)
	a.mu.Lock()
	defer a.mu.Unlock()
	a.failures[ip] = append(a.failures[ip], time.Now())
}

func newSession(c *store.Config, user string) string {
	for k, l := range c.Logins {
		if time.Now().After(l.Expires) {
			delete(c.Logins, k)
		}
	}
	token := rand.Text() + rand.Text()
	c.Logins[digest(token)] = store.Login{User: user, Expires: time.Now().Add(sessionLife)}
	return token
}

// bcryptInput shortens passwords over bcrypt's 72-byte limit, so any length works.
func bcryptInput(password string) []byte {
	if len(password) > 72 {
		return []byte(digest(password))
	}
	return []byte(password)
}

func (a *auth) matches(u *store.User, password string) bool {
	a.hashing.Lock()
	defer a.hashing.Unlock()
	return bcrypt.CompareHashAndPassword([]byte(u.PasswordHash), bcryptInput(password)) == nil
}

func (a *auth) hash(password string) (string, error) {
	a.hashing.Lock()
	defer a.hashing.Unlock()
	return hashPassword(password, a.cost)
}

func hashPassword(password string, cost int) (string, error) {
	if password == "" {
		return "", errors.New("the password can't be blank")
	}
	h, err := bcrypt.GenerateFromPassword(bcryptInput(password), cost)
	return string(h), err
}

func (a *auth) setup(code, name, password string) (token string, err error) {
	h, err := a.hash(password)
	if err != nil {
		return "", err
	}
	err = a.store.Update(func(c *store.Config) error {
		if len(c.Users) > 0 {
			return errors.New("setup is already finished; log in instead")
		}
		want := c.SetupCode
		if want == "" || subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToUpper(strings.TrimSpace(code)))) != 1 {
			return errors.New("that setup code isn't right")
		}
		if name, err = c.FreeName(name, ""); err != nil {
			return err
		}
		u := store.NewUser(name, store.Owner, h)
		c.Users, c.SetupCode = []store.User{u}, ""
		token = newSession(c, u.ID)
		return nil
	})
	return token, err
}

var errBadLogin = errors.New("wrong user name or password")

func (a *auth) login(name, password string) (token string, err error) {
	c := a.store.Get()
	u := c.UserNamed(name)
	naming := c.Unnamed()
	if naming != nil { // set up before there were user names: pick one now
		u = naming
	}
	if u == nil || !a.matches(u, password) {
		if naming != nil {
			return "", errors.New("wrong password")
		}
		return "", errBadLogin
	}
	err = a.store.Update(func(c *store.Config) error {
		now := c.User(u.ID)
		if now == nil || now.PasswordHash != u.PasswordHash {
			return errBadLogin
		}
		if now.Name == "" {
			free, err := c.FreeName(name, now.ID)
			if err != nil {
				return err
			}
			now.Name = free
		}
		token = newSession(c, now.ID)
		return nil
	})
	return token, err
}

func (a *auth) logout(token string) error {
	return a.store.Update(func(c *store.Config) error { delete(c.Logins, digest(token)); return nil })
}

// changePassword also logs out the user's other browsers.
func (a *auth) changePassword(id, old, password string) (token string, err error) {
	c := a.store.Get()
	u := c.User(id)
	if u == nil || !a.matches(u, old) {
		return "", errors.New("the current password is wrong")
	}
	h, err := a.hash(password)
	if err != nil {
		return "", err
	}
	err = a.store.Update(func(c *store.Config) error {
		u := c.User(id)
		if u == nil {
			return errors.New("this account no longer exists")
		}
		u.PasswordHash = h
		c.EndSessions(id)
		token = newSession(c, id)
		return nil
	})
	return token, err
}

// ticket makes a single-use pass for requests that can't carry a header:
// WebSockets and downloads.
func (a *auth) ticket(user string) string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, p := range a.tickets {
		if time.Now().After(p.expires) {
			delete(a.tickets, k)
		}
	}
	t := rand.Text()
	a.tickets[t] = pass{user, time.Now().Add(ticketLife)}
	return t
}

func (a *auth) redeem(t string) *store.User {
	a.mu.Lock()
	p, ok := a.tickets[t]
	delete(a.tickets, t)
	a.mu.Unlock()
	if !ok || time.Now().After(p.expires) {
		return nil
	}
	c := a.store.Get()
	return c.User(p.user)
}

// EnsureSetupCode returns the code needed to create the first account, or "" if
// there already is one. Without it, anyone on the network could claim a fresh install.
func EnsureSetupCode(s *store.Store) (string, error) {
	var code string
	err := s.Update(func(c *store.Config) error {
		if len(c.Users) > 0 {
			return nil
		}
		if c.SetupCode == "" {
			c.SetupCode = rand.Text()[:10]
		}
		code = c.SetupCode
		return nil
	})
	return code, err
}

// ResetPassword gives an account a new password, for the recovery command. A
// blank one becomes a random password, which is returned.
func ResetPassword(s *store.Store, name, password string) (string, error) {
	if password == "" {
		password = strings.ToLower(rand.Text()[:10])
	}
	h, err := hashPassword(password, bcrypt.DefaultCost)
	if err != nil {
		return "", err
	}
	return password, s.Update(func(c *store.Config) error {
		u := c.UserNamed(name)
		if u == nil && strings.EqualFold(name, store.Owner) {
			u = c.TheOwner()
		}
		if u == nil {
			return errors.New("there is no user called " + name + "; \"stevedore95 users\" shows them all")
		}
		u.PasswordHash = h
		c.EndSessions(u.ID)
		return nil
	})
}
