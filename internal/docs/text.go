package docs

import (
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"unicode/utf16"
)

// Editors in browsers count UTF-16 units, and a line break as one of them, so a text is kept in that way here. The
// break is a unit that can't be in a text by itself.
const lineBreak = 0xd800

const maxUnits = 4 << 20

var errBadChange = errors.New("this change doesn't fit the text")

// breakOf is how lines end. Windows files keep their endings; anything mixed is left exactly as it is, as in
// web/src/lib/i18n/languages.ts.
func breakOf(text string) string {
	if n := strings.Count(text, "\r\n"); n > 0 && n == strings.Count(text, "\n") {
		return "\r\n"
	}
	return "\n"
}

func units(text, sep string) []uint16 {
	return joined(strings.Split(text, sep))
}

func joined(lines []string) []uint16 {
	out := []uint16{}
	for i, line := range lines {
		if i > 0 {
			out = append(out, lineBreak)
		}
		out = append(out, utf16.Encode([]rune(line))...)
	}
	return out
}

// lines splits a text at its breaks.
func lines(u []uint16) []string {
	out := []string{}
	for {
		i := slices.Index(u, lineBreak)
		if i < 0 {
			return append(out, string(utf16.Decode(u)))
		}
		out = append(out, string(utf16.Decode(u[:i])))
		u = u[i+1:]
	}
}

func plain(u []uint16, sep string) string { return strings.Join(lines(u), sep) }

// apply makes the changes of an editor. They are a list: a number keeps that many units, and [3,"a","b"] replaces three
// with two lines.
func apply(text []uint16, changes json.RawMessage) ([]uint16, error) {
	var parts []json.RawMessage
	if json.Unmarshal(changes, &parts) != nil {
		return nil, errBadChange
	}
	out, at := make([]uint16, 0, len(text)+64), 0
	take := func(raw []byte) (int, bool) {
		n := 0
		if json.Unmarshal(raw, &n) != nil || n < 0 || n > len(text)-at {
			return 0, false
		}
		return n, true
	}
	for _, p := range parts {
		if len(p) == 0 || p[0] != '[' {
			n, ok := take(p)
			if !ok {
				return nil, errBadChange
			}
			out = append(out, text[at:at+n]...)
			at += n
			continue
		}
		var list []json.RawMessage
		if json.Unmarshal(p, &list) != nil || len(list) == 0 {
			return nil, errBadChange
		}
		n, ok := take(list[0])
		if !ok {
			return nil, errBadChange
		}
		at += n
		for i, raw := range list[1:] {
			var line string
			if json.Unmarshal(raw, &line) != nil {
				return nil, errBadChange
			}
			if i > 0 {
				out = append(out, lineBreak)
			}
			out = append(out, utf16.Encode([]rune(line))...)
		}
	}
	if at != len(text) {
		return nil, errBadChange
	}
	if len(out) > maxUnits {
		return nil, errors.New("this text is too large for Notepad")
	}
	return out, nil
}

// moved is where a place in the text is after changes that fit it.
func moved(pos int, changes json.RawMessage) int {
	var parts []json.RawMessage
	json.Unmarshal(changes, &parts)
	from, to := 0, 0
	for _, p := range parts {
		n := 0
		if p[0] != '[' {
			json.Unmarshal(p, &n)
			if pos < from+n {
				return to + pos - from
			}
			from, to = from+n, to+n
			continue
		}
		var list []json.RawMessage
		json.Unmarshal(p, &list)
		json.Unmarshal(list[0], &n)
		if pos < from+n {
			return to
		}
		from += n
		for i, raw := range list[1:] {
			var line string
			json.Unmarshal(raw, &line)
			to += len(utf16.Encode([]rune(line)))
			if i > 0 {
				to++
			}
		}
	}
	return to + pos - from
}

// difference is the change from one text to another: what is the same at the start and the end stays.
func difference(from, to []uint16) json.RawMessage {
	a, b := 0, 0
	short := min(len(from), len(to))
	for a < short && from[a] == to[a] {
		a++
	}
	high := func(u uint16) bool { return u > lineBreak && u < 0xdc00 }
	for a > 0 && high(from[a-1]) { // not between the two halves of a character
		a--
	}
	for b < short-a && from[len(from)-1-b] == to[len(to)-1-b] {
		b++
	}
	for b > 0 && utf16.IsSurrogate(rune(from[len(from)-b])) && from[len(from)-b] >= 0xdc00 {
		b--
	}
	parts := []any{}
	if a > 0 {
		parts = append(parts, a)
	}
	put := []any{len(from) - a - b}
	if in := to[a : len(to)-b]; len(in) > 0 {
		for _, line := range lines(in) {
			put = append(put, line)
		}
	}
	parts = append(parts, put)
	if b > 0 {
		parts = append(parts, b)
	}
	raw, _ := json.Marshal(parts)
	return raw
}
