package viewer

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"log"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/coder/websocket"
)

// Sound works like the screen: programs connect to a socket of this package,
// and a PulseAudio with a sound card that doesn't exist runs behind it as long
// as they do. Each user of the desktop has one, so nobody hears the others.
// What it plays goes to the browser as it is, on a connection of its own, so
// that pictures don't hold it up.

const (
	rate     = 48000
	frame    = 4                  // bytes: two channels of 16 bits
	piece10  = rate / 100 * frame // 10 ms
	unheard  = 30 * piece10       // how much may be on its way to a browser
	silences = 30                 // pieces of silence before it stops sending
)

// speaker is a running PulseAudio.
type speaker struct {
	user   string
	dir    string
	server *exec.Cmd
	record *exec.Cmd
	gone   chan struct{}
	uses   int
	idle   *time.Timer
}

// Ear is a browser that plays sound.
type ear struct {
	user, desk string
	used       time.Time // when somebody last did something there
	pieces     chan []byte
	sent       int // bytes that the browser hasn't confirmed; guarded by the service's lock
}

func (s *Service) soundPath() string { return filepath.Join(s.Private, "sound") }

// SoundInstalled reports whether programs can have sound.
func (s *Service) SoundInstalled() bool { return s.Has("pulseaudio") && s.Has("parec") }

func (s *Service) startSound(ctx context.Context) error {
	if err := os.MkdirAll(s.Private, 0o711); err != nil {
		return err
	}
	os.Remove(s.soundPath())
	l, err := net.Listen("unix", s.soundPath())
	if err != nil {
		return err
	}
	os.Chmod(s.soundPath(), 0o777)
	s.mu.Lock()
	s.speakers, s.ears = map[string]*speaker{}, map[*ear]bool{}
	s.mu.Unlock()
	go func() {
		<-ctx.Done()
		l.Close()
		s.mu.Lock()
		list := s.speakers
		s.speakers = map[string]*speaker{}
		s.mu.Unlock()
		for _, p := range list {
			p.end()
		}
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
			go s.plays(c.(*net.UnixConn))
		}
	}()
	return nil
}

// plays connects a program to the speaker of its user.
func (s *Service) plays(c *net.UnixConn) {
	defer c.Close()
	p, err := s.identify(c)
	if err != nil || !s.SoundInstalled() {
		return // it goes on without sound
	}
	k, err := s.speaker(p.user)
	if err != nil {
		log.Printf("viewer: no sound: %v", err)
		return
	}
	defer s.unused(k)
	up, err := net.Dial("unix", filepath.Join(k.dir, "native"))
	if err != nil {
		return
	}
	defer up.Close()
	done := make(chan struct{}, 2)
	go func() { pipe(up.(*net.UnixConn), c); done <- struct{}{} }()
	go func() { pipe(c, up.(*net.UnixConn)); done <- struct{}{} }()
	<-done
	c.Close()
	up.Close()
	<-done
}

func (k *speaker) ended() bool {
	select {
	case <-k.gone:
		return true
	default:
		return false
	}
}

func (k *speaker) end() {
	if k.record != nil {
		k.record.Process.Signal(syscall.SIGTERM)
	}
	k.server.Process.Signal(syscall.SIGTERM)
	select {
	case <-k.gone:
	case <-time.After(3 * time.Second):
		k.server.Process.Kill()
		<-k.gone
	}
	os.RemoveAll(k.dir)
}

// speaker returns the one of a user and counts one use, which ends with unused.
func (s *Service) speaker(user string) (*speaker, error) {
	s.mu.Lock()
	for d := range s.desks {
		if user == "" || d.user == user {
			d.say(note{T: "sound"}) // some browsers need a moment for the sound card
		}
	}
	s.mu.Unlock()
	s.tuning.Lock()
	defer s.tuning.Unlock()
	s.mu.Lock()
	k := s.speakers[user]
	if k != nil && !k.ended() {
		k.uses++
		if k.idle != nil {
			k.idle.Stop()
			k.idle = nil
		}
		s.mu.Unlock()
		return k, nil
	}
	s.mu.Unlock()
	k, err := s.tune(user)
	if err != nil {
		return nil, err
	}
	k.uses = 1
	s.mu.Lock()
	s.speakers[user] = k
	s.mu.Unlock()
	return k, nil
}

func (s *Service) unused(k *speaker) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if k.uses--; k.uses > 0 {
		return
	}
	wait := s.Idle
	if wait == 0 {
		wait = time.Minute
	}
	k.idle = time.AfterFunc(wait, func() {
		s.tuning.Lock()
		defer s.tuning.Unlock()
		s.mu.Lock()
		if k.uses > 0 || s.speakers[k.user] != k {
			s.mu.Unlock()
			return
		}
		delete(s.speakers, k.user)
		s.mu.Unlock()
		k.end()
	})
}

// tune starts PulseAudio, and a recorder of what it plays.
func (s *Service) tune(user string) (*speaker, error) {
	dir, err := os.MkdirTemp(s.Private, "pulse")
	if err != nil {
		return nil, err
	}
	k := &speaker{user: user, dir: dir, gone: make(chan struct{})}
	command := func(name string, args ...string) (*exec.Cmd, error) {
		cmd, err := s.Command(context.Background(), name, args...)
		if err != nil {
			return nil, err
		}
		cmd.Dir = "/"
		// Nothing of the account's own settings counts, or gets changed.
		cmd.Env = append(cmd.Env, "HOME="+dir, "XDG_RUNTIME_DIR="+dir, "PULSE_RUNTIME_PATH="+dir, "PULSE_STATE_PATH="+dir, "PULSE_SERVER=unix:"+filepath.Join(dir, "native"))
		return cmd, nil
	}
	fail := func(err error) (*speaker, error) {
		os.RemoveAll(dir)
		return nil, err
	}
	// Only the account can go into the folder, so the socket needs no password.
	k.server, err = command("pulseaudio", "-n", "--daemonize=no", "--use-pid-file=no", "--exit-idle-time=-1", "--disallow-exit=yes", "--high-priority=no", "--realtime=no", "--disable-shm=yes", "--log-target=stderr", "--log-level=error",
		"-L", "module-null-sink sink_name=stevedore95 format=s16le channels=2 rate="+strconv.Itoa(rate)+" sink_properties=device.description=Stevedore95",
		"-L", "module-native-protocol-unix auth-anonymous=1 socket="+filepath.Join(dir, "native"))
	if err != nil {
		return fail(err)
	}
	if a := k.server.SysProcAttr; a != nil && a.Credential != nil {
		if err := os.Chown(dir, int(a.Credential.Uid), int(a.Credential.Gid)); err != nil {
			return fail(err)
		}
	}
	var said tail
	k.server.Stderr = &said
	if err := k.server.Start(); err != nil {
		return fail(err)
	}
	go func() {
		k.server.Wait()
		close(k.gone)
	}()
	for begin := time.Now(); ; time.Sleep(10 * time.Millisecond) {
		if c, err := net.Dial("unix", filepath.Join(dir, "native")); err == nil {
			c.Close()
			break
		}
		if k.ended() {
			return fail(errors.New("PulseAudio ended at once: " + said.last()))
		}
		if time.Since(begin) > 10*time.Second {
			k.end()
			return nil, errors.New("PulseAudio didn't start")
		}
	}
	k.record, err = command("parec", "--raw", "--device=stevedore95.monitor", "--format=s16le", "--channels=2", "--rate="+strconv.Itoa(rate), "--latency-msec=10")
	var out io.ReadCloser
	if err == nil {
		if out, err = k.record.StdoutPipe(); err == nil {
			err = k.record.Start()
		}
	}
	if err != nil {
		k.record = nil
		k.end()
		return nil, err
	}
	flows := make(chan struct{})
	go func() {
		in := bufio.NewReaderSize(out, 4*piece10)
		in.Peek(1)
		close(flows)
		s.carry(k, in)
		k.record.Wait()
	}()
	// The sound card begins with two seconds in one go. It forgets them when it is stopped and started again.
	for range 10 {
		select {
		case <-flows:
			return k, nil
		case <-time.After(30 * time.Millisecond):
		}
		for _, on := range []string{"1", "0"} {
			if cmd, err := command("pactl", "suspend-sink", "stevedore95", on); err == nil {
				cmd.Run()
			}
		}
	}
	return k, nil
}

// carry passes on what a speaker plays, except for silence.
func (s *Service) carry(k *speaker, from io.Reader) {
	quiet := silences
	var last *ear
	for {
		p := make([]byte, 1+piece10)
		if k.user == "" {
			p[0] = 1 // the browser mixes the two
		}
		if _, err := io.ReadFull(from, p[1:]); err != nil {
			s.pause(last, p[0])
			return
		}
		still := true
		for _, b := range p[1:] {
			if b != 0 {
				still = false
				break
			}
		}
		if !still {
			quiet = 0
		} else if quiet++; quiet > silences {
			if quiet == silences+1 {
				s.pause(last, p[0])
				last = nil
			}
			continue
		}
		s.mu.Lock()
		e := s.listener(k.user)
		if e != nil && e.sent < unheard {
			select {
			case e.pieces <- p:
				e.sent += len(p)
			default:
			}
		}
		s.mu.Unlock()
		if last != e {
			s.pause(last, p[0])
			last = e
		}
	}
}

// pause tells a browser that nothing follows, so that it isn't waited for.
func (s *Service) pause(e *ear, channel byte) {
	if e == nil {
		return
	}
	select {
	case e.pieces <- []byte{channel}:
	default:
	}
}

// listener is the browser that a user is at: the same sound from two of them
// would be an echo. The caller has the lock.
func (s *Service) listener(user string) *ear {
	var best *ear
	for e := range s.ears {
		if (user == "" || e.user == user) && (best == nil || e.used.After(best.used)) {
			best = e
		}
	}
	return best
}

// touched notes that somebody uses a desktop.
func (s *Service) touched(d *Desk) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for e := range s.ears {
		if e.desk == d.name && e.user == d.user {
			e.used = time.Now()
		}
	}
}

// ServeSound plays in a browser until it goes away. desk is the name that its desktop has for Serve.
func (s *Service) ServeSound(ctx context.Context, ws *websocket.Conn, user, desk string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	e := &ear{user: user, desk: desk, used: time.Now(), pieces: make(chan []byte, 64)}
	s.mu.Lock()
	if s.ears == nil {
		s.ears = map[*ear]bool{}
	}
	s.ears[e] = true
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.ears, e)
		s.mu.Unlock()
	}()
	go func() {
		defer cancel()
		for {
			_, msg, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var got int
			if json.Unmarshal(msg, &got) == nil {
				s.mu.Lock()
				e.sent = max(e.sent-got, 0)
				s.mu.Unlock()
			}
		}
	}()
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case p := <-e.pieces:
			if ws.Write(ctx, websocket.MessageBinary, p) != nil {
				return
			}
		case <-ping.C:
			c, stop := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(c)
			stop()
			if err != nil {
				return
			}
		}
	}
}
