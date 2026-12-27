package tailscale_test

import (
	"context"
	"io"
	"net/netip"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/fakehost"
	"github.com/GAMER-H2/stevedore95/internal/tailscale"
)

func setup(t *testing.T) (*tailscale.Service, *fakehost.Tailscale, *fakehost.Host) {
	root, err := os.MkdirTemp("/tmp", "s95ts-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(root) })
	h, err := fakehost.New(root)
	if err != nil {
		t.Fatal(err)
	}
	s, f := h.Tailscale(t.Context())
	return s, f, h
}

func TestWholeWay(t *testing.T) {
	ctx := context.Background()
	s, f, h := setup(t)
	is := func(want tailscale.State) tailscale.Status {
		t.Helper()
		st, err := s.Status(ctx)
		if err != nil || st.State != want {
			t.Fatalf("%+v, %v; want %s", st, err, want)
		}
		return st
	}
	do := func(err error) {
		t.Helper()
		if err != nil {
			t.Fatal(err)
		}
	}
	is(tailscale.Missing)
	if s.Up(ctx) == nil {
		t.Fatal("it isn't installed")
	}
	do(s.Install(ctx, io.Discard))
	is(tailscale.SignIn)
	do(s.Up(ctx))
	for is(tailscale.SignIn).URL == "" {
		time.Sleep(20 * time.Millisecond)
	}
	f.Set(func(f *fakehost.Tailscale) { f.State, f.URL = "Running", "" })
	st := is(tailscale.On)
	if st.Name != "homeserver.tail1234.ts.net" || st.Account != "somebody@example.com" || st.Devices != 2 || st.Expires == nil || st.Version != "1.106.7" || st.Server != "" || st.HomeNet != "10.0.0.0/24" {
		t.Fatalf("%+v", st)
	}

	// Routes made by hand stay.
	mine := "10.9.0.0/16"
	f.Set(func(f *fakehost.Tailscale) { f.Prefs["AdvertiseRoutes"] = []any{mine} })
	do(s.Offer(ctx, true, true))
	if st = is(tailscale.On); !st.Home.On || !st.Exit.On || st.Home.Allowed || st.Exit.Allowed {
		t.Fatalf("%+v", st)
	}
	conf, _ := os.ReadFile(filepath.Join(s.Sysctl, "99-stevedore95-tailscale.conf"))
	if !strings.Contains(string(conf), "ipv4.ip_forward = 1") || !strings.Contains(string(conf), "ipv6.conf.all.forwarding = 1") || !slices.ContainsFunc(h.Commands, func(c string) bool { return strings.HasPrefix(c, "sysctl -p") }) {
		t.Fatal(string(conf), h.Commands)
	}
	f.Set(func(f *fakehost.Tailscale) { f.Allowed = true })
	if st = is(tailscale.On); !st.Home.Allowed || !st.Exit.Allowed {
		t.Fatalf("%+v", st)
	}
	do(s.Offer(ctx, false, false))
	f.Set(func(f *fakehost.Tailscale) {
		if r := f.Prefs["AdvertiseRoutes"].([]any); len(r) != 1 || r[0] != mine {
			t.Error(r)
		}
	})
	s.Home = func() (netip.Prefix, string) { return netip.Prefix{}, "" }
	if s.Offer(ctx, true, false) == nil {
		t.Fatal("there is no home network")
	}

	do(s.Down(ctx))
	is(tailscale.Off)
	do(s.Up(ctx))
	is(tailscale.On)

	// A network of one's own is kept when signing out.
	f.Set(func(f *fakehost.Tailscale) { f.Prefs["ControlURL"] = "https://vpn.example.com" })
	if st = is(tailscale.On); st.Server != "https://vpn.example.com" {
		t.Fatalf("%+v", st)
	}
	do(s.SignOut(ctx))
	if st = is(tailscale.SignIn); st.Server != "https://vpn.example.com" || st.Account != "" {
		t.Fatalf("%+v", st)
	}
	do(s.Up(ctx))
	for i := 0; st.URL == "" && i < 100; i++ {
		time.Sleep(20 * time.Millisecond)
		st = is(tailscale.SignIn)
	}
	if !strings.HasPrefix(st.URL, "https://vpn.example.com/") {
		t.Fatalf("signs in at %q", st.URL)
	}
}

func TestOver(t *testing.T) {
	for a, want := range map[string]bool{"100.100.1.2:4": true, "[fd7a:115c:a1e0::1]:80": true, "[::ffff:100.64.0.1]:80": true, "100.1.2.3:4": false, "10.0.0.2:1": false, "": false} {
		if tailscale.Over(a) != want {
			t.Error(a)
		}
	}
}
