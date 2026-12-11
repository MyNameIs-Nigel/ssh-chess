// Package canvas is a fixed grid of styled terminal cells: the one surface
// every GAMBIT frame is painted on before it becomes a string.
//
// It exists to make three classes of bug unrepresentable. A frame assembled by
// joining styled strings leaves whatever the joins forgot to paint — a gutter
// between two cards, the margin beside a centred panel — showing the player's
// own terminal background. A canvas starts as a full grid of ground-coloured
// cells, so there is nothing left to forget. Width arithmetic done on
// strings drifts from the arithmetic done on the layout; a canvas is addressed
// in cells, so a rectangle is the rectangle it was asked to be. And a style
// run that is never closed bleeds into the next line; the serialiser closes
// every row itself.
//
// A canvas is pure data. It imports no Bubble Tea and does no I/O; the only
// thing it knows about the rest of the program is theme.Color, the one colour
// type, so a cell's colour and a theme token are the same value.
//
// # Cells
//
// A cell holds exactly one display column: a single-width glyph (a grapheme
// cluster whose width is 1, so a base character with its variation selector
// still counts), a foreground, a background, and the attributes Bold, Faint
// and Reverse. A glyph wider than one column is replaced by one '?' per column
// it would have taken — the layout that measured it with ansi.StringWidth
// stays aligned, and the damage is visible rather than a sheared row.
//
// # Colour
//
// The empty theme.Color means "no colour of my own". When drawing, an empty
// Fg is the canvas's ground ink and an empty Bg is transparent: the cell keeps
// the background that is already there. That is what lets text sit on a card's
// fill without every call repeating the fill colour.
//
// A plain canvas (NewPlain, or any theme with ASCIIOnly set) discards colour
// when it serialises and emits only bold, faint and reverse. That is the
// accessibility path: the same drawing code produces the colourless frame.
//
// # Pixel layers
//
// Pixels is a grid of colours (or transparent) blitted two rows per cell with
// the half blocks. The same storage is meant to feed a 2x2 quadrant blit when
// the piece sprites arrive; nothing in the current API assumes a cell is
// exactly two pixels tall except Blit itself.
package canvas

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Attr is a set of text attributes.
type Attr uint8

// The attributes a cell can carry. They are all a terminal can show with no
// colour at all, which is why they are the whole set.
const (
	Bold Attr = 1 << iota
	Faint
	Reverse
)

// Style is a cell's colours and attributes. The zero value is "terminal
// default, no attributes".
type Style struct {
	Fg, Bg theme.Color
	Attr   Attr
}

// Cell is one grid position. Glyph is always exactly one display column.
type Cell struct {
	Glyph string
	Style
}

// Rect is a rectangle of cells.
type Rect struct{ X, Y, W, H int }

// Inset shrinks r by n cells on every side. It never returns a negative size.
func (r Rect) Inset(n int) Rect {
	return Rect{r.X + n, r.Y + n, max(0, r.W-2*n), max(0, r.H-2*n)}
}

// Empty reports whether r has no cells.
func (r Rect) Empty() bool { return r.W <= 0 || r.H <= 0 }

// Canvas is a w-by-h grid of cells. The zero value is a 0x0 canvas on which
// every operation is a no-op.
//
// A canvas may be a window onto part of another (Window): it shares the
// parent's cells, addresses them from its own 0,0, and clips every write to
// its own bounds, so a region of a screen can be drawn with local coordinates
// and cannot touch anything outside itself.
type Canvas struct {
	w, h   int
	cells  []Cell
	stride int // width of the root canvas whose cells these are
	ox, oy int // this canvas's top-left within the root
	ground Style
	plain  bool
}

// idx is the position of local cell x,y in the shared cell slice.
func (c *Canvas) idx(x, y int) int { return (c.oy+y)*c.stride + c.ox + x }

// New returns a w-by-h canvas with every cell a blank in ground. ground.Fg is
// also the ink that text drawn with no foreground of its own takes.
func New(w, h int, ground Style) *Canvas {
	w, h = max(0, w), max(0, h)
	c := &Canvas{w: w, h: h, cells: make([]Cell, w*h), stride: w, ground: ground}
	for i := range c.cells {
		c.cells[i] = Cell{Glyph: " ", Style: ground}
	}
	return c
}

// NewPlain returns a canvas that serialises without any colour.
func NewPlain(w, h int) *Canvas {
	c := New(w, h, Style{})
	c.plain = true
	return c
}

// Window returns a canvas over the part of c inside r (clamped to c), sharing
// c's cells: drawing on it draws on c, in coordinates local to r and clipped to
// it. No cells are copied. Windows nest. A window that falls outside c is
// empty.
func (c *Canvas) Window(r Rect) *Canvas {
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, c.w), min(r.Y+r.H, c.h)
	w, h := max(0, x1-x0), max(0, y1-y0)
	return &Canvas{w: w, h: h, cells: c.cells, stride: c.stride,
		ox: c.ox + x0, oy: c.oy + y0, ground: c.ground, plain: c.plain}
}

// Origin is where this canvas's top-left cell sits in the root canvas it is a
// window of: the screen position, for a window onto a whole frame.
func (c *Canvas) Origin() (x, y int) { return c.ox, c.oy }

// NewLike returns a blank w-by-h canvas with c's ground and colour mode, for
// drawing a part that is then placed with Overlay.
func (c *Canvas) NewLike(w, h int) *Canvas {
	n := New(w, h, c.ground)
	n.plain = c.plain
	return n
}

// W is the width in cells.
func (c *Canvas) W() int { return c.w }

// H is the height in cells.
func (c *Canvas) H() int { return c.h }

// Plain reports whether the canvas discards colour when serialising.
func (c *Canvas) Plain() bool { return c.plain }

// Ground is the style blank cells take.
func (c *Canvas) Ground() Style { return c.ground }

// At returns the cell at x,y, or the zero Cell outside the canvas.
func (c *Canvas) At(x, y int) Cell {
	if !c.in(x, y) {
		return Cell{}
	}
	return c.cells[c.idx(x, y)]
}

func (c *Canvas) in(x, y int) bool { return x >= 0 && y >= 0 && x < c.w && y < c.h }

// put writes one glyph, applying the colour rules in the package comment.
func (c *Canvas) put(x, y int, glyph string, st Style) {
	if !c.in(x, y) {
		return
	}
	cell := &c.cells[c.idx(x, y)]
	cell.Glyph = glyph
	cell.Attr = st.Attr
	cell.Fg = st.Fg
	if cell.Fg == "" {
		cell.Fg = c.ground.Fg
	}
	if st.Bg != "" {
		cell.Bg = st.Bg
	}
}

// Fill replaces every cell of r with a blank in st. Unlike Text it overwrites
// the background even when st.Bg is empty, so Fill(r, Style{}) clears a region
// back to the terminal default; use FillBG to recolour without erasing.
func (c *Canvas) Fill(r Rect, st Style) {
	for y := max(r.Y, 0); y < min(r.Y+r.H, c.h); y++ {
		for x := max(r.X, 0); x < min(r.X+r.W, c.w); x++ {
			c.cells[c.idx(x, y)] = Cell{Glyph: " ", Style: st}
		}
	}
}

// FillBG sets the background of every cell of r and leaves glyphs and
// foregrounds alone.
func (c *Canvas) FillBG(r Rect, bg theme.Color) {
	for y := max(r.Y, 0); y < min(r.Y+r.H, c.h); y++ {
		for x := max(r.X, 0); x < min(r.X+r.W, c.w); x++ {
			c.cells[c.idx(x, y)].Bg = bg
		}
	}
}

// Text writes s from x,y rightward and returns the column after its last
// cell, counting columns that fell outside the canvas, so a caller can chain
// segments without caring about clipping. Newlines and escape sequences in s
// are not interpreted: control characters are dropped.
func (c *Canvas) Text(x, y int, s string, st Style) int {
	if y < 0 || y >= c.h {
		return x + Width(s)
	}
	forEachCluster(s, func(glyph string, w int) {
		if w == 1 {
			c.put(x, y, glyph, st)
			x++
			return
		}
		for i := 0; i < w; i++ {
			c.put(x+i, y, "?", st)
		}
		x += w
	})
	return x
}

// TextRight writes s so that it ends just before column xr, and returns the
// column it started at.
func (c *Canvas) TextRight(xr, y int, s string, st Style) int {
	x := xr - Width(s)
	c.Text(x, y, s, st)
	return x
}

// TextCentred writes s centred in the w columns starting at x. When the
// leftover is odd the extra column goes to the right, matching the integer
// division every other centring in the program uses.
func (c *Canvas) TextCentred(x, y, w int, s string, st Style) {
	c.Text(x+max(0, (w-Width(s))/2), y, s, st)
}

// HRule draws a w-column run of glyph.
func (c *Canvas) HRule(x, y, w int, glyph string, st Style) {
	for i := 0; i < w; i++ {
		c.put(x+i, y, glyph, st)
	}
}

// Box draws a border around r with the border set b in st, first filling r
// with fill's background when fill is set. A rectangle under 2x2 has no
// interior to bound and is skipped.
func (c *Canvas) Box(r Rect, b theme.BorderSet, st Style, fill theme.Color) {
	if r.W < 2 || r.H < 2 {
		return
	}
	if fill != "" {
		c.Fill(r, Style{Fg: c.ground.Fg, Bg: fill})
	}
	right, bottom := r.X+r.W-1, r.Y+r.H-1
	c.HRule(r.X+1, r.Y, r.W-2, b.H, st)
	c.HRule(r.X+1, bottom, r.W-2, b.H, st)
	for y := r.Y + 1; y < bottom; y++ {
		c.put(r.X, y, b.V, st)
		c.put(right, y, b.V, st)
	}
	c.put(r.X, r.Y, b.TL, st)
	c.put(right, r.Y, b.TR, st)
	c.put(r.X, bottom, b.BL, st)
	c.put(right, bottom, b.BR, st)
}

// Overlay copies every cell of src onto c with src's top-left at x,y,
// replacing what was there and clipping at c's edges. src is opaque: it is
// how a dialog or a card drawn on its own canvas is placed.
func (c *Canvas) Overlay(src *Canvas, x, y int) {
	if src == nil {
		return
	}
	for sy := 0; sy < src.h; sy++ {
		dy := y + sy
		if dy < 0 || dy >= c.h {
			continue
		}
		for sx := 0; sx < src.w; sx++ {
			dx := x + sx
			if dx < 0 || dx >= c.w {
				continue
			}
			c.cells[c.idx(dx, dy)] = src.cells[src.idx(sx, sy)]
		}
	}
}

// Width is the number of cells Text would use for s: its display width, with
// control characters and escape sequences counting for nothing.
func Width(s string) int {
	n := 0
	forEachCluster(s, func(_ string, w int) { n += w })
	return n
}

// forEachCluster calls f for each printable grapheme cluster of s with its
// display width (>= 1). Escape sequences and control characters are skipped.
func forEachCluster(s string, f func(glyph string, w int)) {
	// ASCII fast path: nearly every string drawn is printable ASCII.
	i := 0
	for i < len(s) {
		b := s[i]
		if b >= 0x20 && b < 0x7f {
			f(s[i:i+1], 1)
			i++
			continue
		}
		break
	}
	if i == len(s) {
		return
	}
	var state byte
	for i < len(s) {
		b := s[i]
		if b >= 0x20 && b < 0x7f && state == 0 {
			f(s[i:i+1], 1)
			i++
			continue
		}
		seq, w, n, st := ansi.DecodeSequence(s[i:], state, nil)
		state = st
		i += n
		if w > 0 && !strings.HasPrefix(seq, "\x1b") {
			f(seq, w)
		}
	}
}
