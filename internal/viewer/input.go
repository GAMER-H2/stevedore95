package viewer

import (
	"slices"
	"sync"
	"time"

	"github.com/jezek/xgb/xproto"
	"github.com/jezek/xgb/xtest"
)

const (
	keyPress, keyRelease       = 2, 3
	buttonPress, buttonRelease = 4, 5
	motion                     = 6

	symTab, symReturn, symEscape = 0xff09, 0xff0d, 0xff1b
	symShift                     = 0xffe1
)

func (m *manager) fake(kind, detail byte, x, y int) {
	xtest.FakeInput(m.x, kind, detail, 0, m.root, int16(x), int16(y), 0)
}

// point moves the mouse to a place in a window.
func (m *manager) point(id uint32, x, y int) bool {
	m.mu.Lock()
	w := m.find(id)
	if w == nil {
		m.mu.Unlock()
		return false
	}
	x, y = x+w.X, y+w.Y
	if w.popup && w.Popup != 0 {
		w = m.find(w.Popup)
	}
	m.mu.Unlock()
	if w != nil {
		m.raise(w)
	}
	m.fake(motion, 0, x, y)
	return true
}

func (m *manager) button(b byte, on bool) {
	kind := byte(buttonPress)
	if !on {
		kind = buttonRelease
	}
	m.fake(kind, b, 0, 0)
}

// dismiss closes the menus that are open, for a click somewhere else on the desktop.
func (m *manager) dismiss() {
	m.mu.Lock()
	n := 0
	for _, w := range m.windows {
		if w.popup && w.menu {
			n++
		}
	}
	m.mu.Unlock()
	for range min(n, 5) {
		m.keys.press(m, "", symEscape, true)
		m.keys.press(m, "", symEscape, false)
	}
}

// keyboard turns the characters of the browser into keys. The browser's
// keyboard can have any layout, so a character without a key gets one.
type keyboard struct {
	mu    sync.Mutex
	first byte
	per   int
	syms  []xproto.Keysym // per for each key
	spare []byte          // keys without a character
	given map[uint32]byte // which of them have one now
	order []uint32        // oldest first
	held  map[string]byte
	shift map[string]byte
}

func (k *keyboard) start(m *manager) error {
	k.first = byte(xproto.Setup(m.x).MinKeycode)
	k.given, k.held, k.shift = map[uint32]byte{}, map[string]byte{}, map[string]byte{}
	// The browser repeats keys itself. Here a slow connection would repeat them.
	xproto.ChangeKeyboardControl(m.x, xproto.KbAutoRepeatMode, []uint32{xproto.AutoRepeatModeOff})
	if err := k.load(m); err != nil {
		return err
	}
	for i := 0; i < len(k.syms)/k.per && len(k.spare) < 24; i++ {
		if !slices.ContainsFunc(k.syms[i*k.per:(i+1)*k.per], func(s xproto.Keysym) bool { return s != 0 }) {
			k.spare = append(k.spare, k.first+byte(i))
		}
	}
	return nil
}

func (k *keyboard) load(m *manager) error {
	last := byte(xproto.Setup(m.x).MaxKeycode)
	r, err := xproto.GetKeyboardMapping(m.x, xproto.Keycode(k.first), last-k.first+1).Reply()
	if err != nil {
		return err
	}
	k.per, k.syms = max(int(r.KeysymsPerKeycode), 1), r.Keysyms
	return nil
}

// reload follows a change of the layout, such as by setxkbmap.
func (k *keyboard) reload(m *manager) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if k.load(m) != nil {
		return
	}
	for sym, code := range k.given {
		if i := int(code-k.first) * k.per; i >= len(k.syms) || uint32(k.syms[i]) != sym {
			delete(k.given, sym)
			k.order = slices.DeleteFunc(k.order, func(s uint32) bool { return s == sym })
		}
	}
}

func printable(sym uint32) bool { return sym < 0xfd00 || sym >= 0x1000000 }

// find returns the key for a character, and whether it needs Shift; both means that it doesn't matter.
func (k *keyboard) find(m *manager, sym uint32) (code byte, shift, both bool) {
	if c, ok := k.given[sym]; ok {
		return c, false, true
	}
	for level := range min(2, k.per) {
		for i := level; i < len(k.syms); i += k.per {
			if uint32(k.syms[i]) == sym && !slices.Contains(k.spare, k.first+byte(i/k.per)) {
				return k.first + byte(i/k.per), level == 1, !printable(sym)
			}
		}
	}
	if len(k.spare) == 0 {
		return 0, false, true
	}
	if len(k.given) < len(k.spare) {
		for _, c := range k.spare {
			free := true
			for _, g := range k.given {
				free = free && g != c
			}
			if free {
				code = c
				break
			}
		}
	} else {
		code = k.given[k.order[0]]
		delete(k.given, k.order[0])
		k.order = k.order[1:]
	}
	k.given[sym] = code
	k.order = append(k.order, sym)
	row := make([]xproto.Keysym, k.per)
	for i := range row {
		row[i] = xproto.Keysym(sym)
	}
	copy(k.syms[int(code-k.first)*k.per:], row)
	xproto.ChangeKeyboardMappingChecked(m.x, 1, xproto.Keycode(code), byte(k.per), row).Check()
	time.Sleep(20 * time.Millisecond) // programs have to hear about it before the key comes
	return code, false, true
}

// press handles a key by the name that the browser has for it.
func (k *keyboard) press(m *manager, name string, sym uint32, on bool) {
	k.mu.Lock()
	defer k.mu.Unlock()
	if !on {
		k.up(m, name)
		return
	}
	code, shift, both := k.find(m, sym)
	if code == 0 {
		return
	}
	k.up(m, name) // repeated
	if sym == symShift || sym == symShift+1 {
		k.shift[name] = code
		m.fake(keyPress, code, 0, 0)
		return
	}
	k.held[name] = code
	switch {
	case both || shift == (len(k.shift) > 0):
		m.fake(keyPress, code, 0, 0)
	case shift:
		extra, _, _ := k.find(m, symShift)
		m.fake(keyPress, extra, 0, 0)
		m.fake(keyPress, code, 0, 0)
		m.fake(keyRelease, extra, 0, 0)
	default:
		for _, c := range k.shift {
			m.fake(keyRelease, c, 0, 0)
		}
		m.fake(keyPress, code, 0, 0)
		for _, c := range k.shift {
			m.fake(keyPress, c, 0, 0)
		}
	}
}

func (k *keyboard) up(m *manager, name string) {
	for _, list := range []map[string]byte{k.held, k.shift} {
		if c, ok := list[name]; ok {
			m.fake(keyRelease, c, 0, 0)
			delete(list, name)
		}
	}
}

// release lets go of everything, as nobody would when the browser is left.
func (k *keyboard) release(m *manager) {
	k.mu.Lock()
	defer k.mu.Unlock()
	for _, list := range []map[string]byte{k.held, k.shift} {
		for name := range list {
			k.up(m, name)
		}
	}
}

func symbol(r rune) uint32 {
	switch {
	case r == '\n' || r == '\r':
		return symReturn
	case r == '\t':
		return symTab
	case r < 32 || r >= 127 && r < 160:
		return 0
	case r < 256:
		return uint32(r)
	}
	return 0x1000000 | uint32(r)
}

// write types a text, such as what an input method made.
func (k *keyboard) write(m *manager, text string) {
	for _, r := range text {
		if sym := symbol(r); sym != 0 {
			k.press(m, "text", sym, true)
			k.press(m, "text", sym, false)
		}
	}
}
