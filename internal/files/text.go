package files

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"time"
	"unicode/utf16"
	"unicode/utf8"
)

const (
	maxText  = 2 << 20
	textPart = 1 << 20
	rawPart  = 64 << 10
)

// Text is a small text file, with a version so edits can't overwrite newer ones.
type Text struct {
	Path     string `json:"path"`
	Content  string `json:"content"`
	Version  string `json:"version"`
	Encoding string `json:"encoding,omitempty"` // empty is UTF-8; kept when it is saved
	Part     *Part  `json:"part,omitempty"`
}

// Part tells which piece of a file this is, if it can only be looked at: because it is large, or isn't text.
type Part struct {
	At   int64 `json:"at"`
	Size int64 `json:"size"` // of the file
	Step int64 `json:"step"`
	Raw  bool  `json:"raw"` // the bytes themselves, as numbers and letters
}

var (
	errNotText  = errors.New("this isn't a text file")
	errTooLarge = errors.New("this file is too large for Notepad (over 2 MB)")
)

func version(st os.FileInfo) string { return fmt.Sprintf("%d-%d", st.ModTime().UnixNano(), st.Size()) }

// VersionOf changes with each change of a file.
func VersionOf(path string) (string, error) {
	path, err := Clean(path)
	if err != nil {
		return "", err
	}
	st, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	return version(st), nil
}

// ErrChanged is the answer when saving would undo what something else wrote.
var ErrChanged = errors.New("this file was changed by something else since you opened it")

func openRegular(path string) (*os.File, os.FileInfo, error) {
	path, err := Clean(path)
	if err != nil {
		return nil, nil, err
	}
	st, err := os.Stat(path) // first, as opening a pipe would wait
	if err != nil {
		return nil, nil, err
	}
	if !st.Mode().IsRegular() {
		return nil, nil, errors.New("this isn't a regular file")
	}
	f, err := os.Open(path)
	return f, st, err
}

// ReadText reads a file that can be edited.
func (b *Browser) ReadText(path string) (Text, error) {
	f, st, err := openRegular(path)
	if err != nil {
		return Text{}, err
	}
	defer f.Close()
	if st.Size() > maxText {
		return Text{}, errTooLarge
	}
	raw, err := io.ReadAll(io.LimitReader(f, maxText+1)) // /proc files report size 0
	if err != nil {
		return Text{}, err
	}
	if len(raw) > maxText {
		return Text{}, errTooLarge
	}
	content, encoding, ok := decode(raw)
	if !ok {
		return Text{}, errNotText
	}
	return Text{Path: shown(filepath.Clean(path)), Content: content, Version: version(st), Encoding: encoding}, nil
}

// ReadAny reads any file for Notepad. One that can't be edited comes in parts; at is where to start.
func (b *Browser) ReadAny(path string, at int64) (Text, error) {
	if at < 0 {
		t, err := b.ReadText(path)
		if !errors.Is(err, errNotText) && !errors.Is(err, errTooLarge) {
			return t, err
		}
		at = 0
	}
	f, st, err := openRegular(path)
	if err != nil {
		return Text{}, err
	}
	defer f.Close()
	start := make([]byte, 4096)
	n, err := io.ReadFull(f, start)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return Text{}, err
	}
	p, encoding := &Part{Size: st.Size(), Step: textPart}, ""
	if !looksText(start[:n]) {
		_, encoding, p.Raw = decode(start[:n])
		p.Raw = !p.Raw || encoding != western
	}
	if p.Raw {
		p.Step = rawPart
	}
	at = min(at, max(p.Size-1, 0))
	p.At = at - at%p.Step
	// A letter of several bytes can be on both sides of the cut. It belongs to the part it starts in.
	raw := make([]byte, p.Step+utf8.UTFMax)
	n, err = f.ReadAt(raw, p.At)
	if err != nil && !errors.Is(err, io.EOF) {
		return Text{}, err
	}
	raw = raw[:n]
	t := Text{Path: shown(filepath.Clean(path)), Version: version(st), Part: p}
	if p.Raw {
		t.Content = dump(raw[:min(int64(n), p.Step)], p.At)
		return t, nil
	}
	if encoding == western {
		t.Content, t.Encoding = fromWestern(raw[:min(int64(n), p.Step)]), western
		return t, nil
	}
	end := min(int(p.Step), n)
	for end < n && !utf8.RuneStart(raw[end]) {
		end++
	}
	from := 0
	for p.At > 0 && from < min(end, utf8.UTFMax) && !utf8.RuneStart(raw[from]) {
		from++
	}
	t.Content = strings.ToValidUTF8(string(raw[from:end]), "\uFFFD")
	return t, nil
}

// looksText judges a file by its start, where the last letter may be cut off.
func looksText(b []byte) bool {
	for cut := range min(utf8.UTFMax, len(b)+1) {
		if utf8.Valid(b[:len(b)-cut]) {
			return !slices.Contains(b, 0)
		}
	}
	return false
}

// peeker returns what finds out whether files without an ending in their names are text. A large folder on a slow disk
// may take too long for that, and the rest are then treated as unknown. Reading the files of the kernel can do things.
func peeker(dir string) func(Entry) bool {
	left := 300 * time.Millisecond
	if real, err := filepath.EvalSymlinks(dir); err != nil || inKernel(real) {
		left = 0
	}
	buf := make([]byte, 512)
	return func(e Entry) bool {
		if left <= 0 || e.Dir || e.Gone || e.Via != "" || len(ending(e.Name)) > 1 && (e.Link == "" || len(ending(e.Link)) > 1) || inKernel(e.Link) {
			return false
		}
		start := time.Now()
		defer func() { left -= time.Since(start) }()
		path := filepath.Join(dir, e.Name)
		if e.Link != "" {
			if real, err := filepath.EvalSymlinks(path); err != nil || inKernel(real) {
				return false
			}
		}
		f, _, err := openRegular(path)
		if err != nil {
			return false
		}
		defer f.Close()
		n, err := io.ReadFull(f, buf)
		return (err == nil || errors.Is(err, io.EOF) || errors.Is(err, io.ErrUnexpectedEOF)) && looksText(buf[:n])
	}
}

func inKernel(p string) bool {
	return slices.ContainsFunc([]string{"/proc", "/sys", "/dev"}, func(d string) bool { return p == d || strings.HasPrefix(p, d+"/") })
}

// dump writes bytes as numbers with the letters beside them, 16 to a line.
func dump(b []byte, at int64) string {
	const digits = "0123456789abcdef"
	var out strings.Builder
	out.Grow(len(b)*5 + 80)
	for row := range slices.Chunk(b, 16) {
		fmt.Fprintf(&out, "%08x  ", at)
		for i := range 16 {
			if i < len(row) {
				out.Write([]byte{digits[row[i]>>4], digits[row[i]&15], ' '})
			} else {
				out.WriteString("   ")
			}
			if i == 7 {
				out.WriteByte(' ')
			}
		}
		out.WriteString(" ")
		for _, c := range row {
			if c < ' ' || c > '~' {
				c = '.'
			}
			out.WriteByte(c)
		}
		out.WriteByte('\n')
		at += 16
	}
	return out.String()
}

// What bytes 0x80 to 0x9f are in Windows-1252; those it doesn't have stand for themselves.
var windows = []rune("€\u0081‚ƒ„…†‡ˆ‰Š‹Œ\u008dŽ\u008f\u0090‘’“”•–—˜™š›œ\u009džŸ")

const (
	utf16LE = "UTF-16 LE"
	utf16BE = "UTF-16 BE"
	western = "Windows-1252"
)

// decode reads text in UTF-8 and the encodings that older files and Windows have.
func decode(raw []byte) (text, encoding string, ok bool) {
	if len(raw) >= 2 && len(raw)%2 == 0 && (raw[0] == 0xff && raw[1] == 0xfe || raw[0] == 0xfe && raw[1] == 0xff) {
		encoding, low := utf16LE, 0
		if raw[0] == 0xfe {
			encoding, low = utf16BE, 1
		}
		units := make([]uint16, 0, len(raw)/2-1)
		for i := 2; i < len(raw); i += 2 {
			units = append(units, uint16(raw[i+low])|uint16(raw[i+1-low])<<8)
		}
		text = string(utf16.Decode(units))
		// What isn't valid couldn't be saved again as it was.
		return text, encoding, !strings.ContainsRune(text, 0) && slices.Equal(utf16.Encode([]rune(text)), units)
	}
	if slices.Contains(raw, 0) {
		return "", "", false
	}
	if utf8.Valid(raw) {
		return string(raw), "", true
	}
	if slices.ContainsFunc(raw, func(c byte) bool { return c < ' ' && !strings.ContainsRune("\t\n\r\f\x1b", rune(c)) }) {
		return "", "", false
	}
	return fromWestern(raw), western, true
}

func fromWestern(raw []byte) string {
	var out strings.Builder
	for _, c := range raw {
		if c >= 0x80 && c < 0xa0 {
			out.WriteRune(windows[c-0x80])
		} else {
			out.WriteRune(rune(c))
		}
	}
	return out.String()
}

func encode(text, encoding string) ([]byte, error) {
	switch encoding {
	case "":
		return []byte(text), nil
	case utf16LE, utf16BE:
		out := make([]byte, 0, 2*len(text)+2)
		for _, u := range append([]uint16{0xfeff}, utf16.Encode([]rune(text))...) {
			if encoding == utf16LE {
				out = append(out, byte(u), byte(u>>8))
			} else {
				out = append(out, byte(u>>8), byte(u))
			}
		}
		return out, nil
	case western:
		out := make([]byte, 0, len(text))
		for _, r := range text {
			if i := slices.Index(windows, r); i >= 0 {
				out = append(out, byte(0x80+i))
			} else if r < 0x80 || r >= 0xa0 && r <= 0xff {
				out = append(out, byte(r))
			} else {
				return nil, fmt.Errorf("the encoding of this file, %s, doesn't have the character %c", encoding, r)
			}
		}
		return out, nil
	}
	return nil, errors.New("unknown encoding")
}

func (b *Browser) WriteText(t Text) (Text, error) {
	path, err := Clean(t.Path)
	if err != nil {
		return t, err
	}
	raw, err := encode(t.Content, t.Encoding)
	if err != nil {
		return t, err
	}
	if len(raw) > maxText { // it couldn't be opened again
		return t, errTooLarge
	}
	if real, err := filepath.EvalSymlinks(path); err == nil {
		path = real // save through links instead of replacing them
	}
	st, err := os.Stat(path)
	if errors.Is(err, fs.ErrNotExist) { // a new one, or it was deleted while it was open
		f, err := os.OpenFile(path, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o664)
		if err != nil {
			return t, err
		}
		_, err = f.Write(raw)
		if err = errors.Join(err, f.Close()); err != nil {
			return t, err
		}
		Adopt(path)
		return b.ReadText(path)
	}
	if err != nil {
		return t, err
	}
	if t.Version == "" {
		return t, fmt.Errorf("%s already exists", filepath.Base(path))
	}
	if t.Version != version(st) {
		return t, ErrChanged
	}
	if err := overwrite(path, raw); err != nil {
		return t, err
	}
	return b.ReadText(path)
}

// overwrite changes what is in a file, but not the file itself: a container that has it mounted sees the change, and
// other links to it stay links to it. Until all is written, there is a copy next to it.
func overwrite(path string, raw []byte) error {
	copy, err := os.CreateTemp(filepath.Dir(path), ".saving-*")
	if err != nil {
		return err
	}
	safe := copy.Name()
	_, err = copy.Write(raw)
	if err = errors.Join(err, copy.Sync(), copy.Close()); err != nil {
		return errors.Join(err, os.Remove(safe))
	}
	f, err := os.OpenFile(path, os.O_WRONLY, 0)
	if err != nil {
		return errors.Join(err, os.Remove(safe))
	}
	_, err = f.Write(raw)
	if err == nil {
		err = f.Truncate(int64(len(raw)))
	}
	if err = errors.Join(err, f.Sync(), f.Close()); err != nil {
		return fmt.Errorf("%w; what you wrote is in %s", err, safe)
	}
	return os.Remove(safe)
}
