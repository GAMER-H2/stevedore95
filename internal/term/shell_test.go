package term

import (
	"context"
	"net/http"
	"net/http/httptest"
	"os/exec"
	"strings"
	"testing"
	"time"

	"github.com/coder/websocket"
)

// look shows a shell in a browser.
func look(t *testing.T, s *Shell) *websocket.Conn {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err == nil {
			s.Serve(context.Background(), ws, Size{80, 24})
			ws.CloseNow()
		}
	}))
	t.Cleanup(srv.Close)
	ws, _, err := websocket.Dial(t.Context(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws.SetReadLimit(16 << 20)
	return ws
}

func until(t *testing.T, ws *websocket.Conn, want string) string {
	t.Helper()
	ctx, stop := context.WithTimeout(t.Context(), 20*time.Second)
	defer stop()
	var out strings.Builder
	for !strings.Contains(out.String()[max(0, out.Len()-40000):], want) {
		_, raw, err := ws.Read(ctx)
		if err != nil {
			t.Fatalf("no %q after %d bytes: %v", want, out.Len(), err)
		}
		out.Write(raw)
	}
	return out.String()
}

func start(t *testing.T, script string) *Shell {
	t.Helper()
	s, err := Start(exec.Command("sh", "-c", script), Size{80, 24})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(s.End)
	return s
}

func TestShellWithoutBrowser(t *testing.T) {
	t.Parallel()
	// Far more than is kept, while nobody looks: it doesn't stop the program.
	s := start(t, `i=0; while [ $i -lt 60 ]; do head -c 100000 /dev/zero | tr '\0' x; i=$((i+1)); done; echo; echo the-end; read a; echo got-$a; read b`)
	ws := look(t, s)
	ws.CloseNow()
	for range 500 {
		s.mu.Lock()
		n := s.base + len(s.buf)
		s.mu.Unlock()
		if n > 6000000 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	ws = look(t, s)
	out := until(t, ws, `"live":true`)
	if !strings.Contains(out, "the-end") || len(out) > maxReplay*2 || !strings.HasPrefix(out, `{"cols":80,"rows":24}`) {
		t.Fatal(len(out), out[:50])
	}
	ws.Write(t.Context(), websocket.MessageBinary, []byte("yes\n"))
	until(t, ws, "got-yes")
	s.End()
	if !s.Done() {
		t.Fatal("goes on")
	}
}

// One that reads slowly still gets everything.
func TestShellSlowBrowser(t *testing.T) {
	t.Parallel()
	s := start(t, `read a; i=0; while [ $i -lt 100 ]; do echo "line-$i-"; head -c 100000 /dev/zero | tr '\0' x; i=$((i+1)); done; echo the-end; read b`)
	ws := look(t, s)
	ws.Write(t.Context(), websocket.MessageBinary, []byte("\n"))
	time.Sleep(500 * time.Millisecond)
	out := until(t, ws, "the-end")
	for _, want := range []string{"line-0-", "line-1-", "line-50-", "line-99-"} {
		if !strings.Contains(out, want) {
			t.Error("lost", want)
		}
	}
	// A browser that hangs is no reason to hang for the next one.
	again := look(t, s)
	until(t, again, "the-end")
}

func TestShellEnds(t *testing.T) {
	t.Parallel()
	s := start(t, `trap '' HUP TERM; echo ready; while :; do sleep 60; done`)
	ws := look(t, s)
	until(t, ws, "ready")
	from := time.Now()
	s.End()
	if s.End(); time.Since(from) > 5*time.Second {
		t.Fatal("slow")
	}
	if _, _, err := ws.Read(t.Context()); websocket.CloseStatus(err) != websocket.StatusNormalClosure {
		t.Fatal(err)
	}
	// And one that ends while nobody looks says what it said.
	s = start(t, `echo bye`)
	s.Wait()
	until(t, look(t, s), "bye")
}
