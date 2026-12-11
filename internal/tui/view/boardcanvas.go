package view

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// boardPainter draws a board onto a canvas. It resolves everything that is the
// same for all sixty-four squares once — the styles, the sprite palette — so a
// square costs a few table lookups and no allocation.
type boardPainter struct {
	cv     *canvas.Canvas
	v      BoardView
	a      theme.Appearance
	g      BoardGeometry
	cw, ch int
	styles canvas.Styles
	look   sprite.Look
}

// drawBoard paints the board block — rank labels down the left, eight rows of
// squares, file labels along the foot — with its top-left cell at x,y.
//
// Flipped is presentation only. Drawing iterates display positions and maps
// them to square indices; nothing outside this function and the hitbox
// registration beside it ever sees a flipped coordinate. A flipped board that
// leaks into move handling is the classic bug in a terminal chess client, and
// the mapping living in exactly one place is what prevents it.
//
// At the Large geometry on a coloured board the squares are pixel sprites;
// everywhere else a square is a fill with a figurine or a letter on it.
func drawBoard(cv *canvas.Canvas, x, y int, v BoardView, a theme.Appearance, g BoardGeometry) {
	p := boardPainter{
		cv: cv, v: v, a: a, g: g,
		cw: max(1, g.CellWidth), ch: max(1, g.CellHeight),
		styles: canvas.StylesFor(a.Chrome),
		look:   spriteLook(a),
	}
	for dr := 0; dr < 8; dr++ {
		rank := 7 - dr
		if v.Flipped {
			rank = dr
		}
		p.cv.Text(x, y+dr*p.ch+p.ch/2, string(rune('1'+rank)), p.styles.Dim)
		for dc := 0; dc < 8; dc++ {
			file := dc
			if v.Flipped {
				file = 7 - dc
			}
			p.square(x+RankGutter+dc*p.cw, y+dr*p.ch, SquareIndex(file, rank))
		}
	}
	for dc := 0; dc < 8; dc++ {
		file := dc
		if v.Flipped {
			file = 7 - dc
		}
		p.cv.Text(x+RankGutter+dc*p.cw+centreOffset(p.cw, 1), y+8*p.ch, string(files[file]), p.styles.Dim)
	}
}

// spriteLook is the sprite palette of an appearance's board.
func spriteLook(a theme.Appearance) sprite.Look { return sprite.LookOf(a.Board) }

// pixelSquares reports whether the geometry is big enough for sprites.
func (g BoardGeometry) pixelSquares() bool {
	return g.CellWidth >= sprite.Width && g.CellHeight >= sprite.Height
}

// centreOffset is where a w-column label starts inside a cw-column square:
// redesign/06's centring, biased lower/right on an even split, so a one-column
// glyph in a 6-wide square sits in column 3 and in a 4-wide one in column 2.
// The file legend uses the same formula, which is what keeps a letter under
// the middle of its file.
func centreOffset(cw, w int) int { return max(0, (cw-w+1)/2) }

// square draws one square with its top-left cell at x,y.
func (p *boardPainter) square(x, y, sq int) {
	piece := p.v.Board[sq].Piece
	light := squareIsLight(sq)
	st, cursor := stateOf(p.v, sq)

	switch p.a.SquareStyle() {
	case theme.SquareBracketed:
		p.bracketed(x, y, piece, st, light, cursor)
	case theme.SquareDotted:
		p.dotted(x, y, piece, st, light, cursor)
	default:
		if p.g.pixelSquares() {
			p.pixel(x, y, piece, st, light, cursor)
		} else {
			p.tinted(x, y, piece, st, light, cursor)
		}
	}
}

// pixel draws a Large square as a sprite. The state tints the square; the
// marks (dot, notches) sit on top of it. A capture is notches, not a wash, so
// the piece keeps its square's colour.
func (p *boardPainter) pixel(x, y int, piece Piece, st squareState, light, cursor bool) {
	var marks sprite.Marks
	switch {
	case st == stateLegal && piece.IsEmpty():
		marks |= sprite.Dot
	case st == stateLegal:
		marks |= sprite.Capture
	case st == stateSelected:
		marks |= sprite.Selected
	}
	if cursor {
		marks |= sprite.Cursor
	}
	sprite.Draw(p.cv, x, y, sprite.Square{
		Bg:      stateColor(p.a, st, light, false),
		Piece:   sprite.Piece(piece),
		Marks:   marks,
		Letters: true,
	}, p.look)
}

// glyphFor is what the centre of a figurine or letter square shows and the
// colour it is drawn in: the man, a dot on an empty legal destination, or
// nothing.
func (p *boardPainter) glyphFor(piece Piece, st squareState, bg theme.Color) (string, theme.Color) {
	switch {
	case !piece.IsEmpty():
		white := piece.Color() == White
		return p.a.Piece(int(piece.Type()), white), p.a.PieceColor(white)
	case st == stateLegal:
		// An empty legal destination shows a dot, so where you may go reads at
		// a glance rather than only as a tint.
		return p.a.Chrome.Glyph("dot"), legalDotInk(p.a, bg)
	}
	return "", p.a.Chrome.Dim
}

// tinted draws a square of a coloured board below the sprite size: the whole
// square filled with its state's colour and the glyph on the middle row. The
// cursor is a pair of brackets at the square's edges on that row, never
// reverse video: inverting swaps the piece and square colours, which paints a
// bright band across the square and hides the piece.
func (p *boardPainter) tinted(x, y int, piece Piece, st squareState, light, cursor bool) {
	bg := stateColor(p.a, st, light, !piece.IsEmpty())
	glyph, fg := p.glyphFor(piece, st, bg)
	p.cv.Fill(canvas.Rect{X: x, Y: y, W: p.cw, H: p.ch}, canvas.Style{Fg: fg, Bg: bg})

	mid := y + p.ch/2
	if glyph != "" {
		p.cv.Text(x+centreOffset(p.cw, 1), mid, glyph, canvas.Style{Fg: fg, Bg: bg})
	}
	if cursor {
		ink := canvas.Style{Fg: cursorInk(p.a, bg), Bg: bg, Attr: canvas.Bold}
		p.cv.Text(x, mid, "[", ink)
		p.cv.Text(x+p.cw-1, mid, "]", ink)
	}
}

// bracketed draws a square for a board that must survive with no colour: frame
// characters carry every state, and the cursor is reverse video on the middle
// row, the one emphasis a colourless terminal has.
func (p *boardPainter) bracketed(x, y int, piece Piece, st squareState, light, cursor bool) {
	glyph, _ := p.glyphFor(piece, st, "")
	l, r := markers(st, light)
	for row := 0; row < p.ch; row++ {
		mid := strings.Repeat(" ", max(0, p.cw-2))
		var attr canvas.Attr
		if row == p.ch/2 {
			mid = centred(glyph, max(0, p.cw-2))
			if cursor {
				attr = canvas.Reverse
			}
		}
		p.cv.Text(x, y+row, l+mid+r, canvas.Style{Attr: attr})
	}
}

// dotted draws a square for a board with no backgrounds: frame characters
// mark the states, and an empty dark square keeps a dot so the grid stays
// readable without them.
func (p *boardPainter) dotted(x, y int, piece Piece, st squareState, light, cursor bool) {
	glyph, fg := p.glyphFor(piece, st, "")
	for row := 0; row < p.ch; row++ {
		centre := row == p.ch/2
		var attr canvas.Attr
		if centre && cursor {
			attr = canvas.Reverse
		}
		body := canvas.Style{Fg: fg, Attr: attr}
		if st == stateBase {
			text := " "
			if centre {
				text = glyph
				if text == "" && !light {
					text = "·"
				} else if text == "" {
					text = " "
				}
			}
			p.cv.Text(x, y+row, centred(text, p.cw), body)
			continue
		}
		l, r := markers(st, light)
		mid := strings.Repeat(" ", max(0, p.cw-2))
		if centre {
			mid = centred(glyph, max(0, p.cw-2))
		}
		frame := canvas.Style{Fg: stateAccent(p.a, st)}
		p.cv.Text(x, y+row, l, frame)
		p.cv.Text(x+1, y+row, mid, body)
		p.cv.Text(x+p.cw-1, y+row, r, frame)
	}
}

// centred pads s to exactly w display columns, biased lower/right on an even
// split like centreOffset.
func centred(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := ansi.StringWidth(s)
	if sw >= w {
		return s
	}
	left := centreOffset(w, sw)
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", w-sw-left)
}
