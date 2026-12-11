package theme

import "testing"

func TestColorRGB(t *testing.T) {
	for _, tc := range []struct {
		in      Color
		r, g, b uint8
		ok      bool
	}{
		{"#0d1512", 0x0d, 0x15, 0x12, true},
		{"#FFF9EC", 0xff, 0xf9, 0xec, true},
		{"", 0, 0, 0, false},
		{"#fff", 0, 0, 0, false},
		{"5", 0, 0, 0, false},
		{"#gg0000", 0, 0, 0, false},
	} {
		r, g, b, ok := tc.in.RGB()
		if r != tc.r || g != tc.g || b != tc.b || ok != tc.ok {
			t.Errorf("Color(%q).RGB() = %d,%d,%d,%v; want %d,%d,%d,%v", tc.in, r, g, b, ok, tc.r, tc.g, tc.b, tc.ok)
		}
	}
}

func TestMix(t *testing.T) {
	if got := Mix("#000000", "#ffffff", 0); got != "#000000" {
		t.Errorf("Mix t=0 = %q, want the first colour", got)
	}
	if got := Mix("#000000", "#ffffff", 1); got != "#ffffff" {
		t.Errorf("Mix t=1 = %q, want the second colour", got)
	}
	if got := Mix("#000000", "#ffffff", 0.5); got != "#808080" {
		t.Errorf("Mix t=.5 = %q, want #808080", got)
	}
	if got := Mix("#102030", "#ffffff", -3); got != "#102030" {
		t.Errorf("Mix clamps below 0: got %q", got)
	}
	if got := Mix("#102030", "#ffffff", 9); got != "#ffffff" {
		t.Errorf("Mix clamps above 1: got %q", got)
	}
	// The terminal's own colour cannot be blended with.
	if got := Mix("", "#ffffff", 0.5); got != "" {
		t.Errorf("Mix with an unset first colour = %q, want it unchanged", got)
	}
	if got := Mix("#102030", "", 0.5); got != "#102030" {
		t.Errorf("Mix with an unset second colour = %q, want the first unchanged", got)
	}
}

func TestContrastHelpers(t *testing.T) {
	if got := ContrastRatio("#000000", "#ffffff"); got < 20.9 || got > 21.1 {
		t.Errorf("black on white = %.2f, want 21", got)
	}
	if got := ContrastRatio("#777777", "#777777"); got != 1 {
		t.Errorf("a colour on itself = %.2f, want 1", got)
	}
	if got := Contrasting("#c9a774", "#fff9ec", "#231c17"); got != "#231c17" {
		t.Errorf("on light walnut the dark piece colour reads better, got %s", got)
	}
	if got := Contrasting("#86583a", "#fff9ec", "#231c17"); got != "#fff9ec" {
		t.Errorf("on dark walnut the light colour reads better, got %s", got)
	}
}
