package network_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/fakehost"
	"github.com/GAMER-H2/stevedore95/internal/network"
	"github.com/GAMER-H2/stevedore95/internal/run"
)

var ctx = context.Background()

func setup(t *testing.T) (*fakehost.Fresh, *network.Service, *fakehost.Host) {
	t.Parallel()
	h, err := fakehost.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, s, _, err := h.Fresh()
	if err != nil {
		t.Fatal(err)
	}
	return f, s, h
}

func status(t *testing.T, s *network.Service) network.Status {
	t.Helper()
	st, err := s.Status(ctx)
	if err != nil {
		t.Fatal(err)
	}
	return st
}

func until(t *testing.T, s *network.Service, what string, fn func(network.Status) bool) network.Status {
	t.Helper()
	for range 200 {
		if st := status(t, s); fn(st) {
			return st
		}
		time.Sleep(20 * time.Millisecond)
	}
	t.Fatalf("%s: %+v", what, status(t, s))
	return network.Status{}
}

var home = network.Fixed{Link: "eth0", Address: "10.0.0.50", Prefix: 24, Gateway: "10.0.0.1", DNS: []string{"10.0.0.1"}}

func TestFixedAddress(t *testing.T) {
	_, s, _ := setup(t)
	st := status(t, s)
	if l := st.Links[0]; st.Problem != "" || len(st.Links) != 2 || l.Name != "eth0" || !l.Dynamic || !l.Change || l.Address != "10.0.0.23" || l.Gateway != "10.0.0.1" || !slices.Equal(l.DNS, []string{"10.0.0.1"}) || !st.Links[1].Wifi {
		t.Fatalf("%+v", st)
	}
	file := filepath.Join(s.Netplan, "99-stevedore95-eth0.yaml")
	c, err := s.Fix(ctx, home)
	if err != nil {
		t.Fatal(err)
	}
	if s.Keep("") == nil {
		t.Fatal("confirmed before it was in use")
	}
	if _, err := s.Fix(ctx, home); err == nil {
		t.Fatal("two changes at once")
	}
	until(t, s, "applied", func(st network.Status) bool { return st.Change != nil && st.Change.Applied })
	if s.Keep("wrong") == nil {
		t.Fatal("any token confirms it")
	}
	if err := s.Keep(c.Token); err != nil {
		t.Fatal(err)
	}
	st = status(t, s)
	if l := st.Links[0]; st.Change != nil || st.Undone != "" || l.Address != "10.0.0.50" || l.Dynamic || l.Change {
		t.Fatalf("%+v", st)
	}
	if _, err := os.Stat(s.Pending); err == nil {
		t.Fatal("it would be taken back at the next start")
	}
	if i, err := os.Stat(file); err != nil || i.Mode().Perm() != 0o600 {
		t.Fatal(i, err)
	}
}

func TestAddressComesBack(t *testing.T) {
	_, s, _ := setup(t)
	s.Wait = 900 * time.Millisecond
	if _, err := s.Fix(ctx, home); err != nil {
		t.Fatal(err)
	}
	st := until(t, s, "taken back", func(st network.Status) bool { return st.Undone == "time" })
	if l := st.Links[0]; l.Address != "10.0.0.23" || !l.Dynamic {
		t.Fatalf("%+v", l)
	}
	if left, _ := filepath.Glob(s.Netplan + "/*"); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestAddressComesBackAfterPowerCut(t *testing.T) {
	_, s, _ := setup(t)
	if _, err := s.Fix(ctx, home); err != nil {
		t.Fatal(err)
	}
	until(t, s, "applied", func(st network.Status) bool { return st.Change != nil && st.Change.Applied })
	after := &network.Service{Run: s.Run, Has: s.Has, Sys: s.Sys, Netplan: s.Netplan, Pending: s.Pending, Reach: s.Reach, Wait: s.Wait}
	after.Recover()
	if l := status(t, after).Links[0]; l.Address != "10.0.0.23" {
		t.Fatalf("%+v", l)
	}
	if _, err := os.Stat(s.Pending); err == nil {
		t.Fatal("still pending")
	}
}

func TestRefusedByNetplan(t *testing.T) {
	f, s, _ := setup(t)
	f.Set(func(f *fakehost.Fresh) { f.Broken = true })
	if _, err := s.Fix(ctx, home); err != nil {
		t.Fatal(err)
	}
	st := until(t, s, "error", func(st network.Status) bool { return st.Undone != "" })
	if !strings.Contains(st.Undone, "network definition") || st.Change != nil {
		t.Fatalf("%+v", st)
	}
	if left, _ := filepath.Glob(s.Netplan + "/*"); len(left) != 0 {
		t.Fatal(left)
	}
}

func TestWrongAddresses(t *testing.T) {
	_, s, h := setup(t)
	for name, fn := range map[string]func(*network.Fixed){
		"none":      func(f *network.Fixed) { f.Address = "" },
		"network":   func(f *network.Fixed) { f.Address = "10.0.0.0" },
		"broadcast": func(f *network.Fixed) { f.Address = "10.0.0.255" },
		"router":    func(f *network.Fixed) { f.Address = "10.0.0.1" },
		"elsewhere": func(f *network.Fixed) { f.Gateway = "10.0.1.1" },
		"v6":        func(f *network.Fixed) { f.Address = "fd00::1" },
		"prefix":    func(f *network.Fixed) { f.Prefix = 31 },
		"no dns":    func(f *network.Fixed) { f.DNS = nil },
		"bad dns":   func(f *network.Fixed) { f.DNS = []string{"router"} },
		"card":      func(f *network.Fixed) { f.Link = "eth9" },
		"unused":    func(f *network.Fixed) { f.Link = "wlan0" },
	} {
		f := home
		fn(&f)
		if _, err := s.Fix(ctx, f); err == nil {
			t.Error(name)
		}
	}
	if slices.ContainsFunc(h.Commands, func(c string) bool { return strings.HasPrefix(c, "netplan") }) {
		t.Fatal(h.Commands)
	}
}

func TestWifi(t *testing.T) {
	f, s, h := setup(t)
	f.Set(func(f *fakehost.Fresh) { f.Offline = true })
	if st := status(t, s); st.Problem != "cable" || st.Wifi != "ready" {
		t.Fatalf("%+v", st)
	}
	list, err := s.Scan(ctx, "wlan0")
	if want := []network.Wifi{{Name: "Home", Signal: 100, Secure: true}, {Name: "Café Guests", Signal: 40}}; err != nil || !slices.Equal(list, want) {
		t.Fatal(list, err)
	}
	var log bytes.Buffer
	if err := s.Join(ctx, &log, "wlan0", "Home", "password"); err != nil {
		t.Fatal(err)
	}
	if strings.Contains(log.String(), "password") || slices.ContainsFunc(h.Commands, func(c string) bool { return strings.Contains(c, "password") }) {
		t.Fatal("the password shows")
	}
	if st := status(t, s); st.Problem != "" || st.Links[0].Name != "wlan0" {
		t.Fatalf("%+v", st)
	}
	f2 := home
	f2.Link = "wlan0"
	if _, err := s.Fix(ctx, f2); err != nil {
		t.Fatal(err)
	}
	until(t, s, "applied", func(st network.Status) bool { return st.Change != nil && st.Change.Applied })
	if l := status(t, s).Links[0]; !l.Wifi || l.Address != "10.0.0.50" || l.Dynamic || s.Keep("") != nil {
		t.Fatalf("%+v", l)
	}
}

// manager is a pretend NetworkManager.
type manager struct {
	*fakehost.Host
	mu     sync.Mutex
	values map[string]string
	ran    []string
	fail   bool
}

func (m *manager) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name != "nmcli" {
		return m.Host.Output(ctx, name, args...)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	line := strings.Join(args, " ")
	switch {
	case strings.HasSuffix(line, "CON-UUID device"):
		return []byte("eth0:connected:uuid-1\nwlan0:disconnected:\ndocker0:connected (externally):uuid-2\nlo:unmanaged:\n"), nil
	case args[0] == "-g":
		return []byte(m.values[args[1]] + "\n"), nil
	case args[1] == "modify":
		for i := 3; i < len(args); i += 2 {
			m.values[args[i]] = args[i+1]
		}
	}
	m.ran = append(m.ran, line)
	if m.fail {
		m.fail = false
		return nil, errors.New("nmcli: not possible")
	}
	return nil, nil
}

func TestNetworkManager(t *testing.T) {
	_, s, h := setup(t)
	before := map[string]string{"ipv4.method": "auto", "ipv4.addresses": "", "ipv4.gateway": "", "ipv4.dns": "9.9.9.9", "ipv4.ignore-auto-dns": "no"}
	m := &manager{Host: h, values: map[string]string{}}
	for k, v := range before {
		m.values[k] = v
	}
	has := s.Has
	s.Run, s.Has = m, func(p string) bool { return p == "nmcli" || has(p) }
	if _, err := s.Fix(ctx, home); err != nil {
		t.Fatal(err)
	}
	until(t, s, "applied", func(st network.Status) bool { return st.Change != nil && st.Change.Applied })
	m.mu.Lock()
	if m.values["ipv4.method"] != "manual" || m.values["ipv4.addresses"] != "10.0.0.50/24" || m.values["ipv4.dns"] != "10.0.0.1" || !strings.HasSuffix(m.ran[len(m.ran)-1], "connection up uuid-1") {
		t.Fatal(m.values, m.ran)
	}
	m.mu.Unlock()
	s.Recover() // as after a restart
	for k, v := range before {
		if m.values[k] != v {
			t.Errorf("%s = %q", k, m.values[k])
		}
	}
	if err := s.Keep(""); err != nil {
		t.Fatal(err)
	}
	for k, v := range before {
		m.values[k] = v
	}
	m.fail = true
	if _, err := s.Fix(ctx, home); err != nil {
		t.Fatal(err)
	}
	until(t, s, "error", func(st network.Status) bool { return strings.Contains(st.Undone, "not possible") })
	for k, v := range before {
		if m.values[k] != v {
			t.Errorf("%s = %q", k, m.values[k])
		}
	}
}

// noRoute is a router that gives addresses, but isn't connected to the internet itself.
type noRoute struct{ run.Runner }

func (n noRoute) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	if name == "ip" && slices.Contains(args, "route") {
		return []byte("[]"), nil
	}
	return n.Runner.Output(ctx, name, args...)
}

func TestRouterOffline(t *testing.T) {
	_, s, _ := setup(t)
	s.Run = noRoute{s.Run}
	s.Reach = func(context.Context) (bool, bool) { return false, false }
	if st := status(t, s); st.Problem != "internet" {
		t.Fatalf("%+v", st)
	}
}
