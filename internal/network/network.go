// Package network shows how this server is connected, and changes the few things a new
// server needs: getting online, and an address that stays the same. It works through
// NetworkManager or netplan, whichever is in charge.
package network

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"net"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/run"
)

// Who is in charge of a connection.
const (
	manual  = "" // something else, such as /etc/network/interfaces; it is left alone
	nm      = "networkmanager"
	netplan = "netplan"
)

type Service struct {
	Run run.Runner
	Has func(string) bool
	// Sys is /sys/class/net, Netplan is /etc/netplan.
	Sys, Netplan string
	// Pending is where a change is written down until it is confirmed, so that a
	// server that loses power halfway comes back with its old address.
	Pending string
	// Reach reports what works: names on the internet, or only addresses.
	Reach func(ctx context.Context) (names, addresses bool)
	// Wait is how long a new address has to be confirmed.
	Wait time.Duration

	mu     sync.Mutex
	change *change
	undone string
}

// Link is a network card.
type Link struct {
	Name      string   `json:"name"`
	Wifi      bool     `json:"wifi"`
	Connected bool     `json:"connected"` // a cable or a Wi-Fi network
	Address   string   `json:"address,omitempty"`
	Prefix    int      `json:"prefix,omitempty"`
	Gateway   string   `json:"gateway,omitempty"`
	DNS       []string `json:"dns"`
	Main      bool     `json:"main"`    // the way to the internet
	Dynamic   bool     `json:"dynamic"` // the router can give it another address at any time
	Change    bool     `json:"change"`  // its address can be changed here
	manager   string
	id        string // of the connection in the manager
}

type Status struct {
	// Problem is why there is no internet: "cable", "address", "internet" or "dns".
	Problem string `json:"problem,omitempty"`
	Links   []Link `json:"links"`
	// Wifi says whether Wi-Fi can be set up: "", "ready" or "missing" (a program for it).
	Wifi string `json:"wifi,omitempty"`
	// Change is an address that still has to be confirmed.
	Change *Change `json:"change,omitempty"`
	// Undone is set after a change that was taken back: "time" or why it failed.
	Undone string `json:"undone,omitempty"`
}

// Reach is the real check. It only opens connections and sends nothing.
func Reach(ctx context.Context) (names, addresses bool) {
	try := func(addr string) bool {
		c, err := (&net.Dialer{Timeout: 4 * time.Second}).DialContext(ctx, "tcp", addr)
		if err == nil {
			c.Close()
		}
		return err == nil
	}
	if try("github.com:443") || try("download.docker.com:443") {
		return true, true
	}
	return false, try("1.1.1.1:443") || try("8.8.8.8:443")
}

func (s *Service) Status(ctx context.Context) (Status, error) {
	// First, because the cards have to be as new as what is said about the change.
	var out Status
	s.mu.Lock()
	if s.change != nil {
		c := s.change.Change
		out.Change = &c
	}
	out.Undone = s.undone
	s.mu.Unlock()
	var names, addresses bool
	done := make(chan struct{})
	go func() { defer close(done); names, addresses = s.Reach(ctx) }()
	links, err := s.links(ctx)
	<-done
	if err != nil {
		return Status{}, err
	}
	out.Links = links
	for _, l := range links {
		if l.Wifi {
			if out.Wifi = "missing"; s.wifiReady(l) {
				out.Wifi = "ready"
			}
			break
		}
	}
	// An address without a way to the internet comes from a router that has none itself.
	home := func(l Link) bool { return l.Main || l.Connected && l.Address != "" }
	switch {
	case names:
	case addresses:
		out.Problem = "dns"
	case slices.ContainsFunc(links, home):
		out.Problem = "internet"
	case slices.ContainsFunc(links, func(l Link) bool { return l.Connected }):
		out.Problem = "address"
	default:
		out.Problem = "cable"
	}
	return out, nil
}

type address struct {
	IfName   string `json:"ifname"`
	Flags    []string
	AddrInfo []struct {
		Family  string
		Local   string
		Prefix  int `json:"prefixlen"`
		Dynamic bool
		Scope   string
	} `json:"addr_info"`
}

type route struct {
	Gateway, Dev, Protocol string
	PrefSrc                string
	Metric                 int
}

// links lists the network cards, and whatever else is the way to the internet, such as a bridge.
func (s *Service) links(ctx context.Context) ([]Link, error) {
	var addrs []address
	raw, err := s.Run.Output(ctx, "ip", "-j", "addr")
	if err == nil {
		err = json.Unmarshal(raw, &addrs)
	}
	if err != nil {
		return nil, err
	}
	var routes []route
	if raw, err := s.Run.Output(ctx, "ip", "-j", "-4", "route", "show", "default"); err == nil {
		json.Unmarshal(raw, &routes) // without a route there is nothing to read
	}
	slices.SortStableFunc(routes, func(a, b route) int { return a.Metric - b.Metric })
	managers := s.managers(ctx)
	out := []Link{}
	for _, a := range addrs {
		var r *route
		for i := range routes {
			if routes[i].Dev == a.IfName {
				r = &routes[i]
				break
			}
		}
		_, err := os.Stat(filepath.Join(s.Sys, a.IfName, "device"))
		card := err == nil
		if !card && r == nil {
			continue
		}
		l := Link{Name: a.IfName, Connected: slices.Contains(a.Flags, "LOWER_UP"), DNS: []string{}}
		if _, err := os.Stat(filepath.Join(s.Sys, a.IfName, "phy80211")); err == nil {
			l.Wifi = true
		}
		if r != nil {
			l.Gateway, l.Main = r.Gateway, r.Dev == routes[0].Dev
		}
		for _, i := range a.AddrInfo {
			if i.Family != "inet" || i.Scope != "global" || l.Address != "" && (r == nil || i.Local != r.PrefSrc) {
				continue
			}
			l.Address, l.Prefix = i.Local, i.Prefix
			l.Dynamic = i.Dynamic || r != nil && r.Protocol == "dhcp"
		}
		if l.Address != "" {
			l.DNS = s.dns(ctx, l.Name)
		}
		if card {
			l.manager, l.id = managers(l.Name)
		}
		l.Change = l.Dynamic && l.manager != manual && l.id != "" && l.Gateway != ""
		out = append(out, l)
	}
	slices.SortStableFunc(out, func(a, b Link) int {
		rank := func(l Link) int {
			return cmp.Or(map[bool]int{l.Main: 1, l.Connected && !l.Main: 2}[true], 3)
		}
		return rank(a) - rank(b)
	})
	return out, nil
}

// managers returns who is in charge of a card, and what the connection is called there.
func (s *Service) managers(ctx context.Context) func(card string) (string, string) {
	known := map[string][]string{}
	if s.Has("nmcli") {
		raw, _ := s.Run.Output(ctx, "nmcli", "-t", "-f", "DEVICE,STATE,CON-UUID", "device")
		for _, line := range strings.Split(string(raw), "\n") {
			if f := split(line); len(f) == 3 && f[1] != "unmanaged" && !strings.Contains(f[1], "external") {
				known[f[0]] = f
			}
		}
	}
	return func(card string) (string, string) {
		if f := known[card]; f != nil {
			return nm, f[2]
		}
		if !s.Has("netplan") || !s.Has("networkctl") {
			return manual, ""
		}
		raw, err := s.Run.Output(ctx, "networkctl", "status", "--no-pager", "--lines=0", card)
		if err != nil {
			return manual, ""
		}
		for _, line := range strings.Split(string(raw), "\n") {
			if k, v, _ := strings.Cut(line, ":"); strings.TrimSpace(k) == "Network File" {
				id, ok := strings.CutPrefix(filepath.Base(strings.TrimSpace(v)), "10-netplan-")
				if !ok && strings.HasPrefix(strings.TrimSpace(v), "/") {
					return manual, "" // somebody wrote that file for systemd-networkd
				}
				if !ok { // "n/a": nobody set it up yet
					return netplan, ""
				}
				return netplan, strings.TrimSuffix(id, ".network")
			}
		}
		return netplan, ""
	}
}

// split takes apart a line of nmcli -t, where a colon inside a value is written as \:.
func split(line string) []string {
	out := []string{""}
	for i := 0; i < len(line); i++ {
		switch {
		case line[i] == '\\' && i+1 < len(line):
			i++
			out[len(out)-1] += line[i : i+1]
		case line[i] == ':':
			out = append(out, "")
		default:
			out[len(out)-1] += line[i : i+1]
		}
	}
	return out
}

// dns lists the name servers of a card; without its own, those of the server.
func (s *Service) dns(ctx context.Context, card string) []string {
	out := []string{}
	add := func(text string) {
		if a, err := netip.ParseAddr(text); err == nil && a.Is4() && !a.IsLoopback() && !slices.Contains(out, text) {
			out = append(out, text)
		}
	}
	if s.Has("resolvectl") {
		raw, _ := s.Run.Output(ctx, "resolvectl", "dns", card)
		_, list, _ := strings.Cut(string(raw), "):")
		for _, f := range strings.Fields(list) {
			add(f)
		}
	}
	return out
}

func (s *Service) find(ctx context.Context, name string) (Link, error) {
	links, err := s.links(ctx)
	if err != nil {
		return Link{}, err
	}
	for _, l := range links {
		if l.Name == name {
			return l, nil
		}
	}
	return Link{}, errors.New("this network card is gone")
}
