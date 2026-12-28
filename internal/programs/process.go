package programs

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/GAMER-H2/stevedore95/internal/store"
)

// account is who a program runs as.
type account struct {
	name, home string
	uid, gid   int
	groups     []uint32
	switching  bool // this process is root and has to change to it
}

// Account finds an account, for running programs as it.
func Account(name string) (*account, error) {
	if os.Geteuid() != 0 {
		u, err := user.Current()
		if err != nil {
			return nil, err
		}
		return &account{name: u.Username, home: u.HomeDir, uid: os.Geteuid(), gid: os.Getegid()}, nil
	}
	if name == "" {
		name = "root"
	}
	u, err := user.Lookup(name)
	if err != nil {
		return nil, errors.New("there is no account called " + name)
	}
	a := &account{name: name, home: u.HomeDir, switching: true}
	a.uid, _ = strconv.Atoi(u.Uid)
	a.gid, _ = strconv.Atoi(u.Gid)
	ids, _ := u.GroupIds()
	for _, id := range ids {
		if n, err := strconv.ParseUint(id, 10, 32); err == nil {
			a.groups = append(a.groups, uint32(n))
		}
	}
	return a, nil
}

func (s *Service) account(root bool) (*account, error) {
	if root {
		return Account("root")
	}
	return Account(s.Store.Get().Settings.TerminalUser)
}

// Command prepares a program that runs as this account, in a process group of its own.
func (a *account) Command(ctx context.Context, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if a.switching {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(a.uid), Gid: uint32(a.gid), Groups: a.groups}
	}
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGTERM) }
	cmd.WaitDelay = 5 * time.Second
	cmd.Dir = a.home
	path := "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin:/usr/games:/run/wrappers/bin:/run/current-system/sw/bin" // the last two are for NixOS
	if !a.switching && os.Getenv("PATH") != "" {
		path = os.Getenv("PATH")
	}
	cmd.Env = []string{"HOME=" + a.home, "USER=" + a.name, "LOGNAME=" + a.name, "SHELL=/bin/sh", "LANG=C.UTF-8", "PATH=" + filepath.Join(a.home, ".local/bin") + ":" + path}
	return cmd
}

// own hands a folder to the account.
func (a *account) own(dir string) error {
	if !a.switching {
		return nil
	}
	return filepath.WalkDir(dir, func(p string, _ fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(p, a.uid, a.gid)
	})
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

func (s *Service) command(ctx context.Context, a *account, m store.Manifest, argv []string) *exec.Cmd {
	cmd := a.Command(ctx, argv[0], argv[1:]...)
	cmd.Dir = s.app(m.ID)
	cmd.Env = append(cmd.Env, s.Env(m)...)
	return cmd
}

// Shell prepares one of the program's commands.
func (s *Service) Shell(ctx context.Context, p store.Program, line string) (*exec.Cmd, error) {
	a, err := s.account(p.Root)
	if err != nil {
		return nil, err
	}
	return s.command(ctx, a, p.Manifest, []string{"/bin/sh", "-c", line}), nil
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
			cmd, err := s.Shell(ctx, p, p.Service.Command)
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
