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
