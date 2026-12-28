package packages

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// managers upgrade everything, including new kernels. Each asks before it starts.
// Those of one kind read the same package lists, so checking works the same for them.
var managers = []struct {
	name, kind, run string
	account         bool // it refuses to run as root, and asks for the password itself
}{
	{name: "apt", kind: Apt, run: "apt update && apt full-upgrade"},
	{name: "nala", kind: Apt, run: "nala full-upgrade"},
	{name: "aptitude", kind: Apt, run: "aptitude update && aptitude full-upgrade"},
	{name: "dnf", kind: Dnf, run: "dnf upgrade --refresh"},
	{name: "zypper", kind: Zypper, run: "zypper refresh && zypper update"},
	{name: "pacman", kind: Pacman, run: "pacman -Syu"},
	{name: "paru", kind: Pacman, run: "paru -Syu", account: true},
	{name: "yay", kind: Pacman, run: "yay -Syu", account: true},
	{name: "nixos-rebuild", kind: Nix, run: "nixos-rebuild switch --upgrade"},
}

// Managers lists the package managers of this server, the usual one first.
func (s *Service) Managers() []string {
	out := []string{}
	for _, m := range managers {
		if m.kind == s.Kind() && s.Has(m.name) && (!m.account || s.account() != "") {
			out = append(out, m.name)
		}
	}
	return out
}

// Pick returns the chosen package manager if it is still installed.
func (s *Service) Pick(want string) string {
	have := s.Managers()
	switch {
	case slices.Contains(have, want):
		return want
	case len(have) > 0:
		return have[0]
	}
	return ""
}

func (s *Service) account() string {
	if s.Account == nil || s.Account() == "root" {
		return ""
	}
	return s.Account()
}

// rolling reports whether this openSUSE has no versions, so that all of it is replaced bit by bit.
func (s *Service) rolling() bool {
	id := s.system().release["ID"]
	return strings.Contains(id, "tumbleweed") || strings.Contains(id, "slowroll")
}

func (s *Service) flake() bool {
	_, err := os.Stat(s.path("etc/nixos/flake.nix"))
	return err == nil
}

// Command is what upgrades the system with a package manager.
func (s *Service) Command(manager string) string {
	for _, m := range managers {
		switch {
		case m.name != manager:
			continue
		case m.account:
			return "runuser -u " + s.account() + " -- " + m.run
		case m.kind == Zypper && s.rolling():
			return "zypper refresh && zypper dist-upgrade"
		case m.kind == Nix && s.flake():
			return "nix --extra-experimental-features 'nix-command flakes' flake update --flake /etc/nixos && nixos-rebuild switch"
		}
		return m.run
	}
	return ""
}

type Update struct {
	Name     string `json:"name"`
	From     string `json:"from,omitempty"` // empty for one that is newly needed
	To       string `json:"to"`
	Security bool   `json:"security"`
}

// Updates refreshes the package lists and returns what an upgrade would install.
// If the lists can't be refreshed that is an error, but the rest is still returned.
func (s *Service) Updates(ctx context.Context) ([]Update, error) {
	var out []Update
	var err error
	switch s.Kind() {
	case Apt:
		out, err = s.aptUpdates(ctx)
	case Dnf:
		out, err = s.dnfUpdates(ctx)
	case Zypper:
		out, err = s.zypperUpdates(ctx)
	case Pacman:
		out, err = s.pacmanUpdates(ctx)
	case Nix:
		out, err = s.nixUpdates(ctx)
	}
	if out == nil {
		out = []Update{}
	}
	return out, err
}

func (s *Service) aptUpdates(ctx context.Context) ([]Update, error) {
	_, warn := s.Run.Output(ctx, "apt-get", "update", "-qq", "-o", "APT::Update::Error-Mode=any")
	raw, err := s.Run.Output(ctx, "apt-get", "--simulate", "-o", "Debug::NoLocking=true", "dist-upgrade")
	if err != nil {
		return nil, err
	}
	return parseApt(raw), warn
}

// Inst fwupd [1.9.31] (2.0.20 Ubuntu:24.04/noble-updates, Ubuntu:24.04/noble-security [amd64])
var instRe = regexp.MustCompile(`^Inst (\S+) (?:\[([^\]]*)\] )?\((\S+) (.*)`)

func parseApt(raw []byte) []Update {
	var out []Update
	for l := range strings.Lines(string(raw)) {
		if m := instRe.FindStringSubmatch(strings.TrimSpace(l)); m != nil {
			out = append(out, Update{Name: m[1], From: m[2], To: m[3], Security: strings.Contains(m[4], "-security") || strings.Contains(m[4], "Debian-Security")})
		}
	}
	return out
}

// dnfUpdates works with version 4 and 5. Both end with 100 if there are updates.
func (s *Service) dnfUpdates(ctx context.Context) ([]Update, error) {
	raw, err := s.Run.Output(ctx, "dnf", "-q", "-y", "--refresh", "check-update")
	list := parseDnf(raw)
	if len(list) == 0 {
		return nil, err
	}
	safe, _ := s.Run.Output(ctx, "dnf", "-q", "-y", "check-update", "--security")
	security := map[string]bool{}
	for _, u := range parseDnf(safe) {
		security[u.Name] = true
	}
	have := map[string]string{}
	raw, _ = s.Run.Output(ctx, "rpm", "-qa", "--qf", "%{NAME}.%{ARCH} %|EPOCH?{%{EPOCH}:}|%{VERSION}-%{RELEASE}\n")
	for l := range strings.Lines(string(raw)) {
		if name, version, ok := strings.Cut(strings.TrimSpace(l), " "); ok {
			have[name] = version // the newest one is the last
		}
	}
	for i, u := range list {
		name, _, _ := cutLast(u.Name, ".")
		list[i] = Update{Name: name, From: have[u.Name], To: u.To, Security: security[u.Name]}
	}
	return list, nil
}

func cutLast(s, sep string) (before, after string, found bool) {
	if i := strings.LastIndex(s, sep); i >= 0 {
		return s[:i], s[i+len(sep):], true
	}
	return s, "", false
}

// parseDnf reads lines such as "glibc.x86_64   2.39-147.el10_3.3   baseos". The names keep their processor.
func parseDnf(raw []byte) []Update {
	var out []Update
	seen := map[string]bool{}
	for l := range strings.Lines(string(raw)) {
		if strings.HasPrefix(l, "Obsolet") {
			break
		}
		f := strings.Fields(l)
		if len(f) == 3 && strings.Contains(f[0], ".") && strings.Contains(f[1], "-") && !seen[f[0]] {
			seen[f[0]] = true
			out = append(out, Update{Name: f[0], To: f[1]})
		}
	}
	return out
}

func (s *Service) zypperUpdates(ctx context.Context) ([]Update, error) {
	_, warn := s.Run.Output(ctx, "zypper", "--non-interactive", "--quiet", "refresh")
	verb := "update"
	if s.rolling() {
		verb = "dist-upgrade"
	}
	// It ends with a number other than 0 for hints too, for example that a restart is needed.
	raw, err := s.Run.Output(ctx, "zypper", "--non-interactive", "--xmlout", "--no-refresh", verb, "--dry-run")
	list, bad := parseZypper(raw)
	if bad != nil {
		return nil, errors.Join(err, bad)
	}
	if !s.rolling() && len(list) > 0 { // only versions have announcements that say what is for security
		raw, _ = s.Run.Output(ctx, "zypper", "--non-interactive", "--xmlout", "--no-refresh", "patch", "--category", "security", "--dry-run")
		safe, _ := parseZypper(raw)
		security := map[string]bool{}
		for _, u := range safe {
			security[u.Name] = true
		}
		for i := range list {
			list[i].Security = security[list[i].Name]
		}
	}
	return list, warn
}

func parseZypper(raw []byte) ([]Update, error) {
	var out []Update
	d := xml.NewDecoder(bytes.NewReader(raw))
	in, answered, message := "", false, false
	for {
		t, err := d.Token()
		if errors.Is(err, io.EOF) && answered {
			return out, nil
		}
		if err != nil {
			return out, fmt.Errorf("zypper's answer can't be read: %w", err)
		}
		e, ok := t.(xml.StartElement)
		if !ok {
			if text, ok := t.(xml.CharData); ok && message { // for example that another zypper is running
				return nil, errors.New(strings.TrimSpace(string(text)))
			}
			continue
		}
		answered = answered || e.Name.Local == "install-summary"
		message = e.Name.Local == "message" && slices.ContainsFunc(e.Attr, func(a xml.Attr) bool { return a.Name.Local == "type" && a.Value == "error" })
		if strings.HasPrefix(e.Name.Local, "to-") {
			in = e.Name.Local
		}
		if e.Name.Local != "solvable" || in == "to-remove" {
			continue
		}
		a := map[string]string{}
		for _, x := range e.Attr {
			a[x.Name.Local] = x.Value
		}
		if a["type"] == "package" {
			out = append(out, Update{Name: a["name"], From: a["edition-old"], To: a["edition"]})
		}
	}
}

// pacmanUpdates refreshes a copy of the lists. Installing something with fresh lists,
// but without upgrading the rest, is what breaks this system.
func (s *Service) pacmanUpdates(ctx context.Context) ([]Update, error) {
	dir := s.path("var/lib/pacman")
	if raw, err := s.Run.Output(ctx, "pacman-conf", "DBPath"); err == nil && len(bytes.TrimSpace(raw)) > 0 {
		dir = strings.TrimSpace(string(raw))
	}
	db := s.path("var/cache/stevedore95/pacman") // kept, so that only what changed is downloaded
	if err := os.MkdirAll(db, 0o755); err != nil {
		return nil, err
	}
	local := filepath.Join(db, "local")
	os.Remove(local)
	if err := os.Symlink(filepath.Join(dir, "local"), local); err != nil {
		return nil, err
	}
	_, warn := s.Run.Output(ctx, "pacman", "-Sy", "--dbpath", db, "--logfile", "/dev/null")
	raw, _ := s.Run.Output(ctx, "pacman", "-Qu", "--dbpath", db) // it fails if there is nothing
	return parsePacman(raw), warn
}

func parsePacman(raw []byte) []Update {
	var out []Update
	for l := range strings.Lines(string(raw)) {
		if f := strings.Fields(l); len(f) == 4 && f[2] == "->" { // "[ignored]" follows the ones to be left alone
			out = append(out, Update{Name: f[0], From: f[1], To: f[3]})
		}
	}
	return out
}

// nixUpdates compares the version of the whole system, which is one thing here.
func (s *Service) nixUpdates(ctx context.Context) ([]Update, error) {
	raw, err := s.Run.Output(ctx, "nixos-version", "--json")
	if err != nil {
		return nil, err
	}
	var have struct{ NixosVersion, NixpkgsRevision string }
	if err := json.Unmarshal(raw, &have); err != nil {
		return nil, err
	}
	m := releaseRe.FindString(have.NixosVersion)
	if m == "" || have.NixpkgsRevision == "" {
		return nil, nil // made from a checkout of its own
	}
	channel := "nixos-" + m
	if strings.Contains(have.NixosVersion, "pre") {
		channel = "nixos-unstable"
	}
	ctx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, "GET", "https://channels.nixos.org/"+channel+"/git-revision", nil)
	if err != nil {
		return nil, err
	}
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, err
	}
	defer res.Body.Close()
	now, err := io.ReadAll(io.LimitReader(res.Body, 100))
	if rev := strings.TrimSpace(string(now)); err != nil || res.StatusCode != 200 || len(rev) < 40 {
		return nil, fmt.Errorf("channels.nixos.org answered %s", res.Status)
	} else if !strings.HasPrefix(rev, have.NixpkgsRevision) {
		return []Update{{Name: "NixOS", From: have.NixosVersion, To: m + " (" + rev[:7] + ")"}}, nil
	}
	return nil, nil
}

var releaseRe = regexp.MustCompile(`^\d\d\.\d\d`)

// RestartNeeded reports whether an update waits for a restart of the server. It only
// looks at a few files, because it is asked all the time.
func (s *Service) RestartNeeded() bool {
	for _, f := range []string{"run/reboot-required", "run/reboot-needed"} {
		if _, err := os.Stat(s.path(f)); err == nil {
			return true
		}
	}
	switch s.Kind() {
	case Nix:
		for _, part := range []string{"kernel", "initrd", "kernel-modules"} {
			was, err1 := os.Readlink(s.path("run/booted-system/" + part))
			is, err2 := os.Readlink(s.path("run/current-system/" + part))
			if err1 == nil && err2 == nil && was != is {
				return true
			}
		}
	case Dnf, Zypper, Pacman:
		// These don't say so themselves: a kernel or the C library that came after the start.
		since := s.started()
		if since.IsZero() {
			return false
		}
		found, _ := filepath.Glob(s.path("usr/lib/modules/*/vmlinuz"))
		for _, f := range append(found, s.path("usr/lib64/libc.so.6"), s.path("usr/lib/libc.so.6")) {
			if arrived(f).After(since) {
				return true
			}
		}
	}
	return false
}

// started is when the first program of the system started. In a container that isn't when the computer did.
func (s *Service) started() time.Time {
	stat, err := os.ReadFile(s.path("proc/1/stat"))
	_, rest, ok := cutLast(string(stat), ")")
	f := strings.Fields(rest)
	if err != nil || !ok || len(f) < 20 {
		return time.Time{}
	}
	ticks, err := strconv.ParseInt(f[19], 10, 64)
	if err != nil {
		return time.Time{}
	}
	raw, _ := os.ReadFile(s.path("proc/stat"))
	for sc := bufio.NewScanner(bytes.NewReader(raw)); sc.Scan(); {
		if v, ok := strings.CutPrefix(sc.Text(), "btime "); ok {
			boot, _ := strconv.ParseInt(strings.TrimSpace(v), 10, 64)
			return time.Unix(boot+ticks/100, 0)
		}
	}
	return time.Time{}
}

// arrived is when a file was put in its place, whatever time it carries itself.
func arrived(path string) time.Time {
	info, err := os.Stat(path)
	if err != nil {
		return time.Time{}
	}
	if st, ok := info.Sys().(*syscall.Stat_t); ok {
		return changed(st)
	}
	return time.Time{}
}
