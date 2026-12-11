package view

import (
	"math"
	"testing"

	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Over SSH a client forwards TERM=xterm-256color and almost never COLORTERM, so
// colorprofile.Env (wish) and Detect (Bubble Tea) settle on ANSI256 and every
// hex token is quantised to the 6x6x6 cube and the grey ramp before it is
// written. A token that is only a few units over a cell boundary lands on a
// different hue: walnut's #86583a became the dusty rose #875f5f. These tests
// push every Clubhouse and Walnut colour through the same conversion and hold
// what players with 256 colours see to the look the tokens describe.

// quantise is c as an ANSI256 terminal shows it.
func quantise(c theme.Color) theme.Color {
	r, g, b, _ := c.RGB()
	out := colorprofile.ANSI256.Convert(ansi.RGBColor{R: r, G: g, B: b})
	rr, gg, bb, _ := out.RGBA()
	return theme.RGBColor(uint8(rr>>8), uint8(gg>>8), uint8(bb>>8))
}

// hsv is a colour's hue in degrees, saturation and value, each 0..1 but the hue.
func hsv(c theme.Color) (h, s, v float64) {
	r, g, b, _ := c.RGB()
	fr, fg, fb := float64(r)/255, float64(g)/255, float64(b)/255
	mx, mn := math.Max(fr, math.Max(fg, fb)), math.Min(fr, math.Min(fg, fb))
	v, d := mx, mx-mn
	if mx > 0 {
		s = d / mx
	}
	switch {
	case d == 0:
	case mx == fr:
		h = math.Mod((fg-fb)/d, 6) * 60
	case mx == fg:
		h = (fb-fr)/d*60 + 120
	default:
		h = (fr-fg)/d*60 + 240
	}
	if h < 0 {
		h += 360
	}
	return h, s, v
}

// family is a hue band with the least saturation and value that still reads as it.
type family struct {
	name       string
	lo, hi     float64 // degrees; lo > hi wraps through 0 (red)
	minS, minV float64
	maxV       float64
}

func (f family) has(c theme.Color) bool {
	h, s, v := hsv(c)
	in := h >= f.lo && h <= f.hi
	if f.lo > f.hi {
		in = h >= f.lo || h <= f.hi
	}
	return in && s >= f.minS && v >= f.minV && (f.maxV == 0 || v <= f.maxV)
}

var (
	brown   = family{"brown", 22, 48, 0.8, 0.4, 0.7} // walnut dark: a saturated, mid-dark orange-yellow
	tan     = family{"tan", 22, 48, 0.3, 0.75, 0}    // walnut light
	gold    = family{"gold", 32, 50, 0.45, 0.45, 0}  // brass, and the brass tints on both squares
	red     = family{"red", 345, 15, 0.5, 0.7, 0}    // check
	neutral = family{"neutral", 0, 360, 0, 0, 0}
)

func luminanceOrder(t *testing.T, names []string, colours map[string]theme.Color) {
	t.Helper()
	prev := -1.0
	for _, n := range names {
		l := theme.Luminance(quantise(colours[n]))
		if l <= prev {
			t.Errorf("in ANSI256 %s (%s) is not lighter than the one before it: ground, band, lift and line must stay four distinct steps", n, quantise(colours[n]))
		}
		prev = l
	}
}

func TestTokensKeepTheirHueFamilyInANSI256(t *testing.T) {
	a := walnutAppearance(theme.SizeLarge)
	ch, bd := a.Chrome, a.Board

	for _, tc := range []struct {
		name string
		c    theme.Color
		fam  family
	}{
		{"walnut dark square", bd.DarkSquare, brown},
		{"walnut light square", bd.LightSquare, tan},
		{"brass", ch.Accent, gold},
		{"brass at rest", ch.AccentDim, gold},
	} {
		if q := quantise(tc.c); !tc.fam.has(q) {
			h, s, v := hsv(q)
			t.Errorf("%s %s becomes %s in ANSI256 (hue %.0f sat %.2f val %.2f), which is not %s", tc.name, tc.c, q, h, s, v, tc.fam.name)
		}
	}

	// Every state on both squares keeps its family: the brass tints stay gold-brown
	// and check stays red, so a highlight never turns a square pink.
	for _, sq := range []struct {
		name  string
		light bool
	}{{"light", true}, {"dark", false}} {
		for _, st := range []struct {
			name string
			s    squareState
			fam  family
		}{
			{"selected", stateSelected, family{"gold-brown", 25, 50, 0.4, 0.4, 0}},
			{"last move", stateLastMove, family{"gold-brown", 25, 50, 0.4, 0.4, 0}},
			{"check", stateCheck, red},
		} {
			c := stateColor(a, st.s, sq.light, false)
			if q := quantise(c); !st.fam.has(q) {
				h, s, v := hsv(q)
				t.Errorf("%s square %s %s becomes %s in ANSI256 (hue %.0f sat %.2f val %.2f), not %s", sq.name, st.name, c, q, h, s, v, st.fam.name)
			}
		}
	}

	luminanceOrder(t, []string{"ground", "band", "lift", "line"}, map[string]theme.Color{
		"ground": ch.Bg, "band": ch.Band, "lift": ch.Lift, "line": ch.Line,
	})
	if neutral.has(quantise(ch.Line)) {
		if h, s, _ := hsv(quantise(ch.Line)); s > 0.1 {
			t.Errorf("line becomes %s (hue %.0f sat %.2f): a coloured rule, not a neutral one", quantise(ch.Line), h, s)
		}
	}
}

// The pieces, the chip text and the muted text must stay legible, and no worse
// than 75% of what the truecolor tokens give.
func TestContrastHoldsInANSI256(t *testing.T) {
	a := walnutAppearance(theme.SizeLarge)
	ch, bd := a.Chrome, a.Board

	check := func(what string, fg, bg theme.Color, floor float64) {
		t.Helper()
		got, want := theme.ContrastRatio(quantise(fg), quantise(bg)), theme.ContrastRatio(fg, bg)
		if got < floor || got < want*0.75 {
			t.Errorf("%s: %.2f:1 in ANSI256 (%s on %s), %.2f:1 in truecolor; want at least %.1f and 75%% of truecolor",
				what, got, quantise(fg), quantise(bg), want, floor)
		}
	}

	for _, sq := range []struct {
		name  string
		light bool
	}{{"light", true}, {"dark", false}} {
		for _, st := range []struct {
			name string
			s    squareState
		}{{"plain", stateBase}, {"selected", stateSelected}, {"last move", stateLastMove}, {"check", stateCheck}} {
			bg := stateColor(a, st.s, sq.light, false)
			check("white piece on a "+sq.name+" "+st.name+" square", bd.LightPiece, bg, 1.8)
			check("black piece on a "+sq.name+" "+st.name+" square", bd.DarkPiece, bg, 1.8)
		}
		// The dot and the capture notches are the square darkened: they must show,
		// and stay a neutral rather than turning olive or rose on the cube.
		for _, st := range []squareState{stateBase, stateSelected, stateLastMove, stateCheck} {
			bg := stateColor(a, st, sq.light, false)
			dot := quantise(sprite.Shade(bg))
			if got := theme.ContrastRatio(dot, quantise(bg)); got < 1.4 {
				t.Errorf("the dot on a %s square in state %d is %.2f:1 against it in ANSI256", sq.name, st, got)
			}
			if _, s, _ := hsv(dot); s > 0.1 {
				t.Errorf("the dot on a %s square in state %d becomes %s in ANSI256, a coloured dot", sq.name, st, dot)
			}
		}
	}

	check("the chip text on brass", ch.Bg, ch.Accent, 4.5)
	check("the chip text on bad", ch.Bg, ch.Danger, 4.5)
	check("the chip text on good", ch.Bg, ch.Good, 4.5)
	check("muted text", ch.Dim, ch.Bg, 4.5)
	check("faint text", ch.Faint, ch.Bg, 2.5)
	check("ink on the lifted plate", ch.Ink, ch.Lift, 7)
	check("brass on the lifted plate", ch.Accent, ch.Lift, 7)
}

// TestWordmarkStaysGoldInANSI256: every one of the seven rows of the GAMBIT
// wordmark's brass gradient lands on a gold or a tan, never the olive or the rose
// that Mix gives between two golds.
func TestWordmarkStaysGoldInANSI256(t *testing.T) {
	ink := wordmarkInk(walnutAppearance(theme.SizeAuto).Chrome)
	gold := family{"gold or tan", 28, 52, 0.3, 0.6, 0}
	for row := 0; row < 7; row++ {
		c := ink(row)
		if q := quantise(c); !gold.has(q) {
			h, s, v := hsv(q)
			t.Errorf("wordmark row %d %s becomes %s in ANSI256 (hue %.0f sat %.2f val %.2f), not gold or tan", row, c, q, h, s, v)
		}
	}
	if top, bottom := theme.Luminance(ink(0)), theme.Luminance(ink(6)); top <= bottom {
		t.Errorf("the wordmark does not fall from light to deep: %.2f then %.2f", top, bottom)
	}
}

// TestHeroKeepsItsColoursInANSI256: the knight's shades keep to cream, tan and
// brown, its mane stays neutral rather than turning rose, the plinth stays brass
// and the floor stays a neutral grey rather than olive.
func TestHeroKeepsItsColoursInANSI256(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	cream := family{"cream", 28, 62, 0, 0.9, 0}
	tanBrown := family{"tan or brown", 28, 52, 0.3, 0.45, 0}
	for _, tc := range []struct {
		name string
		c    theme.Color
		fam  family
	}{
		{"the knight's ivory", sprite.KnightIvory, cream},
		{"its shade", sprite.KnightShade, tanBrown},
		{"its deep shade", sprite.KnightDeep, tanBrown},
		{"the plinth", a.Chrome.Accent, gold},
		{"the plinth's dim side", a.Chrome.AccentDim, gold},
	} {
		if q := quantise(tc.c); !tc.fam.has(q) {
			h, s, v := hsv(q)
			t.Errorf("%s %s becomes %s in ANSI256 (hue %.0f sat %.2f val %.2f), not %s", tc.name, tc.c, q, h, s, v, tc.fam.name)
		}
	}
	// Every colour of the knight stays warm: a hue from red to yellow, saturated
	// enough to read as a colour, with white the one neutral (the lit rim). A grey
	// notch or eye reads as blue beside cream and brass.
	for name, c := range map[string]theme.Color{
		"ivory": sprite.KnightIvory, "shade": sprite.KnightShade, "deep shade": sprite.KnightDeep,
		"rim": sprite.KnightRim, "mane notches": sprite.KnightMane, "eye": sprite.KnightEye,
		"plinth": a.Chrome.Accent, "plinth, dim side": a.Chrome.AccentDim,
	} {
		for depth, col := range map[string]theme.Color{"truecolor": c, "ANSI256": quantise(c)} {
			h, s, v := hsv(col)
			warm := h <= 62 || h >= 345
			if !warm || (s < 0.15 && v < 0.95) {
				t.Errorf("the knight's %s is %s in %s (hue %.0f sat %.2f val %.2f): not a warm colour", name, col, depth, h, s, v)
			}
		}
	}
	// The floor, sampled where DrawFloor draws it.
	cv := canvas.New(60, 3, canvas.Style{Fg: a.Chrome.Ink, Bg: a.Chrome.Bg})
	sprite.DrawFloor(cv, 5, 0, 48, 2, sprite.FloorLook{Light: a.Board.LightSquare, Dark: a.Board.DarkSquare, Ground: a.Chrome.Bg})
	for x := 5; x < 53; x++ {
		for y := 0; y < 2; y++ {
			c := cv.At(x, y).Bg
			if _, s, _ := hsv(quantise(c)); s > 0.1 {
				t.Fatalf("floor cell %d,%d %s becomes %s in ANSI256, a coloured tile", x, y, c, quantise(c))
			}
		}
	}
}

// TestPlayChipsAndHintsStayLegibleInANSI256: THEIR MOVE and IN BETA are muted
// text on the line colour, and START's `enter` is a deep brass on brass.
func TestPlayChipsAndHintsStayLegibleInANSI256(t *testing.T) {
	ch := walnutAppearance(theme.SizeAuto).Chrome
	for _, tc := range []struct {
		name   string
		fg, bg theme.Color
		floor  float64
	}{
		{"the quiet badge", ch.Dim, ch.Line, 3},
		{"START's enter hint", theme.Mix(ch.Accent, ch.Bg, 0.62), ch.Accent, 2},
		{"START's label", ch.Bg, ch.Accent, 4.5},
		{"the Resume caption on the lifted fill", ch.Dim, ch.Lift, 4},
		{"the locked copy when focused", ch.Dim, ch.Lift, 4},
	} {
		got, want := theme.ContrastRatio(quantise(tc.fg), quantise(tc.bg)), theme.ContrastRatio(tc.fg, tc.bg)
		if got < tc.floor || got < want*0.7 {
			t.Errorf("%s: %.2f:1 in ANSI256 (%.2f:1 in truecolor), want at least %.1f and 70%% of truecolor", tc.name, got, want, tc.floor)
		}
	}
}
