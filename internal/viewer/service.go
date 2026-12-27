// Package viewer gives graphical Linux programs a window on the desktop.
//
// A server has no screen, so the programs draw on one in memory (Xvfb). It
// starts with the first program and stops after the last. This package is the
// window manager of that screen: it sends a picture of each window to the
// desktops, and the mouse and keys back.
//
// Programs connect to a socket of this package, which passes everything on.
// That is how it knows who a program belongs to, starts the screen in time, and
// can say what is missing.
package viewer

import (
	"bytes"
	"context"
	"crypto/rand"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"fmt"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
)

const (
	// UserEnv tells which user of the desktop started a program.
	UserEnv = "STEVEDORE95_USER"

	sockets   = "/tmp/.X11-unix"
	first     = 95   // the number of the display, for programs
	behind    = 1000 // what is added for the screen itself
	maxWidth  = 3840
	maxHeight = 2160
)

// ErrMissing is the answer as long as Xvfb isn't installed.
var ErrMissing = errors.New("the Viewer needs the package xvfb")

type Service struct {
	// Command prepares a program that runs as the terminal account.
	Command func(ctx context.Context, name string, args ...string) (*exec.Cmd, error)
	// Has reports whether a program is installed.
	Has func(name string) bool
	// Private is a folder for the key of the screen.
	Private string
	// Xvfb is another name for it, for tests.
	Xvfb string
	// Idle is how long the screen stays without programs.
	Idle time.Duration

	mu       sync.Mutex
	number   int
	screen   *screen
	programs map[int]*program
	next     int
	idle     *time.Timer
	desks    map[*Desk]bool
	warned   time.Time

	starting sync.Mutex

	tuning   sync.Mutex
	speakers map[string]*speaker // by user
	ears     map[*ear]bool
}

// program is a connection to the screen. Most programs have one.
type program struct {
	id        int
	pid, uid  int
	name      string
	user      string // of the desktop; empty for all admins
	base      uint32 // what the IDs of its windows start with
	mask      uint32
	close     func()
	connected time.Time
}

func (s *Service) xvfb() string {
	if s.Xvfb != "" {
		return s.Xvfb
	}
	return "Xvfb"
}

// Installed reports whether everything needed is there.
func (s *Service) Installed() bool { return s.Has(s.xvfb()) }

// Start opens the socket for programs.
func (s *Service) Start(ctx context.Context) error {
	if err := os.Mkdir(sockets, 0o777); err == nil {
		os.Chmod(sockets, 0o777|os.ModeSticky)
	}
	var l net.Listener
	n := first
	for ; ; n++ {
		if n == first+20 {
			return errors.New("no free display for graphical programs")
		}
		path := socket(n)
		if c, err := net.Dial("unix", path); err == nil { // in use
			c.Close()
			continue
		}
		if _, err := os.Stat(fmt.Sprintf("/tmp/.X%d-lock", n)); err == nil {
			continue
		}
		os.Remove(path)
		var err error
		if l, err = net.Listen("unix", path); err == nil {
			os.Chmod(path, 0o777)
			break
		}
	}
	s.mu.Lock()
	s.number = n
	s.mu.Unlock()
	if err := s.startSound(ctx); err != nil {
		log.Printf("viewer: no sound: %v", err)
	}
	go func() {
		<-ctx.Done()
		l.Close()
		s.stop()
	}()
	go func() {
		for {
			c, err := l.Accept()
			if ctx.Err() != nil {
				return
			}
			if err != nil {
				time.Sleep(time.Second)
				continue
			}
			go s.serve(c.(*net.UnixConn))
		}
	}()
	return nil
}

func socket(n int) string { return filepath.Join(sockets, "X"+strconv.Itoa(n)) }

// Env is what a program needs to find the screen. user may be empty.
func (s *Service) Env(user string) []string {
	if s == nil {
		return nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.number == 0 {
		return nil
	}
	// Java draws nothing under window managers it doesn't know, unless it is told.
	env := []string{"DISPLAY=:" + strconv.Itoa(s.number), "_JAVA_AWT_WM_NONREPARENTING=1", "NO_AT_BRIDGE=1", "PULSE_SERVER=unix:" + s.soundPath()}
	if user != "" {
		env = append(env, UserEnv+"="+user)
	}
	return env
}

// serve connects a program to the screen.
func (s *Service) serve(c *net.UnixConn) {
	defer c.Close()
	c.SetDeadline(time.Now().Add(20 * time.Second))
	order, err := hello(c)
	if err != nil {
		return
	}
	p, err := s.identify(c)
	if err != nil {
		refuse(c, order, err.Error())
		return
	}
	p.close = func() { c.Close() }
	s.add(p) // first, or the screen might stop just now
	defer s.remove(p)
	x, err := s.wake()
	if err != nil {
		if errors.Is(err, ErrMissing) {
			s.missing(p.user)
			err = errors.New("The Viewer needs the package xvfb. Your desktop offers to install it, or use: sudo apt install xvfb")
		}
		refuse(c, order, err.Error())
		return
	}
	up, err := x.dial()
	if err != nil {
		refuse(c, order, "The screen of the Viewer doesn't answer.")
		return
	}
	defer up.Close()
	up.SetDeadline(time.Now().Add(20 * time.Second))
	if err := greet(up, order, x.cookie); err != nil {
		return
	}
	reply, err := welcome(up, order)
	if err != nil {
		return
	}
	if reply[0] == 1 && len(reply) >= 20 {
		s.mu.Lock()
		p.base, p.mask = order.Uint32(reply[12:]), order.Uint32(reply[16:])
		s.mu.Unlock()
	}
	if _, err := c.Write(reply); err != nil {
		return
	}
	c.SetDeadline(time.Time{})
	up.SetDeadline(time.Time{})
	done := make(chan struct{}, 2)
	go func() { pipe(up, c); done <- struct{}{} }()
	go func() { pipe(c, up); done <- struct{}{} }()
	<-done
	c.Close()
	up.Close()
	<-done
}

// identify finds out who is connecting, and refuses strangers: whoever is on
// the screen can see and control the other programs on it.
func (s *Service) identify(c *net.UnixConn) (*program, error) {
	uid, pid, err := peer(c)
	if err != nil {
		return nil, err
	}
	cmd, err := s.Command(context.Background(), "true")
	if err != nil {
		return nil, err
	}
	own := os.Geteuid()
	if a := cmd.SysProcAttr; a != nil && a.Credential != nil {
		own = int(a.Credential.Uid)
	}
	if uid != 0 && uid != own {
		return nil, errors.New("Only root and the terminal account of Stevedore95 can use the Viewer.")
	}
	p := &program{uid: uid, pid: pid, connected: time.Now()}
	dir := "/proc/" + strconv.Itoa(pid)
	if b, err := os.ReadFile(dir + "/environ"); err == nil {
		for v := range strings.SplitSeq(string(b), "\x00") {
			if u, ok := strings.CutPrefix(v, UserEnv+"="); ok {
				p.user = u
			}
		}
	}
	if b, err := os.ReadFile(dir + "/comm"); err == nil {
		p.name = strings.TrimSpace(string(b))
	}
	return p, nil
}

func (s *Service) add(p *program) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.programs == nil {
		s.programs = map[int]*program{}
	}
	s.next++
	p.id = s.next
	s.programs[p.id] = p
	if s.idle != nil {
		s.idle.Stop()
		s.idle = nil
	}
}

func (s *Service) remove(p *program) {
	s.mu.Lock()
	defer s.mu.Unlock()
	delete(s.programs, p.id)
	s.rest()
}

// rest stops the screen some time after the last program. The caller has the lock.
func (s *Service) rest() {
	if len(s.programs) > 0 || s.screen == nil {
		return
	}
	if s.idle != nil {
		s.idle.Stop()
	}
	wait := s.Idle
	if wait == 0 {
		wait = time.Minute
	}
	s.idle = time.AfterFunc(wait, func() {
		s.mu.Lock()
		none := len(s.programs) == 0
		s.mu.Unlock()
		if none {
			s.stop()
		}
	})
}

func (s *Service) stop() {
	s.starting.Lock() // the X library has data that all connections share, so there may only be one
	defer s.starting.Unlock()
	s.mu.Lock()
	x := s.screen
	s.screen = nil
	s.mu.Unlock()
	if x != nil {
		x.end()
	}
}

// owner is the program that made a window.
func (s *Service) owner(window uint32) *program {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, p := range s.programs {
		if p.mask != 0 && window&^p.mask == p.base {
			return p
		}
	}
	return nil
}

// missing asks the desktops to offer the installation, though not over and over.
func (s *Service) missing(user string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if time.Since(s.warned) < 30*time.Second {
		return
	}
	s.warned = time.Now()
	for d := range s.desks {
		if user == "" || d.user == user {
			d.say(note{T: "missing"})
		}
	}
}

// wake returns the screen, and starts it if it isn't there.
func (s *Service) wake() (*screen, error) {
	s.starting.Lock()
	defer s.starting.Unlock()
	s.mu.Lock()
	x := s.screen
	s.mu.Unlock()
	if x != nil && !x.ended() {
		return x, nil
	}
	if x != nil {
		<-x.over
	}
	if !s.Installed() {
		return nil, ErrMissing
	}
	var err error
	for n := s.number + behind; n < s.number+behind+5; n++ {
		if x, err = s.boot(n); err == nil {
			break
		}
	}
	if err != nil {
		log.Printf("viewer: %v", err)
		return nil, errors.New("The screen of the Viewer didn't start: " + err.Error())
	}
	s.mu.Lock()
	s.screen = x
	for d := range s.desks {
		x.join(d)
	}
	s.rest()
	s.mu.Unlock()
	return x, nil
}

// screen is a running Xvfb with its window manager.
type screen struct {
	*manager
	number int
	cookie []byte
	cmd    *exec.Cmd
	gone   chan struct{}
}

func (x *screen) dial() (*net.UnixConn, error) {
	c, err := net.Dial("unix", socket(x.number))
	if err != nil {
		return nil, err
	}
	return c.(*net.UnixConn), nil
}

func (x *screen) ended() bool {
	select {
	case <-x.gone:
		return true
	default:
		return false
	}
}

func (x *screen) end() {
	if x.manager != nil {
		x.manager.end()
	}
	x.cmd.Process.Signal(syscall.SIGTERM)
	select {
	case <-x.gone:
	case <-time.After(3 * time.Second):
		x.cmd.Process.Kill()
		<-x.gone
	}
	if x.manager != nil {
		<-x.over
	}
}

func (s *Service) boot(n int) (*screen, error) {
	if c, err := net.Dial("unix", socket(n)); err == nil {
		c.Close()
		return nil, errors.New("this display is in use")
	}
	x := &screen{number: n, cookie: make([]byte, 16), gone: make(chan struct{})}
	rand.Read(x.cookie)
	auth := filepath.Join(s.Private, "key")
	cmd, err := s.Command(context.Background(), s.xvfb(), ":"+strconv.Itoa(n), "-screen", "0", fmt.Sprintf("%dx%dx24", maxWidth, maxHeight),
		"-dpi", "96", "-nolisten", "tcp", "-noreset", "-auth", auth)
	if err != nil {
		return nil, err
	}
	if err := s.key(auth, x.cookie, cmd); err != nil {
		return nil, err
	}
	var said tail
	cmd.Dir, cmd.Stderr = "/", &said
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	x.cmd = cmd
	go func() {
		cmd.Wait()
		close(x.gone)
	}()
	for begin := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		if x.ended() {
			return nil, errors.New("it ended at once: " + said.last())
		}
		c, err := x.dial()
		if err == nil {
			if x.manager, err = manage(s, c, hex.EncodeToString(x.cookie)); err == nil {
				return x, nil
			}
			c.Close()
		}
		if time.Since(begin) > 10*time.Second {
			x.end()
			return nil, err
		}
	}
}

// key writes the file that lets only this service, and what it passes on, on the screen.
func (s *Service) key(path string, cookie []byte, cmd *exec.Cmd) error {
	if err := os.MkdirAll(s.Private, 0o711); err != nil {
		return err
	}
	var b bytes.Buffer
	b.Write([]byte{0xff, 0xff, 0, 0, 0, 0}) // for every address and display
	for _, v := range [][]byte{[]byte("MIT-MAGIC-COOKIE-1"), cookie} {
		binary.Write(&b, binary.BigEndian, uint16(len(v)))
		b.Write(v)
	}
	os.Remove(path)
	if err := os.WriteFile(path, b.Bytes(), 0o600); err != nil {
		return err
	}
	if a := cmd.SysProcAttr; a != nil && a.Credential != nil {
		return os.Chown(path, int(a.Credential.Uid), int(a.Credential.Gid))
	}
	return nil
}

// tail keeps the end of what a program prints.
type tail struct {
	mu sync.Mutex
	b  []byte
}

func (t *tail) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.b = append(t.b, p...)
	if over := len(t.b) - 4096; over > 0 {
		t.b = append([]byte(nil), t.b[over:]...)
	}
	return len(p), nil
}

func (t *tail) last() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	lines := strings.Split(strings.TrimSpace(strings.ToValidUTF8(string(t.b), "?")), "\n")
	return strings.TrimSpace(lines[len(lines)-1])
}

// Run starts a program for a user, and waits a moment to see whether it can start at all.
func (s *Service) Run(cmd *exec.Cmd, user string) error {
	if !s.Installed() {
		return ErrMissing
	}
	var said tail
	cmd.Env = append(cmd.Env, s.Env(user)...)
	cmd.Stdout, cmd.Stderr = &said, &said
	if err := cmd.Start(); err != nil {
		return err
	}
	ended := make(chan error, 1)
	go func() { ended <- cmd.Wait() }()
	select {
	case err := <-ended:
		if err != nil {
			if why := said.last(); why != "" {
				return errors.New(why)
			}
			return err
		}
	case <-time.After(1500 * time.Millisecond):
	}
	return nil
}

// Running is a program on the screen.
type Running struct {
	ID      int       `json:"id"`
	Name    string    `json:"name"`
	PID     int       `json:"pid"`
	Windows []string  `json:"windows"`
	Started time.Time `json:"started"`
}

type Status struct {
	Installed bool      `json:"installed"`
	Sound     bool      `json:"sound"` // whether programs can be heard
	Display   string    `json:"display"`
	Env       []string  `json:"env"`   // what programs need
	Desks     int       `json:"desks"` // how many browsers would show a window
	Programs  []Running `json:"programs"`
}

func (s *Service) Status() Status {
	s.mu.Lock()
	x, out := s.screen, Status{Programs: []Running{}, Desks: len(s.desks)}
	if s.number > 0 {
		out.Display = ":" + strconv.Itoa(s.number)
	}
	for _, p := range s.programs {
		out.Programs = append(out.Programs, Running{ID: p.id, Name: p.name, PID: p.pid, Windows: []string{}, Started: p.connected})
	}
	s.mu.Unlock()
	out.Installed, out.Sound, out.Env = s.Installed(), s.SoundInstalled(), s.Env("")
	slices.SortFunc(out.Programs, func(a, b Running) int { return a.ID - b.ID })
	if x != nil {
		titles := x.titles()
		for i, p := range out.Programs {
			out.Programs[i].Windows = append(p.Windows, titles[p.ID]...)
		}
	}
	return out
}

// End takes a program off the screen, which ends it.
func (s *Service) End(id int) error {
	s.mu.Lock()
	p := s.programs[id]
	s.mu.Unlock()
	if p == nil {
		return errors.New("this program has ended already")
	}
	p.close()
	return nil
}
