package files_test

import (
	"bytes"
	"os"
	"strings"
	"testing"
)

func TestEncodings(t *testing.T) {
	b, dir := setup(t)
	for name, x := range map[string]struct{ raw, text, encoding string }{
		"plain":  {"größe\r\n", "größe\r\n", ""},
		"empty":  {"", "", ""},
		"bom":    {"\xef\xbb\xbfx", "\ufeffx", ""},
		"latin":  {"gr\xf6\xdfe \x80\x9f\x81", "größe €Ÿ\u0081", "Windows-1252"},
		"little": {"\xff\xfeh\x00\x2c\x67\x3d\xd8\x00\xde", "h本😀", "UTF-16 LE"},
		"big":    {"\xfe\xff\x00h\x67\x2c", "h本", "UTF-16 BE"},
		"marker": {"\xff\xfe", "", "UTF-16 LE"},
	} {
		p := dir + "/" + name
		os.WriteFile(p, []byte(x.raw), 0o600)
		got, err := b.ReadAny(p, -1)
		if err != nil || got.Content != x.text || got.Encoding != x.encoding || got.Part != nil {
			t.Errorf("%s: %+v %v", name, got, err)
			continue
		}
		if _, err := b.WriteText(got); err != nil {
			t.Errorf("%s: %v", name, err)
		}
		if raw, _ := os.ReadFile(p); string(raw) != x.raw {
			t.Errorf("%s became %q", name, raw)
		}
	}
	latin, _ := b.ReadText(dir + "/latin")
	latin.Content += "本"
	if _, err := b.WriteText(latin); err == nil || !strings.Contains(err.Error(), "本") {
		t.Error(err)
	}
	if raw, _ := os.ReadFile(dir + "/latin"); len(raw) != 9 {
		t.Errorf("a refused save changed the file: %q", raw)
	}
	plain, _ := b.ReadText(dir + "/plain")
	plain.Content = strings.Repeat("x", 2<<20+1)
	if _, err := b.WriteText(plain); err == nil {
		t.Error("saved what can't be opened again")
	}
}

func TestParts(t *testing.T) {
	b, dir := setup(t)
	raw := []byte("MZ\x00\x01 hello\xff~")
	os.WriteFile(dir+"/x.exe", raw, 0o644)
	x, err := b.ReadAny(dir+"/x.exe", -1)
	if err != nil || x.Part == nil || !x.Part.Raw || x.Content != "00000000  4d 5a 00 01 20 68 65 6c  6c 6f ff 7e              MZ.. hello.~\n" {
		t.Errorf("%q %+v %v", x.Content, x.Part, err)
	}
	// Letters of three bytes never fit the size of a part. Together, the parts are the whole text.
	text := strings.Repeat("本", 1_000_000) + "end"
	os.WriteFile(dir+"/big.log", []byte(text), 0o644)
	var all strings.Builder
	for at := int64(-1); ; {
		p, err := b.ReadAny(dir+"/big.log", at)
		if err != nil || p.Part == nil || p.Part.Raw {
			t.Fatal(p.Part, err)
		}
		all.WriteString(p.Content)
		if at = p.Part.At + p.Part.Step; at >= p.Part.Size {
			break
		}
	}
	if all.String() != text {
		t.Error("the parts aren't the file")
	}
	if p, err := b.ReadAny(dir+"/big.log", 1<<40); err != nil || !strings.HasSuffix(p.Content, "end") {
		t.Error("past the end isn't the last part", err)
	}
	latin := bytes.Repeat([]byte("\xe4 "), 1_500_000)
	os.WriteFile(dir+"/latin.log", latin, 0o644)
	if p, err := b.ReadAny(dir+"/latin.log", 1<<20); err != nil || p.Part.Raw || !strings.HasPrefix(p.Content, "ä ä") {
		t.Error(err, p.Part)
	}
	if _, err := b.ReadAny(dir, -1); err == nil {
		t.Error("opened a folder")
	}
}
