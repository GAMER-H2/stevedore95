package viewer

import (
	"bytes"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/color"
	_ "image/jpeg"
	_ "image/png"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/coder/websocket"
	"github.com/jezek/xgb"
	"github.com/jezek/xgb/xproto"
)

func TestRects(t *testing.T) {
	// ##.
	// ##.
	// ..#
	marked := []bool{true, true, false, true, true, false, false, false, true}
	got := rects(marked, 3, 3, 150, 140)
	want := []image.Rectangle{image.Rect(0, 0, 128, 128), image.Rect(128, 128, 150, 140)}
	if !slices.Equal(got, want) || contains(marked) {
		t.Fatal(got, marked)
	}
}

func service(t *testing.T, xvfb string) *Service {
	dir, err := os.MkdirTemp("/tmp", "s95v")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { os.RemoveAll(dir) })
	s := &Service{Private: dir, Xvfb: xvfb, Has: func(n string) bool { _, err := exec.LookPath(n); return err == nil },
		Command: func(ctx context.Context, name string, args ...string) (*exec.Cmd, error) {
			return exec.CommandContext(ctx, name, args...), nil
		}}
	ctx, stop := context.WithCancel(context.Background())
	if err := s.Start(ctx); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { stop(); s.stop() })
	return s
}

func display(s *Service) string { return strings.TrimPrefix(s.Env("")[0], "DISPLAY=") }

type desk struct {
	t  *testing.T
	ws *websocket.Conn
}

func connect(t *testing.T, s *Service, user string) *desk {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err == nil {
			s.Serve(r.Context(), ws, user, "tab")
			ws.CloseNow()
		}
	}))
	t.Cleanup(srv.Close)
	ws, _, err := websocket.Dial(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	ws.SetReadLimit(64 << 20)
	t.Cleanup(func() { ws.CloseNow() })
	for range 100 {
		s.mu.Lock()
		n := len(s.desks)
		s.mu.Unlock()
		if n > 0 {
			break
		}
		time.Sleep(10 * time.Millisecond)
	}
	return &desk{t, ws}
}

func (d *desk) send(o map[string]any) {
	b, _ := json.Marshal(o)
	if err := d.ws.Write(context.Background(), websocket.MessageText, b); err != nil {
		d.t.Fatal(err)
	}
}

// until reads messages until one is right. Pictures come as T "frame".
func (d *desk) until(what string, ok func(note, []byte) bool) note {
	d.t.Helper()
	ctx, stop := context.WithTimeout(context.Background(), 5*time.Second)
	defer stop()
	for {
		kind, b, err := d.ws.Read(ctx)
		if err != nil {
			d.t.Fatalf("waiting for %s: %v", what, err)
		}
		n := note{look: &look{}}
		if kind == websocket.MessageBinary {
			d.send(map[string]any{"T": "ack"})
			n.T = "frame"
		} else {
			json.Unmarshal(b, &n)
			b = nil
		}
		if ok(n, b) {
			return n
		}
	}
}

func at(t *testing.T, frame []byte, x, y int) color.Color {
	n := binary.LittleEndian.Uint32(frame)
	var head struct{ Parts []piece }
	if err := json.Unmarshal(frame[4:4+n], &head); err != nil {
		t.Fatal(err)
	}
	from := 4 + int(n)
	for _, p := range head.Parts {
		if image.Pt(x, y).In(image.Rect(p.X, p.Y, p.X+p.W, p.Y+p.H)) {
			img, _, err := image.Decode(bytes.NewReader(frame[from : from+p.N]))
			if err != nil {
				t.Fatal(err)
			}
			return color.RGBAModel.Convert(img.At(x-p.X, y-p.Y))
		}
		from += p.N
	}
	return nil
}

func TestMissing(t *testing.T) {
	s := service(t, "/nowhere/Xvfb")
	d := connect(t, s, "u1")
	_, err := xgb.NewConnDisplay(display(s))
	if err == nil || !strings.Contains(err.Error(), "xvfb") {
		t.Fatalf("a program has to hear what is missing: %v", err)
	}
	d.until("the offer to install it", func(n note, _ []byte) bool { return n.T == "missing" })
	if err := s.Run(exec.Command("true"), ""); err != ErrMissing {
		t.Fatal(err)
	}
}

// client is a small graphical program.
func client(t *testing.T, s *Service) (*xgb.Conn, *xproto.ScreenInfo) {
	x, err := xgb.NewConnDisplay(display(s))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(x.Close)
	return x, xproto.Setup(x).DefaultScreen(x)
}

func open(x *xgb.Conn, screen *xproto.ScreenInfo, colour uint32, w, h uint16, popup uint32) xproto.Window {
	id, _ := xproto.NewWindowId(x)
	xproto.CreateWindow(x, screen.RootDepth, id, screen.Root, 30, 40, w, h, 0, xproto.WindowClassInputOutput, screen.RootVisual, xproto.CwBackPixel|xproto.CwOverrideRedirect|xproto.CwEventMask,
		[]uint32{colour, popup, xproto.EventMaskKeyPress | xproto.EventMaskButtonPress | xproto.EventMaskStructureNotify | xproto.EventMaskPointerMotion})
	return id
}

func TestScreen(t *testing.T) {
	xvfb := os.Getenv("STEVEDORE95_XVFB")
	if xvfb == "" {
		xvfb = "Xvfb"
	}
	if _, err := exec.LookPath(xvfb); err != nil {
		t.Skip("Xvfb isn't installed; STEVEDORE95_XVFB can name another one")
	}
	s := service(t, xvfb)
	s.Idle = 100 * time.Millisecond
	d := connect(t, s, "u1")
	x, screen := client(t, s)
	id := open(x, screen, 0xff8000, 200, 100, 0)
	const title = "Größe"
	name, _ := xproto.InternAtom(x, false, 12, "_NET_WM_NAME").Reply()
	utf8, _ := xproto.InternAtom(x, false, 11, "UTF8_STRING").Reply()
	xproto.ChangeProperty(x, xproto.PropModeReplace, id, name.Atom, utf8.Atom, 8, uint32(len(title)), []byte(title))
	xproto.MapWindow(x, id)

	n := d.until("the window", func(n note, _ []byte) bool { return n.T == "win" && n.ID == uint32(id) })
	if n.look.Title != title || n.W != 200 || n.H != 100 || n.Placed || n.Popup != 0 {
		t.Fatalf("%+v", n.look)
	}
	d.until("its picture", func(n note, b []byte) bool {
		return n.T == "frame" && at(t, b, 199, 99) == color.RGBA{255, 128, 0, 255}
	})
	if st := s.Status(); len(st.Programs) != 1 || !slices.Equal(st.Programs[0].Windows, []string{title}) {
		t.Fatalf("%+v", st)
	}

	d.send(map[string]any{"T": "screen", "W": 1000, "H": 700})
	d.send(map[string]any{"T": "place", "ID": id, "X": 100, "Y": 50, "W": 300, "H": 150})
	d.until("the new size", func(n note, _ []byte) bool { return n.T == "win" && n.W == 300 && n.look.X == 100 && n.Placed })
	d.until("a picture of that size", func(n note, b []byte) bool { return n.T == "frame" && at(t, b, 299, 149) != nil })
	if g, err := xproto.GetGeometry(x, xproto.Drawable(screen.Root)).Reply(); err != nil || g.Width != 1000 || g.Height != 700 {
		t.Errorf("the screen should be as large as the desktop: %v %v", g, err)
	}

	event := func(what string, ok func(xgb.Event) bool) {
		t.Helper()
		for begin := time.Now(); time.Since(begin) < 5*time.Second; {
			e, _ := x.PollForEvent()
			if e == nil {
				time.Sleep(5 * time.Millisecond)
			} else if ok(e) {
				return
			}
		}
		t.Fatal("no " + what)
	}
	d.send(map[string]any{"T": "focus", "ID": id})
	d.send(map[string]any{"T": "button", "ID": id, "X": 7, "Y": 9, "B": 3, "On": true})
	d.send(map[string]any{"T": "button", "ID": id, "X": 7, "Y": 9, "B": 3})
	event("click", func(e xgb.Event) bool {
		b, ok := e.(xproto.ButtonPressEvent)
		return ok && b.Detail == 3 && b.EventX == 7 && b.EventY == 9
	})
	for _, c := range []struct {
		sym   uint32
		shift bool
	}{{'a', false}, {'A', true}, {0x10020ac, false}, {0x1006f22, false}} {
		d.send(map[string]any{"T": "key", "ID": id, "Code": "k", "Sym": c.sym, "On": true})
		d.send(map[string]any{"T": "key", "ID": id, "Code": "k"})
		event("key", func(e xgb.Event) bool {
			k, ok := e.(xproto.KeyPressEvent)
			if !ok {
				return false
			}
			r, err := xproto.GetKeyboardMapping(x, k.Detail, 1).Reply()
			if err != nil {
				t.Fatal(err)
			}
			level := 0
			if c.shift {
				level = 1
			}
			return uint32(r.Keysyms[level]) == c.sym && (k.State&xproto.ModMaskShift != 0) == c.shift
		})
	}

	menu := open(x, screen, 0x0000ff, 50, 60, 1)
	xproto.MapWindow(x, menu)
	n = d.until("a menu", func(n note, _ []byte) bool { return n.T == "win" && n.ID == uint32(menu) })
	if n.Popup != uint32(id) {
		t.Errorf("it belongs to the window: %+v", n.look)
	}
	xproto.UnmapWindow(x, menu)
	d.until("its end", func(n note, _ []byte) bool { return n.T == "gone" && n.ID == uint32(menu) })

	// Another desktop sees what is open, with the picture.
	d2 := connect(t, s, "u2")
	d2.until("the window", func(n note, _ []byte) bool { return n.T == "win" && n.ID == uint32(id) && n.Placed })
	d2.until("the picture", func(n note, b []byte) bool { return n.T == "frame" && at(t, b, 5, 5) == color.RGBA{255, 128, 0, 255} })

	// What a program wrote about its user counts.
	s.mu.Lock()
	for _, p := range s.programs {
		p.user = "u1"
	}
	s.mu.Unlock()
	private := open(x, screen, 0, 10, 10, 0)
	xproto.MapWindow(x, private)
	d.until("a window of the user", func(n note, _ []byte) bool { return n.T == "win" && n.ID == uint32(private) })
	xproto.UnmapWindow(x, id)
	d2.until("only what is for everyone", func(n note, _ []byte) bool {
		if n.ID == uint32(private) {
			t.Error("this window belongs to somebody else")
		}
		return n.T == "gone"
	})

	d.send(map[string]any{"T": "close", "ID": private}) // it doesn't know how to close, so it is ended
	d.until("the end of the program", func(n note, _ []byte) bool { return n.T == "gone" && n.ID == uint32(private) })
	for i := 0; ; i++ {
		s.mu.Lock()
		off := s.screen == nil
		s.mu.Unlock()
		if off {
			break
		}
		if i == 100 {
			t.Fatal("the screen should stop after the last program")
		}
		time.Sleep(20 * time.Millisecond)
	}
	if _, err := net.Dial("unix", socket(s.number+behind)); err == nil {
		time.Sleep(time.Second)
		if _, err := net.Dial("unix", socket(s.number+behind)); err == nil {
			t.Error("Xvfb still runs")
		}
	}
}

func listenTo(t *testing.T, s *Service, user, name string) *desk {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		ws, err := websocket.Accept(w, r, nil)
		if err == nil {
			s.ServeSound(r.Context(), ws, user, name)
			ws.CloseNow()
		}
	}))
	t.Cleanup(srv.Close)
	ws, _, err := websocket.Dial(context.Background(), srv.URL, nil)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ws.CloseNow() })
	return &desk{t, ws}
}

// loud counts the pieces with sound that arrive in a time, by channel.
func (d *desk) loud(wait time.Duration) (n [2]int) {
	ctx, stop := context.WithTimeout(context.Background(), wait)
	defer stop()
	for {
		_, p, err := d.ws.Read(ctx)
		if err != nil {
			return n
		}
		if bytes.ContainsFunc(p[1:], func(r rune) bool { return r != 0 }) {
			n[p[0]]++
		}
		d.ws.Write(ctx, websocket.MessageText, []byte(strconv.Itoa(len(p))))
	}
}

func TestSound(t *testing.T) {
	for _, n := range []string{"pulseaudio", "parec", "pacat"} {
		if _, err := exec.LookPath(n); err != nil {
			t.Skip("PulseAudio isn't installed")
		}
	}
	s := service(t, "Xvfb")
	s.Idle = 200 * time.Millisecond
	play := func(user string) {
		t.Helper()
		cmd := exec.Command("pacat", "--raw", "--rate=48000", "--channels=2", "--format=s16le", "--latency-msec=20")
		cmd.Env = append(os.Environ(), s.Env(user)...)
		cmd.Stdin = bytes.NewReader(bytes.Repeat([]byte{0, 0x20}, 48000)) // half a second
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Error(err, string(out))
		}
	}
	// A read that times out ends the connection, so each round has its own.
	round := func(user string, touch int, who ...string) (heard [][2]int) {
		t.Helper()
		var wait sync.WaitGroup
		heard = make([][2]int, len(who))
		for i, u := range who {
			d := listenTo(t, s, u, strconv.Itoa(i))
			for ok := false; !ok; time.Sleep(time.Millisecond) {
				s.mu.Lock()
				ok = len(s.ears) == i+1
				s.mu.Unlock()
			}
			wait.Go(func() { heard[i] = d.loud(2 * time.Second) })
		}
		s.touched(&Desk{user: who[touch], name: strconv.Itoa(touch)})
		play(user)
		wait.Wait()
		for n := 1; n > 0; time.Sleep(time.Millisecond) {
			s.mu.Lock()
			n = len(s.ears)
			s.mu.Unlock()
		}
		return heard
	}
	all := func(n int) bool { return n >= 45 && n <= 52 }
	if h := round("ann", 0, "ann", "ann", "bob"); !all(h[0][0]) || h[1] != [2]int{} || h[2] != [2]int{} {
		t.Fatal("the desktop that was used last should hear it, and only that one:", h)
	}
	if h := round("ann", 1, "ann", "ann"); !all(h[1][0]) || h[0] != [2]int{} {
		t.Fatal("the other desktop is used now:", h)
	}
	if h := round("", 0, "bob"); !all(h[0][1]) || h[0][0] != 0 {
		t.Fatal("a program of nobody in particular:", h)
	}
	for begin := time.Now(); ; time.Sleep(20 * time.Millisecond) {
		left, _ := filepath.Glob(filepath.Join(s.Private, "pulse*"))
		if len(left) == 0 {
			break
		}
		if time.Since(begin) > 5*time.Second {
			t.Fatal("it should have ended:", left)
		}
	}
}
