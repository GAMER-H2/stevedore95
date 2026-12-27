package fakehost

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"io/fs"
	"net"
	"net/http"
	"net/http/httptest"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/tailscale"
)

// Tailscale is a pretend tailscaled. It gets installed and signs in like the real one.
type Tailscale struct {
	// SignIn is how long after asking for the address somebody signs in; 0 is never.
	SignIn time.Duration

	mu        sync.Mutex
	socket    string
	installed bool
	State     string // like tailscaled's BackendState
	URL       string
	Prefs     map[string]any
	Allowed   bool   // routes are allowed
	server    string // the one it talks to since its last start
}

// Tailscale serves a pretend tailscaled once it is "installed".
func (h *Host) Tailscale(ctx context.Context) (*tailscale.Service, *Tailscale) {
	f := &Tailscale{socket: filepath.Join(h.Root, "ts.sock"), State: "NeedsLogin", Prefs: fresh()}
	script := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { w.Write([]byte("#!/bin/sh\n")) }))
	context.AfterFunc(ctx, script.Close)
	h.start = func(unit string) {
		if unit == "tailscaled" {
			f.serve(ctx)
		}
	}
	os.MkdirAll(filepath.Join(h.Root, "etc/sysctl.d"), 0o755)
	return &tailscale.Service{Run: h, Sockets: []string{f.socket}, Installer: script.URL, Sysctl: filepath.Join(h.Root, "etc/sysctl.d"),
		Has:  func(string) bool { f.mu.Lock(); defer f.mu.Unlock(); return f.installed },
		Home: func() (netip.Prefix, string) { return netip.MustParsePrefix("10.0.0.0/24"), "eth0" }}, f
}

func fresh() map[string]any {
	return map[string]any{"ControlURL": "https://controlplane.tailscale.com", "WantRunning": false, "AdvertiseRoutes": nil}
}

func (f *Tailscale) serve(ctx context.Context) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.installed {
		return
	}
	l, err := net.Listen("unix", f.socket)
	if err != nil && !errors.Is(err, fs.ErrExist) {
		return
	}
	f.installed = true
	context.AfterFunc(ctx, func() { l.Close() })
	go http.Serve(l, f)
}

// Set changes the state, as if somebody did that elsewhere.
func (f *Tailscale) Set(fn func(*Tailscale)) {
	f.mu.Lock()
	defer f.mu.Unlock()
	fn(f)
}

func (f *Tailscale) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	f.mu.Lock()
	defer f.mu.Unlock()
	if r.Host != "local-tailscaled.sock" {
		http.Error(w, "invalid localapi request", http.StatusForbidden)
		return
	}
	switch r.Method + " " + r.URL.Path {
	case "GET /localapi/v0/status":
		json.NewEncoder(w).Encode(f.status())
	case "GET /localapi/v0/prefs":
		json.NewEncoder(w).Encode(f.Prefs)
	case "PATCH /localapi/v0/prefs":
		var in map[string]any
		if json.NewDecoder(r.Body).Decode(&in) != nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		for k, v := range in {
			if on, _ := in[k+"Set"].(bool); on {
				f.Prefs[k] = v
			}
		}
		if on := f.Prefs["WantRunning"] == true; on && f.State == "Stopped" {
			f.State = "Running"
		} else if !on && f.State == "Running" {
			f.State = "Stopped"
		}
		json.NewEncoder(w).Encode(f.Prefs)
	case "POST /localapi/v0/start":
		var in struct{ UpdatePrefs map[string]any }
		if json.NewDecoder(r.Body).Decode(&in) != nil || in.UpdatePrefs == nil {
			http.Error(w, "bad json", http.StatusBadRequest)
			return
		}
		f.Prefs = in.UpdatePrefs
		f.server, _ = f.Prefs["ControlURL"].(string)
		w.WriteHeader(http.StatusNoContent)
	case "POST /localapi/v0/login-interactive":
		time.AfterFunc(300*time.Millisecond, func() {
			f.Set(func(f *Tailscale) { f.URL = cmp.Or(f.server, "https://login.tailscale.com") + "/a/1a2b3c4d5e6f" })
		})
		if f.SignIn > 0 {
			time.AfterFunc(f.SignIn, func() { f.Set(func(f *Tailscale) { f.State, f.URL = "Running", "" }) })
		}
		w.WriteHeader(http.StatusNoContent)
	case "POST /localapi/v0/logout":
		f.State, f.Prefs, f.Allowed = "NeedsLogin", fresh(), false
		w.WriteHeader(http.StatusNoContent)
	default:
		http.NotFound(w, r)
	}
}

func (f *Tailscale) status() map[string]any {
	out := map[string]any{"Version": "1.106.7-t1234", "BackendState": f.State, "AuthURL": f.URL, "Health": nil, "Self": map[string]any{"UserID": 0, "DNSName": ""}}
	if f.State != "Running" && f.State != "Stopped" {
		return out
	}
	expires := time.Now().Add(170 * 24 * time.Hour).UTC().Truncate(time.Second)
	allowed := []string{"100.101.102.103/32"}
	if routes, _ := f.Prefs["AdvertiseRoutes"].([]any); f.Allowed {
		for _, r := range routes {
			allowed = append(allowed, r.(string))
		}
	}
	out["TailscaleIPs"] = []string{"100.101.102.103", "fd7a:115c:a1e0::1234:5678"}
	out["CurrentTailnet"] = map[string]any{"Name": "somebody@example.com"}
	out["User"] = map[string]any{"42": map[string]any{"LoginName": "somebody@example.com"}}
	out["Peer"] = map[string]any{"nodekey:1": map[string]any{}, "nodekey:2": map[string]any{}, "nodekey:3": map[string]any{"ShareeNode": true}}
	out["Self"] = map[string]any{"UserID": 42, "DNSName": "homeserver.tail1234.ts.net.", "KeyExpiry": expires, "AllowedIPs": allowed, "ExitNodeOption": slices.Contains(allowed, "0.0.0.0/0")}
	return out
}
