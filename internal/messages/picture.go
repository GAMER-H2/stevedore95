package messages

import (
	"bytes"
	"crypto/rand"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/color/palette"
	"image/draw"
	"image/gif"
	"image/jpeg"
	"image/png"
	"strings"
)

const (
	side    = 256
	quality = 12 // of 100: a picture is meant to look like one from 1995
	frames  = 80
	// maxPixels is for all frames of a picture together, before it is made small.
	maxPixels = 60 << 20
	maxStill  = 16 << 20 // these take more memory for each pixel
)

func newID() string { return strings.ToLower(rand.Text()[:20]) }

var errPicture = errors.New("this picture can't be used")

// Crush makes a picture small and coarse. The result is a JPEG, or a GIF if it moves.
func Crush(raw []byte) (small []byte, ext string, err error) {
	if bytes.HasPrefix(raw, []byte("GIF8")) {
		if n := count(raw); n > 1 {
			small, err = crushGIF(raw, n)
			return small, ".gif", err
		}
	}
	c, kind, err := image.DecodeConfig(bytes.NewReader(raw))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > maxStill/c.Height {
		return nil, "", errPicture
	}
	decode := map[string]func() (image.Image, error){
		"gif": func() (image.Image, error) { return gif.Decode(bytes.NewReader(raw)) }, "png": func() (image.Image, error) { return png.Decode(bytes.NewReader(raw)) },
		"jpeg": func() (image.Image, error) { return jpeg.Decode(bytes.NewReader(raw)) }}[kind]
	if decode == nil {
		return nil, "", errPicture
	}
	img, err := decode()
	if err != nil {
		return nil, "", errPicture
	}
	flat := onWhite(img.Bounds().Dx(), img.Bounds().Dy())
	draw.Draw(flat, flat.Rect, img, img.Bounds().Min, draw.Over)
	var out bytes.Buffer
	err = jpeg.Encode(&out, shrink(flat), &jpeg.Options{Quality: quality})
	return out.Bytes(), ".jpg", err
}

func onWhite(w, h int) *image.RGBA {
	flat := image.NewRGBA(image.Rect(0, 0, w, h))
	draw.Draw(flat, flat.Rect, image.White, image.Point{}, draw.Src)
	return flat
}

// shrink makes a picture fit, with the average of the pixels that become one.
func shrink(in *image.RGBA) *image.RGBA {
	w, h := in.Rect.Dx(), in.Rect.Dy()
	if w <= side && h <= side {
		return in
	}
	long := max(w, h)
	tw, th := max(1, w*side/long), max(1, h*side/long)
	out := image.NewRGBA(image.Rect(0, 0, tw, th))
	for y := range th {
		y0, y1 := y*h/th, max((y+1)*h/th, y*h/th+1)
		for x := range tw {
			x0, x1 := x*w/tw, max((x+1)*w/tw, x*w/tw+1)
			var r, g, b, n int
			for sy := y0; sy < y1; sy++ {
				line := in.Pix[sy*in.Stride+x0*4 : sy*in.Stride+x1*4]
				for i := 0; i < len(line); i += 4 {
					r, g, b, n = r+int(line[i]), g+int(line[i+1]), b+int(line[i+2]), n+1
				}
			}
			out.SetRGBA(x, y, color.RGBA{uint8(r / n), uint8(g / n), uint8(b / n), 255})
		}
	}
	return out
}

// count returns how many frames a GIF has, without decoding them, or 0 if they would take too much memory.
func count(raw []byte) int {
	if len(raw) < 13 {
		return 0
	}
	table := func(flags byte) int {
		if flags&0x80 == 0 {
			return 0
		}
		return 3 << (flags&7 + 1)
	}
	at, n, pixels := 13+table(raw[10]), 0, 0
	blocks := func() {
		for at < len(raw) && raw[at] != 0 {
			at += int(raw[at]) + 1
		}
		at++
	}
	for at < len(raw) {
		switch raw[at] {
		case 0x21:
			at += 2
			blocks()
		case 0x2c:
			if at+10 > len(raw) {
				return n
			}
			n++
			pixels += int(binary.LittleEndian.Uint16(raw[at+5:])) * int(binary.LittleEndian.Uint16(raw[at+7:]))
			if pixels > maxPixels || n > 5000 {
				return 0
			}
			at += 11 + table(raw[at+9])
			blocks()
		default:
			return n
		}
	}
	return n
}

// nearest finds colours of the palette quickly, by their first five bits.
var nearest = func() (out [1 << 15]uint8) {
	for i := range out {
		out[i] = uint8(color.Palette(palette.Plan9).Index(color.RGBA{uint8(i>>10)<<3 | 4, uint8(i>>5&31)<<3 | 4, uint8(i&31)<<3 | 4, 255}))
	}
	return
}

func crushGIF(raw []byte, n int) ([]byte, error) {
	c, err := gif.DecodeConfig(bytes.NewReader(raw))
	if err != nil || c.Width < 1 || c.Height < 1 || c.Width > 2048 || c.Height > 2048 {
		return nil, errPicture
	}
	in, err := gif.DecodeAll(bytes.NewReader(raw))
	if err != nil {
		return nil, errPicture
	}
	table := nearest()
	step := (len(in.Image) + frames - 1) / frames
	out := gif.GIF{LoopCount: in.LoopCount}
	flat := onWhite(c.Width, c.Height)
	for i, f := range in.Image {
		var before *image.RGBA
		how := byte(0)
		if i < len(in.Disposal) {
			how = in.Disposal[i]
		}
		if how == gif.DisposalPrevious {
			before = &image.RGBA{Pix: bytes.Clone(flat.Pix), Stride: flat.Stride, Rect: flat.Rect}
		}
		draw.Draw(flat, f.Rect, f, f.Rect.Min, draw.Over)
		if i%step == 0 {
			var buf bytes.Buffer
			if err := jpeg.Encode(&buf, shrink(flat), &jpeg.Options{Quality: quality}); err != nil {
				return nil, err
			}
			coarse, err := jpeg.Decode(&buf)
			if err != nil {
				return nil, err
			}
			small := image.NewPaletted(coarse.Bounds(), palette.Plan9)
			for y := range small.Rect.Dy() {
				for x := range small.Rect.Dx() {
					r, g, b, _ := coarse.At(x, y).RGBA()
					small.Pix[y*small.Stride+x] = table[r>>11<<10|g>>11<<5|b>>11]
				}
			}
			out.Image, out.Delay = append(out.Image, small), append(out.Delay, 0)
		}
		out.Delay[len(out.Delay)-1] += in.Delay[i]
		switch how {
		case gif.DisposalBackground:
			draw.Draw(flat, f.Rect, image.White, image.Point{}, draw.Src)
		case gif.DisposalPrevious:
			flat = before
		}
	}
	var buf bytes.Buffer
	err = gif.EncodeAll(&buf, &out)
	return buf.Bytes(), err
}
