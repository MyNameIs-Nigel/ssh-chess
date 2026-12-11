package view

import (
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Every board palette is held to what a 256-colour terminal shows of it, which is
// what players over SSH get: see colorprofile_test.go for the conversion and the
// hue families.

// paletteFamilies are the hue families each board palette is held to once
// quantised: its two squares, and what its brass tints must still read as on them.
// Walnut is the brown and tan PR 2 tuned; Tournament must stay green and Slate
// blue, and a tint on either must stay warm, since a brass wash on a green or blue
// square mixes toward a neutral and lands on grey, or on an olive of the wrong
// hue, unless the target colour is chosen to survive the cube.
var paletteFamilies = map[string]struct {
	light, dark    family
	selected, last family
}{
	"walnut": {
		light: tan, dark: brown,
		selected: family{"gold-brown", 25, 50, 0.4, 0.4, 0},
		last:     family{"gold-brown", 25, 50, 0.4, 0.4, 0},
	},
	"tournament": {
		light:    family{"sage green", 75, 150, 0.2, 0.65, 0},
		dark:     family{"felt green", 90, 150, 0.25, 0.4, 0.7},
		selected: family{"warm", 25, 62, 0.3, 0.45, 0},
		last:     family{"khaki", 35, 66, 0.2, 0.4, 0},
	},
	"slate": {
		light:    family{"light blue", 195, 235, 0.25, 0.7, 0},
		dark:     family{"steel blue", 195, 235, 0.35, 0.5, 0.8},
		selected: family{"gold", 30, 55, 0.45, 0.5, 0}, // gold on blue, not the peach a paler tint gave
		last:     family{"khaki", 35, 66, 0.2, 0.4, 0},
	},
}

// appearanceOn is the default appearance on a palette, at the Large geometry.
func appearanceOn(p theme.BoardPalette) theme.Appearance {
	a := theme.Default()
	a.Board, a.Size = p, theme.SizeLarge
	return a
}

// TestEveryBoardKeepsItsHueFamilyInANSI256: over SSH a client forwards
// TERM=xterm-256color and almost never COLORTERM, so every board colour is
// quantised to the 6x6x6 cube. Each palette's squares must keep the hue the
// palette is named for — Tournament green, Slate blue, Walnut brown, never grey or
// the teal and violet a few units over a cell boundary give — and every state
// tint on both squares must stay in its family, so a highlight never turns a
// square pink or grey.
func TestEveryBoardKeepsItsHueFamilyInANSI256(t *testing.T) {
	for _, pal := range theme.Palettes() {
		fam, ok := paletteFamilies[pal.Name]
		if !ok {
			t.Fatalf("palette %s has no hue families in this test: a new board must say what it should survive as", pal.Name)
		}
		a := appearanceOn(pal)
		for _, tc := range []struct {
			name string
			c    theme.Color
			fam  family
		}{
			{"light square", pal.LightSquare, fam.light},
			{"dark square", pal.DarkSquare, fam.dark},
		} {
			if q := quantise(tc.c); !tc.fam.has(q) {
				h, s, v := hsv(q)
				t.Errorf("%s %s %s becomes %s in ANSI256 (hue %.0f sat %.2f val %.2f), which is not %s",
					pal.Name, tc.name, tc.c, q, h, s, v, tc.fam.name)
			}
		}

		for _, sq := range []struct {
			name  string
			light bool
		}{{"light", true}, {"dark", false}} {
			base := quantise(stateColor(a, stateBase, sq.light, false))
			for _, st := range []struct {
				name string
				s    squareState
				fam  family
			}{
				{"selected", stateSelected, fam.selected},
				{"last move", stateLastMove, fam.last},
				{"check", stateCheck, red},
			} {
				c := stateColor(a, st.s, sq.light, false)
				q := quantise(c)
				if !st.fam.has(q) {
					h, s, v := hsv(q)
					t.Errorf("%s %s square %s %s becomes %s in ANSI256 (hue %.0f sat %.2f val %.2f), not %s",
						pal.Name, sq.name, st.name, c, q, h, s, v, st.fam.name)
				}
				// A tint that lands on the square's own cell is no tint: the pixel
				// board has notches to say selected, but last move and check are
				// only the colour.
				if q == base {
					t.Errorf("%s %s square %s is the same cell as the plain square in ANSI256 (%s)", pal.Name, sq.name, st.name, q)
				}
			}
		}

		// The two squares are told apart in 256 colours: a checker that has
		// collapsed to one cell, or to two near neighbours, is not a board.
		light, dark := quantise(pal.LightSquare), quantise(pal.DarkSquare)
		if got := theme.ContrastRatio(light, dark); got < 1.6 {
			t.Errorf("%s: the squares are %.2f:1 apart in ANSI256 (%s and %s), want at least 1.6", pal.Name, got, light, dark)
		}
		if tr, tq := theme.ContrastRatio(pal.LightSquare, pal.DarkSquare), theme.ContrastRatio(light, dark); tq < tr*0.7 {
			t.Errorf("%s: the checker's contrast falls from %.2f:1 to %.2f:1 in ANSI256", pal.Name, tr, tq)
		}

		// The men: the white set stays light and the black set dark, so the two
		// sides are never one colour.
		if _, s, v := hsv(quantise(pal.LightPiece)); v < 0.9 || s > 0.2 {
			t.Errorf("%s: the white men %s become %s in ANSI256, not a near-white", pal.Name, pal.LightPiece, quantise(pal.LightPiece))
		}
		if _, _, v := hsv(quantise(pal.DarkPiece)); v > 0.25 {
			t.Errorf("%s: the black men %s become %s in ANSI256, not a near-black", pal.Name, pal.DarkPiece, quantise(pal.DarkPiece))
		}
	}
}

// TestEveryBoardContrastHoldsInANSI256: the men and the marks on the squares stay
// legible on every palette, in every state a square can be in, and no worse than
// 75% of what truecolor gives.
func TestEveryBoardContrastHoldsInANSI256(t *testing.T) {
	check := func(what string, fg, bg theme.Color, floor float64) {
		t.Helper()
		got, want := theme.ContrastRatio(quantise(fg), quantise(bg)), theme.ContrastRatio(fg, bg)
		if got < floor || got < want*0.75 {
			t.Errorf("%s: %.2f:1 in ANSI256 (%s on %s), %.2f:1 in truecolor; want at least %.1f and 75%% of truecolor",
				what, got, quantise(fg), quantise(bg), want, floor)
		}
	}

	for _, pal := range theme.Palettes() {
		a := appearanceOn(pal)
		for _, sq := range []struct {
			name  string
			light bool
		}{{"light", true}, {"dark", false}} {
			for _, st := range []struct {
				name     string
				s        squareState
				occupied bool
			}{
				{"plain", stateBase, false}, {"selected", stateSelected, false}, {"last move", stateLastMove, false},
				{"check", stateCheck, false}, {"capture", stateLegal, true},
			} {
				bg := stateColor(a, st.s, sq.light, st.occupied)
				what := pal.Name + " " + sq.name + " " + st.name + " square"
				check("white piece on a "+what, pal.LightPiece, bg, 1.8)
				check("black piece on a "+what, pal.DarkPiece, bg, 1.8)
			}
			// The dot and the capture notches are the square darkened: they must
			// show, and stay a neutral rather than turning olive or rose on the cube.
			for _, st := range []squareState{stateBase, stateSelected, stateLastMove, stateCheck} {
				bg := stateColor(a, st, sq.light, false)
				dot := quantise(sprite.Shade(bg))
				if got := theme.ContrastRatio(dot, quantise(bg)); got < 1.4 {
					t.Errorf("the dot on a %s %s square in state %d is %.2f:1 against it in ANSI256", pal.Name, sq.name, st, got)
				}
				if _, s, _ := hsv(dot); s > 0.1 {
					t.Errorf("the dot on a %s %s square in state %d becomes %s in ANSI256, a coloured dot", pal.Name, sq.name, st, dot)
				}
			}
		}
		// The cursor's notches are near-white, and must show on the brightest
		// squares a palette has.
		for _, st := range []squareState{stateBase, stateSelected, stateLastMove} {
			bg := stateColor(a, st, true, false)
			check("the cursor on a "+pal.Name+" light square", sprite.CursorInk, bg, 1.2)
		}
	}
}

// TestChromeContrastHoldsInANSI256: the chip text and the muted text stay
// legible in 256 colours.
func TestChromeContrastHoldsInANSI256(t *testing.T) {
	ch := theme.Clubhouse()
	for _, tc := range []struct {
		what   string
		fg, bg theme.Color
		floor  float64
	}{
		{"the chip text on brass", ch.Bg, ch.Accent, 4.5},
		{"the chip text on bad", ch.Bg, ch.Danger, 4.5},
		{"the chip text on good", ch.Bg, ch.Good, 4.5},
		{"muted text", ch.Dim, ch.Bg, 4.5},
		{"faint text", ch.Faint, ch.Bg, 2.5},
		{"ink on the lifted plate", ch.Ink, ch.Lift, 7},
		{"brass on the lifted plate", ch.Accent, ch.Lift, 7},
	} {
		got, want := theme.ContrastRatio(quantise(tc.fg), quantise(tc.bg)), theme.ContrastRatio(tc.fg, tc.bg)
		if got < tc.floor || got < want*0.75 {
			t.Errorf("%s: %.2f:1 in ANSI256 (%s on %s), %.2f:1 in truecolor; want at least %.1f and 75%% of truecolor",
				tc.what, got, quantise(tc.fg), quantise(tc.bg), want, tc.floor)
		}
	}
}
