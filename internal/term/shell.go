package term

import (
	"bytes"
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/coder/websocket"
	"github.com/creack/pty"
	"golang.org/x/sys/unix"
)

// Shell is a program in a terminal that goes on while no browser shows it.
type Shell struct {
	session
	cmd  *exec.Cmd
	size Size // guarded by mu
	seen bool // it was shown before
	// The last browser that looks, how far it is, and what is closed when it gets further or leaves.
	by     *int
	at     int
	room   chan struct{}
	exited chan struct{}
	end    sync.Once
}

// Start runs cmd in a terminal.
func Start(cmd *exec.Cmd, size Size) (*Shell, error) {
	if cmd.Env == nil {
		cmd.Env = append(os.Environ(), "TERM=xterm-256color")
	}
	tty, err := pty.StartWithSize(cmd, size.win())
	if err != nil {
		return nil, err
	}
	s := &Shell{session: session{tty: tty, wake: make(chan struct{})}, cmd: cmd, size: size, room: make(chan struct{}), exited: make(chan struct{})}
	go func() {
		cmd.Wait()
		close(s.exited)
	}()
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := tty.Read(buf)
			s.add(buf[:n], err != nil)
			if err != nil {
				return
			}
			s.wait()
		}
	}()
	return s, nil
}

// wait lets a browser with a slow connection catch up, so that it gets everything.
func (s *Shell) wait() {
	for {
		s.mu.Lock()
		far, room := s.by != nil && s.base+len(s.buf)-s.at > maxReplay/2, s.room
		s.mu.Unlock()
		if !far {
			return
		}
		<-room
	}
}

// got notes how far a browser is. One that left gives nil for next.
func (s *Shell) got(by, next *int) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if next != nil {
		s.by, s.at = by, *next
	} else if s.by == by {
		s.by = nil
	}
	close(s.room)
	s.room = make(chan struct{})
}

// Done reports whether the program has ended.
func (s *Shell) Done() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.done
}

// Wait returns when the program has ended.
func (s *Shell) Wait() { <-s.exited }

// End stops the program and what it started, as closing a terminal does.
func (s *Shell) End() {
	s.end.Do(func() {
		s.tty.Close() // hangs up everything attached to the terminal
		select {
		case <-s.exited:
		case <-time.After(2 * time.Second):
			syscall.Kill(-s.cmd.Process.Pid, syscall.SIGKILL)
			<-s.exited
		}
		s.add(nil, true)
	})
}

var shells = []string{"bash", "sh", "dash", "ash", "zsh", "fish", "ksh", "su", "login", "nu"}

// Busy is the name of the program that runs in front, or empty if that is only the shell waiting for a command.
func (s *Shell) Busy() string {
	if s.Done() {
		return ""
	}
	raw, err := s.tty.SyscallConn()
	if err != nil {
		return ""
	}
	group := 0
	raw.Control(func(fd uintptr) { group, _ = unix.IoctlGetInt(int(fd), unix.TIOCGPGRP) })
	name, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(group), "comm"))
	if err != nil {
		return ""
	}
	if n := strings.TrimSpace(string(name)); !slices.Contains(shells, strings.TrimPrefix(n, "-")) {
		return n
	}
	return ""
}

// drawn reports whether a program such as an editor has the whole screen. It draws that itself when its size changes.
func drawn(out []byte) bool {
	return bytes.LastIndex(out, []byte("\x1b[?1049h")) > bytes.LastIndex(out, []byte("\x1b[?1049l"))
}

func text(ctx context.Context, ws *websocket.Conn, v any) error {
	raw, _ := json.Marshal(v)
	return ws.Write(ctx, websocket.MessageText, raw)
}

// Serve connects a browser until it goes away or the program ends.
func (s *Shell) Serve(ctx context.Context, ws *websocket.Conn, size Size) error {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	resize := func(z Size) {
		s.mu.Lock()
		s.size = z
		s.mu.Unlock()
		pty.Setsize(s.tty, z.win())
	}
	s.mu.Lock()
	again, old := s.seen, s.size
	s.seen = true
	s.mu.Unlock()
	pos := 0
	if again {
		// What was printed was made for the old size. The browser answers with the new one once it has all of it.
		data, next, _, _ := s.after(0)
		pos = next
		if text(ctx, ws, old) != nil || ws.Write(ctx, websocket.MessageBinary, data) != nil || text(ctx, ws, map[string]bool{"live": true}) != nil {
			return nil
		}
		if drawn(data) {
			z := *old.win()
			z.Rows--
			pty.Setsize(s.tty, &z)
			time.Sleep(50 * time.Millisecond)
			pty.Setsize(s.tty, old.win())
		}
	} else {
		resize(size)
	}
	go func() {
		defer cancel()
		listen(ctx, ws, func(m message) error {
			if m.Cols > 0 {
				resize(m.Size)
			}
			if len(m.Data) > 0 {
				s.tty.Write(m.Data) // nobody listens any more if it has ended
			}
			return nil
		})
	}()
	go ping(ctx, ws, cancel)
	defer s.got(&pos, nil)
	s.got(&pos, &pos)
	for {
		data, next, done, wake := s.after(pos)
		pos = next
		if len(data) > 0 && ws.Write(ctx, websocket.MessageBinary, data) != nil {
			return nil
		}
		s.got(&pos, &pos) // before waiting for more, as the program may be waiting for this
		if done {
			ws.Close(websocket.StatusNormalClosure, "ended")
			return nil
		}
		select {
		case <-wake:
		case <-ctx.Done():
			return nil
		}
	}
}
