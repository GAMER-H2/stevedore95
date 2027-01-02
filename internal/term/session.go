package term

import (
	"context"
	"encoding/json"
	"io"
	"net"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/creack/pty"
)

const (
	maxReplay = 512 << 10
	linger    = 10 * time.Second
)

// session is a program in a terminal, with its output so far.
type session struct {
	tty  *os.File
	mu   sync.Mutex
	buf  []byte
	base int           // offset of buf[0] in the whole output
	wake chan struct{} // closed when there is more, or it ended
	done bool
}

// message goes to the program: a new size, or something typed.
type message struct {
	Size
	Data []byte `json:"data,omitempty"`
}

// Hold runs a program in a terminal that is reached through a socket, so that
// both survive a restart of Stevedore95. A package manager whose terminal
// disappears can leave packages half installed. It returns when the program
// has ended and those watching have seen the rest.
func Hold(socket string, cmd *exec.Cmd) error {
	os.Remove(socket) // left behind by a power cut
	l, err := net.Listen("unix", socket)
	if err != nil {
		return err
	}
	defer l.Close()
	if err := os.Chmod(socket, 0o600); err != nil {
		return err
	}
	tty, err := pty.StartWithSize(cmd, Size{}.win())
	if err != nil {
		return err
	}
	defer tty.Close()
	s := &session{tty: tty, wake: make(chan struct{})}
	seen, stop := context.WithCancel(context.Background()) // somebody has watched it to the end
	defer stop()
	// In this order, so that it no longer counts as running once a browser hears that it ended.
	last := func() { l.Close(); stop() }
	var watching sync.WaitGroup
	go func() {
		for {
			c, err := l.Accept()
			if err != nil {
				return
			}
			watching.Go(func() { s.serve(c, last) })
		}
	}()
	buf := make([]byte, 32<<10)
	for {
		n, err := tty.Read(buf)
		s.add(buf[:n], err != nil)
		if err != nil {
			break
		}
	}
	cmd.Wait()
	// One that ended at once may not have been opened yet.
	select {
	case <-seen.Done():
	case <-time.After(linger):
	}
	l.Close()
	all := make(chan struct{})
	go func() { watching.Wait(); close(all) }()
	select {
	case <-all:
	case <-time.After(linger):
	}
	return nil
}

func (s *session) add(p []byte, done bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	if over := len(s.buf) - maxReplay; over > maxReplay/2 { // not each time: that would copy all of it for each read
		s.buf = append([]byte(nil), s.buf[over:]...)
		s.base += over
	}
	s.done = done
	close(s.wake)
	s.wake = make(chan struct{})
}

// after returns the output from offset pos on, and the offset that follows it.
func (s *session) after(pos int) ([]byte, int, bool, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	from := max(pos-s.base, 0)
	return append([]byte(nil), s.buf[from:]...), s.base + len(s.buf), s.done, s.wake
}

// serve shows the output from the start. A connection that never sends
// anything only checks whether the program runs.
func (s *session) serve(c net.Conn, last func()) {
	defer c.Close()
	in := json.NewDecoder(c)
	var first message
	if in.Decode(&first) != nil {
		return
	}
	pty.Setsize(s.tty, first.win())
	gone := make(chan struct{})
	go func() {
		defer close(gone)
		for {
			var m message
			if in.Decode(&m) != nil {
				return
			}
			if m.Cols > 0 {
				pty.Setsize(s.tty, m.win())
			}
			s.tty.Write(m.Data)
		}
	}()
	for pos := 0; ; {
		data, next, done, wake := s.after(pos)
		pos = next
		if _, err := c.Write(data); err != nil {
			return
		}
		if done {
			last()
			return
		}
		select {
		case <-wake:
		case <-gone:
			return
		}
	}
}

// Held reports whether a program runs behind a socket.
func Held(socket string) bool {
	c, err := net.Dial("unix", socket)
	if err != nil {
		return false
	}
	c.Close()
	return true
}

// Join connects a browser to a held program until it ends or the browser leaves.
func Join(ctx context.Context, ws *websocket.Conn, socket string, size Size) error {
	c, err := net.Dial("unix", socket)
	if err != nil {
		return err
	}
	defer c.Close()
	out := json.NewEncoder(c)
	if err := out.Encode(message{Size: size}); err != nil {
		return err
	}
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	go func() {
		defer c.Close() // ends the loop below
		defer cancel()
		listen(ctx, ws, func(m message) error { return out.Encode(m) })
	}()
	go ping(ctx, ws, cancel)
	buf := make([]byte, 32<<10)
	for {
		n, err := c.Read(buf)
		if n > 0 && ws.Write(ctx, websocket.MessageBinary, buf[:n]) != nil {
			return nil
		}
		if err == io.EOF {
			ws.Close(websocket.StatusNormalClosure, "ended")
		}
		if err != nil {
			return nil
		}
	}
}

// listen passes on what the browser sends, until it goes away.
func listen(ctx context.Context, ws *websocket.Conn, each func(message) error) {
	for {
		kind, msg, err := ws.Read(ctx)
		if err != nil {
			return
		}
		m := message{Data: msg}
		if kind == websocket.MessageText {
			if m = (message{}); json.Unmarshal(msg, &m.Size) != nil {
				continue
			}
		}
		if each(m) != nil {
			return
		}
	}
}

// ping notices a laptop that went to sleep.
func ping(ctx context.Context, ws *websocket.Conn, gone func()) {
	for {
		select {
		case <-ctx.Done():
			return
		case <-time.After(30 * time.Second):
		}
		pctx, stop := context.WithTimeout(ctx, 10*time.Second)
		err := ws.Ping(pctx)
		stop()
		if err != nil {
			gone()
			return
		}
	}
}
