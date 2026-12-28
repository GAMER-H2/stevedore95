package updater

import (
	"bytes"
	"cmp"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"syscall"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/term"
)

const upgradeScript = `printf '\033[1m# %s\033[0m\n' "$1"
sh -c "$1"
code=$?
echo
if [ $code = 0 ]; then echo "Finished."; else echo "Ended with code $code."; fi
if "$2" -restart-needed; then echo "Restart the server to finish installing the updates."; fi
exit $code`

// Upgrade returns the socket of the running upgrade, or starts one. That runs in
// a scope of its own with its own terminal: a package that restarts services could
// otherwise stop Stevedore95, and with it the upgrade.
func (s *Service) Upgrade(command string) (string, error) {
	if s.Upgrading() {
		return s.Socket, nil
	}
	ended := make(chan error, 1)
	if s.Demo != "" {
		go func() { ended <- term.Hold(s.Socket, exec.Command("/bin/sh", "-c", s.Demo)) }()
	} else {
		cmd := exec.Command("systemd-run", "--scope", "--quiet", "--collect", "--", s.Exe, "-hold-upgrade", command)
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
func (s *Service) Hold(command string) error {
	cmd := exec.Command("/bin/sh", "-c", upgradeScript, "sh", command, s.Exe)
	cmd.Dir = "/"
	cmd.Env = append(os.Environ(), "TERM=xterm-256color", "HOME=/root")
	return term.Hold(s.Socket, cmd)
}
