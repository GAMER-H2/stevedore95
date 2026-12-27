package viewer

import (
	"bytes"
	"cmp"
	"encoding/base64"
	"encoding/binary"
	"errors"
	"image"
	"image/png"
	"io"
	"net"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/jezek/xgb"
	"github.com/jezek/xgb/composite"
	"github.com/jezek/xgb/damage"
	"github.com/jezek/xgb/randr"
	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

// manager is the window manager. Windows get no frames here: each becomes a
// window of the desktop. Their place on the screen is kept the same as on the
// desktop, so that menus open to the side where there is room.
type manager struct {
	s    *Service
	x    *xgb.Conn
	root xproto.Window
	own  xproto.Window // for the clipboard and the hints
	atom map[string]xproto.Atom
	done chan struct{}
	over chan struct{} // nothing of this connection runs any more
	once sync.Once

	mu      sync.Mutex
	windows map[xproto.Window]*window
	desks   map[*Desk]bool
	top     xproto.Window // the one that gets the mouse
	focused xproto.Window
	w, h    int
	pointer note // the last shape of the mouse pointer
	changed chan struct{}

	keys  keyboard
	board clipboard
}

type size struct{ W, H int }

// look is what a desktop knows about a window.
type look struct {
	Title string `json:"title"`
	Icon  string `json:"icon,omitempty"`
	Name  string `json:"name"` // of the program
	X     int    `json:"x"`
	Y     int    `json:"y"`
	W     int    `json:"w"`
	H     int    `json:"h"`
	// Placed is set once a desktop has chosen X and Y.
	Placed bool `json:"placed"`
	Fixed  bool `json:"fixed"`
	MinW   int  `json:"minw,omitempty"`
	MinH   int  `json:"minh,omitempty"`
	// Popup is the window a menu or tip belongs to.
	Popup uint32 `json:"popup,omitempty"`
	Max   bool   `json:"max"`
}

type window struct {
	id   xproto.Window
	p    *program
	user string
	look
	popup   bool // places itself, such as a menu
	menu    bool // goes away with Escape
	border  int
	input   bool
	takes   bool // WM_TAKE_FOCUS
	deletes bool // WM_DELETE_WINDOW
	pings   bool
	max     size
	leader  xproto.Window // transient for
	pixmap  xproto.Pixmap
	damage  damage.Damage
	asked   time.Time // to close

	pix     []byte // the picture so far, four bytes for each pixel
	pw, ph  int
	pending image.Rectangle // what the program has drawn since
}

func manage(s *Service, c net.Conn, cookie string) (m *manager, err error) {
	x, err := xgb.NewConnNetWithCookieHex(c, cookie)
	if err != nil {
		return nil, err
	}
	defer func() {
		if err != nil {
			x.Close()
		}
	}()
	screen := xproto.Setup(x).DefaultScreen(x)
	m = &manager{s: s, x: x, root: screen.Root, atom: map[string]xproto.Atom{}, done: make(chan struct{}), over: make(chan struct{}), windows: map[xproto.Window]*window{},
		desks: map[*Desk]bool{}, changed: make(chan struct{}, 1), w: int(screen.WidthInPixels), h: int(screen.HeightInPixels)}
	if err := errors.Join(composite.Init(x), damage.Init(x), xfixes.Init(x), xtest.Init(x), randr.Init(x)); err != nil {
		return nil, err
	}
	if _, err := composite.QueryVersion(x, 0, 4).Reply(); err != nil {
		return nil, err
	}
	if _, err := damage.QueryVersion(x, 1, 1).Reply(); err != nil {
		return nil, err
	}
	if _, err := xfixes.QueryVersion(x, 5, 0).Reply(); err != nil {
		return nil, err
	}
	for _, n := range atoms {
		r, err := xproto.InternAtom(x, false, uint16(len(n)), n).Reply()
		if err != nil {
			return nil, err
		}
		m.atom[n] = r.Atom
	}
	const mask = xproto.EventMaskSubstructureRedirect | xproto.EventMaskSubstructureNotify | xproto.EventMaskPropertyChange
	if err := xproto.ChangeWindowAttributesChecked(x, m.root, xproto.CwEventMask, []uint32{mask}).Check(); err != nil {
		return nil, err
	}
	if err := composite.RedirectSubwindowsChecked(x, m.root, composite.RedirectManual).Check(); err != nil {
		return nil, err
	}
	if m.own, err = xproto.NewWindowId(x); err != nil {
		return nil, err
	}
	xproto.CreateWindow(x, 0, m.own, m.root, -10, -10, 1, 1, 0, xproto.WindowClassInputOnly, 0, xproto.CwOverrideRedirect|xproto.CwEventMask, []uint32{1, xproto.EventMaskPropertyChange})
	m.hints()
	m.arrow()
	if err := m.keys.start(m); err != nil {
		return nil, err
	}
	xfixes.SelectSelectionInput(x, m.own, m.atom["CLIPBOARD"], xfixes.SelectionEventMaskSetSelectionOwner)
	xfixes.SelectCursorInput(x, m.root, xfixes.CursorNotifyMaskDisplayCursor)
	m.resize(1280, 800)
	go m.events()
	go m.watch()
	return m, nil
}

func init() { xgb.Logger.SetOutput(io.Discard) } // it reports every end of a connection

var atoms = []string{
	"UTF8_STRING", "TARGETS", "CLIPBOARD", "INCR", "STEVEDORE95", "WM_NAME", "WM_PROTOCOLS", "WM_DELETE_WINDOW", "WM_TAKE_FOCUS", "WM_STATE", "WM_CHANGE_STATE", "WM_HINTS", "WM_NORMAL_HINTS", "WM_TRANSIENT_FOR", "WM_CLASS",
	"_NET_SUPPORTED", "_NET_SUPPORTING_WM_CHECK", "_NET_WM_NAME", "_NET_WM_ICON", "_NET_WM_PID", "_NET_WM_PING", "_NET_WM_STATE", "_NET_WM_STATE_MAXIMIZED_VERT", "_NET_WM_STATE_MAXIMIZED_HORZ", "_NET_WM_STATE_FULLSCREEN", "_NET_WM_STATE_FOCUSED",
	"_NET_ACTIVE_WINDOW", "_NET_CLIENT_LIST", "_NET_CLIENT_LIST_STACKING", "_NET_CLOSE_WINDOW", "_NET_WORKAREA", "_NET_CURRENT_DESKTOP", "_NET_NUMBER_OF_DESKTOPS", "_NET_DESKTOP_GEOMETRY", "_NET_DESKTOP_VIEWPORT", "_NET_FRAME_EXTENTS", "_NET_REQUEST_FRAME_EXTENTS",
	"_NET_WM_WINDOW_TYPE", "_NET_WM_WINDOW_TYPE_NORMAL", "_NET_WM_WINDOW_TYPE_DIALOG", "_NET_WM_WINDOW_TYPE_MENU", "_NET_WM_WINDOW_TYPE_POPUP_MENU", "_NET_WM_WINDOW_TYPE_DROPDOWN_MENU", "_NET_WM_WINDOW_TYPE_COMBO",
}

func (m *manager) end() {
	m.once.Do(func() {
		close(m.done)
		m.x.Close()
		m.mu.Lock()
		defer m.mu.Unlock()
		for id := range m.windows {
			m.tell(m.windows[id], note{T: "gone", ID: uint32(id)})
		}
		m.windows = map[xproto.Window]*window{}
	})
}

// --- properties

func (m *manager) set(w xproto.Window, name string, kind xproto.Atom, values ...uint32) {
	b := make([]byte, 0, 4*len(values))
	for _, v := range values {
		b = binary.LittleEndian.AppendUint32(b, v)
	}
	xproto.ChangeProperty(m.x, xproto.PropModeReplace, w, m.atom[name], kind, 32, uint32(len(values)), b)
}

func (m *manager) setText(w xproto.Window, name, text string) {
	xproto.ChangeProperty(m.x, xproto.PropModeReplace, w, m.atom[name], m.atom["UTF8_STRING"], 8, uint32(len(text)), []byte(text))
}

func (m *manager) get(w xproto.Window, name string, limit uint32) *xproto.GetPropertyReply {
	r, err := xproto.GetProperty(m.x, false, w, m.atom[name], xproto.GetPropertyTypeAny, 0, limit).Reply()
	if err != nil || r == nil {
		return &xproto.GetPropertyReply{}
	}
	return r
}

func (m *manager) numbers(w xproto.Window, name string, limit uint32) []uint32 {
	r := m.get(w, name, limit)
	if r.Format != 32 {
		return nil
	}
	out := make([]uint32, len(r.Value)/4)
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(r.Value[4*i:])
	}
	return out
}

func (m *manager) text(w xproto.Window, name string) string {
	r := m.get(w, name, 512)
	s := string(r.Value)
	if r.Type == xproto.AtomString { // Latin-1
		u := make([]rune, len(r.Value))
		for i, b := range r.Value {
			u[i] = rune(b)
		}
		s = string(u)
	}
	return strings.TrimRight(strings.ToValidUTF8(s, "?"), "\x00")
}

func (m *manager) hints() {
	list := []uint32{}
	for _, n := range atoms {
		if strings.HasPrefix(n, "_NET_") && n != "_NET_SUPPORTED" {
			list = append(list, uint32(m.atom[n]))
		}
	}
	m.set(m.root, "_NET_SUPPORTED", xproto.AtomAtom, list...)
	m.set(m.root, "_NET_SUPPORTING_WM_CHECK", xproto.AtomWindow, uint32(m.own))
	m.set(m.own, "_NET_SUPPORTING_WM_CHECK", xproto.AtomWindow, uint32(m.own))
	m.setText(m.own, "_NET_WM_NAME", "Stevedore95")
	m.set(m.root, "_NET_NUMBER_OF_DESKTOPS", xproto.AtomCardinal, 1)
	m.set(m.root, "_NET_CURRENT_DESKTOP", xproto.AtomCardinal, 0)
	m.set(m.root, "_NET_DESKTOP_VIEWPORT", xproto.AtomCardinal, 0, 0)
	m.list()
}

// arrow replaces the cross that a screen without a desktop has.
func (m *manager) arrow() {
	font, err := xproto.NewFontId(m.x)
	if err != nil {
		return
	}
	cursor, err := xproto.NewCursorId(m.x)
	if err != nil {
		return
	}
	const name, arrow = "cursor", 68
	xproto.OpenFont(m.x, font, uint16(len(name)), name)
	xproto.CreateGlyphCursor(m.x, cursor, font, font, arrow, arrow+1, 0, 0, 0, 0xffff, 0xffff, 0xffff)
	xproto.ChangeWindowAttributes(m.x, m.root, xproto.CwCursor, []uint32{uint32(cursor)})
	xproto.CloseFont(m.x, font)
}

// resize makes the screen as large as the desktop.
func (m *manager) resize(w, h int) {
	w, h = min(max(w, 320), maxWidth), min(max(h, 200), maxHeight)
	m.mu.Lock()
	same := w == m.w && h == m.h
	m.w, m.h = w, h
	m.mu.Unlock()
	if !same {
		m.mode(w, h)
	}
	m.set(m.root, "_NET_DESKTOP_GEOMETRY", xproto.AtomCardinal, uint32(w), uint32(h))
	m.set(m.root, "_NET_WORKAREA", xproto.AtomCardinal, 0, 0, uint32(w), uint32(h))
}

// mode changes the size of the monitor. Without it, menus may open outside the desktop.
func (m *manager) mode(w, h int) {
	if v, err := randr.QueryVersion(m.x, 1, 5).Reply(); err != nil || v.MajorVersion < 1 {
		return
	}
	r, err := randr.GetScreenResourcesCurrent(m.x, m.root).Reply()
	if err != nil || len(r.Crtcs) == 0 || len(r.Outputs) == 0 {
		return
	}
	name := "s95-" + time.Now().Format("150405.000")
	made, err := randr.CreateMode(m.x, m.root, randr.ModeInfo{Width: uint16(w), Height: uint16(h), DotClock: uint32(w * h * 60), HsyncStart: uint16(w), HsyncEnd: uint16(w), Htotal: uint16(w), VsyncStart: uint16(h), VsyncEnd: uint16(h), Vtotal: uint16(h), NameLen: uint16(len(name))}, name).Reply()
	if err != nil {
		return
	}
	mm := func(n int) uint32 { return uint32(n * 254 / 960) }
	if randr.AddOutputModeChecked(m.x, r.Outputs[0], made.Mode).Check() != nil {
		return
	}
	// The monitor may not be larger than the screen at any moment.
	randr.SetCrtcConfig(m.x, r.Crtcs[0], xproto.TimeCurrentTime, r.ConfigTimestamp, 0, 0, 0, randr.RotationRotate0, nil).Reply()
	randr.SetScreenSizeChecked(m.x, m.root, uint16(w), uint16(h), mm(w), mm(h)).Check()
	randr.SetCrtcConfig(m.x, r.Crtcs[0], xproto.TimeCurrentTime, r.ConfigTimestamp, 0, 0, made.Mode, randr.RotationRotate0, r.Outputs[:1]).Reply()
	for _, old := range r.Modes {
		if n := string(r.Names); strings.Contains(n, "s95-") && old.NameLen == uint16(len(name)) {
			randr.DeleteOutputMode(m.x, r.Outputs[0], randr.Mode(old.Id))
			randr.DestroyMode(m.x, randr.Mode(old.Id))
		}
	}
}

// --- windows

func (m *manager) events() {
	defer close(m.over)
	for {
		e, err := m.x.WaitForEvent()
		if e == nil && err == nil {
			m.end()
			return
		}
		switch e := e.(type) {
		case xproto.MapRequestEvent:
			m.show(e.Window, false)
		case xproto.MapNotifyEvent:
			if e.OverrideRedirect && e.Window != m.own {
				m.show(e.Window, true)
			}
		case xproto.UnmapNotifyEvent:
			m.drop(e.Window, true)
		case xproto.DestroyNotifyEvent:
			m.drop(e.Window, false)
		case xproto.ReparentNotifyEvent:
			if e.Parent != m.root {
				m.drop(e.Window, true)
			}
		case xproto.ConfigureRequestEvent:
			m.asks(e)
		case xproto.ConfigureNotifyEvent:
			m.moved(e)
		case xproto.PropertyNotifyEvent:
			if e.Window == m.own {
				m.board.more(m, e)
			} else {
				m.property(e)
			}
		case xproto.ClientMessageEvent:
			m.message(e)
		case xproto.MappingNotifyEvent:
			if e.Request == xproto.MappingKeyboard {
				m.keys.reload(m)
			}
		case xproto.SelectionRequestEvent:
			m.board.answer(m, e)
		case xproto.SelectionNotifyEvent:
			m.board.receive(m, e)
		case xfixes.SelectionNotifyEvent:
			m.board.taken(m, e)
		case xfixes.CursorNotifyEvent:
			m.cursor()
		case damage.NotifyEvent:
			m.drawn(e)
		}
	}
}

func (m *manager) find(id uint32) *window { return m.windows[xproto.Window(id)] }

// show takes a window in that a program opens.
func (m *manager) show(id xproto.Window, popup bool) {
	m.mu.Lock()
	known := m.windows[id]
	m.mu.Unlock()
	if known != nil {
		xproto.MapWindow(m.x, id)
		return
	}
	at, err := xproto.GetWindowAttributes(m.x, id).Reply()
	if err != nil || at.Class == xproto.WindowClassInputOnly {
		if err == nil && !popup {
			xproto.MapWindow(m.x, id)
		}
		return
	}
	g, err := xproto.GetGeometry(m.x, xproto.Drawable(id)).Reply()
	if err != nil {
		return
	}
	w := &window{id: id, popup: popup, border: int(g.BorderWidth), input: true, p: m.s.owner(uint32(id))}
	w.look = look{X: int(g.X), Y: int(g.Y), W: int(g.Width), H: int(g.Height)}
	if w.p != nil {
		w.user, w.Name = w.p.user, w.p.name
	}
	xproto.ChangeWindowAttributes(m.x, id, xproto.CwEventMask, []uint32{xproto.EventMaskPropertyChange})
	m.kind(w)
	m.leads(w)
	m.wmHints(w)
	m.protocols(w)
	m.sizes(w)
	m.name(w)
	m.icon(w)
	if popup {
		w.W, w.H = w.W+2*w.border, w.H+2*w.border
	} else {
		if w.border != 0 {
			xproto.ConfigureWindow(m.x, id, xproto.ConfigWindowBorderWidth, []uint32{0})
			w.border = 0
		}
		w.Max = m.maximised(id)
		m.set(id, "_NET_FRAME_EXTENTS", xproto.AtomCardinal, 0, 0, 0, 0)
		m.set(id, "WM_STATE", m.atom["WM_STATE"], 1, 0)
		xproto.MapWindow(m.x, id)
	}
	if w.damage, err = damage.NewDamageId(m.x); err != nil {
		return
	}
	damage.Create(m.x, w.damage, xproto.Drawable(id), damage.ReportLevelBoundingBox)
	m.mu.Lock()
	if popup {
		w.Popup = m.host(w)
	}
	m.windows[id] = w
	m.picture(w)
	m.tell(w, note{T: "win", ID: uint32(id), look: &w.look})
	m.mu.Unlock()
	if !popup {
		m.list()
	}
	m.poke()
}

// host finds the window that a menu belongs to. The caller has the lock.
func (m *manager) host(w *window) uint32 {
	for id, n := w.leader, 0; id != 0 && n < 10; n++ {
		l := m.windows[id]
		if l == nil {
			break
		}
		if !l.popup || l.Popup == 0 {
			return uint32(id)
		}
		id = xproto.Window(l.Popup)
	}
	same := func(o *window) bool { return o != nil && !o.popup && o.p == w.p }
	if o := m.windows[m.focused]; same(o) {
		return uint32(o.id)
	}
	if o := m.windows[m.top]; same(o) {
		return uint32(o.id)
	}
	for _, o := range m.windows {
		if same(o) {
			return uint32(o.id)
		}
	}
	return 0 // a window of its own, such as a splash screen
}

// picture gets hold of what a window draws on, which is new after each change of its size. The caller has the lock.
func (m *manager) picture(w *window) {
	if w.pixmap != 0 {
		xproto.FreePixmap(m.x, w.pixmap)
		w.pixmap = 0
	}
	id, err := xproto.NewPixmapId(m.x)
	if err != nil {
		return
	}
	composite.NameWindowPixmap(m.x, w.id, id)
	w.pixmap = id
	w.pending = image.Rect(0, 0, w.W, w.H)
}

func (m *manager) drop(id xproto.Window, exists bool) {
	m.mu.Lock()
	w := m.windows[id]
	if w == nil {
		m.mu.Unlock()
		return
	}
	delete(m.windows, id)
	if m.focused == id {
		m.focused = 0
	}
	if m.top == id {
		m.top = 0
	}
	if w.pixmap != 0 {
		xproto.FreePixmap(m.x, w.pixmap)
	}
	m.tell(w, note{T: "gone", ID: uint32(id)})
	for d := range m.desks {
		d.forget(uint32(id))
	}
	m.mu.Unlock()
	if exists {
		damage.Destroy(m.x, w.damage)
		if !w.popup {
			m.set(id, "WM_STATE", m.atom["WM_STATE"], 0, 0)
		}
	}
	if !w.popup {
		m.list()
	}
}

func (m *manager) asks(e xproto.ConfigureRequestEvent) {
	m.mu.Lock()
	w := m.windows[e.Window]
	if w == nil {
		m.mu.Unlock()
		values := []uint32{}
		for _, v := range []struct {
			bit   uint16
			value uint32
		}{{xproto.ConfigWindowX, uint32(int32(e.X))}, {xproto.ConfigWindowY, uint32(int32(e.Y))}, {xproto.ConfigWindowWidth, uint32(e.Width)}, {xproto.ConfigWindowHeight, uint32(e.Height)},
			{xproto.ConfigWindowBorderWidth, uint32(e.BorderWidth)}, {xproto.ConfigWindowSibling, uint32(e.Sibling)}, {xproto.ConfigWindowStackMode, uint32(e.StackMode)}} {
			if e.ValueMask&v.bit != 0 {
				values = append(values, v.value)
			}
		}
		xproto.ConfigureWindow(m.x, e.Window, e.ValueMask, values)
		return
	}
	width, height := w.W, w.H
	if e.ValueMask&xproto.ConfigWindowWidth != 0 && !w.Max {
		width = int(e.Width)
	}
	if e.ValueMask&xproto.ConfigWindowHeight != 0 && !w.Max {
		height = int(e.Height)
	}
	x, y := w.X, w.Y
	m.mu.Unlock()
	m.place(w, x, y, width, height)
}

// place moves a window, and tells the program also when nothing changed, as it waits for that.
func (m *manager) place(w *window, x, y, width, height int) {
	width, height = min(max(width, 1), maxWidth), min(max(height, 1), maxHeight)
	xproto.ConfigureWindow(m.x, w.id, xproto.ConfigWindowX|xproto.ConfigWindowY|xproto.ConfigWindowWidth|xproto.ConfigWindowHeight, []uint32{uint32(int32(x)), uint32(int32(y)), uint32(width), uint32(height)})
	e := xproto.ConfigureNotifyEvent{Event: w.id, Window: w.id, X: int16(x), Y: int16(y), Width: uint16(width), Height: uint16(height)}
	xproto.SendEvent(m.x, false, w.id, xproto.EventMaskStructureNotify, string(e.Bytes()))
}

func (m *manager) moved(e xproto.ConfigureNotifyEvent) {
	m.mu.Lock()
	defer m.mu.Unlock()
	w := m.windows[e.Window]
	if w == nil {
		return
	}
	now := look{X: int(e.X), Y: int(e.Y), W: int(e.Width) + 2*int(e.BorderWidth), H: int(e.Height) + 2*int(e.BorderWidth)}
	resized := now.W != w.W || now.H != w.H
	if !resized && now.X == w.X && now.Y == w.Y {
		return
	}
	w.border = int(e.BorderWidth)
	w.X, w.Y, w.W, w.H = now.X, now.Y, now.W, now.H
	if resized {
		m.picture(w)
		m.poke()
	}
	m.tell(w, note{T: "win", ID: uint32(w.id), look: &w.look})
}

func (m *manager) property(e xproto.PropertyNotifyEvent) {
	m.mu.Lock()
	w := m.windows[e.Window]
	if w == nil {
		m.mu.Unlock()
		return
	}
	next := *w
	m.mu.Unlock()
	switch e.Atom {
	case m.atom["_NET_WM_NAME"], m.atom["WM_NAME"]:
		m.name(&next)
	case m.atom["_NET_WM_ICON"]:
		m.icon(&next)
	case m.atom["WM_NORMAL_HINTS"]:
		m.sizes(&next)
	case m.atom["WM_PROTOCOLS"]:
		m.protocols(&next)
	case m.atom["WM_HINTS"]:
		m.wmHints(&next)
	case m.atom["WM_TRANSIENT_FOR"]:
		m.leads(&next)
	default:
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	was := w.look
	w.Title, w.Icon, w.Fixed, w.MinW, w.MinH, w.max = next.Title, next.Icon, next.Fixed, next.MinW, next.MinH, next.max
	w.deletes, w.takes, w.pings, w.input, w.leader = next.deletes, next.takes, next.pings, next.input, next.leader
	if w.look != was {
		m.tell(w, note{T: "win", ID: uint32(w.id), look: &w.look})
	}
}

func (m *manager) kind(w *window) {
	for _, a := range m.numbers(w.id, "_NET_WM_WINDOW_TYPE", 16) {
		for _, n := range []string{"MENU", "POPUP_MENU", "DROPDOWN_MENU", "COMBO"} {
			w.menu = w.menu || xproto.Atom(a) == m.atom["_NET_WM_WINDOW_TYPE_"+n]
		}
	}
}

func (m *manager) leads(w *window) {
	w.leader = 0
	if v := m.numbers(w.id, "WM_TRANSIENT_FOR", 1); len(v) > 0 && xproto.Window(v[0]) != w.id {
		w.leader = xproto.Window(v[0])
	}
}

func (m *manager) wmHints(w *window) {
	if v := m.numbers(w.id, "WM_HINTS", 9); len(v) > 1 && v[0]&1 != 0 {
		w.input = v[1] != 0
	}
}

func (m *manager) protocols(w *window) {
	w.deletes, w.takes, w.pings = false, false, false
	for _, a := range m.numbers(w.id, "WM_PROTOCOLS", 32) {
		switch xproto.Atom(a) {
		case m.atom["WM_DELETE_WINDOW"]:
			w.deletes = true
		case m.atom["WM_TAKE_FOCUS"]:
			w.takes = true
		case m.atom["_NET_WM_PING"]:
			w.pings = true
		}
	}
}

func (m *manager) sizes(w *window) {
	v := m.numbers(w.id, "WM_NORMAL_HINTS", 18)
	w.Fixed, w.MinW, w.MinH, w.max = false, 0, 0, size{}
	if len(v) < 9 {
		return
	}
	if v[0]&(1<<4) != 0 {
		w.MinW, w.MinH = min(int(v[5]), maxWidth), min(int(v[6]), maxHeight)
	}
	if v[0]&(1<<5) != 0 {
		w.max = size{int(v[7]), int(v[8])}
		w.Fixed = w.MinW > 0 && w.max.W <= w.MinW && w.max.H <= w.MinH
	}
}

func (m *manager) name(w *window) {
	w.Title = cmp.Or(m.text(w.id, "_NET_WM_NAME"), m.text(w.id, "WM_NAME"))
	if r := []rune(w.Title); len(r) > 300 {
		w.Title = string(r[:300])
	}
}

// icon picks the picture nearest to 32 pixels.
func (m *manager) icon(w *window) {
	v := m.numbers(w.id, "_NET_WM_ICON", 1<<18)
	var best []uint32
	bw, bh := 0, 0
	for len(v) > 2 {
		iw, ih := int(v[0]), int(v[1])
		if iw <= 0 || ih <= 0 || iw > 1024 || ih > 1024 || len(v) < 2+iw*ih {
			break
		}
		far := func(n int) int {
			if n < 32 {
				return 1000 - n
			}
			return n - 32
		}
		if best == nil || far(iw) < far(bw) {
			best, bw, bh = v[2:2+iw*ih], iw, ih
		}
		v = v[2+iw*ih:]
	}
	if best == nil || bw > 256 {
		return
	}
	img := image.NewNRGBA(image.Rect(0, 0, bw, bh))
	for i, c := range best {
		copy(img.Pix[4*i:], []byte{byte(c >> 16), byte(c >> 8), byte(c), byte(c >> 24)})
	}
	w.Icon = dataURL(img)
}

func dataURL(img image.Image) string {
	var b bytes.Buffer
	if png.Encode(&b, img) != nil {
		return ""
	}
	return "data:image/png;base64," + base64.StdEncoding.EncodeToString(b.Bytes())
}

func (m *manager) maximised(id xproto.Window) bool {
	v := m.numbers(id, "_NET_WM_STATE", 32)
	has := func(n string) bool { return slices.Contains(v, uint32(m.atom["_NET_WM_STATE_"+n])) }
	return has("FULLSCREEN") || has("MAXIMIZED_VERT") && has("MAXIMIZED_HORZ")
}

func (m *manager) list() {
	m.mu.Lock()
	ids := []uint32{}
	for id, w := range m.windows {
		if !w.popup {
			ids = append(ids, uint32(id))
		}
	}
	m.mu.Unlock()
	slices.Sort(ids)
	m.set(m.root, "_NET_CLIENT_LIST", xproto.AtomWindow, ids...)
	m.set(m.root, "_NET_CLIENT_LIST_STACKING", xproto.AtomWindow, ids...)
}

// message handles what programs ask of a window manager.
func (m *manager) message(e xproto.ClientMessageEvent) {
	m.mu.Lock()
	w := m.windows[e.Window]
	m.mu.Unlock()
	if e.Type == m.atom["WM_PROTOCOLS"] && e.Format == 32 && xproto.Atom(e.Data.Data32[0]) == m.atom["_NET_WM_PING"] {
		m.mu.Lock()
		if w := m.find(e.Data.Data32[2]); w != nil {
			w.asked = time.Time{} // it answered
		}
		m.mu.Unlock()
		return
	}
	if e.Type == m.atom["_NET_REQUEST_FRAME_EXTENTS"] {
		m.set(e.Window, "_NET_FRAME_EXTENTS", xproto.AtomCardinal, 0, 0, 0, 0)
		return
	}
	if w == nil || e.Format != 32 {
		return
	}
	d := e.Data.Data32
	switch e.Type {
	case m.atom["_NET_ACTIVE_WINDOW"]:
		m.mu.Lock()
		m.tell(w, note{T: "raise", ID: uint32(w.id)})
		m.mu.Unlock()
	case m.atom["_NET_CLOSE_WINDOW"]:
		m.shut(w, nil)
	case m.atom["WM_CHANGE_STATE"]:
		if d[0] == 3 {
			m.mu.Lock()
			m.tell(w, note{T: "min", ID: uint32(w.id)})
			m.mu.Unlock()
		}
	case m.atom["_NET_WM_STATE"]:
		big := false
		for _, a := range d[1:3] {
			switch xproto.Atom(a) {
			case m.atom["_NET_WM_STATE_MAXIMIZED_VERT"], m.atom["_NET_WM_STATE_MAXIMIZED_HORZ"], m.atom["_NET_WM_STATE_FULLSCREEN"]:
				big = true
			}
		}
		if !big {
			return
		}
		m.mu.Lock()
		on := d[0] == 1 || d[0] == 2 && !w.Max
		full := xproto.Atom(d[1]) == m.atom["_NET_WM_STATE_FULLSCREEN"]
		w.Max = on
		m.tell(w, note{T: "win", ID: uint32(w.id), look: &w.look})
		m.mu.Unlock()
		m.state(w, on, full)
	}
}

// state says on the window itself how it is shown; programs look at that.
func (m *manager) state(w *window, big, full bool) {
	list := []uint32{}
	if full && big {
		list = append(list, uint32(m.atom["_NET_WM_STATE_FULLSCREEN"]))
	} else if big {
		list = append(list, uint32(m.atom["_NET_WM_STATE_MAXIMIZED_VERT"]), uint32(m.atom["_NET_WM_STATE_MAXIMIZED_HORZ"]))
	}
	m.mu.Lock()
	if m.focused == w.id {
		list = append(list, uint32(m.atom["_NET_WM_STATE_FOCUSED"]))
	}
	m.mu.Unlock()
	m.set(w.id, "_NET_WM_STATE", xproto.AtomAtom, list...)
}

func (m *manager) protocol(w *window, name string, more ...uint32) {
	data := append([]uint32{uint32(m.atom[name]), xproto.TimeCurrentTime}, more...)
	e := xproto.ClientMessageEvent{Format: 32, Window: w.id, Type: m.atom["WM_PROTOCOLS"], Data: xproto.ClientMessageDataUnionData32New(append(data, make([]uint32, 5-len(data))...))}
	xproto.SendEvent(m.x, false, w.id, xproto.EventMaskNoEvent, string(e.Bytes()))
}

// shut asks a window to close. The desktop hears about it when the program doesn't react at all.
func (m *manager) shut(w *window, d *Desk) {
	m.mu.Lock()
	deletes, pings := w.deletes, w.pings
	m.mu.Unlock()
	if !deletes {
		xproto.KillClient(m.x, uint32(w.id))
		return
	}
	m.protocol(w, "WM_DELETE_WINDOW")
	if !pings || d == nil {
		return
	}
	now := time.Now()
	m.mu.Lock()
	w.asked = now
	m.mu.Unlock()
	m.protocol(w, "_NET_WM_PING", uint32(w.id))
	time.AfterFunc(5*time.Second, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		if m.windows[w.id] == w && w.asked == now {
			d.say(note{T: "hung", ID: uint32(w.id)})
		}
	})
}

func (m *manager) focus(w *window) {
	m.mu.Lock()
	was := m.windows[m.focused]
	m.focused = w.id
	big, wasBig, input, takes := w.Max, was != nil && was.Max, w.input, w.takes
	m.mu.Unlock()
	m.raise(w)
	if input {
		xproto.SetInputFocus(m.x, xproto.InputFocusPointerRoot, w.id, xproto.TimeCurrentTime)
	}
	if takes {
		m.protocol(w, "WM_TAKE_FOCUS")
	}
	m.set(m.root, "_NET_ACTIVE_WINDOW", xproto.AtomWindow, uint32(w.id))
	if was != w {
		m.state(w, big, false)
		if was != nil {
			m.state(was, wasBig, false)
		}
	}
}

// raise puts a window on top, below the menus, so that the mouse reaches it.
func (m *manager) raise(w *window) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.top == w.id || w.popup {
		return
	}
	m.top = w.id
	xproto.ConfigureWindow(m.x, w.id, xproto.ConfigWindowStackMode, []uint32{xproto.StackModeAbove})
	for _, o := range m.windows {
		if o.popup {
			xproto.ConfigureWindow(m.x, o.id, xproto.ConfigWindowStackMode|xproto.ConfigWindowSibling, []uint32{uint32(w.id), xproto.StackModeAbove})
		}
	}
}

// cursor sends the shape of the mouse pointer.
func (m *manager) cursor() {
	r, err := xfixes.GetCursorImageAndName(m.x).Reply()
	if err != nil {
		return
	}
	n := note{T: "cursor", Text: r.Name}
	seen := false
	img := image.NewNRGBA(image.Rect(0, 0, int(r.Width), int(r.Height)))
	for i, c := range r.CursorImage[:min(len(r.CursorImage), int(r.Width)*int(r.Height))] {
		a := c >> 24
		if a == 0 {
			continue
		}
		seen = true
		un := func(v uint32) byte { return byte(min((v&255)*255/a, 255)) }
		copy(img.Pix[4*i:], []byte{un(c >> 16), un(c >> 8), un(c), byte(a)})
	}
	if seen && r.Width <= 128 && r.Height <= 128 {
		n.Data, n.X, n.Y = dataURL(img), int(r.Xhot), int(r.Yhot)
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	m.pointer = n
	for d := range m.desks {
		d.say(n)
	}
}

func (m *manager) titles() map[int][]string {
	m.mu.Lock()
	defer m.mu.Unlock()
	out := map[int][]string{}
	for _, w := range m.windows {
		if w.p != nil && !w.popup {
			out[w.p.id] = append(out[w.p.id], cmp.Or(w.Title, w.Name))
		}
	}
	for _, t := range out {
		slices.Sort(t)
	}
	return out
}
