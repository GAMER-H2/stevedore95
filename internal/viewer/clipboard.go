package viewer

import (
	"strings"

	"github.com/jezek/xgb/xfixes"
	"github.com/jezek/xgb/xproto"
)

const maxClip = 4 << 20

// clipboard carries text between programs and the browser. It is only used by
// the goroutine that handles events, except for text.
type clipboard struct {
	text  string // from the browser; guarded by the manager's lock
	parts []byte
	incr  bool
}

// offer puts text from the browser on the clipboard, also for the middle mouse button.
func (m *manager) offer(text string) {
	if len(text) > maxClip {
		return
	}
	m.mu.Lock()
	m.board.text = text
	m.mu.Unlock()
	xproto.SetSelectionOwner(m.x, m.own, m.atom["CLIPBOARD"], xproto.TimeCurrentTime)
	xproto.SetSelectionOwner(m.x, m.own, xproto.AtomPrimary, xproto.TimeCurrentTime)
	xproto.GetInputFocus(m.x).Reply() // the screen has done it all when this is answered
}

// answer gives a program the text that it pastes.
func (c *clipboard) answer(m *manager, e xproto.SelectionRequestEvent) {
	m.mu.Lock()
	text := c.text
	m.mu.Unlock()
	to := e.Property
	if to == 0 {
		to = e.Target
	}
	switch e.Target {
	case m.atom["TARGETS"]:
		b := []byte{}
		for _, a := range []xproto.Atom{m.atom["TARGETS"], m.atom["UTF8_STRING"], xproto.AtomString} {
			b = append(b, byte(a), byte(a>>8), byte(a>>16), byte(a>>24))
		}
		xproto.ChangeProperty(m.x, xproto.PropModeReplace, e.Requestor, to, xproto.AtomAtom, 32, uint32(len(b)/4), b)
	case m.atom["UTF8_STRING"], xproto.AtomString:
		if e.Target == xproto.AtomString {
			b := []byte{}
			for _, r := range text {
				if r > 255 {
					r = '?'
				}
				b = append(b, byte(r))
			}
			text = string(b)
		}
		// One request can't carry more; the rest is added to the same property.
		for mode := byte(xproto.PropModeReplace); ; mode = xproto.PropModeAppend {
			n := min(len(text), 200<<10)
			xproto.ChangeProperty(m.x, mode, e.Requestor, to, e.Target, 8, uint32(n), []byte(text[:n]))
			if text = text[n:]; text == "" {
				break
			}
		}
	default:
		to = 0
	}
	done := xproto.SelectionNotifyEvent{Time: e.Time, Requestor: e.Requestor, Selection: e.Selection, Target: e.Target, Property: to}
	xproto.SendEvent(m.x, false, e.Requestor, xproto.EventMaskNoEvent, string(done.Bytes()))
}

// taken happens when something is copied in a program.
func (c *clipboard) taken(m *manager, e xfixes.SelectionNotifyEvent) {
	if e.Owner == 0 || e.Owner == m.own {
		return
	}
	xproto.ConvertSelection(m.x, m.own, m.atom["CLIPBOARD"], m.atom["UTF8_STRING"], m.atom["STEVEDORE95"], e.Timestamp)
}

func (c *clipboard) receive(m *manager, e xproto.SelectionNotifyEvent) {
	if e.Property == 0 {
		return
	}
	r, err := xproto.GetProperty(m.x, true, m.own, e.Property, xproto.GetPropertyTypeAny, 0, maxClip/4).Reply()
	if err != nil {
		return
	}
	c.parts, c.incr = nil, r.Type == m.atom["INCR"] // it comes in pieces
	if !c.incr {
		m.copied(r.Value)
	}
}

func (c *clipboard) more(m *manager, e xproto.PropertyNotifyEvent) {
	if !c.incr || e.State != xproto.PropertyNewValue || e.Atom != m.atom["STEVEDORE95"] {
		return
	}
	r, err := xproto.GetProperty(m.x, true, m.own, e.Atom, xproto.GetPropertyTypeAny, 0, maxClip/4).Reply()
	if err != nil {
		return
	}
	if len(r.Value) > 0 {
		if len(c.parts) < maxClip {
			c.parts = append(c.parts, r.Value...)
		}
		return
	}
	c.incr = false
	m.copied(c.parts)
	c.parts = nil
}

func (m *manager) copied(b []byte) {
	text := strings.ToValidUTF8(strings.TrimRight(string(b), "\x00"), "?")
	if text == "" {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	n := note{T: "clip", Text: text}
	for d := range m.desks {
		if w := m.windows[m.focused]; w == nil || w.user == "" || w.user == d.user {
			d.say(n)
		}
	}
}
