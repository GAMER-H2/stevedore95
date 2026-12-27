package updater

import (
	"bufio"
	"bytes"
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"regexp"
	"strings"
	"syscall"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/term"
)

// commands upgrade everything, including new kernels. Each asks before it starts.
// They all read the same package lists, so checking works the same for every one.
var commands = []struct{ name, run string }{
	{"apt", "apt update && apt full-upgrade"},
	{"nala", "nala full-upgrade"},
	{"aptitude", "aptitude update && aptitude full-upgrade"},
}

// Managers lists the package managers on this server.
func (s *Service) Managers() []string {
	out := []string{}
	for _, c := range commands {
		if s.Has(c.name) {
			out = append(out, c.name)
		}
	}
	return out
}

// Pick returns the chosen package manager if it is still installed.
func (s *Service) Pick(want string) string {
	have := s.Managers()
	for _, m := range have {
		if m == want {
			return m
		}
	}
	if len(have) > 0 {
		return have[0]
	}
	return ""
}

// Command is what upgrades the system with a package manager.
func Command(manager string) string {
	for _, c := range commands {
		if c.name == manager {
			return c.run
		}
	}
	return ""
}

const upgradeScript = `printf '\033[1m# %s\033[0m\n' "$1"
sh -c "$1"
code=$?
echo
if [ $code = 0 ]; then echo "Finished."; else echo "Ended with code $code."; fi
if [ -e /run/reboot-required ]; then echo "Restart the server to finish installing the updates."; fi
exit $code`

// Upgrade returns the socket of the running upgrade, or starts one. That runs in
// a scope of its own with its own terminal: a package that restarts services could
// otherwise stop Stevedore95, and with it the upgrade.
func (s *Service) Upgrade(manager string) (string, error) {
	if s.Upgrading() {
		return s.Socket, nil
	}
	ended := make(chan error, 1)
	if s.Demo != "" {
		go func() { ended <- term.Hold(s.Socket, exec.Command("/bin/sh", "-c", s.Demo)) }()
	} else {
		cmd := exec.Command("systemd-run", "--scope", "--quiet", "--collect", "--", s.Exe, "-hold-upgrade", manager)
		cmd.Dir = "/"
		cmd.SysProcAttr = &syscall.SysProcAttr{Setsid: true}
		var msg bytes.Buffer
		cmd.Stderr = &msg
		if err := cmd.Start(); err != nil {
			return "", err
		}
		go func() {
			if err := cmd.Wait(); err != nil {
				ended <- fmt.Errorf("can't start the upgrade: %w: %s", err, bytes.TrimSpace(msg.Bytes()))
				return
			}
			ended <- nil
		}()
	}
	for range 100 {
		if s.Upgrading() {
			return s.Socket, nil
		}
		select {
		case err := <-ended:
			return "", cmp.Or(err, errors.New("the upgrade ended before it was shown"))
		case <-time.After(100 * time.Millisecond):
		}
	}
	return "", errors.New("the upgrade didn't start")
}

// Upgrading reports whether an upgrade runs, also one from before a restart.
func (s *Service) Upgrading() bool { return term.Held(s.Socket) }

// Hold is the other side of Upgrade, in the new scope.
func (s *Service) Hold(manager string) error {
	if Command(manager) == "" {
		return errors.New("unknown package manager")
	}
	cmd := exec.Command("/bin/sh", "-c", upgradeScript, "sh", Command(manager))
	cmd.Dir = "/"
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "HOME=/root")
	return term.Hold(s.Socket, cmd)
}

type Package struct {
	Name     string `json:"name"`
	From     string `json:"from,omitempty"` // empty for one that is newly needed
	To       string `json:"to"`
	Security bool   `json:"security"`
}

// Packages refreshes the package lists and returns what an upgrade would install.
// A list that can't be refreshed is an error, but the rest is still returned.
func (s *Service) Packages(ctx context.Context) ([]Package, error) {
	_, warn := s.Run.Output(ctx, "apt-get", "update", "-qq", "-o", "APT::Update::Error-Mode=any")
	raw, err := s.Run.Output(ctx, "apt-get", "--simulate", "-o", "Debug::NoLocking=true", "dist-upgrade")
	if err != nil {
		return []Package{}, err
	}
	return parsePackages(raw), warn
}

// Inst fwupd [1.9.31] (2.0.20 Ubuntu:24.04/noble-updates, Ubuntu:24.04/noble-security [amd64])
var instRe = regexp.MustCompile(`^Inst (\S+) (?:\[([^\]]*)\] )?\((\S+) (.*)`)

func parsePackages(raw []byte) []Package {
	out := []Package{}
	sc := bufio.NewScanner(bytes.NewReader(raw))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if m := instRe.FindStringSubmatch(sc.Text()); m != nil {
			out = append(out, Package{Name: m[1], From: m[2], To: m[3], Security: strings.Contains(m[4], "-security")})
		}
	}
	return out
}

// RebootNeeded reports whether an update waits for a restart of the server.
func RebootNeeded() bool {
	_, err := os.Stat("/run/reboot-required")
	return err == nil
}
