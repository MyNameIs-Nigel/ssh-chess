package canvas

import "github.com/mynameis-nigel/ssh-chess/internal/tui/theme"

// Quad is a 2x2 sub-pixel pattern for one cell, one bit per quadrant. It is
// the unit of pixel art that needs more horizontal detail than the half block
// gives: a cell shows a foreground in the quadrants that are set and the
// background in the rest, so two colours per cell, four pixels per cell.
type Quad uint8

// The quadrants, as bits of a Quad.
const (
	QuadTL Quad = 1 << (3 - iota)
	QuadTR
	QuadBL
	QuadBR
)

// QuadFull is every quadrant: a solid cell.
const QuadFull = QuadTL | QuadTR | QuadBL | QuadBR

// quadGlyphs is the block-element glyph for each pattern, indexed by Quad:
// bit 3 top-left, bit 2 top-right, bit 1 bottom-left, bit 0 bottom-right.
var quadGlyphs = [16]string{
	" ", "▗", "▖", "▄", "▝", "▐", "▞", "▟",
	"▘", "▚", "▌", "▙", "▀", "▜", "▛", "█",
}

// QuadOf builds a Quad from its four pixels.
func QuadOf(tl, tr, bl, br bool) Quad {
	var q Quad
	for _, p := range []struct {
		on  bool
		bit Quad
	}{{tl, QuadTL}, {tr, QuadTR}, {bl, QuadBL}, {br, QuadBR}} {
		if p.on {
			q |= p.bit
		}
	}
	return q
}

// Glyph is the block element that draws q: " " for none, "█" for all four.
func (q Quad) Glyph() string { return quadGlyphs[q&QuadFull] }

// PutQuad draws one cell of quadrant pixels: fg where q is set, bg elsewhere.
//
// Every pattern, even the blank and the solid, is written as its glyph with
// the same fg and bg rather than as a space on a swapped background. That is
// deliberate: a run of cells that differ only in their pattern then shares one
// style, so the serialiser writes one colour change for a whole sprite instead
// of one per cell.
func (c *Canvas) PutQuad(x, y int, q Quad, fg, bg theme.Color) {
	c.put(x, y, q.Glyph(), Style{Fg: fg, Bg: bg})
}

// Put writes one glyph into one cell without parsing it. The caller
// guarantees glyph is exactly one display column; use Text for anything it has
// not already measured. It is the fast path for pixel art, which draws
// thousands of known-width block elements per frame.
func (c *Canvas) Put(x, y int, glyph string, st Style) { c.put(x, y, glyph, st) }
