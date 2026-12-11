package sprite

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

const (
	brass theme.Color = "#e8b860"
	lift  theme.Color = "#1b2b24"
)

func TestEveryGlyphIsSevenRowsOfOneWidth(t *testing.T) {
	for r, rows := range glyphSource {
		w := len(rows[0])
		for y, row := range rows {
			if len(row) != w || strings.Trim(row, "#.") != "" {
				t.Errorf("glyph %q row %d = %q, want %d of '#' and '.'", r, y, row, w)
			}
		}
		if g := font[r]; g.w != w {
			t.Errorf("glyph %q cut to width %d, want %d", r, g.w, w)
		}
	}
}

// hasGlyph reports whether the font can draw r.
func hasGlyph(r rune) bool {
	_, ok := glyphOf(r)
	return r == ' ' || ok
}

func TestTheFontCoversTheClocksAndEveryCapitalLetter(t *testing.T) {
	for _, r := range "0123456789:.-— ABCDEFGHIJKLMNOPQRSTUVWXYZ" {
		if !hasGlyph(r) {
			t.Errorf("the font cannot draw %q", r)
		}
	}
	if hasGlyph('z') || hasGlyph('!') {
		t.Error("the font claims a glyph it does not have")
	}
}

// A headline is a word the screen picks from how the game ended, so every
// letter must be a shape of its own: two that drew the same would let a typo in
// a word read as another one.
func TestNoTwoGlyphsDrawTheSame(t *testing.T) {
	seen := map[[pixelRows]string]rune{}
	for r, rows := range glyphSource {
		if other, dup := seen[rows]; dup {
			t.Errorf("%q and %q draw the same shape", r, other)
		}
		seen[rows] = r
	}
}

// The words a result screen can headline, pinned as the block art they draw, so
// the letters added for them (N, O, P, S, V) are seen in use.
func TestHeadlineWordsAsBlockArt(t *testing.T) {
	for _, tc := range []struct{ s, want string }{
		{"SNOW", "" +
			"▄▀▀▀▀ █▄  █ ▄▀▀▀▄ █   █ \n" +
			"▀▄▄▄  █ █ █ █   █ █ ▄ █ \n" +
			"    █ █  ▀█ █   █ █▄▀▄█ \n" +
			"▀▀▀▀  ▀   ▀  ▀▀▀  ▀   ▀ \n" +
			"                        \n"},
	} {
		if got := textGrid(tc.s, Solid(brass)); got != tc.want {
			t.Errorf("%q:\n%s\nwant:\n%s", tc.s, got, tc.want)
		}
	}
}

func TestTextWidth(t *testing.T) {
	for _, tc := range []struct {
		s    string
		want int
	}{
		{"", 0},
		{"1", 4},
		{"1:47.2", 23},
		{"0:09.4", 23},
		{"10:00", 4 + 1 + 4 + 1 + 1 + 1 + 4 + 1 + 4},
		{"M", 7},
		{"GAMBIT", 5 + 1 + 5 + 1 + 7 + 1 + 5 + 1 + 3 + 1 + 5},
		{"1 1", 4 + 1 + 3 + 4},
	} {
		if got := TextWidth(tc.s); got != tc.want {
			t.Errorf("TextWidth(%q) = %d, want %d", tc.s, got, tc.want)
		}
	}
	if TextWidth("—:—") != TextWidth("-:-") {
		t.Error("the em dash of an untimed clock must measure as the hyphen")
	}
	// An unknown rune is a gap, never a panic and never a negative width.
	if got := TextWidth("1?1"); got != 4+1+spaceWidth+4 {
		t.Errorf("TextWidth with an unknown rune = %d, want %d", got, 4+1+spaceWidth+4)
	}
}

func textGrid(s string, ink Ink) string {
	cv := square(TextWidth(s)+1, TextRows+1)
	Text(cv, 0, 0, s, ink)
	return rowsOf(cv)
}

// The display font, pinned as the block art it draws: a change to a glyph, or
// to how two pixel rows pair into a cell, shows here.
func TestDisplayTextAsBlockArt(t *testing.T) {
	for _, tc := range []struct{ s, want string }{
		{"8", "▄▀▀▄ \n▀▄▄▀ \n█  █ \n ▀▀  \n     \n"},
		{"-", "    \n▄▄▄ \n    \n    \n    \n"},
		{"M", "█▄   ▄█ \n█ ▀▄▀ █ \n█     █ \n▀     ▀ \n        \n"},
		{"1:47.2", "" +
			"▄█     █  █ ▀▀▀█   ▄▀▀▄ \n" +
			" █   ▀ █▄▄█   █      ▄▀ \n" +
			" █   ▄    █  █     ▄▀   \n" +
			"▀▀▀       ▀  ▀   ▀ ▀▀▀▀ \n" +
			"                        \n"},
		{"GAMBIT", "" +
			"▄▀▀▀▄ ▄▀▀▀▄ █▄   ▄█ █▀▀▀▄ ▀█▀ ▀▀█▀▀ \n" +
			"█ ▄▄▄ █▄▄▄█ █ ▀▄▀ █ █▄▄▄▀  █    █   \n" +
			"█   █ █   █ █     █ █   █  █    █   \n" +
			" ▀▀▀  ▀   ▀ ▀     ▀ ▀▀▀▀  ▀▀▀   ▀   \n" +
			"                                    \n"},
	} {
		if got := textGrid(tc.s, Solid(brass)); got != tc.want {
			t.Errorf("%q:\n%s\nwant:\n%s", tc.s, got, tc.want)
		}
	}
}

func TestTextWritesOnlyItsGlyphs(t *testing.T) {
	cv := canvas.New(30, 5, canvas.Style{Fg: "#eee6d2", Bg: lift})
	Text(cv, 2, 0, "1:47.2", Solid(brass))
	for y := 0; y < 5; y++ {
		for x := 0; x < 30; x++ {
			c := cv.At(x, y)
			if c.Bg != lift {
				t.Fatalf("cell %d,%d lost the plate's fill: %+v", x, y, c)
			}
			inked := c.Glyph != " "
			if inked && c.Fg != brass {
				t.Errorf("glyph %q at %d,%d is %q, want brass", c.Glyph, x, y, c.Fg)
			}
			if inked && (x < 2 || x >= 2+23 || y >= TextRows) {
				t.Errorf("glyph %q at %d,%d is outside the text's box", c.Glyph, x, y)
			}
		}
	}
}

func TestGradientAndSolidInk(t *testing.T) {
	top, bottom := theme.Color("#ffe6a8"), theme.Color("#b98234")
	g := Gradient(top, bottom)
	if g(0) != top || g(pixelRows-1) != bottom {
		t.Errorf("gradient ends = %q .. %q, want %q .. %q", g(0), g(pixelRows-1), top, bottom)
	}
	if mid := g(3); mid == top || mid == bottom {
		t.Errorf("gradient is flat in the middle: %q", mid)
	}
	if Solid(brass)(5) != brass {
		t.Error("Solid is not constant")
	}
}

// Where a gradient gives the two pixels of one cell different colours the cell
// is an upper half block, coloured top over bottom.
func TestGradientCellsCarryBothPixelColours(t *testing.T) {
	cv := square(5, 5)
	Text(cv, 0, 0, "I", Gradient("#ff0000", "#0000ff"))
	c := cv.At(1, 1) // the stem of the I: pixel rows 2 and 3, both set
	if c.Glyph != "▀" || c.Fg == c.Bg || c.Fg == "" || c.Bg == "" {
		t.Errorf("a gradient cell = %+v, want ▀ with two different colours", c)
	}
	r, _, b, _ := c.Fg.RGB()
	r2, _, b2, _ := c.Bg.RGB()
	if r <= r2 || b >= b2 {
		t.Errorf("the top pixel %q should be redder than the bottom %q", c.Fg, c.Bg)
	}
}

func TestTextLeavesAPlainCanvasAlone(t *testing.T) {
	cv := canvas.NewPlain(10, 4)
	if w := Text(cv, 0, 0, "12", Solid(brass)); w != TextWidth("12") {
		t.Errorf("width = %d", w)
	}
	if strings.TrimSpace(rowsOf(cv)) != "" {
		t.Errorf("display text drew on a plain canvas:\n%s", rowsOf(cv))
	}
}

func TestTextClipsAtTheCanvasEdge(t *testing.T) {
	cv := square(6, 4)
	Text(cv, 3, 0, "88", Solid(brass))
	Text(cv, -2, 0, "88", Solid(brass))
	Text(cv, 0, 3, "88", Solid(brass)) // runs off the bottom
}

func TestUnknownRunesAreGapsAndEmDashIsAHyphen(t *testing.T) {
	if textGrid("—", Solid(brass)) != textGrid("-", Solid(brass)) {
		t.Error("an em dash must draw as the hyphen")
	}
	cv := square(12, 5)
	if w := Text(cv, 0, 0, "1?1", Solid(brass)); w != 4+1+spaceWidth+4 {
		t.Errorf("width = %d", w)
	}
}
