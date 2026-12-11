package canvas

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"
)

func TestQuadGlyphTable(t *testing.T) {
	cases := []struct {
		q    Quad
		want string
	}{
		{0, " "},
		{QuadTL, "▘"}, {QuadTR, "▝"}, {QuadBL, "▖"}, {QuadBR, "▗"},
		{QuadTL | QuadTR, "▀"}, {QuadBL | QuadBR, "▄"},
		{QuadTL | QuadBL, "▌"}, {QuadTR | QuadBR, "▐"},
		{QuadTL | QuadBR, "▚"}, {QuadTR | QuadBL, "▞"},
		{QuadFull &^ QuadTL, "▟"}, {QuadFull &^ QuadTR, "▙"},
		{QuadFull &^ QuadBL, "▜"}, {QuadFull &^ QuadBR, "▛"},
		{QuadFull, "█"},
	}
	seen := map[string]bool{}
	for _, c := range cases {
		if got := c.q.Glyph(); got != c.want {
			t.Errorf("Quad(%04b).Glyph() = %q, want %q", c.q, got, c.want)
		}
		seen[c.want] = true
	}
	if len(seen) != 16 {
		t.Errorf("the table covers %d distinct glyphs, want all 16 patterns", len(seen))
	}
	if got := QuadOf(true, false, false, true); got != QuadTL|QuadBR {
		t.Errorf("QuadOf(tl, br) = %04b", got)
	}
}

// Every quadrant glyph must be one column wide in the width table the canvas
// itself uses, or a sprite row shears.
func TestQuadGlyphsAreOneColumn(t *testing.T) {
	for q := Quad(0); q <= QuadFull; q++ {
		if w := ansi.StringWidth(q.Glyph()); w != 1 {
			t.Errorf("Quad(%04b) glyph %q is %d columns", q, q.Glyph(), w)
		}
	}
}

func TestPutQuadSharesOneStyleAcrossPatterns(t *testing.T) {
	c := New(4, 1, gnd)
	for x, q := range []Quad{0, QuadFull, QuadTL | QuadBR, QuadTR} {
		c.PutQuad(x, 0, q, brass, lift)
	}
	if got := strings.Count(c.String(), "\x1b["); got != 2 {
		t.Errorf("four patterns in one colour pair wrote %d escape sequences, want one opening and one closing: %q", got, c.String())
	}
	if cell := c.At(1, 0); cell.Glyph != "█" || cell.Fg != brass || cell.Bg != lift {
		t.Errorf("solid cell = %+v", cell)
	}
}

func TestPutQuadAndPutClipAtTheEdges(t *testing.T) {
	c := New(2, 1, gnd)
	c.PutQuad(-1, 0, QuadFull, brass, lift)
	c.PutQuad(2, 0, QuadFull, brass, lift)
	c.PutQuad(0, 1, QuadFull, brass, lift)
	c.Put(5, 5, "x", Style{})
	wantRows(t, c, "  ")
}

func TestPutKeepsTheBackgroundWhenNoneIsGiven(t *testing.T) {
	c := New(1, 1, Style{Fg: ink, Bg: lift})
	c.Put(0, 0, "█", Style{Fg: brass})
	if got := c.At(0, 0); got.Glyph != "█" || got.Fg != brass || got.Bg != lift {
		t.Errorf("Put = %+v, want brass on the existing lift", got)
	}
}
