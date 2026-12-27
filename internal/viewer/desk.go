package viewer

import (
	"bytes"
	"cmp"
	"context"
	"encoding/binary"
	"encoding/json"
	"image"
	"image/jpeg"
	"image/png"
	"slices"
	"sync"
	"time"

	"github.com/coder/websocket"
	"github.com/jezek/xgb/damage"
	"github.com/jezek/xgb/xproto"
)

const tile = 64

// note is a message to a desktop.
type note struct {
	T  string `json:"t"`
	ID uint32 `json:"id,omitempty"`
	*look
	Text string `json:"text,omitempty"`
	Data string `json:"data,omitempty"`
	// Where a mouse pointer points.
	X int `json:"hx,omitempty"`
	Y int `json:"hy,omitempty"`
}

// order is a message from a desktop.
type order struct {
	T    string
	ID   uint32
	X, Y int
	W, H int
	B    byte
	On   bool
	Max  bool
	Code string
	Sym  uint32
	Text string
}

// Desk is a desktop in a browser.
type Desk struct {
	user string
	name string // the same for its sound
	wake chan struct{}

	mu       sync.Mutex
	notes    [][]byte
	areas    map[uint32]*area
	hidden   map[uint32]bool
	asleep   bool
	inflight int
	turn     uint32
}

// area is what a desktop still has to get of a window.
type area struct {
	w, h, cols, rows int
	dirty            []bool
	rough            []bool // sent in lower quality
	sent             time.Time
}

func (d *Desk) say(n note) {
	b, err := json.Marshal(n)
	if err != nil {
		return
	}
	d.mu.Lock()
	d.notes = append(d.notes, b)
	d.mu.Unlock()
	d.poke()
}

func (d *Desk) poke() {
	select {
	case d.wake <- struct{}{}:
	default:
	}
}

func (d *Desk) forget(id uint32) {
	d.mu.Lock()
	defer d.mu.Unlock()
	delete(d.areas, id)
	delete(d.hidden, id)
}

func (w *window) seenBy(d *Desk) bool { return w.user == "" || w.user == d.user }

// tell sends something about a window to those who see it. The caller has the lock.
func (m *manager) tell(w *window, n note) {
	for d := range m.desks {
		if w.seenBy(d) {
			d.say(n)
		}
	}
}

// join shows a desktop everything that is open.
func (m *manager) join(d *Desk) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.desks[d] = true
	d.say(note{T: "start"})
	list := []*window{}
	for _, w := range m.windows {
		if w.seenBy(d) {
			list = append(list, w)
		}
	}
	// Dialogs after their window, menus last.
	rank := func(w *window) int {
		switch {
		case w.Popup != 0:
			return 3
		case w.id == m.focused:
			return 2
		case w.leader != 0:
			return 1
		}
		return 0
	}
	slices.SortFunc(list, func(a, b *window) int { return cmp.Or(rank(a)-rank(b), cmp.Compare(a.id, b.id)) })
	for _, w := range list {
		d.say(note{T: "win", ID: uint32(w.id), look: &w.look})
		w.pending = image.Rect(0, 0, w.W, w.H)
	}
	if m.pointer.T != "" {
		d.say(m.pointer)
	}
	m.poke()
}

func (m *manager) leave(d *Desk) {
	m.mu.Lock()
	delete(m.desks, d)
	m.mu.Unlock()
	m.keys.release(m)
}

// --- pictures

func (m *manager) poke() {
	select {
	case m.changed <- struct{}{}:
	default:
	}
}

func (m *manager) drawn(e damage.NotifyEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.windows[xproto.Window(e.Drawable)]
	if w == nil {
		return
	}
	r := image.Rect(int(e.Area.X), int(e.Area.Y), int(e.Area.X)+int(e.Area.Width), int(e.Area.Y)+int(e.Area.Height)).Add(image.Pt(w.border, w.border))
	w.pending = w.pending.Union(r.Inset(-w.border))
	m.poke()
}

// watch looks at what programs have drawn.
func (m *manager) watch() {
	for {
		select {
		case <-m.done:
			return
		case <-m.changed:
		}
		type job struct {
			w      *window
			pixmap xproto.Pixmap
			r      image.Rectangle
			pw, ph int
		}
		jobs := []job{}
		m.mu.Lock()
		for _, w := range m.windows {
			seen := false
			for d := range m.desks {
				seen = seen || w.seenBy(d)
			}
			r := w.pending.Intersect(image.Rect(0, 0, w.W, w.H))
			if !seen || r.Empty() || w.pixmap == 0 {
				continue
			}
			w.pending = image.Rectangle{}
			damage.Subtract(m.x, w.damage, 0, 0)
			jobs = append(jobs, job{w, w.pixmap, r, w.W, w.H})
		}
		m.mu.Unlock()
		for _, j := range jobs {
			r, err := xproto.GetImage(m.x, xproto.ImageFormatZPixmap, xproto.Drawable(j.pixmap), int16(j.r.Min.X), int16(j.r.Min.Y), uint16(j.r.Dx()), uint16(j.r.Dy()), 0xffffffff).Reply()
			if err != nil || len(r.Data) < 4*j.r.Dx()*j.r.Dy() {
				continue // its size has changed; then everything comes again
			}
			m.mu.Lock()
			if j.w.pixmap == j.pixmap && m.windows[j.w.id] == j.w {
				m.merge(j.w, j.r, r.Data, j.pw, j.ph)
			}
			m.mu.Unlock()
		}
		select {
		case <-m.done:
			return
		case <-time.After(25 * time.Millisecond):
		}
	}
}

// merge notes which parts are really different. The caller has the lock.
func (m *manager) merge(w *window, r image.Rectangle, data []byte, pw, ph int) {
	all := w.pw != pw || w.ph != ph || w.pix == nil
	if all {
		w.pix, w.pw, w.ph = make([]byte, 4*pw*ph), pw, ph
	}
	cols := (pw + tile - 1) / tile
	changed := make([]bool, cols*((ph+tile-1)/tile))
	some := false
	for y := r.Min.Y; y < r.Max.Y; y++ {
		from := data[4*r.Dx()*(y-r.Min.Y):][:4*r.Dx()]
		to := w.pix[4*(pw*y+r.Min.X):][:4*r.Dx()]
		if !all && bytes.Equal(from, to) {
			continue
		}
		for x := r.Min.X; x < r.Max.X; {
			end := min((x/tile+1)*tile, r.Max.X)
			a, b := 4*(x-r.Min.X), 4*(end-r.Min.X)
			if t := y/tile*cols + x/tile; !changed[t] && (all || !bytes.Equal(from[a:b], to[a:b])) {
				changed[t], some = true, true
			}
			x = end
		}
		copy(to, from)
	}
	for d := range m.desks {
		if !w.seenBy(d) {
			continue
		}
		d.mu.Lock()
		a := d.areas[uint32(w.id)]
		if !some && a != nil {
			d.mu.Unlock()
			continue
		}
		if a == nil || a.w != pw || a.h != ph {
			a = &area{w: pw, h: ph, cols: cols, rows: len(changed) / cols, dirty: make([]bool, len(changed)), rough: make([]bool, len(changed))}
			for i := range a.dirty {
				a.dirty[i] = true
			}
			d.areas[uint32(w.id)] = a
		}
		for i, c := range changed {
			a.dirty[i] = a.dirty[i] || c
		}
		d.mu.Unlock()
		d.poke()
	}
}

// rects covers the marked tiles with few rectangles, and unmarks them.
func rects(marked []bool, cols, rows, w, h int) []image.Rectangle {
	out := []image.Rectangle{}
	for y := range rows {
		for x := 0; x < cols; x++ {
			if !marked[y*cols+x] {
				continue
			}
			x2 := x
			for x2 < cols && marked[y*cols+x2] {
				x2++
			}
			y2 := y + 1
		down:
			for ; y2 < rows; y2++ {
				for i := x; i < x2; i++ {
					if !marked[y2*cols+i] {
						break down
					}
				}
			}
			for j := y; j < y2; j++ {
				clear(marked[j*cols+x : j*cols+x2])
			}
			out = append(out, image.Rect(x*tile, y*tile, min(x2*tile, w), min(y2*tile, h)))
			x = x2 - 1
		}
	}
	return out
}

type piece struct {
	X int    `json:"x"`
	Y int    `json:"y"`
	W int    `json:"w"`
	H int    `json:"h"`
	N int    `json:"n"`
	T string `json:"t"`
}

// frame is the next picture for a desktop, or nil.
func (d *Desk) frame(m *manager) []byte {
	m.mu.Lock()
	d.mu.Lock()
	var id uint32
	var w *window
	var a *area
	polish := false
	now := time.Now()
	for pass := 0; pass < 2 && w == nil; pass++ { // first what changed, then what can look better
		best := ^uint32(0)
		for i, x := range d.areas {
			o := m.find(i)
			if o == nil || d.hidden[i] || o.pw != x.w || o.ph != x.h {
				continue
			}
			list := x.dirty
			if pass == 1 {
				list = x.rough
			}
			if !contains(list) || pass == 1 && now.Sub(x.sent) < 400*time.Millisecond {
				continue
			}
			if after := i - d.turn - 1; after <= best { // everyone in turn
				best, id, w, a, polish = after, i, o, x, pass == 1
			}
		}
	}
	if w == nil {
		d.mu.Unlock()
		m.mu.Unlock()
		return nil
	}
	d.turn = id
	fast := now.Sub(a.sent) < 300*time.Millisecond
	a.sent = now
	list := a.dirty
	if polish {
		list = a.rough
	}
	was := append([]bool(nil), list...)
	parts := rects(list, a.cols, a.rows, a.w, a.h)
	area := 0
	pics := make([]*image.RGBA, len(parts))
	for i, r := range parts {
		img := image.NewRGBA(image.Rect(0, 0, r.Dx(), r.Dy()))
		for y := range r.Dy() {
			from, to := w.pix[4*(a.w*(r.Min.Y+y)+r.Min.X):][:4*r.Dx()], img.Pix[4*r.Dx()*y:][:4*r.Dx()]
			for x := 0; x < len(from); x += 4 {
				to[x], to[x+1], to[x+2], to[x+3] = from[x+2], from[x+1], from[x], 255
			}
		}
		pics[i] = img
		area += r.Dx() * r.Dy()
	}
	photo := !polish && fast && area > 60_000 && colourful(pics)
	for i, v := range was {
		if v {
			a.rough[i] = photo
		}
	}
	head := struct {
		ID    uint32  `json:"id"`
		W     int     `json:"w"`
		H     int     `json:"h"`
		Parts []piece `json:"parts"`
	}{ID: id, W: a.w, H: a.h}
	d.mu.Unlock()
	m.mu.Unlock()
	var body bytes.Buffer
	for i, img := range pics {
		from, kind := body.Len(), "image/png"
		if photo {
			kind = "image/jpeg"
			jpeg.Encode(&body, img, &jpeg.Options{Quality: 75})
		} else {
			(&png.Encoder{CompressionLevel: png.BestSpeed}).Encode(&body, img)
		}
		r := parts[i]
		head.Parts = append(head.Parts, piece{r.Min.X, r.Min.Y, r.Dx(), r.Dy(), body.Len() - from, kind})
	}
	h, _ := json.Marshal(head)
	return append(append(binary.LittleEndian.AppendUint32(nil, uint32(len(h))), h...), body.Bytes()...)
}

func contains(list []bool) bool {
	for _, v := range list {
		if v {
			return true
		}
	}
	return false
}

// colourful looks at a few pixels: photos and films have many colours, windows don't.
func colourful(pics []*image.RGBA) bool {
	seen, n := map[[3]byte]bool{}, 0
	for _, img := range pics {
		for i := 0; i+3 < len(img.Pix); i += 4 * 211 {
			seen[[3]byte(img.Pix[i:])] = true
			n++
		}
	}
	return len(seen) > n/3
}

// Serve connects a desktop until the browser goes away.
func (s *Service) Serve(ctx context.Context, ws *websocket.Conn, user, name string) {
	ctx, cancel := context.WithCancel(ctx)
	defer cancel()
	ws.SetReadLimit(8 << 20)
	d := &Desk{user: user, name: name, wake: make(chan struct{}, 1), areas: map[uint32]*area{}, hidden: map[uint32]bool{}}
	current := func() *screen {
		s.mu.Lock()
		defer s.mu.Unlock()
		return s.screen
	}
	s.mu.Lock()
	if s.desks == nil {
		s.desks = map[*Desk]bool{}
	}
	s.desks[d] = true
	if s.screen != nil {
		s.screen.join(d)
	}
	s.mu.Unlock()
	defer func() {
		s.mu.Lock()
		delete(s.desks, d)
		x := s.screen
		s.mu.Unlock()
		if x != nil {
			x.leave(d)
		}
	}()
	go func() {
		defer cancel()
		for {
			_, msg, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var o order
			if json.Unmarshal(msg, &o) != nil {
				continue
			}
			if x := current(); x != nil {
				switch o.T {
				case "focus", "button", "key", "text":
					if o.T != "button" || o.On {
						s.touched(d)
					}
				}
				x.obey(d, o)
			} else if o.T == "ack" {
				d.ack()
			}
		}
	}()
	ping := time.NewTicker(30 * time.Second)
	defer ping.Stop()
	polish := time.NewTicker(300 * time.Millisecond)
	defer polish.Stop()
	for {
		d.mu.Lock()
		notes := d.notes
		d.notes = nil
		free := d.inflight < 2 && !d.asleep
		d.mu.Unlock()
		for _, n := range notes {
			if ws.Write(ctx, websocket.MessageText, n) != nil {
				return
			}
		}
		if free {
			if x := current(); x != nil {
				if f := d.frame(x.manager); f != nil {
					d.mu.Lock()
					d.inflight++
					d.mu.Unlock()
					if ws.Write(ctx, websocket.MessageBinary, f) != nil {
						return
					}
					continue
				}
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-d.wake:
		case <-polish.C:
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

func (d *Desk) ack() {
	d.mu.Lock()
	d.inflight = max(d.inflight-1, 0)
	d.mu.Unlock()
	d.poke()
}

// obey does what a desktop asks for.
func (m *manager) obey(d *Desk, o order) {
	switch o.T {
	case "ack":
		d.ack()
		return
	case "screen":
		m.resize(o.W, o.H)
		return
	case "sleep":
		d.mu.Lock()
		d.asleep = o.On
		d.mu.Unlock()
		d.poke()
		return
	case "hide":
		d.mu.Lock()
		if o.On {
			d.hidden[o.ID] = true
		} else {
			delete(d.hidden, o.ID)
		}
		d.mu.Unlock()
		d.poke()
		return
	case "up":
		m.keys.release(m)
		return
	case "blur":
		m.keys.release(m)
		m.dismiss()
		return
	case "clip":
		m.offer(o.Text)
		return
	}
	m.mu.Lock()
	w := m.find(o.ID)
	if w != nil && !w.seenBy(d) {
		w = nil
	}
	m.mu.Unlock()
	if w == nil {
		return
	}
	switch o.T {
	case "place":
		m.mu.Lock()
		changed := w.Max != o.Max
		w.Placed, w.Max = true, o.Max
		if w.max.W > 0 && !o.Max {
			o.W, o.H = min(o.W, w.max.W), min(o.H, max(w.max.H, 1))
		}
		o.W, o.H = max(o.W, w.MinW), max(o.H, w.MinH)
		m.mu.Unlock()
		if changed {
			m.state(w, o.Max, false)
		}
		m.place(w, o.X, o.Y, o.W, o.H)
	case "focus":
		m.focus(w)
	case "close":
		m.shut(w, d)
	case "kill":
		xproto.KillClient(m.x, uint32(w.id))
	case "move":
		m.point(o.ID, o.X, o.Y)
	case "button":
		if o.B >= 1 && o.B <= 9 && m.point(o.ID, o.X, o.Y) {
			m.button(o.B, o.On)
		}
	case "wheel":
		if o.B >= 4 && o.B <= 7 && m.point(o.ID, o.X, o.Y) {
			for range min(max(o.W, 1), 20) {
				m.button(o.B, true)
				m.button(o.B, false)
			}
		}
	case "key":
		m.keys.press(m, o.Code, o.Sym, o.On)
	case "text":
		m.keys.write(m, o.Text)
	}
}
