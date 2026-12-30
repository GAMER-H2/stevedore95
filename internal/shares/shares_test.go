package shares_test

import (
	"context"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/GAMER-H2/stevedore95/internal/fakehost"
	"github.com/GAMER-H2/stevedore95/internal/shares"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func TestAccessFollowsFolders(t *testing.T) {
	admin := store.User{Role: store.Admin}
	kid := store.User{Role: store.Limited, Folders: []store.Folder{{Path: "/mnt/media"}, {Path: "/mnt/media/kid", Write: true}}}
	for _, c := range []struct {
		u    store.User
		s    store.Share
		want string
	}{
		{admin, store.Share{Path: "/"}, "write"},
		{admin, store.Share{Path: "/", ReadOnly: true}, "read"},
		{admin, store.Share{Path: "/srv", For: "someone"}, ""},
		{kid, store.Share{Path: "/"}, ""},
		{kid, store.Share{Path: "/mnt"}, ""},
		{kid, store.Share{Path: "/mnt/media"}, "read"},
		{kid, store.Share{Path: "/mnt/media/films"}, "read"},
		{kid, store.Share{Path: "/mnt/media/kid"}, "write"},
		{kid, store.Share{Path: "/mnt/media/kid", ReadOnly: true}, "read"},
		{kid, store.Share{Path: "/srv/open", Guest: "read"}, "read"},
		{kid, store.Share{Path: "/mnt/media", Guest: "write"}, "write"},
	} {
		if got := shares.Access(c.u, c.s); got != c.want {
			t.Errorf("%s on %+v = %q, want %q", c.u.Role, c.s, got, c.want)
		}
	}
}

func TestNames(t *testing.T) {
	for name, ok := range map[string]bool{"Films": true, "Fotos für Oma": true, "a.b-c_d": true, "": false, "global": false, "IPC$": false,
		"a]b": false, "a\nb": false, " x": false, "x ": false, "-x": false, strings.Repeat("x", 41): false} {
		if (shares.CheckName(name) == nil) != ok {
			t.Errorf("%q", name)
		}
	}
	for name, ok := range map[string]bool{"Anna": true, "O'Neil": true, "Jörg B": true, "*": false, "@wheel": false, "+x": false, `a"b`: false, "a=b": false} {
		if shares.LoginOK(name) != ok {
			t.Errorf("login %q", name)
		}
	}
	if shares.CheckPath("/mnt/100%") == nil || shares.CheckPath("/mnt/a\nguest ok = yes") == nil {
		t.Error("unsafe paths pass")
	}
}

func TestApply(t *testing.T) {
	h, err := fakehost.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(h.Root, "data"), store.Settings{ServerName: `my "server" %h`})
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := h.Storage(st, h.Disks())
	ctx := context.Background()
	unit := filepath.Join(h.Root, "etc", shares.Unit)
	if err := s.Apply(ctx); err != nil || len(h.Commands) != 0 {
		t.Fatal("something happened without any shares:", err, h.Commands)
	}
	boss, kid := store.NewUser("Boss", store.Owner, ""), store.NewUser("Kid", store.Limited, "")
	media := h.Root + "/srv/media"
	set := func(fn func(*store.Config)) {
		t.Helper()
		if err := st.Update(func(c *store.Config) error { fn(c); return nil }); err != nil {
			t.Fatal(err)
		}
		if err := s.Apply(ctx); err != nil {
			t.Fatal(err)
		}
	}
	conf := func() string { raw, _ := os.ReadFile(h.Root + "/samba/smb.conf"); return string(raw) }
	set(func(c *store.Config) {
		c.Users = []store.User{boss, kid}
		c.Shares = []store.Share{{Name: "Media", Path: media}, {Name: "All", Path: "/", ReadOnly: true}}
	})
	b, k := shares.Account(boss.ID), shares.Account(kid.ID)
	// Shortcuts may lead out of a share only while nobody but admins can open it.
	wide := func() int { return strings.Count(conf(), "wide links = yes") }
	if wide() != 2 || s.Outdated() {
		t.Error(conf())
	}
	if got := conf(); !strings.Contains(got, "server string = my server h\n") || strings.Count(got, "valid users = "+b+" root") != 2 || strings.Contains(got, k) ||
		strings.Count(got, "write list = "+b) != 1 {
		t.Fatal(got)
	}
	if !s.Running(ctx) || !strings.Contains(read(unit), "smbd --foreground") {
		t.Fatal("not started")
	}
	if err := s.SetPassword(ctx, boss.ID, "old"); err != nil || h.Login(b) != "old" || !s.Ready(ctx)[strings.ToLower(boss.ID)] {
		t.Fatal(err)
	}
	h.Commands = nil
	set(func(c *store.Config) { c.Users[1].Folders = []store.Folder{{Path: media}} })
	if !strings.Contains(conf(), "valid users = "+b+" "+k+" root") || !strings.Contains(strings.Join(h.Commands, "\n"), "close-share Media") ||
		strings.Contains(strings.Join(h.Commands, "\n"), "close-share All") {
		t.Fatal(conf(), h.Commands)
	}
	if wide() != 1 {
		t.Error("shortcuts lead limited users out of the share")
	}
	if err := s.SetPassword(ctx, kid.ID, "kid"); err != nil {
		t.Fatal(err)
	}
	set(func(c *store.Config) { c.Users = c.Users[:1] })
	if h.Login(k) != "" || strings.Contains(conf(), k) {
		t.Error("a deleted user can still connect")
	}
	set(func(c *store.Config) {
		c.Computers = []store.Computer{{ID: "PC1", Name: "Laptop", Login: "laptop", System: "mac", Path: media, LimitGB: 500}, {ID: "PC2", Name: "Box", Login: "box", System: "linux", Path: media, LimitGB: 10, Used: 4 << 30}}
	})
	if got := conf(); !strings.Contains(got, "[Backup-laptop]") || !strings.Contains(got, "time machine max size = 500G") || !strings.Contains(got, "valid users = s95-pc1\n") {
		t.Error(got)
	}
	if got := read(h.Root + "/samba/room/PC2"); got != "#!/bin/sh\necho 10485760 6291456\n" {
		t.Error(got)
	}
	set(func(c *store.Config) { c.Shares, c.Computers = nil, nil })
	if s.Running(ctx) {
		t.Error("still running with nothing shared")
	}
}

func read(p string) string { raw, _ := os.ReadFile(p); return string(raw) }

// Fedora's own service for finding the server would start Fedora's own Samba.
func TestInstallOnFedora(t *testing.T) {
	h, err := fakehost.New(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	os.MkdirAll(filepath.Join(h.Root, "etc"), 0o755)
	if err := os.WriteFile(filepath.Join(h.Root, "etc/os-release"), []byte("ID=fedora\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	st, err := store.Open(filepath.Join(h.Root, "data"), store.Settings{})
	if err != nil {
		t.Fatal(err)
	}
	s, _, _ := h.Storage(st, h.Disks())
	if err := s.Install(context.Background(), io.Discard); err != nil {
		t.Fatal(err)
	}
	ran := strings.Join(h.Commands, "\n")
	for _, want := range []string{"dnf install -y --setopt=install_weak_deps=False samba", "enable --now avahi-daemon.service", "enable --now stevedore95-wsdd.service"} {
		if !strings.Contains(ran, want) {
			t.Errorf("no %q in\n%s", want, ran)
		}
	}
	if strings.Contains(ran, " wsdd.service") {
		t.Error("the system's own service was started")
	}
}
