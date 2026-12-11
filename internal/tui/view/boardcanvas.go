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
	legend := y + 8*p.ch
	if g.Grid {
		p.closeGrid(x+RankGutter, y)
		legend++
	}
	for dc := 0; dc < 8; dc++ {
		file := dc
		if v.Flipped {
			file = 7 - dc
		}
		p.cv.Text(x+RankGutter+dc*p.cw+centreOffset(p.cw, 1), legend, string(files[file]), p.styles.Dim)
	}
}

// closeGrid draws the column to the right of the h-file and the row under rank
// 1 that close an ASCII grid, with x,y the top-left of the squares.
func (p *boardPainter) closeGrid(x, y int) {
	rule := canvas.Style{Attr: canvas.Faint}
	right := x + 8*p.cw
	for dr := 0; dr < 8; dr++ {
		p.cv.Text(right, y+dr*p.ch, "+", rule)
		for row := 1; row < p.ch; row++ {
			p.cv.Text(right, y+dr*p.ch+row, "|", rule)
		}
	}
	bottom := y + 8*p.ch
	for dc := 0; dc < 8; dc++ {
		p.cv.Text(x+dc*p.cw, bottom, "+"+strings.Repeat("-", p.cw-1), rule)
	}
	p.cv.Text(right, bottom, "+", rule)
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

// plainMarks are the two cells that flank a man in the plain board, by state:
// every state is distinct with no colour, as text.
//
//	selected  (N)     check  !K!     capture  <p>
//	last move =r=     legal empty  *     base  (nothing)
//
// The cursor is not a state of its own: it is reverse video over the square's
// interior, whatever else the square is.
func plainMarks(st squareState, occupied bool) (l, r string) {
	switch st {
	case stateCheck:
		return "!", "!"
	case stateSelected:
		return "(", ")"
	case stateLegal:
		if occupied {
			return "<", ">"
		}
	case stateLastMove:
		return "=", "="
	}
	return " ", " "
}

// bracketed draws a square for a board that must survive with no colour.
//
// Where a square is two rows tall it is a cell of an ASCII grid, so the lines
// carry the checker and the board reads like a diagram:
//
//	+-----+-----        a plain square, and a dark empty one
//	|  r  |  .  |
//	|     |     |
//
// Light squares are blank and an empty dark square has a centred dot. A
// one-row square has no room for lines: dark squares are flanked by colons
// instead. States are the marks plainMarks gives, in the cells beside the man,
// and the cursor is reverse video over everything inside the lines.
func (p *boardPainter) bracketed(x, y int, piece Piece, st squareState, light, cursor bool) {
	glyph, _ := p.glyphFor(piece, st, "")
	empty := piece.IsEmpty()
	l, r := plainMarks(st, !empty)
	centre := glyph
	switch {
	case st == stateLegal && empty:
		centre = "*"
	case centre == "":
		centre = " "
	}
	var attr canvas.Attr
	switch st {
	case stateCheck, stateSelected, stateLastMove:
		attr = canvas.Bold
	}
	reverse := canvas.Attr(0)
	if cursor {
		reverse = canvas.Reverse
	}

	if !p.g.Grid {
		if st == stateBase && !light {
			l, r = ":", ":"
		}
		p.cv.Text(x, y, centred(l+centre+r, p.cw), canvas.Style{Attr: attr | reverse})
		return
	}

	rule := canvas.Style{Attr: canvas.Faint}
	p.cv.Text(x, y, "+"+strings.Repeat("-", p.cw-1), rule)
	inner := p.cw - 1
	for row := 1; row < p.ch; row++ {
		p.cv.Text(x, y+row, "|", rule)
		cells := []rune(strings.Repeat(" ", inner))
		if row == p.ch/2 {
			at := centreOffset(p.cw, 1) - 1
			if st == stateBase && !light && empty {
				centre = "."
			}
			cells[at-1], cells[at+1] = []rune(l)[0], []rune(r)[0]
			cells[at] = []rune(centre)[0]
		}
		p.cv.Text(x+1, y+row, string(cells), canvas.Style{Attr: attr | reverse})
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
