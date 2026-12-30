package programs

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/account"
	"github.com/GAMER-H2/stevedore95/internal/store"
)

func (s *Service) account(root bool) (*account.Account, error) {
	if root {
		return account.Find("root")
	}
	return account.Find(s.Store.Get().Settings.TerminalUser)
}

// script runs a file with the interpreter it names, or with sh.
func script(path string) []string {
	if f, err := os.Open(path); err == nil {
		defer f.Close()
		start := make([]byte, 2)
		if f.Read(start); string(start) == "#!" {
			f.Chmod(0o755)
			return []string{path}
		}
	}
	return []string{"/bin/sh", path}
}

// Env is what every command of a program can use.
func (s *Service) Env(m store.Manifest) []string {
	return []string{"PROGRAM_ID=" + m.ID, "PROGRAM_VERSION=" + m.Version, "PROGRAM_DIR=" + s.app(m.ID), "DATA_DIR=" + s.Data(m.ID), "STEVEDORE95_VERSION=" + s.Version}
}

func (s *Service) command(ctx context.Context, a *account.Account, m store.Manifest, argv []string) *exec.Cmd {
	cmd := a.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir = s.app(m.ID)
	cmd.Env = append(cmd.Env, s.Env(m)...)
	return cmd
}

// Shell prepares one of the program's commands, with a file to open if there is one.
func (s *Service) Shell(ctx context.Context, p store.Program, line, file string) (*exec.Cmd, error) {
	a, err := s.account(p.Root)
	if err != nil {
		return nil, err
	}
	argv := []string{"/bin/sh", "-c", line}
	if file != "" {
		if !filepath.IsAbs(file) {
			return nil, errors.New("paths must start with /")
		}
		argv = append(argv[:2], line+` "$1"`, "sh", file)
	}
	return s.command(ctx, a, p.Manifest, argv), nil
}

// process is a service that is kept running.
type process struct {
	stop context.CancelFunc
	done chan struct{}
	dial func(context.Context) (net.Conn, error)

	mu    sync.Mutex
	log   []byte
	state string // running, or why it isn't
}

func (p *process) Write(b []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.log = append(p.log, b...)
	if over := len(p.log) - 64<<10; over > 0 {
		p.log = append([]byte(nil), p.log[over:]...)
	}
	return len(b), nil
}

func (p *process) set(state string) {
	p.mu.Lock()
	defer p.mu.Unlock()
	p.state = state
}

func (s *Service) start(p store.Program) {
	if p.Service == nil {
		return
	}
	s.stop(p.ID)
	ctx, stop := context.WithCancel(context.Background())
	x := &process{stop: stop, done: make(chan struct{}), state: "starting"}
	socket := filepath.Join(s.Dir, p.ID, "run", "service.sock")
	env := []string{"SOCKET=" + socket}
	x.dial = func(ctx context.Context) (net.Conn, error) { return (&net.Dialer{}).DialContext(ctx, "unix", socket) }
	if p.Service.Port {
		l, err := net.Listen("tcp", "127.0.0.1:0") // finds a free one
		if err == nil {
			addr := l.Addr().String()
			l.Close()
			_, port, _ := net.SplitHostPort(addr)
			env = []string{"PORT=" + port}
			x.dial = func(ctx context.Context) (net.Conn, error) { return (&net.Dialer{}).DialContext(ctx, "tcp", addr) }
		}
	}
	s.mu.Lock()
	if s.services == nil {
		s.services = map[string]*process{}
	}
	s.services[p.ID] = x
	s.mu.Unlock()
	go func() {
		defer close(x.done)
		for wait := time.Second; ; wait = min(2*wait, time.Minute) {
			began := time.Now()
			os.Remove(socket)
			cmd, err := s.Shell(ctx, p, p.Service.Command, "")
			if err == nil {
				cmd.Env = append(cmd.Env, env...)
				cmd.Stdout, cmd.Stderr = x, x
				x.set("running")
				err = cmd.Run()
			}
			if ctx.Err() != nil {
				os.Remove(socket)
				return
			}
			if time.Since(began) > time.Minute {
				wait = time.Second
			}
			why := "ended"
			if err != nil {
				why = err.Error()
			}
			x.set(why)
			fmt.Fprintf(x, "[%s: %s; starting it again in %s]\n", time.Now().Format("15:04:05"), why, wait)
			select {
			case <-ctx.Done():
				return
			case <-time.After(wait):
			}
		}
	}()
}

func (s *Service) stop(id string) {
	s.mu.Lock()
	x := s.services[id]
	delete(s.services, id)
	s.mu.Unlock()
	if x != nil {
		x.stop()
		<-x.done
	}
}

func (s *Service) process(id string) *process {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.services[id]
}

// State tells how the service of a program is doing; "" if it has none.
func (s *Service) State(id string) (state, log string) {
	x := s.process(id)
	if x == nil {
		return "", ""
	}
	x.mu.Lock()
	defer x.mu.Unlock()
	return x.state, strings.ToValidUTF8(string(x.log), "?")
}

// Transport reaches the service of a program. One that is just starting gets a few seconds.
func (s *Service) Transport(id string) http.RoundTripper {
	return &http.Transport{DisableKeepAlives: true, DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
		for i := 0; ; i++ {
			x := s.process(id)
			if x == nil {
				return nil, errors.New("this program has no service")
			}
			c, err := x.dial(ctx)
			if err == nil || i == 20 {
				return c, err
			}
			select {
			case <-ctx.Done():
				return nil, ctx.Err()
			case <-time.After(250 * time.Millisecond):
			}
		}
	}}
}
