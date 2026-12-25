package tint

import (
	"bytes"
	"image"
	"image/color"
	"image/draw"
	"image/png"
	"testing"
)

func pic(t *testing.T, ground color.Color, dots map[image.Rectangle]color.Color) []byte {
	t.Helper()
	m := image.NewNRGBA(image.Rect(0, 0, 128, 128))
	draw.Draw(m, m.Bounds(), image.NewUniform(ground), image.Point{}, draw.Src)
	for r, c := range dots {
		draw.Draw(m, r, image.NewUniform(c), image.Point{}, draw.Src)
	}
	var b bytes.Buffer
	if err := png.Encode(&b, m); err != nil {
		t.Fatal(err)
	}
	return b.Bytes()
}

func TestOf(t *testing.T) {
	green, red, ink := color.NRGBA{0x0b, 0x7a, 0x55, 255}, color.NRGBA{0xd4, 0x20, 0x20, 255}, color.NRGBA{0x16, 0x16, 0x1a, 255}
	half, corner := image.Rect(0, 0, 128, 64), image.Rect(0, 0, 5, 5)
	for name, c := range map[string]struct {
		data []byte
		want Tint
	}{
		"green on white":       {pic(t, color.White, map[image.Rectangle]color.Color{half: green}), Tint{Color: "#0b7a55"}},
		"a speck is no color":  {pic(t, ink, map[image.Rectangle]color.Color{corner: red}), Tint{}},
		"black and white":      {pic(t, color.White, map[image.Rectangle]color.Color{half: ink}), Tint{}},
		"white on nothing":     {pic(t, color.Transparent, map[image.Rectangle]color.Color{half: color.White}), Tint{Pale: true}},
		"most of it is red":    {pic(t, red, map[image.Rectangle]color.Color{image.Rect(0, 0, 40, 40): green}), Tint{Color: "#d42020"}},
		"a drawing":            {[]byte(`<svg viewBox="0 0 10 10"><rect fill="#fff"/><path fill="#E30613"/><path style="fill:#e30613"/></svg>`), Tint{Color: "#e30613"}},
		"a drawing in black":   {[]byte(`<svg viewBox="0 0 10 10"><path d="M0 0"/></svg>`), Tint{}},
		"a drawing in white":   {[]byte(`<svg viewBox="0 0 10 10"><path fill="white"/></svg>`), Tint{Pale: true}},
		"something else":       {[]byte("hello"), Tint{}},
		"a picture cut in two": {pic(t, red, nil)[:60], Tint{}},
	} {
		if got := Of(c.data); got != c.want {
			t.Errorf("%s: %+v, want %+v", name, got, c.want)
		}
	}
}

func TestHex(t *testing.T) {
	for in, want := range map[string]string{"#0B7": "#00bb77", "0b7a55": "#0b7a55", " #0B7A55 ": "#0b7a55", "#0b7a55ff": "#0b7a55", "green": "", "#12": "", "red;}": ""} {
		if got := Hex(in); got != want {
			t.Errorf("%q: %q, want %q", in, got, want)
		}
	}
}
