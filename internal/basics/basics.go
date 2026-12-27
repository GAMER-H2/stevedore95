// Package basics does the small jobs every new server needs once: the clock, the name,
// Docker, a way in, automatic security updates. It first looks at what is done already.
package basics

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

type Service struct {
	Run run.Runner
	Has func(string) bool
	// Root is "/", except in tests.
	Root string
	// Docker is the script that installs Docker.
	Docker []byte
	// Zoned hears about a new time zone, because a running program keeps the old one.
	Zoned func(*time.Location)
}

// The jobs, in the order they are done.
const (
	Clock  = "clock"
	Name   = "name"
	Space  = "space"
	Docker = "docker"
	SSH    = "ssh"
	Fixes  = "fixes"
	Awake  = "awake"
)

var order = []string{Clock, Name, Space, Docker, SSH, Fixes, Awake}

// Item is a job, and whether it is still to be done. Those that don't concern this server are left out.
type Item struct {
	ID   string `json:"id"`
	Done bool   `json:"done"`
	// Why tells apart the reasons: for Docker "missing", "stopped" or "offline".
	Why string `json:"why,omitempty"`
	// Online is set if the job downloads something.
	Online bool `json:"online"`
}

type Status struct {
	Items []Item `json:"items"`
	Zone  string `json:"zone"`
	Host  string `json:"host"`
	// Unused and Used are the bytes of the system disk that Linux leaves alone, and those it uses.
	Unused uint64 `json:"unused,omitempty"`
	Used   uint64 `json:"used,omitempty"`
}

func (s *Service) path(p string) string { return filepath.Join(s.Root, p) }

func (s *Service) active(ctx context.Context, units ...string) bool {
	for _, u := range units {
		raw, _ := s.Run.Output(ctx, "systemctl", "is-active", u) // it fails for a stopped one
		if strings.TrimSpace(string(raw)) == "active" {
			return true
		}
	}
	return false
}

// Status looks at everything. zone is the time zone of the person asking.
func (s *Service) Status(ctx context.Context, zone string) Status {
	st := Status{Items: []Item{}, Zone: "Etc/UTC"}
	add := func(id string, done bool, why string, online bool) {
		st.Items = append(st.Items, Item{id, done, why, online && !done})
	}
	apt := s.Has("apt-get")

	raw, err := s.Run.Output(ctx, "timedatectl", "show")
	if err == nil {
		clock := values(raw)
		st.Zone = clock["Timezone"]
		// Only the default is a sign that nobody chose: people travel, and servers can be elsewhere.
		unset := strings.TrimPrefix(st.Zone, "Etc/") == "UTC" || st.Zone == ""
		theirs := strings.TrimPrefix(known(zone), "Etc/")
		zoned := !unset || theirs == "UTC" || theirs == ""
		synced := clock["NTP"] == "yes" || clock["CanNTP"] == "no" && !apt
		add(Clock, zoned && synced, "", clock["CanNTP"] == "no")
	}

	host, _ := s.Run.Output(ctx, "hostname")
	st.Host = strings.TrimSpace(string(host))
	if found := s.active(ctx, "avahi-daemon"); found || apt {
		add(Name, found, "", !s.Has("avahi-daemon"))
	}

	if l := s.leftover(ctx); l != nil {
		st.Unused, st.Used = l.free, l.size
		add(Space, l.free < spare(l.size), "", false)
	}

	switch {
	case !s.Has("docker"):
		add(Docker, false, "missing", true)
	case !s.active(ctx, "docker"):
		add(Docker, false, "stopped", false)
	case exists(s.path("usr/local/lib/stevedore95-docker/files")):
		add(Docker, false, "offline", true)
	default:
		add(Docker, true, "", false)
	}

	if s.active(ctx, "ssh.socket", "ssh", "sshd") {
		add(SSH, true, "", false)
	} else if apt && !s.Has("sshd") { // somebody turned it off otherwise
		add(SSH, false, "", true)
	}

	if apt {
		conf, _ := s.Run.Output(ctx, "apt-config", "dump", "APT::Periodic::Unattended-Upgrade")
		has := s.Has("unattended-upgrade")
		add(Fixes, has && strings.Contains(string(conf), `"1"`), "", !has)
	}

	if s.sleeps(ctx) {
		target, _ := s.Run.Output(ctx, "systemctl", "is-enabled", "sleep.target")
		add(Awake, strings.TrimSpace(string(target)) == "masked", "", false)
	}
	return st
}

func values(raw []byte) map[string]string {
	out := map[string]string{}
	for sc := bufio.NewScanner(bytes.NewReader(raw)); sc.Scan(); {
		if k, v, ok := strings.Cut(sc.Text(), "="); ok {
			out[k] = strings.Trim(v, `"`)
		}
	}
	return out
}

func exists(path string) bool {
	_, err := os.Stat(path)
	return err == nil
}

// sleeps reports whether this computer may go to sleep by itself: laptops when they are
// closed, and any with a desktop when nobody uses it.
func (s *Service) sleeps(ctx context.Context) bool {
	raw, _ := os.ReadFile(s.path("sys/class/dmi/id/chassis_type"))
	if slices.Contains([]string{"8", "9", "10", "14", "30", "31", "32"}, strings.TrimSpace(string(raw))) {
		return true
	}
	return s.active(ctx, "display-manager")
}

type volume struct {
	path, group string
	size, free  uint64
}

// leftover finds a system volume in a group that has room left. The installer of Ubuntu
// Server gives the system 100 GB at most, however big the disk is. A group with other
// volumes was planned by somebody, and stays as it is.
func (s *Service) leftover(ctx context.Context) *volume {
	if !s.Has("lvs") || !s.Has("lvextend") {
		return nil
	}
	raw, err := s.Run.Output(ctx, "findmnt", "-n", "-o", "SOURCE,FSTYPE", s.Root)
	f := strings.Fields(string(raw))
	if err != nil || len(f) != 2 || !strings.HasPrefix(f[0], "/dev/") || f[1] != "ext4" && f[1] != "xfs" {
		return nil
	}
	raw, err = s.Run.Output(ctx, "lvs", "--reportformat", "json", "--units", "b", "--nosuffix", "-o", "lv_path,vg_name,lv_size,vg_free,lv_count,segtype", f[0])
	var out struct {
		Report []struct {
			LV []struct {
				Path  string `json:"lv_path"`
				Group string `json:"vg_name"`
				Size  string `json:"lv_size"`
				Free  string `json:"vg_free"`
				Count string `json:"lv_count"`
				Type  string `json:"segtype"`
			} `json:"lv"`
		} `json:"report"`
	}
	if err != nil || json.Unmarshal(raw, &out) != nil || len(out.Report) != 1 || len(out.Report[0].LV) != 1 {
		return nil // not on LVM
	}
	l := out.Report[0].LV[0]
	if l.Count != "1" || l.Type != "linear" {
		return nil
	}
	size, _ := strconv.ParseUint(l.Size, 10, 64)
	free, _ := strconv.ParseUint(l.Free, 10, 64)
	return &volume{l.Path, l.Group, size, free}
}

// spare is how much may stay unused without being worth a mention.
func spare(size uint64) uint64 { return max(1<<30, size/20) }

// Wish says which jobs to do.
type Wish struct {
	Items []string `json:"items"`
	Zone  string   `json:"zone"`
	Name  string   `json:"name"`
}

var hostRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9-]{0,61}[a-z0-9])?$`)

func (w Wish) Check() error {
	if len(w.Items) == 0 {
		return errors.New("choose at least one thing")
	}
	for _, i := range w.Items {
		if !slices.Contains(order, i) {
			return errors.New("unknown operation")
		}
	}
	if slices.Contains(w.Items, Name) && !hostRe.MatchString(w.Name) {
		return errors.New("a name for the server can have small letters, digits and hyphens")
	}
	if slices.Contains(w.Items, Clock) && !zoneRe.MatchString(w.Zone) {
		return errors.New("choose a time zone")
	}
	return nil
}

// Do does the chosen jobs. One that fails doesn't keep the others from being done.
func (s *Service) Do(ctx context.Context, w io.Writer, wish Wish) error {
	if err := wish.Check(); err != nil {
		return err
	}
	p := &worker{Service: s, ctx: ctx, w: w}
	jobs := map[string]func() error{Clock: func() error { return p.clock(wish.Zone) }, Name: func() error { return p.name(wish.Name) },
		Space: p.space, Docker: p.docker, SSH: p.ssh, Fixes: p.fixes, Awake: p.awake}
	var errs []error
	for _, id := range order {
		if !slices.Contains(wish.Items, id) {
			continue
		}
		if err := jobs[id](); err != nil {
			fmt.Fprintf(w, "%v\n", err)
			errs = append(errs, err)
		}
		fmt.Fprintln(w)
	}
	if len(errs) == 1 {
		return errs[0]
	}
	return errors.Join(errs...)
}

type worker struct {
	*Service
	ctx     context.Context
	w       io.Writer
	updated bool
}

func (p *worker) run(name string, args ...string) error {
	return p.Run.Stream(p.ctx, p.w, "", name, args...)
}

// install adds packages. A new server is often busy with its first updates, so it waits for those.
func (p *worker) install(names ...string) error {
	wait := []string{"-o", "DPkg::Lock::Timeout=600"}
	if !p.updated {
		if err := p.run("apt-get", append(wait, "update", "-q")...); err != nil {
			return err
		}
		p.updated = true
	}
	return p.run("apt-get", append(append(wait, "install", "-y", "-q"), names...)...)
}

func (p *worker) clock(zone string) error {
	zone = known(zone)
	if !exists(p.path(filepath.Join("usr/share/zoneinfo", zone))) && p.Has("apt-get") {
		if err := p.install("tzdata"); err != nil {
			return err
		}
	}
	if err := p.run("timedatectl", "set-timezone", zone); err != nil {
		return err
	}
	if loc, err := time.LoadLocation(zone); err == nil && p.Zoned != nil {
		p.Zoned(loc)
	}
	raw, _ := p.Run.Output(p.ctx, "timedatectl", "show")
	switch clock := values(raw); {
	case clock["NTP"] == "yes":
		return nil
	case clock["CanNTP"] == "no" && p.Has("apt-get"):
		if err := p.install("systemd-timesyncd"); err != nil {
			return err
		}
	}
	return p.run("timedatectl", "set-ntp", "true")
}

func (p *worker) name(name string) error {
	raw, _ := p.Run.Output(p.ctx, "hostname")
	if old := strings.TrimSpace(string(raw)); old != name {
		if err := p.run("hostnamectl", "set-hostname", name); err != nil {
			return err
		}
		if err := p.hosts(old, name); err != nil {
			return err
		}
	}
	if !p.Has("avahi-daemon") {
		if err := p.install("avahi-daemon"); err != nil {
			return err
		}
	}
	if err := p.run("systemctl", "enable", "--now", "avahi-daemon"); err != nil {
		return err
	}
	return p.run("systemctl", "restart", "avahi-daemon") // for the new name
}

// hosts lets the server find itself under its new name. Without that, sudo is slow.
func (p *worker) hosts(old, name string) error {
	path := p.path("etc/hosts")
	raw, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	lines := strings.Split(string(raw), "\n")
	done := false
	for i, l := range lines {
		text, note, _ := strings.Cut(l, "#")
		f := strings.Fields(text)
		if len(f) < 2 || f[0] != "127.0.1.1" {
			continue
		}
		for k, n := range f[1:] {
			if n == old {
				f[k+1] = name
			}
		}
		if !slices.Contains(f[1:], name) {
			f = append(f, name)
		}
		if lines[i] = f[0] + "\t" + strings.Join(f[1:], " "); note != "" {
			lines[i] += " #" + note
		}
		done = true
	}
	if !done {
		lines = append([]string{"127.0.1.1\t" + name}, lines...)
	}
	return store.WriteFile(path, []byte(strings.Join(lines, "\n")), 0o644)
}

func (p *worker) space() error {
	l := p.leftover(p.ctx)
	if l == nil || l.free < spare(l.size) {
		return nil
	}
	return p.run("lvextend", "--resizefs", "--extents", "+100%FREE", l.path)
}

func (p *worker) docker() error {
	if p.Has("docker") && !p.active(p.ctx, "docker") {
		return p.run("systemctl", "enable", "--now", "docker")
	}
	f, err := os.CreateTemp("", "docker-*.sh")
	if err != nil {
		return err
	}
	defer os.Remove(f.Name())
	_, err = f.Write(p.Docker)
	if err = errors.Join(err, f.Close()); err != nil {
		return err
	}
	return p.run("sh", f.Name(), "docker")
}

func (p *worker) ssh() error {
	if err := p.install("openssh-server"); err != nil {
		return err
	}
	return p.run("systemctl", "enable", "--now", "ssh")
}

func (p *worker) fixes() error {
	if !p.Has("unattended-upgrade") {
		if err := p.install("unattended-upgrades"); err != nil {
			return err
		}
	}
	fmt.Fprintln(p.w, "Turning on automatic security updates")
	return store.WriteFile(p.path("etc/apt/apt.conf.d/20auto-upgrades"), []byte("APT::Periodic::Update-Package-Lists \"1\";\nAPT::Periodic::Unattended-Upgrade \"1\";\n"), 0o644)
}

func (p *worker) awake() error {
	// The lid has to be ignored too, or the server goes on trying to sleep while it is closed.
	dir := p.path("etc/systemd/logind.conf.d")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	conf := "# Made by Stevedore95: a server stays awake with its lid closed.\n[Login]\nHandleLidSwitch=ignore\nHandleLidSwitchExternalPower=ignore\nHandleLidSwitchDocked=ignore\n"
	if err := store.WriteFile(filepath.Join(dir, "stevedore95.conf"), []byte(conf), 0o644); err != nil {
		return err
	}
	if err := p.run("systemctl", "mask", "sleep.target", "suspend.target", "hibernate.target", "hybrid-sleep.target"); err != nil {
		return err
	}
	return p.run("systemctl", "kill", "--signal=HUP", "systemd-logind") // reads its settings again
}

var zoneRe = regexp.MustCompile(`^[A-Za-z][A-Za-z0-9_+-]*(/[A-Za-z0-9_+-]+){0,2}$`)

// Browsers still use the names of some cities from long ago, which newer systems don't have.
var renamed = map[string]string{"Asia/Calcutta": "Asia/Kolkata", "Asia/Saigon": "Asia/Ho_Chi_Minh", "Asia/Katmandu": "Asia/Kathmandu", "Asia/Rangoon": "Asia/Yangon",
	"Europe/Kiev": "Europe/Kyiv", "America/Buenos_Aires": "America/Argentina/Buenos_Aires", "America/Cordoba": "America/Argentina/Cordoba", "America/Mendoza": "America/Argentina/Mendoza",
	"America/Catamarca": "America/Argentina/Catamarca", "America/Jujuy": "America/Argentina/Jujuy", "America/Godthab": "America/Nuuk", "America/Indianapolis": "America/Indiana/Indianapolis",
	"America/Louisville": "America/Kentucky/Louisville", "America/Coral_Harbour": "America/Atikokan", "Atlantic/Faeroe": "Atlantic/Faroe", "Africa/Asmera": "Africa/Asmara",
	"Pacific/Ponape": "Pacific/Pohnpei", "Pacific/Truk": "Pacific/Chuuk", "Pacific/Enderbury": "Pacific/Kanton"}

func known(zone string) string {
	if n := renamed[zone]; n != "" {
		return n
	}
	return zone
}
