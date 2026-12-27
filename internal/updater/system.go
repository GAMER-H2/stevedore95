package updater

import (
	"bufio"
	"bytes"
	"context"
	"os"
	"os/exec"
	"regexp"
	"strings"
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

// upgradeScript ignores hang-ups, so that the package manager can finish its
// work if the terminal disappears.
const upgradeScript = `trap '' HUP
printf '\033[1m# %s\033[0m\n' "$1"
sh -c "$1"
code=$?
echo
if [ $code = 0 ]; then echo "Finished."; else echo "Ended with code $code."; fi
if [ -e /run/reboot-required ]; then echo "Restart the server to finish installing the updates."; fi
exit $code`

// Upgrade is the program for the terminal window. It runs in a scope of its own:
// a package that restarts services could otherwise stop Stevedore95, and with it
// the upgrade while packages are half installed.
func (s *Service) Upgrade(manager string) *exec.Cmd {
	if s.Demo != "" {
		return exec.Command("/bin/sh", "-c", s.Demo)
	}
	run := []string{"/bin/sh", "-c", upgradeScript, "sh", Command(manager)}
	if os.Geteuid() == 0 {
		run = append([]string{"systemd-run", "--scope", "--quiet", "--collect", "--"}, run...)
	}
	cmd := exec.Command(run[0], run[1:]...)
	cmd.Dir = "/"
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "HOME=/root")
	return cmd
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
