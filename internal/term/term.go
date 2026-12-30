// Package term connects a pseudo-terminal to a WebSocket.
//
// Binary messages carry terminal data. Text messages from the browser are
// {"cols":80,"rows":24} resizes.
package term

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"os/user"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/creack/pty"
)

type Size struct {
	Cols uint16 `json:"cols"`
	Rows uint16 `json:"rows"`
}

func (s Size) win() *pty.Winsize {
	return &pty.Winsize{Cols: min(max(s.Cols, 2), 1000), Rows: min(max(s.Rows, 2), 500)}
}

// keeps reports whether su can leave variables alone. Busybox can't.
var keeps = sync.OnceValue(func() bool {
	out, _ := exec.Command("su", "--help").CombinedOutput()
	return strings.Contains(string(out), "--whitelist-environment")
})

// HostShell opens a login shell. As root it switches to the chosen account.
// env has more variables for it.
func HostShell(username, dir string, env []string) (*exec.Cmd, error) {
	if os.Geteuid() == 0 {
		if username == "" {
			username = "root"
		}
		if _, err := user.Lookup(username); err != nil {
			return nil, err
		}
		args := []string{"-l"}
		if len(env) > 0 && keeps() {
			names := []string{}
			for _, v := range env {
				name, _, _ := strings.Cut(v, "=")
				names = append(names, name)
			}
			args = append(args, "--whitelist-environment="+strings.Join(names, ","))
		}
		if dir != "" {
			// A login shell starts in the home folder. If the account may not open the other one, it says so and stays there.
			start := "cd " + quote(dir) + `; exec "$SHELL"`
			if keeps() { // there, -c would take the terminal away
				args = append(args, "--session-command="+start)
			} else {
				args = append(args, "-c", start)
			}
		}
		cmd := exec.Command("su", append(args, "--", username)...)
		cmd.Env = append([]string{"TERM=xterm-256color", "PATH=" + os.Getenv("PATH")}, env...)
		return cmd, nil
	}
	shell := os.Getenv("SHELL")
	if shell == "" {
		shell = "/bin/sh"
	}
	cmd := exec.Command(shell, "-l")
	if cmd.Dir = dir; dir == "" {
		cmd.Dir, _ = os.UserHomeDir()
	}
	cmd.Env = append(append(os.Environ(), "TERM=xterm-256color"), env...)
	return cmd, nil
}

// quote makes one word of any text, for sh and the shells that people choose instead.
func quote(s string) string { return "'" + strings.ReplaceAll(s, "'", `'\''`) + "'" }

// Serve runs cmd until it exits or the browser goes away.
func Serve(ctx context.Context, ws *websocket.Conn, cmd *exec.Cmd, size Size) error {
	if cmd.Env == nil {
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	}
	tty, err := pty.StartWithSize(cmd, size.win())
	if err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	exited := make(chan struct{})
	defer func() {
		tty.Close() // hangs up everything attached to the terminal
		select {
		case <-exited:
		case <-time.After(2 * time.Second):
			syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			<-exited
		}
	}()
	go func() {
		cmd.Wait()
		close(exited)
	}()

	done := make(chan struct{})
	go func() {
		defer close(done)
		buf := make([]byte, 32<<10)
		for {
			n, err := tty.Read(buf)
			if n > 0 && ws.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
				return
			}
			if err != nil {
				return
			}
		}
	}()
	go func() {
		defer cancel()
		for {
			kind, msg, err := ws.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageText {
				var s Size
				if json.Unmarshal(msg, &s) == nil {
					pty.Setsize(tty, s.win())
				}
			} else if _, err := tty.Write(msg); err != nil {
				return
			}
		}
	}()
	// Pings notice a laptop that went to sleep, so shells don't pile up.
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-done:
			ws.Close(websocket.StatusNormalClosure, "ended")
			return nil
		case <-ctx.Done():
			return nil
		case <-ping.C:
			pctx, stop := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			stop()
			if err != nil {
				return nil
			}
		}
	}
}
