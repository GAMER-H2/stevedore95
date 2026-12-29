package messages

import (
	"bytes"
	"context"
	"image"
	"image/color"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func start(t *testing.T, dir string) *Service {
	t.Helper()
	s := &Service{Dir: dir}
	if err := s.Start(); err != nil {
		t.Fatal(err)
	}
	return s
}

func all(*Message) bool { return true }

func say() func(*Message) bool { return all }

func TestChannels(t *testing.T) {
	s := start(t, t.TempDir())
	for in, want := range map[string]string{" #Films  und Serien ": "films-und-serien", "写真": "写真"} {
		if got, err := s.Create("a", in); got != want || err != nil {
			t.Error(in, got, err)
		}
	}
	for _, in := range []string{"", "general", "GENERAL", "films und serien", "../x", "a.b", strings.Repeat("x", 31), "-"} {
		if got, err := s.Create("a", in); err == nil {
			t.Error(in, got)
		}
	}
	nobody, anybody := func(string) bool { return false }, func(by string) bool { return by == "a" }
	if s.Delete("写真", nobody) == nil || s.Delete(General, func(string) bool { return true }) == nil || s.Delete("写真", anybody) != nil {
		t.Error("the wrong ones can delete channels")
	}
	if _, err := s.Post("写真", Message{By: "a", Text: "x"}, nil); err == nil {
		t.Error("a deleted channel goes on")
	}
}

func TestMessages(t *testing.T) {
	dir := t.TempDir()
	s := start(t, dir)
	post := func(m Message) Message {
		t.Helper()
		out, err := s.Post(General, m, nil)
		if err != nil {
			t.Fatal(err)
		}
		return out
	}
	view := func(user string, since int64) View { return s.Watch(context.Background(), user, since, false, say) }
	news := func(user string) int { return view(user, 0).Channels[0].Unread }
	news("bob")
	first := post(Message{By: "ann", Name: "Ann", Text: " hello\r\nyou "})
	if first.Text != "hello\nyou" || first.N != 1 || news("bob") != 1 || news("ann") != 0 {
		t.Fatal(first, news("bob"), news("ann"))
	}
	if n := news("new"); n != 0 {
		t.Error("a new user has to read everything:", n)
	}
	since := s.Rev()
	reply := post(Message{By: "eve", Name: "Eve", Text: "hi", Thread: 1})
	if news("bob") != 1 || news("ann") != 1 {
		t.Error("threads count for the wrong ones", news("bob"), news("ann"))
	}
	if v := view("ann", since); len(v.Messages) != 2 || v.Messages[0].Replies != 1 || len(v.News) != 1 || v.News[0].N != 2 {
		t.Error(v)
	}
	if _, err := s.Post(General, Message{By: "eve", Text: "x", Thread: reply.N}, nil); err == nil {
		t.Error("a thread in a thread")
	}
	s.Read("ann", General, 1, 2)
	s.Read("bob", General, 0, 1)
	if news("ann") != 0 || news("bob") != 0 {
		t.Error("read messages stay new")
	}
	for range 70 {
		post(Message{By: "ann", Text: "more"})
	}
	s.Change(General, 3, func(m *Message) { m.Pinned = true })
	p, err := s.Page("bob", General, 0, 0, 0)
	if err != nil || len(p.Messages) != page || !p.More || len(p.Pinned) != 1 || len(p.Threads) != 1 || p.Threads[0].Replies != 1 || p.Messages[page-1].N != 72 {
		t.Fatal(err, len(p.Messages), p.More, p.Pinned, p.Threads)
	}
	if p, _ := s.Page("bob", General, 0, p.Messages[0].N, 0); len(p.Messages) != 11 || p.More {
		t.Error(len(p.Messages), p.More)
	}
	if p, _ := s.Page("bob", General, 0, 0, 3); p.Messages[0].N != 3 || !p.More {
		t.Error("a message from before isn't there", p.Messages[0])
	}
	if s.Remove(General, 1, func(m Message) bool { return m.By == "bob" }) == nil {
		t.Error("anybody can delete")
	}
	if err := s.Remove(General, 1, func(m Message) bool { return m.By == "ann" }); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(s.file(General))
	if bytes.Contains(raw, []byte("hello")) || bytes.Contains(raw, []byte(`"hi"`)) {
		t.Error("deleted text is still in the file")
	}
	s = start(t, dir)
	if p, _ := s.Page("bob", General, 0, 0, 1); len(p.Messages) != 70 || len(p.Pinned) != 1 || len(p.Threads) != 0 {
		t.Error("after a restart:", len(p.Messages), p.Pinned, p.Threads)
	}
	if post(Message{By: "ann", Text: "next"}).N != 73 {
		t.Error("a number is used twice")
	}
}

func TestWatch(t *testing.T) {
	s := start(t, t.TempDir())
	rev := s.Rev()
	go func() {
		time.Sleep(50 * time.Millisecond)
		s.Post(General, Message{By: "ann", Text: "x"}, nil)
	}()
	v := s.Watch(context.Background(), "bob", rev, true, func() func(*Message) bool { return func(m *Message) bool { return m.To("bob") } })
	if len(v.Messages) != 1 || len(v.News) != 0 || v.Channels[0].Unread != 1 || v.Channels[0].News != 0 {
		t.Error(v)
	}
	id := s.Begin(General, 0, Agent{Kind: "claude"})
	if v := s.Watch(context.Background(), "bob", v.Rev, true, say); len(v.Working) != 1 {
		t.Error(v)
	}
	s.End(id)
	if v := s.Watch(context.Background(), "bob", 1, false, say); len(v.Working) != 0 {
		t.Error(v)
	}
}

func TestPictures(t *testing.T) {
	big := image.NewRGBA(image.Rect(0, 0, 900, 300))
	draw.Draw(big, image.Rect(0, 0, 450, 300), image.NewUniform(color.RGBA{200, 0, 0, 255}), image.Point{}, draw.Src)
	var raw bytes.Buffer
	png.Encode(&raw, big)
	small, ext, err := Crush(raw.Bytes())
	if err != nil || ext != ".jpg" {
		t.Fatal(ext, err)
	}
	img, err := jpeg.Decode(bytes.NewReader(small))
	if err != nil || img.Bounds().Dx() != 128 || img.Bounds().Dy() != 42 {
		t.Fatal(img.Bounds(), err)
	}
	if r, _, _, _ := img.At(20, 20).RGBA(); r>>8 < 170 {
		t.Error("the colour is gone")
	}
	if r, g, _, _ := img.At(110, 20).RGBA(); r>>8 < 240 || g>>8 < 240 {
		t.Error("what is transparent isn't white")
	}
	moving := &gif.GIF{}
	for i := range 200 {
		f := image.NewPaletted(image.Rect(0, 0, 400, 400), color.Palette{color.White, color.RGBA{0, 0, 255, 255}})
		f.SetColorIndex(i, i, 1)
		moving.Image, moving.Delay = append(moving.Image, f), append(moving.Delay, 5)
	}
	raw.Reset()
	gif.EncodeAll(&raw, moving)
	if n := count(raw.Bytes()); n != 200 {
		t.Error("frames:", n)
	}
	small, ext, err = Crush(raw.Bytes())
	if err != nil || ext != ".gif" {
		t.Fatal(ext, err)
	}
	out, err := gif.DecodeAll(bytes.NewReader(small))
	if err != nil || len(out.Image) > frames || out.Config.Width != 128 {
		t.Fatal(len(out.Image), out.Config, err)
	}
	total := 0
	for _, d := range out.Delay {
		total += d
	}
	if total != 1000 {
		t.Error("it moves at another speed:", total)
	}
	for _, x := range []string{"", "GIF89a", "GIF89a" + strings.Repeat("\xff", 40), "<svg>", "\x89PNG\r\n\x1a\n"} {
		if _, _, err := Crush([]byte(x)); err == nil {
			t.Errorf("%q passes", x)
		}
	}
	// 1000 frames of 8000x8000 in a few bytes.
	bomb := append([]byte("GIF89a\x40\x1f\x40\x1f\x00\x00\x00"), bytes.Repeat([]byte{0x2c, 0, 0, 0, 0, 0x40, 0x1f, 0x40, 0x1f, 0, 2, 1, 0, 0}, 1000)...)
	if _, _, err := Crush(bomb); err == nil {
		t.Error("a bomb passes")
	}
}

// Pictures from before they were this small are made smaller when it starts.
func TestOldPictures(t *testing.T) {
	dir := t.TempDir()
	os.MkdirAll(dir+"/images", 0o700)
	var still, moving bytes.Buffer
	jpeg.Encode(&still, image.NewRGBA(image.Rect(0, 0, 256, 100)), nil)
	g := &gif.GIF{}
	for range 3 {
		g.Image, g.Delay = append(g.Image, image.NewPaletted(image.Rect(0, 0, 200, 256), color.Palette{color.White, color.Black})), append(g.Delay, 5)
	}
	gif.EncodeAll(&moving, g)
	os.WriteFile(filepath.Join(dir, "images", "a.jpg"), still.Bytes(), 0o600)
	os.WriteFile(filepath.Join(dir, "images", "b.gif"), moving.Bytes(), 0o600)
	os.WriteFile(filepath.Join(dir, "images", "c.jpg"), []byte("broken"), 0o600)
	s := start(t, dir)
	for name, want := range map[string]image.Point{"a.jpg": {X: 128, Y: 50}, "b.gif": {X: 100, Y: 128}} {
		var c image.Config
		for range 100 {
			raw, err := s.Picture(name)
			if err != nil {
				t.Fatal(err)
			}
			if c, _, err = image.DecodeConfig(bytes.NewReader(raw)); err != nil {
				t.Fatal(err)
			}
			if c.Width == want.X {
				break
			}
			time.Sleep(20 * time.Millisecond)
		}
		if c.Width != want.X || c.Height != want.Y {
			t.Error(name, c.Width, c.Height)
		}
	}
	raw, _ := s.Picture("b.gif")
	if out, err := gif.DecodeAll(bytes.NewReader(raw)); err != nil || len(out.Image) != 3 {
		t.Error("it doesn't move any more", err)
	}
}

func TestTalk(t *testing.T) {
	s := start(t, t.TempDir())
	opus, other := Agent{Kind: "claude", Model: "opus", For: "a"}, Agent{Kind: "claude", For: "a"}
	to := func(by, text string, thread int, names ...string) Message {
		m := Message{By: by, Text: text, Thread: thread}
		for _, n := range names {
			m.Mentions = append(m.Mentions, Mention{Name: n, Agent: "claude"})
		}
		return m
	}
	last := 0
	for _, m := range []Message{
		to("a", "old", 0, "opus"), to("a", "one", 0, "opus"), {Agent: &opus, Text: "answer"}, to("a", "to nobody", 0), to("a", "to another", 0, "claude", "opus"),
		{Agent: &other, Text: "from another"}, {Agent: &opus, Text: "broken", Failed: true}, to("b", "from b", 0, "opus"), to("a", "in thread", 3, "opus"), to("a", "new", 0, "opus"),
	} {
		m, err := s.Post(General, m, nil)
		if err != nil {
			t.Fatal(err)
		}
		last = m.N
	}
	s.channels[0].list[0].Time = time.Now().Add(-73 * time.Hour)
	talk := func(thread, before int, may func(string) bool) string {
		out := []string{}
		for _, m := range s.Talk(General, thread, before, opus, time.Now().Add(-72*time.Hour), may) {
			out = append(out, m.Text)
		}
		return strings.Join(out, ", ")
	}
	anybody := func(string) bool { return true }
	for got, want := range map[string]string{
		talk(0, last, anybody):                                 "one, answer, from b",
		talk(0, last, func(u string) bool { return u == "a" }): "one, answer",
		talk(3, last+1, anybody):                               "one, answer, in thread",
	} {
		if got != want {
			t.Errorf("%q instead of %q", got, want)
		}
	}
	s.Post(General, to("a", strings.Repeat("x", 3999), 0, "opus"), nil)
	for range 5 {
		s.Post(General, to("a", strings.Repeat("y", 3999), 0, "opus"), nil)
	}
	if n := len(s.Talk(General, 0, 1000, opus, time.Time{}, anybody)); n != 4 {
		t.Error("long talks aren't cut:", n)
	}
}
