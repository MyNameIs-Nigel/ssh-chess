package canvas

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

const (
	ground theme.Color = "#0d1512"
	ink    theme.Color = "#eee6d2"
	brass  theme.Color = "#e8b860"
	lift   theme.Color = "#1b2b24"
)

var gnd = Style{Fg: ink, Bg: ground}

// text returns the glyphs of a canvas, one string per row.
func text(c *Canvas) []string {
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

func wantRows(t *testing.T, c *Canvas, want ...string) {
	t.Helper()
	got := text(c)
	if strings.Join(got, "\n") != strings.Join(want, "\n") {
		t.Fatalf("canvas rows:\n%s\nwant:\n%s", strings.Join(got, "\n"), strings.Join(want, "\n"))
	}
}

func TestNewIsAFullGridOfGroundCells(t *testing.T) {
	c := New(5, 3, gnd)
	if c.W() != 5 || c.H() != 3 {
		t.Fatalf("size = %dx%d, want 5x3", c.W(), c.H())
	}
	for y := 0; y < 3; y++ {
		for x := 0; x < 5; x++ {
			if got := c.At(x, y); got.Glyph != " " || got.Style != gnd {
				t.Fatalf("cell %d,%d = %+v, want a blank ground cell", x, y, got)
			}
		}
	}
	if got := c.At(5, 0); got != (Cell{}) {
		t.Errorf("At outside the canvas = %+v, want the zero Cell", got)
	}
	if got := New(-3, -1, gnd); got.W() != 0 || got.H() != 0 || got.String() != "" {
		t.Errorf("a negative size must give an empty canvas, got %dx%d %q", got.W(), got.H(), got.String())
	}
}

func TestZeroCanvasOperationsAreNoOps(t *testing.T) {
	var c Canvas
	c.Fill(Rect{0, 0, 4, 4}, gnd)
	c.Text(0, 0, "hi", gnd)
	c.Box(Rect{0, 0, 4, 4}, theme.BorderSet{}, gnd, "")
	c.Text(0, 1, "x", gnd)
	c.Overlay(New(2, 2, gnd), 0, 0)
	c.Blit(NewPixels(2, 2), 0, 0)
	if c.String() != "" {
		t.Fatalf("zero canvas serialised to %q", c.String())
	}
}

func TestTextWritesAndReturnsTheNextColumn(t *testing.T) {
	c := New(10, 2, gnd)
	if end := c.Text(2, 1, "hello", Style{Fg: brass}); end != 7 {
		t.Errorf("Text returned %d, want 7", end)
	}
	wantRows(t, c, "          ", "  hello   ")
	if got := c.At(2, 1); got.Fg != brass || got.Bg != ground {
		t.Errorf("text cell = %+v, want brass on the existing ground", got)
	}
}

func TestTextColourRules(t *testing.T) {
	c := New(6, 1, gnd)
	c.FillBG(Rect{0, 0, 6, 1}, lift)
	// An empty Fg is the ground ink; an empty Bg is transparent.
	c.Text(0, 0, "ab", Style{})
	if got := c.At(0, 0); got.Fg != ink || got.Bg != lift {
		t.Errorf("unstyled text = %+v, want ground ink on the underlying %s", got, lift)
	}
	// An explicit Bg replaces it.
	c.Text(2, 0, "cd", Style{Fg: brass, Bg: ground})
	if got := c.At(2, 0); got.Fg != brass || got.Bg != ground {
		t.Errorf("styled text = %+v, want brass on ground", got)
	}
	// Attributes are replaced, not merged: plain text over bold text is not bold.
	c.Text(4, 0, "e", Style{Attr: Bold})
	c.Text(4, 0, "f", Style{})
	if got := c.At(4, 0); got.Attr != 0 {
		t.Errorf("attr after overwrite = %v, want none", got.Attr)
	}
}

func TestTextClips(t *testing.T) {
	c := New(5, 2, gnd)
	if end := c.Text(3, 0, "abcdef", gnd); end != 9 {
		t.Errorf("clipped Text returned %d, want 9 (the column after the whole string)", end)
	}
	c.Text(-2, 1, "abcdef", gnd)
	c.Text(0, 2, "below", gnd)
	c.Text(0, -1, "above", gnd)
	wantRows(t, c, "   ab", "cdef ")
}

func TestWideGlyphsAreReplacedPerColumn(t *testing.T) {
	c := New(8, 1, gnd)
	end := c.Text(0, 0, "a世b", gnd)
	wantRows(t, c, "a??b    ")
	if end != 4 || Width("a世b") != 4 || ansi.StringWidth("a世b") != 4 {
		t.Errorf("a wide glyph must keep its two columns: end=%d Width=%d", end, Width("a世b"))
	}
}

func TestGraphemeClustersCountOnce(t *testing.T) {
	// A chess figurine with the text-presentation selector is one column.
	pawn := "♟︎"
	if Width(pawn) != 1 {
		t.Fatalf("Width(%q) = %d, want 1", pawn, Width(pawn))
	}
	c := New(3, 1, gnd)
	c.Text(1, 0, pawn, gnd)
	if got := c.At(1, 0).Glyph; got != pawn {
		t.Errorf("glyph = %q, want the whole cluster %q", got, pawn)
	}
}

func TestControlCharactersAreDropped(t *testing.T) {
	c := New(6, 2, gnd)
	end := c.Text(0, 0, "a\tb\nc\x1b[31md", gnd)
	wantRows(t, c, "abcd  ", "      ")
	if end != 4 || Width("a\tb\nc\x1b[31md") != 4 {
		t.Errorf("end=%d width=%d, want both 4", end, Width("a\tb\nc\x1b[31md"))
	}
}

func TestTextRightAndCentred(t *testing.T) {
	c := New(10, 3, gnd)
	if x := c.TextRight(10, 0, "abc", gnd); x != 7 {
		t.Errorf("TextRight start = %d, want 7", x)
	}
	c.TextCentred(0, 1, 10, "abc", gnd)
	c.TextCentred(2, 2, 6, "ab", gnd)
	wantRows(t, c, "       abc", "   abc    ", "    ab    ")
	// Wider than the space: starts at the left edge rather than at a negative offset.
	c2 := New(4, 1, gnd)
	c2.TextCentred(0, 0, 4, "abcdef", gnd)
	wantRows(t, c2, "abcd")
}

var light = theme.BorderSet{TL: "┌", TR: "┐", BL: "└", BR: "┘", H: "─", V: "│"}

func TestBox(t *testing.T) {
	c := New(6, 4, gnd)
	c.Box(Rect{0, 0, 6, 4}, light, Style{Fg: brass}, lift)
	wantRows(t, c, "┌────┐", "│    │", "│    │", "└────┘")
	if got := c.At(2, 1); got.Bg != lift {
		t.Errorf("interior bg = %s, want fill %s", got.Bg, lift)
	}
	if got := c.At(0, 0); got.Fg != brass || got.Bg != lift {
		t.Errorf("corner = %+v, want brass on the fill", got)
	}

	// No fill leaves the background alone.
	c = New(4, 3, gnd)
	c.Box(Rect{0, 0, 4, 3}, light, Style{Fg: brass}, "")
	if got := c.At(1, 1); got.Bg != ground {
		t.Errorf("unfilled interior bg = %s, want ground", got.Bg)
	}

	// Smallest legal box, a box hanging off the edge, and degenerate boxes.
	c = New(4, 3, gnd)
	c.Box(Rect{2, 1, 4, 4}, light, gnd, "")
	wantRows(t, c, "    ", "  ┌─", "  │ ")
	c = New(3, 3, gnd)
	c.Box(Rect{0, 0, 1, 3}, light, gnd, "")
	c.Box(Rect{0, 0, 3, 1}, light, gnd, "")
	wantRows(t, c, "   ", "   ", "   ")
	c.Box(Rect{0, 0, 2, 2}, light, gnd, "")
	wantRows(t, c, "┌┐ ", "└┘ ", "   ")
}

func TestHRule(t *testing.T) {
	c := New(6, 1, gnd)
	c.HRule(1, 0, 3, "─", Style{Fg: brass})
	c.HRule(4, 0, 9, "=", gnd)
	wantRows(t, c, " ───==")
}

func TestOverlayIsOpaqueAndClipped(t *testing.T) {
	base := New(6, 3, gnd)
	base.Text(0, 1, "......", gnd)
	base.Text(0, 2, "......", gnd)
	part := New(3, 2, Style{Fg: ink, Bg: lift})
	part.Text(0, 0, "ab", gnd)
	base.Overlay(part, 1, 1)
	wantRows(t, base, "      ", ".ab ..", ".   ..")
	if got := base.At(1, 2); got.Bg != lift {
		t.Errorf("overlaid blank cell bg = %s, want the part's own %s (opaque)", got.Bg, lift)
	}

	// Hanging off every edge, and nil, must not panic.
	base.Overlay(part, -1, 0)
	base.Overlay(part, 5, 2)
	base.Overlay(part, 100, 100)
	base.Overlay(nil, 0, 0)
	if got := base.At(0, 0).Glyph; got != "b" {
		t.Errorf("a part overlaid at -1,0 should show its cell 1,0 at 0,0; got %q", got)
	}
}

func TestBlit(t *testing.T) {
	c := New(5, 2, gnd)
	p := NewPixels(5, 4)
	red, blue := theme.Color("#ff0000"), theme.Color("#0000ff")
	p.Set(0, 0, red)  // top only      -> ▀ red on ground
	p.Set(1, 1, blue) // bottom only   -> ▄ blue on ground
	p.Set(2, 0, red)  // both, equal   -> solid red
	p.Set(2, 1, red)
	p.Set(3, 0, red) // both, differ  -> ▀ red on blue
	p.Set(3, 1, blue)
	// column 4 untouched: transparent, cell must keep ground
	c.Blit(p, 0, 0)
	wantRows(t, c, "▀▄ ▀ ", "     ")
	check := func(x int, glyph string, fg, bg theme.Color) {
		t.Helper()
		if got := c.At(x, 0); got.Glyph != glyph || got.Fg != fg || got.Bg != bg {
			t.Errorf("cell %d = %q fg=%s bg=%s, want %q fg=%s bg=%s", x, got.Glyph, got.Fg, got.Bg, glyph, fg, bg)
		}
	}
	check(0, "▀", red, ground)
	check(1, "▄", blue, ground)
	check(2, " ", red, red)
	check(3, "▀", red, blue)
	check(4, " ", ink, ground)
}

func TestBlitOddHeightAndClipping(t *testing.T) {
	c := New(2, 2, gnd)
	p := NewPixels(3, 3)
	p.Rect(0, 0, 3, 3, "#ff0000")
	c.Blit(p, 1, 1) // hangs off the right and bottom; third pixel row is a lone top half
	if got := c.At(1, 1); got.Glyph != " " || got.Bg != "#ff0000" {
		t.Errorf("clipped blit cell = %+v", got)
	}
	c.Blit(nil, 0, 0)
	if p.Get(9, 9) != "" || p.Get(-1, 0) != "" {
		t.Error("Pixels.Get outside the layer must be transparent")
	}
	p.Set(-1, -1, "#fff000") // must not panic
}

func TestBlitDoesNothingOnAPlainCanvas(t *testing.T) {
	c := NewPlain(2, 1)
	p := NewPixels(2, 2)
	p.Rect(0, 0, 2, 2, "#ff0000")
	c.Blit(p, 0, 0)
	if c.String() != "  " {
		t.Fatalf("plain canvas after Blit = %q, want blank", c.String())
	}
}

func TestRectInset(t *testing.T) {
	if got := (Rect{2, 3, 10, 6}).Inset(1); got != (Rect{3, 4, 8, 4}) {
		t.Errorf("Inset = %+v", got)
	}
	if got := (Rect{0, 0, 3, 1}).Inset(2); !got.Empty() || got.W < 0 || got.H < 0 {
		t.Errorf("over-inset = %+v, want empty with non-negative size", got)
	}
}

func TestWindowSharesCellsAndClipsToItself(t *testing.T) {
	root := New(10, 5, gnd)
	w := root.Window(Rect{X: 2, Y: 1, W: 4, H: 3})
	if w.W() != 4 || w.H() != 3 {
		t.Fatalf("window size = %dx%d, want 4x3", w.W(), w.H())
	}
	if x, y := w.Origin(); x != 2 || y != 1 {
		t.Fatalf("Origin = %d,%d, want 2,1", x, y)
	}
	// Local coordinates; the overrun is clipped to the window, not the root.
	if end := w.Text(1, 0, "abcdefgh", gnd); end != 9 {
		t.Errorf("Text returned %d, want 9", end)
	}
	w.Text(-1, 1, "xyz", gnd)
	w.Text(0, 3, "below", gnd) // outside the window, inside the root
	w.Fill(Rect{X: 3, Y: 2, W: 9, H: 9}, Style{Fg: brass, Bg: lift})
	w.HRule(0, 2, 9, "=", gnd)
	wantRows(t, root,
		"          ",
		"   abc    ",
		"  yz      ",
		"  ====    ", // the Fill hit only in-window cells; HRule then ran to the window's edge
		"          ",
	)
	// The window is a view, not a copy.
	if got := root.At(3, 1).Glyph; got != "a" {
		t.Errorf("root cell 3,1 = %q, want a", got)
	}
	if root.At(2, 1).Glyph != " " || root.At(6, 1).Glyph != " " {
		t.Error("a window write leaked outside it")
	}
}

func TestWindowsNestAndOverlayAndSerialise(t *testing.T) {
	root := New(8, 4, gnd)
	outer := root.Window(Rect{X: 1, Y: 1, W: 6, H: 3})
	inner := outer.Window(Rect{X: 2, Y: 1, W: 9, H: 9}) // clamped to the outer window
	if inner.W() != 4 || inner.H() != 2 {
		t.Fatalf("nested window = %dx%d, want 4x2", inner.W(), inner.H())
	}
	if x, y := inner.Origin(); x != 3 || y != 2 {
		t.Fatalf("nested Origin = %d,%d, want 3,2", x, y)
	}
	part := New(2, 1, Style{Fg: ink, Bg: lift})
	part.Text(0, 0, "ok", gnd)
	inner.Overlay(part, 3, 1) // second cell hangs off the window edge
	inner.Text(0, 0, "hi", gnd)
	wantRows(t, root, "        ", "        ", "   hi   ", "      o ")
	empty := root.Window(Rect{X: 100, Y: 100, W: 3, H: 3})
	empty.Text(0, 0, "x", gnd)
	if empty.W() != 0 || empty.String() != "" {
		t.Errorf("an off-canvas window must be empty, got %dx%d %q", empty.W(), empty.H(), empty.String())
	}
	// A window serialises only itself.
	if got := stripSGR(outer.Window(Rect{X: 2, Y: 1, W: 2, H: 1}).String()); got != "hi" {
		t.Errorf("window String = %q, want hi", got)
	}
}

func TestWindowBlitAndPasteStayInside(t *testing.T) {
	root := New(6, 3, gnd)
	w := root.Window(Rect{X: 1, Y: 1, W: 3, H: 1})
	p := NewPixels(5, 4)
	p.Rect(0, 0, 5, 4, "#ff0000")
	w.Blit(p, 0, 0)
	w.Text(0, 0, "abcdef", gnd)
	w.Text(0, 1, "second", gnd)
	wantRows(t, root, "      ", " abc  ", "      ")
}

func TestWidthMatchesANSIStringWidthForPrintableText(t *testing.T) {
	for _, s := range []string{"", "plain", "┌──┐", "世界", "♞︎ x", "ünï"} {
		if got, want := Width(s), ansi.StringWidth(s); got != want {
			t.Errorf("Width(%q) = %d, ansi.StringWidth = %d", s, got, want)
		}
	}
	if Width("a\x1b[1mb\x1b[m") != 2 {
		t.Error("escape sequences must not count")
	}
}
