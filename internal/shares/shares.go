// Package shares opens folders of the server to other computers over SMB. It
// runs its own copy of Samba with its own settings, so an existing Samba setup
// is never changed.
package shares

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/user"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"

	"github.com/GAMER-H2/stevedore95/internal/disks"
	"github.com/GAMER-H2/stevedore95/internal/packages"
	"github.com/GAMER-H2/stevedore95/internal/run"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

const Unit = "stevedore95-smb.service"

type Service struct {
	Run      run.Runner
	Store    *store.Store
	Has      func(program string) bool
	Packages *packages.Service
	Dir      string // for the settings and passwords of our Samba
	Units    string // systemd's folder for local units
	// FSType names the filesystem a folder is on.
	FSType func(path string) string

	mu sync.Mutex
}

// Account is the system account Samba uses for a user or computer.
func Account(id string) string { return "s95-" + strings.ToLower(id) }

var (
	shareRe = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}_ .-]{0,39}$`)
	loginRe = regexp.MustCompile(`^[\p{L}\p{N}_][\p{L}\p{N}_ .'-]{0,31}$`)
)

// LoginOK reports whether a user name can be used to connect. Some characters
// have a special meaning in Samba's list of users.
func LoginOK(name string) bool { return loginRe.MatchString(name) }

// CheckName refuses names Samba uses itself, and ones Windows can't show.
func CheckName(name string) error {
	if !shareRe.MatchString(name) || strings.HasSuffix(name, " ") || strings.HasSuffix(name, ".") {
		return errors.New("the name can have up to 40 letters, numbers, spaces, dots, - and _")
	}
	if slices.Contains([]string{"global", "homes", "printers", "print$", "ipc$"}, strings.ToLower(name)) {
		return fmt.Errorf("%s can't be used as a name", name)
	}
	return nil
}

func CheckPath(path string) error {
	if strings.ContainsAny(path, "%\"\\\r\n") || strings.TrimSpace(path) != path {
		return errors.New(`folders with %, " or \ in their name can't be shared`)
	}
	return nil
}

// Access is what a user may do in a share: "", read or write.
func Access(u store.User, s store.Share) string {
	how := ""
	if s.For != "" && s.For != u.ID {
		return ""
	}
	if u.IsAdmin() {
		how = "write"
	}
	for _, f := range u.Folders {
		if !u.IsAdmin() && disks.Under(s.Path, f.Path) && (how == "" || f.Write) {
			how = map[bool]string{true: "write", false: "read"}[f.Write]
		}
	}
	if s.Guest == "write" || s.Guest == "read" && how == "" {
		how = s.Guest
	}
	if s.ReadOnly && how == "write" {
		how = "read"
	}
	return how
}

func (s *Service) path(parts ...string) string {
	return filepath.Join(append([]string{s.Dir}, parts...)...)
}
func (s *Service) conf() string { return s.path("smb.conf") }

const header = `# Written by Stevedore95. Changes made here are lost.
[global]
  server role = standalone server
  workgroup = WORKGROUP
  server string = %s
  disable netbios = yes
  smb ports = 445
  map to guest = Bad User
  username map = %[2]s/users
  passdb backend = tdbsam
  private dir = %[2]s/private
  lock directory = %[2]s/lock
  state directory = %[2]s/state
  cache directory = %[2]s/cache
  pid directory = %[2]s/run
  ncalrpc dir = %[2]s/ncalrpc
  logging = systemd
  load printers = no
  printcap name = /dev/null
  disable spoolss = yes
  unix extensions = no
  smb3 unix extensions = no
  use sendfile = yes
  vfs objects = catia fruit streams_xattr
  fruit:metadata = stream
  fruit:model = MacSamba
  fruit:veto_appledouble = no
  fruit:nfs_aces = no
  fruit:wipe_intentionally_left_blank_rfork = yes
  fruit:delete_empty_adfiles = yes
  inherit owner = yes
  inherit permissions = yes
  map archive = no
  veto files = /.stevedore95-bin/
  read only = yes
`

// group is the group of a folder, which new files in the share get too.
func group(path string) string {
	st, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if sys, ok := st.Sys().(*syscall.Stat_t); ok && sys.Gid != 0 {
		if g, err := user.LookupGroupId(strconv.Itoa(int(sys.Gid))); err == nil {
			return g.Name
		}
	}
	return ""
}

// plain filesystems can't keep the extra information macOS sends.
var plain = []string{"vfat", "exfat", "msdos"}

func (s *Service) section(b *strings.Builder, name, path string, lines ...string) {
	fmt.Fprintf(b, "\n[%s]\n  path = %s\n  force user = root\n", name, path)
	if g := group(path); g != "" {
		fmt.Fprintf(b, "  force group = %s\n", g)
	}
	if slices.Contains(plain, s.FSType(path)) {
		b.WriteString("  vfs objects =\n  store dos attributes = no\n  inherit owner = no\n")
	}
	for _, l := range lines {
		b.WriteString("  " + l + "\n")
	}
}

// trusted reports whether only admins can open a share. They may read all of the server anyway, so shortcuts in it can
// lead out of it. For others, a link that somebody or some container made would open folders they weren't given.
func trusted(c store.Config, sh store.Share) bool {
	return sh.Guest == "" && !slices.ContainsFunc(c.Users, func(u store.User) bool { return !u.IsAdmin() && Access(u, sh) != "" })
}

// config builds Samba's settings. Everything in a share is done as root, like
// in the desktop's own file explorer, and new files get the owner of the
// folder they are in. Who may connect is decided by the lists of users.
func (s *Service) config(c store.Config) string {
	var b strings.Builder
	name := strings.Map(func(r rune) rune {
		if strings.ContainsRune("%\"\\", r) || r < ' ' {
			return -1
		}
		return r
	}, c.Settings.ServerName)
	fmt.Fprintf(&b, header, name, s.Dir)
	for _, sh := range c.Shares {
		var in, writers []string
		for _, u := range c.Users {
			switch Access(u, sh) {
			case "write":
				writers = append(writers, Account(u.ID))
				fallthrough
			case "read":
				in = append(in, Account(u.ID))
			}
		}
		lines := []string{}
		if sh.Guest == "" {
			// Without anyone to let in, an empty list would let in everybody.
			lines = append(lines, "valid users = "+strings.Join(append(in, "root"), " "), "invalid users = root")
		} else {
			lines = append(lines, "guest ok = yes")
		}
		if sh.Guest == "write" && !sh.ReadOnly {
			lines = append(lines, "read only = no")
		} else if len(writers) > 0 {
			lines = append(lines, "write list = "+strings.Join(writers, " "))
		}
		if sh.For != "" {
			lines = append(lines, "browseable = no")
		}
		if trusted(c, sh) {
			lines = append(lines, "wide links = yes")
		}
		if sh.Path == "/" {
			lines = append(lines, "dont descend = proc,sys,dev,run")
		}
		s.section(&b, sh.Name, sh.Path, lines...)
	}
	for _, p := range c.Computers {
		lines := []string{"valid users = " + Account(p.ID), "read only = no", "comment = Backups of " + strings.Map(func(r rune) rune {
			if strings.ContainsRune("%\"\\", r) {
				return -1
			}
			return r
		}, p.Name)}
		if p.System == "mac" {
			lines = append(lines, "fruit:time machine = yes")
			if p.LimitGB > 0 {
				lines = append(lines, fmt.Sprintf("fruit:time machine max size = %dG", p.LimitGB))
			}
		} else {
			lines = append(lines, "browseable = no")
			if p.LimitGB > 0 {
				lines = append(lines, "dfree command = "+s.path("room", p.ID), "dfree cache time = 60")
			}
		}
		s.section(&b, ComputerShare(p), p.Path, lines...)
	}
	return b.String()
}

// ComputerShare is the name of the share a computer backs up to.
func ComputerShare(p store.Computer) string { return "Backup-" + p.Login }

const unit = `# Written by Stevedore95.
[Unit]
Description=Stevedore95 file sharing (Samba)
After=network-online.target local-fs.target
Wants=network-online.target

[Service]
Type=notify
# Through env, because SELinux gives smbd narrow rights if systemd starts it itself:
# it could only share folders that were marked for that.
ExecStart=/usr/bin/env %ssmbd --foreground --no-process-group -s %s
Restart=on-failure
RestartSec=5
LimitNOFILE=65536

[Install]
WantedBy=multi-user.target
`

const finderUnit = "stevedore95-wsdd.service"

const finder = `# Written by Stevedore95.
[Unit]
Description=Stevedore95 file sharing (shows the server on Windows computers)
After=network-online.target
Wants=network-online.target

[Service]
ExecStart=/usr/bin/env wsdd --shortlog
DynamicUser=yes
Restart=on-failure
RestartSec=5

[Install]
WantedBy=multi-user.target
`

// volatile reports whether our unit is gone after a restart of the server. On
// NixOS there is no other place for it, so it is made again each time.
func (s *Service) volatile() bool { return strings.HasPrefix(s.Units, "/run/") }

// Active reports whether anything is shared.
func Active(c store.Config) bool { return len(c.Shares)+len(c.Computers) > 0 }

// own are the services of the system's Samba, by the names different systems give them.
var own = []string{"smbd.service", "nmbd.service", "smb.service", "nmb.service", "samba-ad-dc.service", "samba.service"}

// Taken says why sharing can't be turned on, or returns "".
func (s *Service) Taken(ctx context.Context) string {
	for _, u := range []string{"smbd.service", "smb.service", "samba-ad-dc.service", "samba.service"} {
		if raw, _ := s.Run.Output(ctx, "systemctl", "is-active", u); strings.TrimSpace(string(raw)) == "active" {
			return "This server already shares files with its own Samba setup (" + u + "). Only one can run at a time."
		}
	}
	if !s.Running(ctx) {
		l, err := net.Listen("tcp", ":445")
		if errors.Is(err, syscall.EADDRINUSE) {
			return "Another program on this server already uses the port for file sharing (445), perhaps a Samba container."
		}
		if err == nil {
			l.Close()
		}
	}
	return ""
}

// Replace turns off the server's own Samba. Its settings stay in /etc/samba.
func (s *Service) Replace(ctx context.Context, w io.Writer) error {
	var err error
	for _, u := range own {
		if raw, _ := s.Run.Output(ctx, "systemctl", "is-active", u); strings.TrimSpace(string(raw)) == "active" {
			err = errors.Join(err, s.Run.Stream(ctx, w, "", "systemctl", "disable", "--now", u))
		}
	}
	return err
}

// Running reports whether our Samba is up.
func (s *Service) Running(ctx context.Context) bool {
	raw, _ := s.Run.Output(ctx, "systemctl", "is-active", Unit)
	return strings.TrimSpace(string(raw)) == "active"
}

// Outdated reports whether another version of Stevedore95 wrote the settings.
func (s *Service) Outdated() bool {
	have, err := os.ReadFile(s.conf())
	return err == nil && string(have) != s.config(s.Store.Get())
}

// Apply makes the running system match the stored shares and users. It is
// called after every change to either, and does nothing when nothing is shared.
func (s *Service) Apply(ctx context.Context) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	c := s.Store.Get()
	unitPath := filepath.Join(s.Units, Unit)
	if !Active(c) {
		if _, err := os.Stat(unitPath); err != nil {
			return nil
		}
		s.Run.Output(ctx, "systemctl", "disable", "--now", Unit)
		if s.volatile() {
			s.Run.Output(ctx, "systemctl", "stop", Unit)
		}
		return s.write(c)
	}
	if !s.Has("smbd") {
		return errors.New("file sharing isn't installed on this server yet")
	}
	if why := s.Taken(ctx); why != "" {
		return errors.New(why)
	}
	for _, d := range []string{"", "lock", "state", "cache", "private", "run", "ncalrpc", "room"} {
		mode := os.FileMode(0o755)
		if d == "private" {
			mode = 0o700
		}
		if err := os.MkdirAll(s.path(d), mode); err != nil {
			return err
		}
	}
	old, _ := os.ReadFile(s.conf())
	if err := s.accounts(ctx, c); err != nil {
		return err
	}
	if err := s.write(c); err != nil {
		return err
	}
	if out, err := s.Run.Output(ctx, "testparm", "--suppress-prompt", s.conf()); err != nil {
		if len(old) > 0 {
			store.WriteFile(s.conf(), old, 0o644)
		}
		return fmt.Errorf("Samba refused the settings: %w %s", err, out)
	}
	path := ""
	if s.volatile() { // systemd doesn't know where the programs of NixOS are
		path = "PATH=" + os.Getenv("PATH") + " "
	}
	want := fmt.Sprintf(unit, path, s.conf())
	if have, _ := os.ReadFile(unitPath); string(have) != want {
		if err := store.WriteFile(unitPath, []byte(want), 0o644); err != nil {
			return err
		}
		if _, err := s.Run.Output(ctx, "systemctl", "daemon-reload"); err != nil {
			return err
		}
	}
	if !s.Running(ctx) {
		args := []string{"enable", "--now", Unit}
		if s.volatile() {
			args = []string{"start", Unit}
		}
		_, err := s.Run.Output(ctx, "systemctl", args...)
		return err
	}
	if _, err := s.Run.Output(ctx, "smbcontrol", "-s", s.conf(), "smbd", "reload-config"); err != nil {
		return err
	}
	// Open connections keep the rights they started with, so they are closed
	// for each share that changed. Computers reconnect by themselves.
	now := sections(s.config(c))
	for name, text := range sections(string(old)) {
		if name != "global" && now[name] != text {
			s.Run.Output(ctx, "smbcontrol", "-s", s.conf(), "smbd", "close-share", name)
		}
	}
	return nil
}

func sections(conf string) map[string]string {
	out := map[string]string{}
	for _, part := range strings.Split(conf, "\n[")[1:] {
		name, text, _ := strings.Cut(part, "]\n")
		out[name] = strings.TrimSpace(text)
	}
	return out
}

// write saves the settings, the list of users and the size limits.
func (s *Service) write(c store.Config) error {
	var users strings.Builder
	for _, u := range c.Users {
		if LoginOK(u.Name) {
			fmt.Fprintf(&users, "!%s = \"%s\"\n", Account(u.ID), u.Name)
		}
	}
	for _, p := range c.Computers {
		fmt.Fprintf(&users, "!%s = \"%s\"\n", Account(p.ID), p.Login)
	}
	if err := store.WriteFile(s.path("users"), []byte(users.String()), 0o644); err != nil {
		return err
	}
	for _, p := range c.Computers {
		if err := s.Room(p); err != nil {
			return err
		}
	}
	return store.WriteFile(s.conf(), []byte(s.config(c)), 0o644)
}

// Room tells Samba how much space a computer has left, so that backup programs
// see the limit instead of the size of the whole disk.
func (s *Service) Room(p store.Computer) error {
	if p.LimitGB <= 0 || p.System == "mac" {
		return nil
	}
	total := int64(p.LimitGB) << 20 // in KB
	free := max(total-p.Used>>10, 0)
	return store.WriteFile(s.path("room", p.ID), fmt.Appendf(nil, "#!/bin/sh\necho %d %d\n", total, free), 0o755)
}

func (s *Service) known(ctx context.Context) ([]string, error) {
	if _, err := os.Stat(s.conf()); err != nil {
		return nil, nil
	}
	raw, err := s.Run.Output(ctx, "pdbedit", "-s", s.conf(), "-L")
	if err != nil {
		return nil, err
	}
	out := []string{}
	for _, l := range strings.Split(string(raw), "\n") {
		if name, _, ok := strings.Cut(l, ":"); ok && strings.HasPrefix(name, "s95-") {
			out = append(out, name)
		}
	}
	return out, nil
}

// accounts removes the logins of users and computers that no longer exist.
func (s *Service) accounts(ctx context.Context, c store.Config) error {
	have, err := s.known(ctx)
	if err != nil {
		return err
	}
	want := map[string]bool{}
	for _, u := range c.Users {
		want[Account(u.ID)] = true
	}
	for _, p := range c.Computers {
		want[Account(p.ID)] = true
	}
	for _, a := range have {
		if !want[a] {
			if _, err := s.Run.Output(ctx, "smbpasswd", "-c", s.conf(), "-x", a); err != nil {
				return err
			}
			s.Run.Output(ctx, "userdel", a)
		}
	}
	return nil
}

// Ready lists the IDs, in lower case, that have a password for sharing.
func (s *Service) Ready(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	names, _ := s.known(ctx)
	for _, n := range names {
		out[strings.TrimPrefix(n, "s95-")] = true
	}
	return out
}

// SetPassword gives a user or computer its password for sharing. Samba needs
// its own kind of hash, which can't be made from the one used for the desktop.
func (s *Service) SetPassword(ctx context.Context, id, password string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, err := os.Stat(s.conf()); err != nil {
		return errors.New("nothing is shared yet")
	}
	if strings.ContainsAny(password, "\r\n") {
		return errors.New("this password can't be used for file sharing")
	}
	name := Account(id)
	if _, err := s.Run.Output(ctx, "id", "-u", name); err != nil {
		if _, err := s.Run.Output(ctx, "useradd", "--system", "--no-create-home", "--home-dir", "/nonexistent", "--shell", "/usr/sbin/nologin", name); err != nil {
			return err
		}
	}
	var out bytes.Buffer
	if err := s.Run.Stream(ctx, &out, password+"\n"+password+"\n", "smbpasswd", "-c", s.conf(), "-s", "-a", name); err != nil {
		return fmt.Errorf("%w\n%s", err, out.String())
	}
	return nil
}

// Install adds the programs file sharing needs. The packages can start a
// Samba of their own, so that is turned off again unless it was there before.
func (s *Service) Install(ctx context.Context, w io.Writer) error {
	had := s.Has("smbd")
	if err := s.Packages.Add(ctx, w, "samba"); err != nil {
		return err
	}
	if !had {
		if err := s.Replace(ctx, w); err != nil {
			return err
		}
		for _, u := range own { // also those that only start with the server
			s.Run.Output(ctx, "systemctl", "disable", u)
		}
	}
	// These make the server show up by itself on Macs and Windows computers.
	for _, tool := range []string{"avahi", "wsdd"} {
		if err := s.Packages.Add(ctx, w, tool); err != nil {
			fmt.Fprintf(w, "Note: %s couldn't be installed. Sharing works without it, but you have to type the server's address.\n", tool)
			continue
		}
		// Only Debian and Ubuntu start what they install.
		unit := map[string]string{"avahi": "avahi-daemon.service", "wsdd": "wsdd.service"}[tool]
		if tool == "wsdd" && s.Packages.Kind() == packages.Dnf { // theirs always starts the system's own Samba
			unit = finderUnit
			if err := store.WriteFile(filepath.Join(s.Units, unit), []byte(finder), 0o644); err != nil {
				return err
			}
			s.Run.Output(ctx, "systemctl", "daemon-reload")
		}
		if s.Packages.Kind() != packages.Apt {
			s.Run.Stream(ctx, w, "", "systemctl", "enable", "--now", unit)
		}
	}
	return nil
}

// Connected lists the shares that are open on some computer right now.
func (s *Service) Connected(ctx context.Context) map[string]bool {
	out := map[string]bool{}
	raw, _ := s.Run.Output(ctx, "smbstatus", "-s", s.conf(), "-S")
	for _, l := range strings.Split(string(raw), "\n") {
		if f := strings.Fields(l); len(f) > 3 && strings.HasPrefix(f[0], "Backup-") {
			out[f[0]] = true
		}
	}
	return out
}

// Blocked reports whether a firewall is on and doesn't let sharing through.
func (s *Service) Blocked(ctx context.Context) bool {
	if s.Has("ufw") {
		raw, err := s.Run.Output(ctx, "ufw", "status")
		out := string(raw)
		if err == nil && strings.Contains(out, "Status: active") {
			return !strings.Contains(out, "445") && !strings.Contains(out, "Samba")
		}
	}
	if !s.firewalld(ctx) {
		return false
	}
	_, service := s.Run.Output(ctx, "firewall-cmd", "--query-service=samba")
	_, port := s.Run.Output(ctx, "firewall-cmd", "--query-port=445/tcp")
	return service != nil && port != nil
}

func (s *Service) firewalld(ctx context.Context) bool {
	if !s.Has("firewall-cmd") {
		return false
	}
	raw, _ := s.Run.Output(ctx, "firewall-cmd", "--state")
	return strings.TrimSpace(string(raw)) == "running"
}

// Unblock opens the firewall for sharing and for finding the server.
func (s *Service) Unblock(ctx context.Context) error {
	ports := []string{"445/tcp", "5353/udp", "3702/udp", "5357/tcp"}
	if s.firewalld(ctx) {
		for _, when := range [][]string{nil, {"--permanent"}} { // now, and after a restart
			args := when
			for _, p := range ports {
				args = append(args, "--add-port="+p)
			}
			if _, err := s.Run.Output(ctx, "firewall-cmd", args...); err != nil {
				return err
			}
		}
		return nil
	}
	for _, p := range ports {
		if _, err := s.Run.Output(ctx, "ufw", "allow", p); err != nil {
			return err
		}
	}
	return nil
}
