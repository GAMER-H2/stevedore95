package term

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/creack/pty"
)

const maxReplay = 512 << 10

// Session is a program that keeps running when the browser goes away, and can
// be opened again. An upgrade of the system must not stop halfway.
type Session struct {
	tty  *os.File
	mu   sync.Mutex
	buf  []byte
	base int           // offset of buf[0] in the whole output
	wake chan struct{} // closed when there is more, or it ended
	done bool
}

func Start(cmd *exec.Cmd, size Size) (*Session, error) {
	tty, err := pty.StartWithSize(cmd, size.win())
	if err != nil {
		return nil, err
	}
	s := &Session{tty: tty, wake: make(chan struct{})}
	go func() {
		buf := make([]byte, 32<<10)
		for {
			n, err := tty.Read(buf)
			s.add(buf[:n], err != nil)
			if err != nil {
				break
			}
		}
		cmd.Wait()
		tty.Close()
	}()
	return s, nil
}

func (s *Session) add(p []byte, done bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.buf = append(s.buf, p...)
	if over := len(s.buf) - maxReplay; over > 0 {
		s.buf = append([]byte(nil), s.buf[over:]...)
		s.base += over
	}
	s.done = done
	close(s.wake)
	s.wake = make(chan struct{})
}

func (s *Session) Running() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	return !s.done
}

// after returns the output from offset pos on, and the offset that follows it.
func (s *Session) after(pos int) ([]byte, int, bool, <-chan struct{}) {
	s.mu.Lock()
	defer s.mu.Unlock()
	from := max(pos-s.base, 0)
	return append([]byte(nil), s.buf[from:]...), s.base + len(s.buf), s.done, s.wake
}

// Attach shows the session from its start until it ends or the browser leaves.
func (s *Session) Attach(ctx context.Context, ws *websocket.Conn, size Size) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	pty.Setsize(s.tty, size.win())
	go func() {
		defer cancel()
		for {
			kind, msg, err := ws.Read(ctx)
			if err != nil {
				return
			}
			if kind == websocket.MessageText {
				var n Size
				if json.Unmarshal(msg, &n) == nil {
					pty.Setsize(s.tty, n.win())
				}
			} else if _, err := s.tty.Write(msg); err != nil {
				return
			}
		}
	}()
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	pos := 0
	for {
		data, next, done, wake := s.after(pos)
		pos = next
		if len(data) > 0 && ws.Write(ctx, websocket.MessageBinary, data) != nil {
			return
		}
		if done {
			ws.Close(websocket.StatusNormalClosure, "ended")
			return
		}
		select {
		case <-wake:
		case <-ctx.Done():
			return
		case <-ping.C:
			pctx, stop := context.WithTimeout(ctx, 10*time.Second)
			err := ws.Ping(pctx)
			stop()
			if err != nil {
				return
			}
		}
	}
}
