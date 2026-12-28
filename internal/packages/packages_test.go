package packages

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// host answers from a list, and remembers what was run.
type host struct {
	answers map[string]string // by the start of the command
	fail    string
	ran     []string
}

func (h *host) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	line := name + " " + strings.Join(args, " ")
	h.ran = append(h.ran, line)
	best := ""
	for start := range h.answers {
		if strings.HasPrefix(line, start) && len(start) > len(best) {
			best = start
		}
	}
	if h.fail != "" && strings.Contains(line, h.fail) {
		return []byte(h.answers[best]), errors.New("failed")
	}
	return []byte(h.answers[best]), nil
}

func (h *host) Stream(ctx context.Context, w io.Writer, _ string, name string, args ...string) error {
	out, err := h.Output(ctx, name, args...)
	w.Write(out)
	return err
}

func linux(t *testing.T, release string, h *host, programs ...string) *Service {
	t.Helper()
	root := t.TempDir()
	put(t, root, "etc/os-release", release)
	os.MkdirAll(filepath.Join(root, "usr"), 0o755)
	return &Service{Run: h, Root: root, Has: func(p string) bool { return slices.Contains(programs, p) }}
}

func put(t *testing.T, root, name, text string) {
	t.Helper()
	path := filepath.Join(root, name)
	if err := errors.Join(os.MkdirAll(filepath.Dir(path), 0o755), os.WriteFile(path, []byte(text), 0o644)); err != nil {
		t.Fatal(err)
	}
}

const (
	ubuntu = "NAME=\"Ubuntu\"\nID=ubuntu\nID_LIKE=debian\n"
	fedora = "NAME=\"Fedora Linux\"\nID=fedora\nVERSION_ID=45\n"
	alma   = "NAME=\"AlmaLinux\"\nID=\"almalinux\"\nID_LIKE=\"rhel centos fedora\"\nVERSION_ID=\"10.3\"\n"
	leap   = "NAME=\"openSUSE Leap\"\nID=\"opensuse-leap\"\nID_LIKE=\"suse opensuse\"\n"
	tumble = "NAME=\"openSUSE Tumbleweed\"\nID=\"opensuse-tumbleweed\"\nID_LIKE=\"opensuse suse\"\n"
	arch   = "NAME=\"Arch Linux\"\nID=arch\n"
	nixos  = "NAME=NixOS\nID=nixos\n"
)

func TestManagers(t *testing.T) {
	for _, c := range []struct {
		release, programs, kind, managers, account, command string
	}{
		{ubuntu, "apt-get apt nala dnf", Apt, "apt nala", "bob", "apt update && apt full-upgrade"},
		{fedora, "dnf apt-get apt", Dnf, "dnf", "bob", "dnf upgrade --refresh"}, // Fedora has apt too, for building packages
		{alma, "dnf rpm", Dnf, "dnf", "bob", "dnf upgrade --refresh"},
		{leap, "zypper dnf", Zypper, "zypper", "bob", "zypper refresh && zypper update"},
		{tumble, "zypper", Zypper, "zypper", "bob", "zypper refresh && zypper dist-upgrade"},
		{arch, "pacman yay", Pacman, "pacman yay", "bob", "pacman -Syu"},
		{arch, "pacman yay", Pacman, "pacman", "root", "pacman -Syu"},
		{nixos, "nixos-rebuild nix", Nix, "nixos-rebuild", "bob", "nixos-rebuild switch --upgrade"},
		{"", "apt-get apt", Apt, "apt", "bob", "apt update && apt full-upgrade"},
		{"ID=gentoo\n", "emerge", "", "", "bob", ""},
	} {
		s := linux(t, c.release, &host{}, strings.Fields(c.programs)...)
		s.Account = func() string { return c.account }
		if got := strings.Join(s.Managers(), " "); s.Kind() != c.kind || got != c.managers {
			t.Errorf("%q: kind %q, managers %q", c.release, s.Kind(), got)
		}
		if got := s.Command(s.Pick("")); got != c.command {
			t.Errorf("%q: %q", c.release, got)
		}
	}
	s := linux(t, arch, &host{}, "pacman", "yay")
	s.Account = func() string { return "bob" }
	if got := s.Command(s.Pick("yay")); got != "runuser -u bob -- yay -Syu" {
		t.Error(got)
	}
	if s.Pick("aptitude") != "pacman" {
		t.Error("a package manager that is gone was picked")
	}
}

func same2(t *testing.T, got []Update, want ...Update) {
	t.Helper()
	if !slices.Equal(got, want) {
		t.Errorf("got  %+v\nwant %+v", got, want)
	}
}

func TestUpdates(t *testing.T) {
	ctx := context.Background()
	s := linux(t, ubuntu, &host{answers: map[string]string{"apt-get --simulate": `NOTE: This is only a simulation!
Inst fwupd [1.9.31] (2.0.20 Ubuntu:24.04/noble-updates, Ubuntu:24.04/noble-security [amd64])
Inst libc6 [2.39-0ubuntu8.4] (2.39-0ubuntu8.6 Ubuntu:24.04/noble-updates [amd64]) [libc6:amd64 on libc-bin:amd64]
Inst linux-image-6.8.0-163-generic (6.8.0-163.163 Ubuntu:24.04/noble-updates [amd64])
Inst openssl [3.5.1-1] (3.5.4-1~deb13u1 Debian-Security:13/stable-security [amd64])
Conf fwupd (2.0.20 Ubuntu:24.04/noble-updates [amd64])
`}}, "apt-get")
	got, err := s.Updates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	same2(t, got, Update{"fwupd", "1.9.31", "2.0.20", true}, Update{"libc6", "2.39-0ubuntu8.4", "2.39-0ubuntu8.6", false},
		Update{"linux-image-6.8.0-163-generic", "", "6.8.0-163.163", false}, Update{"openssl", "3.5.1-1", "3.5.4-1~deb13u1", true})

	h := &host{fail: "check-update", answers: map[string]string{
		"dnf -q -y --refresh check-update":  "\nUpgrades\nNetworkManager.x86_64    1:1.58.1-4.fc45    updates\nkernel.x86_64   7.2.12-300.fc45   updates\npython3.14.x86_64 3.14.3-1.fc45 updates\nObsoleting Packages\ngrub2.x86_64  1:2.12-1  updates\n    grub2.x86_64  1:2.11-1 @System\n",
		"dnf -q -y check-update --security": "NetworkManager.x86_64    1:1.58.1-4.fc45    updates\n",
		"rpm -qa":                           "NetworkManager.x86_64 1:1.58.0-1.fc45\nkernel.x86_64 7.2.10-300.fc45\nkernel.x86_64 7.2.11-300.fc45\npython3.14.x86_64 3.14.2-1.fc45\n"}}
	got, err = linux(t, fedora, h, "dnf").Updates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	same2(t, got, Update{"NetworkManager", "1:1.58.0-1.fc45", "1:1.58.1-4.fc45", true}, Update{"kernel", "7.2.11-300.fc45", "7.2.12-300.fc45", false},
		Update{"python3.14", "3.14.2-1.fc45", "3.14.3-1.fc45", false})
	if _, err = linux(t, fedora, &host{fail: "check-update"}, "dnf").Updates(ctx); err == nil {
		t.Error("an unreachable server isn't the same as no updates")
	}
	if got, err = linux(t, fedora, &host{}, "dnf").Updates(ctx); err != nil || got == nil || len(got) > 0 {
		t.Error("nothing to update:", got, err)
	}

	const xml = `<?xml version='1.0'?><stream><message type="info">Loading repository data...</message>
<install-summary packages-to-change="3"><to-upgrade>
<solvable type="package" name="git" edition="2.53.1-1.1" arch="x86_64" edition-old="2.53.0-2.1" arch-old="x86_64" summary="A &amp; B"/>
<solvable type="patch" name="x" edition="1"/></to-upgrade>
<to-install><solvable type="package" name="new" edition="1-1" arch="x86_64"/></to-install>
<to-remove><solvable type="package" name="old" edition="1-1" arch="x86_64"/></to-remove></install-summary></stream>`
	h = &host{answers: map[string]string{"zypper --non-interactive --xmlout --no-refresh update": xml, "zypper --non-interactive --xmlout --no-refresh patch": xml}}
	got, err = linux(t, leap, h, "zypper").Updates(ctx)
	if err != nil {
		t.Fatal(err)
	}
	same2(t, got, Update{"git", "2.53.0-2.1", "2.53.1-1.1", true}, Update{"new", "", "1-1", true})
	h = &host{answers: map[string]string{"zypper --non-interactive --xmlout --no-refresh dist-upgrade": xml}}
	if got, _ = linux(t, tumble, h, "zypper").Updates(ctx); len(got) != 2 || got[0].Security {
		t.Errorf("%+v", got)
	}
	if _, err = linux(t, leap, &host{}, "zypper").Updates(ctx); err == nil {
		t.Error("no answer isn't the same as no updates")
	}

	busy := `<?xml version='1.0'?><stream><message type="error">System management is locked by the application with pid 1983 (zypper).</message></stream>`
	if _, err = linux(t, leap, &host{answers: map[string]string{"zypper": busy}}, "zypper").Updates(ctx); err == nil || !strings.Contains(err.Error(), "locked") {
		t.Error(err)
	}

	h = &host{fail: "-Sy", answers: map[string]string{"pacman -Qu": "base 3-3 -> 3-4\nlinux 7.3.8.arch1-1 -> 7.3.9.arch1-1 [ignored]\n"}}
	got, err = linux(t, arch, h, "pacman").Updates(ctx)
	if err == nil {
		t.Error("the lists couldn't be refreshed, and nobody was told")
	}
	same2(t, got, Update{"base", "3-3", "3-4", false})
	for _, line := range h.ran {
		if strings.Contains(line, "-Sy") && !strings.Contains(line, "--dbpath") {
			t.Error("this breaks Arch:", line)
		}
	}
}

func TestAdd(t *testing.T) {
	ctx := context.Background()
	h := &host{fail: "wsdd-server"}
	if err := linux(t, ubuntu, h, "apt-get").Add(ctx, io.Discard, "wsdd"); err != nil {
		t.Fatal(err)
	}
	if last := h.ran[len(h.ran)-1]; !strings.HasSuffix(last, "--no-remove wsdd") {
		t.Error(last)
	}

	h = &host{fail: "samba"}
	if err := linux(t, fedora, h, "dnf").Add(ctx, io.Discard, "samba"); err == nil || len(h.ran) != 1 {
		t.Error(err, h.ran)
	}
	// Relatives of Red Hat's system get another try with EPEL.
	h = &host{fail: "snapraid"}
	h.answers = map[string]string{}
	s := linux(t, alma, h, "dnf")
	h.fail = "rpm -q epel-release"
	if !s.extra(ctx, io.Discard) || !strings.Contains(h.ran[len(h.ran)-1], "epel-release") {
		t.Error(h.ran)
	}

	var out bytes.Buffer
	err := linux(t, nixos, &host{}, "nixos-rebuild").Add(ctx, &out, "mergerfs")
	if err == nil || !strings.Contains(err.Error(), "add mergerfs to environment.systemPackages") {
		t.Error(err)
	}
	if err = linux(t, "NAME=Gentoo\nID=gentoo\n", &host{}).Add(ctx, &out, "rsync"); err == nil {
		t.Error("nothing can be installed here")
	}
	if err = linux(t, arch, &host{}, "pacman").Add(ctx, &out, "time"); err == nil || err.Error() != "Arch Linux has no package for this" {
		t.Error(err)
	}
}

func TestOwner(t *testing.T) {
	ctx := context.Background()
	for release, h := range map[string]*host{ubuntu: {answers: map[string]string{"dpkg-query -S": "stevedore95: /usr/bin/stevedore95\n"}}, fedora: {answers: map[string]string{"rpm -qf": "stevedore95"}}, arch: {answers: map[string]string{"pacman -Qqo": "stevedore95\n"}}} {
		if got := linux(t, release, h, "apt-get", "dnf", "pacman").Owner(ctx, "/usr/bin/stevedore95"); got != "stevedore95" {
			t.Errorf("%q: %q", release, got)
		}
		h.fail = "/usr"
		if got := linux(t, release, h, "apt-get", "dnf", "pacman").Owner(ctx, "/usr/local/bin/stevedore95"); got != "" {
			t.Errorf("%q: %q", release, got)
		}
	}
}

func TestSetting(t *testing.T) {
	const conf = "[commands]\n# apply_updates = maybe\nupgrade_type = default\napply_updates = no\n\n[email]\nemail_from = root\n"
	got := set(set(conf, "commands", "upgrade_type", "security"), "commands", "apply_updates", "yes")
	if got != "[commands]\n# apply_updates = maybe\nupgrade_type = security\napply_updates = yes\n\n[email]\nemail_from = root\n" || setting(got, "apply_updates") != "yes" {
		t.Error(got)
	}
	if got = set(set("", "commands", "a", "1"), "commands", "b", "2"); got != "[commands]\nb = 2\na = 1\n" {
		t.Errorf("%q", got)
	}
	if got = set("[email]\nx = 1\n", "commands", "a", "1"); got != "[email]\nx = 1\n[commands]\na = 1\n" {
		t.Errorf("%q", got)
	}
}

func TestRestartNeeded(t *testing.T) {
	stat := func(t *testing.T, s *Service, ago time.Duration) {
		put(t, s.Root, "proc/stat", fmt.Sprintf("cpu 1 2\nbtime %d\n", time.Now().Add(-ago).Unix()))
		put(t, s.Root, "proc/1/stat", "1 (systemd) S 0 1 1 0 -1 4194560 1 2 3 4 5 6 7 8 20 0 1 0 5 6 7\n")
	}
	s := linux(t, ubuntu, &host{}, "apt-get")
	if s.RestartNeeded() {
		t.Error("nothing asked for it")
	}
	put(t, s.Root, "run/reboot-required", "")
	if !s.RestartNeeded() {
		t.Error("a restart is needed")
	}
	s = linux(t, fedora, &host{}, "dnf")
	put(t, s.Root, "usr/lib/modules/7.2/vmlinuz", "")
	if s.RestartNeeded() { // it isn't known when it started
		t.Error("nothing asked for it")
	}
	if stat(t, s, -time.Minute); s.RestartNeeded() { // started after the kernel came
		t.Error("nothing asked for it")
	}
	if stat(t, s, time.Hour); !s.RestartNeeded() {
		t.Error("a new kernel waits")
	}
}
