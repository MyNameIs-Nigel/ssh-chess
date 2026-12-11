package theme

import (
	"fmt"
	"math"
)

// RGB reads a "#rrggbb" colour. ok is false for the empty string (the
// terminal's own colour), for an ANSI index, and for anything malformed —
// callers treat all three as "no colour to compute with".
func (c Color) RGB() (r, g, b uint8, ok bool) {
	s := string(c)
	if len(s) != 7 || s[0] != '#' {
		return 0, 0, 0, false
	}
	var v [3]uint8
	for i := range v {
		hi, ok1 := hexNibble(s[1+i*2])
		lo, ok2 := hexNibble(s[2+i*2])
		if !ok1 || !ok2 {
			return 0, 0, 0, false
		}
		v[i] = hi<<4 | lo
	}
	return v[0], v[1], v[2], true
}

func hexNibble(b byte) (uint8, bool) {
	switch {
	case b >= '0' && b <= '9':
		return b - '0', true
	case b >= 'a' && b <= 'f':
		return b - 'a' + 10, true
	case b >= 'A' && b <= 'F':
		return b - 'A' + 10, true
	}
	return 0, false
}

// RGBColor formats three channels as a lowercase "#rrggbb" Color.
func RGBColor(r, g, b uint8) Color {
	return Color(fmt.Sprintf("#%02x%02x%02x", r, g, b))
}

// Mix blends a toward b: t=0 is a, t=1 is b, clamped to that range. If either
// colour is not a #rrggbb value the result is a, unchanged — a blend with
// "the terminal's own colour" has no defined answer, and silently inventing
// one would paint a hole.
func Mix(a, b Color, t float64) Color {
	ar, ag, ab, okA := a.RGB()
	br, bg, bb, okB := b.RGB()
	if !okA || !okB {
		return a
	}
	t = math.Max(0, math.Min(1, t))
	lerp := func(x, y uint8) uint8 { return uint8(math.Round(float64(x)*(1-t) + float64(y)*t)) }
	return RGBColor(lerp(ar, br), lerp(ag, bg), lerp(ab, bb))
}

// Luminance is the WCAG relative luminance of c, 0 (black) to 1 (white). A
// colour that is not #rrggbb has none and reads as 0.
func Luminance(c Color) float64 {
	r, g, b, _ := c.RGB()
	ch := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

// ContrastRatio is the WCAG contrast ratio of two colours, 1 to 21.
func ContrastRatio(a, b Color) float64 {
	la, lb := Luminance(a), Luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// Contrasting returns whichever of a and b reads better on bg.
func Contrasting(bg, a, b Color) Color {
	if ContrastRatio(bg, a) >= ContrastRatio(bg, b) {
		return a
	}
	return b
}
