// Package tint finds the color a company is known by in its logo.
package tint

import (
	"bytes"
	"fmt"
	"image"
	_ "image/gif" // the kinds of picture it opens
	_ "image/jpeg"
	_ "image/png"
	"math"
	"regexp"
	"strconv"
	"strings"
)

const (
	most  = 4096 // pixels a side; a larger picture is no logo
	grid  = 96   // points looked at per side
	gray  = 0.16 // below this share of color it is gray
	turns = 24   // parts of the color wheel
	tiny  = 0.02 // less than this share of the picture is a speck and no color of the house
)

// Tint is what a logo says about the house.
type Tint struct {
	Color string // "#0b7a55"; empty: black, white and gray only, or a picture it cannot open
	Pale  bool   // it is drawn in light ink on nothing: it needs a dark ground
}

// Of looks at a picture: png, jpeg, gif or a drawing (svg).
func Of(data []byte) Tint {
	if c, _, err := image.DecodeConfig(bytes.NewReader(data)); err == nil {
		if c.Width > most || c.Height > most {
			return Tint{}
		}
		img, _, err := image.Decode(bytes.NewReader(data))
		if err != nil {
			return Tint{}
		}
		return picture(img)
	}
	return drawing(string(data))
}

type wheel struct {
	parts       [turns]struct{ w, r, g, b float64 }
	seen, light float64
}

func (o *wheel) add(r, g, b, n float64) {
	o.seen += n
	o.light += n * (0.21*r + 0.72*g + 0.07*b)
	hi, lo := max(r, g, b), min(r, g, b)
	c := hi - lo
	if c < gray {
		return
	}
	var h float64
	switch hi {
	case r:
		h = math.Mod((g-b)/c+6, 6)
	case g:
		h = (b-r)/c + 2
	default:
		h = (r-g)/c + 4
	}
	p := &o.parts[int(h*turns/6)%turns]
	w := n * c
	p.w, p.r, p.g, p.b = p.w+w, p.r+w*r, p.g+w*g, p.b+w*b
}

// color is the one most of the picture has, with its neighbors on the wheel.
func (o *wheel) color() string {
	at, best := 0, 0.0
	for i := range o.parts {
		if w := o.parts[i].w + (o.parts[(i+1)%turns].w+o.parts[(i+turns-1)%turns].w)/2; w > best {
			at, best = i, w
		}
	}
	p := o.parts[at]
	if o.seen == 0 || p.w == 0 || best/o.seen < tiny {
		return ""
	}
	x := func(v float64) int { return int(math.Round(255 * v / p.w)) }
	return fmt.Sprintf("#%02x%02x%02x", x(p.r), x(p.g), x(p.b))
}

func picture(img image.Image) Tint {
	var o wheel
	b, clear := img.Bounds(), 0.0
	nx, ny := min(grid, b.Dx()), min(grid, b.Dy())
	for y := range ny {
		for x := range nx {
			r, g, bl, a := img.At(b.Min.X+x*b.Dx()/nx, b.Min.Y+y*b.Dy()/ny).RGBA()
			if a < 0x8000 {
				clear++
				continue
			}
			f := float64(a)
			o.add(float64(r)/f, float64(g)/f, float64(bl)/f, 1)
		}
	}
	return Tint{Color: o.color(), Pale: clear > 0 && o.seen > 0 && o.light/o.seen > 0.86}
}

var painted = regexp.MustCompile(`(?i)(?:fill|stroke|stop-color|[^-]color)\s*[:=]\s*["']?\s*(#[0-9a-f]{3,8}\b|rgb\([^)]*\)|white\b|black\b)`)

// drawing counts the colors a drawing names: it is not painted here.
func drawing(s string) Tint {
	if !strings.Contains(s, "<svg") {
		return Tint{}
	}
	var o wheel
	l := painted.FindAllStringSubmatch(s, 400)
	for _, m := range l {
		if r, g, b, ok := parse(strings.ToLower(m[1])); ok {
			o.add(r, g, b, 1)
		}
	}
	// Ink nobody names is black, and a plate behind it would be named: only an all-white one is pale.
	return Tint{Color: o.color(), Pale: o.seen > 0 && o.light/o.seen > 0.94}
}

func parse(s string) (r, g, b float64, ok bool) {
	switch s {
	case "white":
		return 1, 1, 1, true
	case "black":
		return 0, 0, 0, true
	}
	if n, found := strings.CutPrefix(s, "rgb("); found {
		p := strings.FieldsFunc(strings.TrimSuffix(n, ")"), func(c rune) bool { return c == ',' || c == ' ' || c == '/' })
		var v [3]float64
		if len(p) < 3 {
			return
		}
		for i := range v {
			x, err := strconv.ParseFloat(p[i], 64)
			if err != nil || x != x {
				return
			}
			v[i] = max(0, min(1, x/255))
		}
		return v[0], v[1], v[2], true
	}
	h := Hex(s)
	if h == "" {
		return
	}
	n, _ := strconv.ParseUint(h[1:], 16, 32)
	return float64(n>>16) / 255, float64(n>>8&255) / 255, float64(n&255) / 255, true
}

var hex = regexp.MustCompile(`^#?([0-9a-fA-F]{3}|[0-9a-fA-F]{6})([0-9a-fA-F]{2})?$`)

// Hex writes a color in full, "" when it is none.
func Hex(s string) string {
	m := hex.FindStringSubmatch(strings.TrimSpace(s))
	if m == nil {
		return ""
	}
	c := strings.ToLower(m[1])
	if len(c) == 3 {
		c = string([]byte{c[0], c[0], c[1], c[1], c[2], c[2]})
	}
	return "#" + c
}
