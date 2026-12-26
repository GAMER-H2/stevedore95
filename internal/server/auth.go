package server

import (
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

type auth struct {
	store *store.Store
	cost  int

	mu       sync.Mutex
	tickets  map[string]time.Time
	failures map[string][]time.Time
	hashing  sync.Mutex // bcrypt is slow on purpose; run one at a time
}

func newAuth(s *store.Store, cost int) *auth {
	if cost == 0 {
		cost = 12
	}
	return &auth{store: s, cost: cost, tickets: map[string]time.Time{}, failures: map[string][]time.Time{}}
}

func digest(s string) string {
	h := sha256.Sum256([]byte(s))
	return hex.EncodeToString(h[:])
}

func (a *auth) valid(token string) bool {
	if token == "" {
		return false
	}
	exp, ok := a.store.Get().Sessions[digest(token)]
	return ok && time.Now().Before(exp)
}

func bearer(r *http.Request) string {
	t, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer ")
	if !ok {
		return ""
	}
	return t
}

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

func newSession(c *store.Config) string {
	for k, exp := range c.Sessions {
		if time.Now().After(exp) {
			delete(c.Sessions, k)
		}
	}
	token := rand.Text() + rand.Text()
	c.Sessions[digest(token)] = time.Now().Add(sessionLife)
	return token
}

func (a *auth) checkPassword(password string) bool {
	a.hashing.Lock()
	defer a.hashing.Unlock()
	return bcrypt.CompareHashAndPassword([]byte(a.store.Get().PasswordHash), []byte(password)) == nil
}

func (a *auth) hash(password string) (string, error) {
	if len(password) < 8 {
		return "", errors.New("use at least 8 characters")
	}
	if len(password) > 72 {
		return "", errors.New("use at most 72 characters")
	}
	a.hashing.Lock()
	defer a.hashing.Unlock()
	h, err := bcrypt.GenerateFromPassword([]byte(password), a.cost)
	return string(h), err
}

func (a *auth) setup(code, password string) (token string, err error) {
	h, err := a.hash(password)
	if err != nil {
		return "", err
	}
	err = a.store.Update(func(c *store.Config) error {
		if c.PasswordHash != "" {
			return errors.New("setup is already finished; log in instead")
		}
		want := c.SetupCode
		if want == "" || subtle.ConstantTimeCompare([]byte(want), []byte(strings.ToUpper(strings.TrimSpace(code)))) != 1 {
			return errBadCode
		}
		c.PasswordHash, c.SetupCode = h, ""
		token = newSession(c)
		return nil
	})
	return token, err
}

var errBadCode = errors.New("that setup code isn't right")

func (a *auth) login(password string) (token string, err error) {
	if !a.checkPassword(password) {
		return "", errors.New("wrong password")
	}
	err = a.store.Update(func(c *store.Config) error { token = newSession(c); return nil })
	return token, err
}

func (a *auth) logout(token string) error {
	return a.store.Update(func(c *store.Config) error { delete(c.Sessions, digest(token)); return nil })
}

// changePassword also logs out every other browser.
func (a *auth) changePassword(old, password string) (token string, err error) {
	if !a.checkPassword(old) {
		return "", errors.New("the current password is wrong")
	}
	h, err := a.hash(password)
	if err != nil {
		return "", err
	}
	err = a.store.Update(func(c *store.Config) error {
		c.PasswordHash = h
		clear(c.Sessions)
		token = newSession(c)
		return nil
	})
	return token, err
}

// ticket makes a single-use pass for requests that can't carry a header:
// WebSockets and downloads.
func (a *auth) ticket() string {
	a.mu.Lock()
	defer a.mu.Unlock()
	for k, exp := range a.tickets {
		if time.Now().After(exp) {
			delete(a.tickets, k)
		}
	}
	t := rand.Text()
	a.tickets[t] = time.Now().Add(ticketLife)
	return t
}

func (a *auth) redeem(t string) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	exp, ok := a.tickets[t]
	delete(a.tickets, t)
	return ok && time.Now().Before(exp)
}

// EnsureSetupCode returns the code needed to choose the first password, or ""
// if a password is already set. Without it, anyone on the network could claim
// a fresh install.
func EnsureSetupCode(s *store.Store) (string, error) {
	var code string
	err := s.Update(func(c *store.Config) error {
		if c.PasswordHash != "" {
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
