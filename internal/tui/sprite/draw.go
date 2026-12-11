package sprite

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Marks are the overlays a square can carry on top of its piece. They are
// independent flags because the board's own precedence decides which of them
// apply; this package only knows how to draw each.
type Marks uint8

const (
	// Dot is the centre dot of an empty legal destination. It is ignored on an
	// occupied square, which shows Capture instead.
	Dot Marks = 1 << iota
	// Capture is dark corner notches: a legal destination with a man on it.
	Capture
	// Selected is brass corner notches: the piece that is picked up.
	Selected
	// Cursor is white corner notches, drawn after every other mark so it
	// always wins a corner both want.
	Cursor
)

// shadeGrey is how far Shade pulls its darkened colour toward the grey of the
// same brightness.
const shadeGrey = 0.9

// Shade is the colour the dot and the capture notches are drawn in: the
// square darkened 38%, which reads on a light and a dark square alike and on
// every tint, and mostly desaturated.
//
// The desaturation is for terminals with 256 colours, which is what most SSH
// clients get. A dark brown has no cell of its own in that palette and lands on
// whichever of olive, maroon or rose is nearest, so a dot on a walnut square
// came out green; a near-grey lands on the grey ramp, a neutral dot on every
// square, and in truecolor reads as the square's own shadow all the same.
func Shade(bg theme.Color) theme.Color {
	dark := theme.Mix(bg, "#000000", 0.38)
	r, g, b, ok := dark.RGB()
	if !ok {
		return dark
	}
	grey := uint8(0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b) + 0.5)
	return theme.Mix(dark, theme.RGBColor(grey, grey, grey), shadeGrey)
}

// Square is one 6x3 square to draw.
type Square struct {
	// Bg is the square's colour with its state tint already applied.
	Bg    theme.Color
	Piece Piece
	Marks Marks
	// Letters stamps the SAN letter on the piece and moves the sprite one
	// sub-pixel right to centre it.
	Letters bool
}

// Draw paints sq with its top-left cell at x,y on cv.
//
// Every cell of the square is written, so nothing underneath survives. A
// piece's cells all share one foreground and one background, which keeps the
// serialised frame to one colour change per square. The letter, the dot and
// the notches are the only cells that differ.
//
// Marks only ever paint cells the piece left empty, so a notch can never hide
// part of a piece. A plain canvas has no colour to carry any of this, so Draw
// leaves it alone: plain mode draws squares as text.
func Draw(cv *canvas.Canvas, x, y int, sq Square, look Look) {
	if cv.Plain() {
		return
	}
	var mask *cellMask
	fg, ink := look.White, look.Black
	if sq.Piece != None {
		shift := 0
		if sq.Letters {
			shift = 1
		}
		mask = &masks[shift][sq.Piece.Kind()]
		fg, ink = look.fill(sq.Piece.White()), look.ink(sq.Piece.White())
	}

	for r := 0; r < Height; r++ {
		for c := 0; c < Width; c++ {
			var q canvas.Quad
			if mask != nil {
				q = mask[r][c]
			}
			cv.PutQuad(x+c, y+r, q, fg, sq.Bg)
		}
	}

	if sq.Marks&Dot != 0 && mask == nil {
		cv.Text(x+Width/2-1, y+Height/2, "▐▌", canvas.Style{Fg: Shade(sq.Bg), Bg: sq.Bg})
	}
	notches := func(col theme.Color) {
		for _, n := range [...]struct {
			c, r int
			q    canvas.Quad
		}{
			{0, 0, canvas.QuadTL}, {Width - 1, 0, canvas.QuadTR},
			{0, Height - 1, canvas.QuadBL}, {Width - 1, Height - 1, canvas.QuadBR},
		} {
			if mask == nil || mask[n.r][n.c] == 0 {
				cv.PutQuad(x+n.c, y+n.r, n.q, col, sq.Bg)
			}
		}
	}
	if sq.Marks&Capture != 0 {
		notches(Shade(sq.Bg))
	}
	if sq.Marks&Selected != 0 {
		notches(look.Selected)
	}
	if sq.Marks&Cursor != 0 {
		notches(CursorInk)
	}

	if sq.Letters && sq.Piece != None {
		if l := sq.Piece.Kind().Letter(); l != 0 {
			cv.Put(x+Width/2, y+Height/2, string(l), canvas.Style{Fg: ink, Bg: fg, Attr: canvas.Bold})
		}
	}
}
