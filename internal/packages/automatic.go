package packages

import (
	"context"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// Automatic says whether this system can install security updates by itself, whether
// it does, and whether something has to be downloaded for it. Systems without versions
// can't: their updates replace everything, and now and then need a look.
func (s *Service) Automatic(ctx context.Context) (can, on, missing bool) {
	switch s.Kind() {
	case Apt:
		conf, _ := s.Run.Output(ctx, "apt-config", "dump", "APT::Periodic::Unattended-Upgrade")
		has := s.Has("unattended-upgrade")
		return true, has && strings.Contains(string(conf), `"1"`), !has
	case Dnf:
		conf, _ := os.ReadFile(s.path(dnfConf))
		return true, setting(string(conf), "apply_updates") == "yes" && s.enabled(ctx, s.dnfTimer()), !s.Has("dnf-automatic")
	case Zypper:
		return !s.rolling(), s.enabled(ctx, suseTimer), false
	}
	return false, false, false
}

const (
	dnfConf   = "etc/dnf/automatic.conf"
	suseTimer = "security-updates.timer"
)

func (s *Service) enabled(ctx context.Context, unit string) bool {
	raw, _ := s.Run.Output(ctx, "systemctl", "is-enabled", unit)
	return strings.TrimSpace(string(raw)) == "enabled"
}

func (s *Service) dnfTimer() string {
	if s.Has("dnf5") {
		return "dnf5-automatic.timer"
	}
	return "dnf-automatic.timer"
}

// TurnOnAutomatic makes the system install security updates by itself.
func (s *Service) TurnOnAutomatic(ctx context.Context, w io.Writer) error {
	_, _, missing := s.Automatic(ctx)
	if missing {
		if err := s.Add(ctx, w, "automatic"); err != nil {
			return err
		}
	}
	fmt.Fprintln(w, "Turning on automatic security updates")
	switch s.Kind() {
	case Apt:
		return store.WriteFile(s.path("etc/apt/apt.conf.d/20auto-upgrades"), []byte("APT::Periodic::Update-Package-Lists \"1\";\nAPT::Periodic::Unattended-Upgrade \"1\";\n"), 0o644)
	case Dnf:
		raw, _ := os.ReadFile(s.path(dnfConf))
		conf := set(set(string(raw), "commands", "upgrade_type", "security"), "commands", "apply_updates", "yes")
		if err := store.WriteFile(s.path(dnfConf), []byte(conf), 0o644); err != nil {
			return err
		}
		return s.Run.Stream(ctx, w, "", "systemctl", "enable", "--now", s.dnfTimer())
	case Zypper:
		units := s.path("etc/systemd/system")
		for name, text := range map[string]string{
			"security-updates.service": "# Made by Stevedore95.\n[Unit]\nDescription=Install security updates\nAfter=network-online.target\nWants=network-online.target\n\n[Service]\nType=oneshot\nExecStart=/usr/bin/zypper --non-interactive patch --category security\n# These say that a restart is needed, or another go for updates of zypper itself.\nSuccessExitStatus=102 103\n",
			suseTimer:                  "# Made by Stevedore95.\n[Unit]\nDescription=Install security updates every day\n\n[Timer]\nOnCalendar=daily\nRandomizedDelaySec=2h\nPersistent=true\n\n[Install]\nWantedBy=timers.target\n",
		} {
			if err := store.WriteFile(filepath.Join(units, name), []byte(text), 0o644); err != nil {
				return err
			}
		}
		if err := s.Run.Stream(ctx, w, "", "systemctl", "daemon-reload"); err != nil {
			return err
		}
		return s.Run.Stream(ctx, w, "", "systemctl", "enable", "--now", suseTimer)
	}
	return fmt.Errorf("%s can't do this", s.Linux())
}

func key(line string) (name, value string) {
	name, value, _ = strings.Cut(line, "=")
	return strings.TrimSpace(name), strings.TrimSpace(value)
}

func setting(conf, name string) string {
	for l := range strings.Lines(conf) {
		if n, v := key(l); n == name {
			return v
		}
	}
	return ""
}

// set changes one setting and leaves the rest of the file alone.
func set(conf, section, name, value string) string {
	lines := strings.Split(strings.TrimRight(conf, "\n"), "\n")
	head := -1
	for i, l := range lines {
		if n, _ := key(l); n == name {
			lines[i] = name + " = " + value
			return strings.Join(lines, "\n") + "\n"
		}
		if strings.TrimSpace(l) == "["+section+"]" {
			head = i
		}
	}
	if head < 0 {
		lines = append(lines, "["+section+"]")
		head = len(lines) - 1
	}
	lines = append(lines[:head+1], append([]string{name + " = " + value}, lines[head+1:]...)...)
	return strings.TrimLeft(strings.Join(lines, "\n"), "\n") + "\n"
}
