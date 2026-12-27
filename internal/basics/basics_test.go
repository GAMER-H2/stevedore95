package basics_test

import (
	"bytes"
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/basics"
	"github.com/GAMER-H2/stevedore95/internal/fakehost"
)

var (
	ctx = context.Background()
	all = []string{basics.Clock, basics.Name, basics.Space, basics.Docker, basics.SSH, basics.Fixes, basics.Awake}
)

func setup(t *testing.T) (*fakehost.Fresh, *basics.Service, *fakehost.Host) {
	t.Parallel()
	h, err := fakehost.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	f, _, s, err := h.Fresh()
	if err != nil {
		t.Fatal(err)
	}
	return f, s, h
}

// open lists what is still to be done.
func open(st basics.Status) []string {
	out := []string{}
	for _, i := range st.Items {
		if !i.Done {
			out = append(out, i.ID)
		}
	}
	return out
}

func TestEverything(t *testing.T) {
	_, s, h := setup(t)
	st := s.Status(ctx, "Europe/Berlin")
	if !slices.Equal(open(st), all) || st.Host != "ubuntu" || st.Unused != 380<<30 {
		t.Fatalf("%+v", st)
	}
	var log bytes.Buffer
	if err := s.Do(ctx, &log, basics.Wish{Items: all, Zone: "Asia/Calcutta", Name: "homeserver"}); err != nil {
		t.Fatal(err)
	}
	st = s.Status(ctx, "Europe/Berlin")
	if left := open(st); len(left) != 0 || len(st.Items) != len(all) || st.Zone != "Asia/Kolkata" || st.Host != "homeserver" {
		t.Fatalf("%v %+v", left, st)
	}
	if raw, _ := os.ReadFile(filepath.Join(h.Root, "etc/hosts")); string(raw) != "127.0.0.1 localhost\n127.0.1.1\thomeserver\n" {
		t.Fatalf("%q", raw)
	}
	if n := strings.Count(log.String(), " update -q"); n != 1 {
		t.Fatalf("refreshed the package lists %d times", n)
	}
	h.Commands = nil
	if err := s.Do(ctx, &log, basics.Wish{Items: []string{basics.Space}}); err != nil || slices.ContainsFunc(h.Commands, func(c string) bool { return strings.HasPrefix(c, "lvextend") }) {
		t.Fatal(err, h.Commands)
	}
}

func TestOneFailureDoesNotStopTheRest(t *testing.T) {
	_, s, h := setup(t)
	h.Fail["hostnamectl"] = errors.New("no")
	err := s.Do(ctx, &bytes.Buffer{}, basics.Wish{Items: all, Zone: "Europe/Berlin", Name: "homeserver"})
	if err == nil || !slices.Equal(open(s.Status(ctx, "Europe/Berlin")), []string{basics.Name}) {
		t.Fatal(err, open(s.Status(ctx, "Europe/Berlin")))
	}
}

func TestClockIsLeftAloneIfChosen(t *testing.T) {
	f, s, _ := setup(t)
	for _, c := range []struct {
		server, browser string
		ntp, done       bool
	}{{"Etc/UTC", "Europe/Berlin", true, false}, {"Etc/UTC", "UTC", true, true}, {"Etc/UTC", "", true, true}, {"Europe/Paris", "Asia/Tokyo", true, true}, {"Europe/Paris", "Europe/Paris", false, false}} {
		f.Set(func(f *fakehost.Fresh) { f.Zone, f.NTP = c.server, c.ntp })
		if done := !slices.Contains(open(s.Status(ctx, c.browser)), basics.Clock); done != c.done {
			t.Errorf("%+v: %v", c, done)
		}
	}
}

func TestDockerFromTheStick(t *testing.T) {
	f, s, h := setup(t)
	f.Ready()
	why := func() string {
		for _, i := range s.Status(ctx, "").Items {
			if i.ID == basics.Docker {
				return i.Why
			}
		}
		return "none"
	}
	if w := why(); w != "" {
		t.Fatal(w)
	}
	dir := filepath.Join(h.Root, "usr/local/lib/stevedore95-docker")
	if err := errors.Join(os.MkdirAll(dir, 0o755), os.WriteFile(dir+"/files", nil, 0o644)); err != nil {
		t.Fatal(err)
	}
	if w := why(); w != "offline" {
		t.Fatal(w)
	}
	h.Output(ctx, "systemctl", "disable", "--now", "docker")
	if w := why(); w != "stopped" {
		t.Fatal(w)
	}
	if err := s.Do(ctx, &bytes.Buffer{}, basics.Wish{Items: []string{basics.Docker}}); err != nil || why() != "offline" {
		t.Fatal(err, why())
	}
}

func TestWishes(t *testing.T) {
	_, s, h := setup(t)
	for _, w := range []basics.Wish{{}, {Items: []string{"rm"}}, {Items: []string{basics.Name}, Name: "-x"}, {Items: []string{basics.Name}, Name: "a b"}, {Items: []string{basics.Clock}, Zone: "../../etc/passwd"}, {Items: []string{basics.Clock}, Zone: "--help"}} {
		h.Commands = nil
		if err := s.Do(ctx, &bytes.Buffer{}, w); err == nil || len(h.Commands) > 0 {
			t.Errorf("%+v: %v", w, h.Commands)
		}
	}
}
