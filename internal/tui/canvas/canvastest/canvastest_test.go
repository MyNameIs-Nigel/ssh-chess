package canvastest

import (
	"math/rand"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

const (
	ground theme.Color = "#0d1512"
	ink    theme.Color = "#eee6d2"
	brass  theme.Color = "#e8b860"
	lift   theme.Color = "#1b2b24"
)

var gnd = canvas.Style{Fg: ink, Bg: ground}

func text(c *canvas.Canvas) []string {
	rows := make([]string, c.H())
	for y := range rows {
		var b strings.Builder
		for x := 0; x < c.W(); x++ {
			b.WriteString(c.At(x, y).Glyph)
		}
		rows[y] = b.String()
	}
	return rows
}

func wantRows(t *testing.T, c *canvas.Canvas, want ...string) {
	t.Helper()
	got := text(c)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("canvas rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestPasteKeepsTheBackgroundBeneathDefaultRuns(t *testing.T) {
	c := canvas.New(8, 2, canvas.Style{Fg: ink, Bg: ground})
	c.FillBG(canvas.Rect{X: 0, Y: 0, W: 8, H: 2}, lift)
	// "ab" has no colour of its own, "cd" sets a foreground only, "ef" sets a
	// background; after a reset the next run is "default" again.
	Paste(c, 0, 0, "ab\x1b[38;2;232;184;96mcd\x1b[0;48;2;1;2;3mef\x1b[mg")
	for x, want := range []struct{ fg, bg theme.Color }{
		{ink, lift}, {ink, lift}, {brass, lift}, {brass, lift}, {ink, "#010203"}, {ink, "#010203"}, {ink, lift},
	} {
		got := c.At(x, 0)
		if got.Fg != want.fg || got.Bg != want.bg {
			t.Errorf("cell %d = fg %s bg %s, want fg %s bg %s", x, got.Fg, got.Bg, want.fg, want.bg)
		}
	}
	wantRows(t, c, "abcdefg ", "        ")
}

func TestPasteReadsAttributesAndColourForms(t *testing.T) {
	c := canvas.New(10, 1, canvas.Style{Fg: ink, Bg: ground})
	Paste(c, 0, 0, ""+
		"\x1b[1;2;7ma"+ // bold faint reverse
		"\x1b[22mb"+ // intensity off
		"\x1b[27mc"+ // reverse off
		"\x1b[31md"+ // basic red
		"\x1b[38;5;196me"+ // 256 colour red
		"\x1b[38;2;1;2;3;48;2;4;5;6mf"+ // truecolor pair
		"\x1b[39;49mg"+ // defaults
		"\x1b[3;4mh") // italic and underline are dropped, not misread
	want := []canvas.Attr{canvas.Bold | canvas.Faint | canvas.Reverse, canvas.Reverse, 0, 0, 0, 0, 0, 0}
	for x, a := range want {
		if got := c.At(x, 0).Attr; got != a {
			t.Errorf("cell %d attr = %v, want %v", x, got, a)
		}
	}
	if got := c.At(3, 0).Fg; got == "" || got == ink {
		t.Errorf("basic red parsed to %q", got)
	}
	if got := c.At(4, 0).Fg; got != "#ff0000" {
		t.Errorf("256-colour 196 parsed to %q, want #ff0000", got)
	}
	if got := c.At(5, 0); got.Fg != "#010203" || got.Bg != "#040506" {
		t.Errorf("truecolor pair = %+v", got)
	}
	if got := c.At(6, 0); got.Fg != ink {
		t.Errorf("39 should return to the ground ink, got %s", got.Fg)
	}
}

func TestPasteClipsAndHandlesLines(t *testing.T) {
	c := canvas.New(5, 2, gnd)
	Paste(c, 3, 0, "abcdef\r\nxyz\nthird line is below the canvas")
	wantRows(t, c, "   ab", "   xy")
	Paste(c, -2, 1, "01234")
	wantRows(t, c, "   ab", "234xy")
	Paste(c, 0, -1, "up\ndown")
	wantRows(t, c, "downb", "234xy")
}

func TestPasteWideGlyphKeepsItsColumns(t *testing.T) {
	c := canvas.New(6, 1, gnd)
	Paste(c, 0, 0, "a世b")
	wantRows(t, c, "a??b  ")
}

func TestPasteIgnoresOtherEscapes(t *testing.T) {
	c := canvas.New(6, 1, gnd)
	Paste(c, 0, 0, "a\x1b[2Kb\x1b]0;title\x07c\x1b[?25ld")
	wantRows(t, c, "abcd  ")
}

func TestPasteMalformedColourIsIgnored(t *testing.T) {
	c := canvas.New(4, 1, gnd)
	Paste(c, 0, 0, "a\x1b[38;2;1mb\x1b[38mc")
	if got := c.At(2, 0).Glyph; got != "c" {
		t.Fatalf("a malformed colour must not eat text: %q", text(c))
	}
}

// TestPasteOfLipglossOutput is the real producer: whatever lipgloss
// writes for a styled run, pasting it must give back the same glyphs and the
// colours it asked for.
func TestPasteOfLipglossOutput(t *testing.T) {
	s := lipgloss.NewStyle().Foreground(lipgloss.Color("#e8b860")).Background(lipgloss.Color("#1b2b24")).Bold(true).Render("RESUME") +
		lipgloss.NewStyle().Faint(true).Reverse(true).Render("!")
	c := canvas.New(10, 1, gnd)
	Paste(c, 0, 0, s)
	wantRows(t, c, "RESUME!   ")
	if got := c.At(0, 0); got.Fg != brass || got.Bg != lift || got.Attr != canvas.Bold {
		t.Errorf("cell 0 = %+v, want bold brass on lift", got)
	}
	if got := c.At(6, 0); got.Attr != canvas.Faint|canvas.Reverse || got.Fg != ink || got.Bg != ground {
		t.Errorf("cell 6 = %+v, want faint reverse on the ground", got)
	}
}

func TestFromANSIExposesUnpaintedCells(t *testing.T) {
	// One painted row and one row with no colour at all.
	s := "\x1b[48;2;13;21;18mabc\x1b[m\nxyz"
	c := FromANSI(s, 4, 2)
	if c.At(0, 0).Bg != ground {
		t.Error("painted cell lost its background")
	}
	for _, p := range [][2]int{{3, 0}, {0, 1}, {2, 1}, {3, 1}} {
		if bg := c.At(p[0], p[1]).Bg; bg != "" {
			t.Errorf("cell %v bg = %q, want unpainted", p, bg)
		}
	}
}

func BenchmarkPasteFrame(b *testing.B) {
	src := canvas.New(120, 32, gnd)
	for y := 0; y < 32; y++ {
		src.Text(2, y, "row of text for the paste benchmark", canvas.Style{Fg: brass})
	}
	s := src.String()
	dst := canvas.New(120, 32, gnd)
	b.ReportAllocs()
	b.SetBytes(int64(len(s)))
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		Paste(dst, 0, 0, s)
	}
}

func TestPasteInClipsToItsRectangle(t *testing.T) {
	c := canvas.New(10, 4, gnd)
	PasteIn(c, canvas.Rect{X: 2, Y: 1, W: 4, H: 2}, "abcdefgh\n\x1b[38;2;232;184;96mWXYZ123\nthird")
	wantRows(t, c, "          ", "  abcd    ", "  WXYZ    ", "          ")
	if got := c.At(2, 2); got.Fg != brass {
		t.Errorf("styled run lost its colour inside the clip: %+v", got)
	}
	if got := c.At(6, 1); got.Glyph != " " {
		t.Errorf("a cell just right of the clip changed: %q", got.Glyph)
	}
	// Wide glyphs straddling the clip are cut, not smeared past it.
	c = canvas.New(6, 1, gnd)
	PasteIn(c, canvas.Rect{X: 0, Y: 0, W: 3, H: 1}, "ab世cd")
	wantRows(t, c, "ab?   ")
}

// TestSerialiseParseRoundTrip is the property test for the pair: for random
// styled canvases, parsing the serialised string reproduces every cell.
func TestSerialiseParseRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	cols := []theme.Color{"", "#0d1512", "#e8b860", "#ff6b5e", "#010101"}
	glyphs := []string{"a", "Z", " ", "─", "▀", "♞︎", "·", "✓"}
	for iter := 0; iter < 200; iter++ {
		w, h := 1+rng.Intn(20), 1+rng.Intn(6)
		c := canvas.New(w, h, canvas.Style{})
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c.Put(x, y, glyphs[rng.Intn(len(glyphs))],
					canvas.Style{Fg: cols[rng.Intn(len(cols))], Bg: cols[rng.Intn(len(cols))], Attr: canvas.Attr(rng.Intn(8))})
			}
		}
		back := FromANSI(c.String(), w, h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if got, want := back.At(x, y), c.At(x, y); got != want {
					t.Fatalf("iter %d cell %d,%d: parsed %+v, serialised from %+v\n%q", iter, x, y, got, want, c.String())
				}
			}
		}
	}
}

// TestEachRowParsesAloneToTheSameCells: a row never depends on the one above it,
// since the serialiser closes every row.
func TestEachRowParsesAloneToTheSameCells(t *testing.T) {
	c := canvas.New(5, 3, gnd)
	c.Text(3, 0, "ab", canvas.Style{Fg: brass, Attr: canvas.Bold}) // style still open at the row's end
	c.Text(0, 1, "x", canvas.Style{Attr: canvas.Reverse})
	for i, r := range strings.Split(c.String(), "\n") {
		alone := FromANSI(r, 5, 1)
		for x := 0; x < 5; x++ {
			if alone.At(x, 0) != c.At(x, i) {
				t.Errorf("row %d col %d parsed alone as %+v, in the canvas it is %+v", i, x, alone.At(x, 0), c.At(x, i))
			}
		}
	}
}
