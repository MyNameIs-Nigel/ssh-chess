package view

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Tokens are pieces used as pictures rather than as men on a board: a bot is a
// pawn, a knight, a bishop or a queen; a side is a king. They are the board's
// own sprites on a board square, so they look like the board the player will
// meet, and where there is no pixel art to draw them with they are a letter in
// a small box, which says the same thing.

// tokenArt reports whether tokens can be pixel sprites: only on a canvas with
// colour and a board theme with squares to put them on.
func tokenArt(cv *canvas.Canvas, a theme.Appearance) bool {
	return !cv.Plain() && a.SquareStyle() == theme.SquareTinted
}

// tokenSquare is the square a token stands on: the one that shows its side
// best, the dark for a white piece and the light for a black one.
func tokenSquare(a theme.Appearance, p sprite.Piece) theme.Color {
	if p.White() {
		return a.Board.DarkSquare
	}
	return a.Board.LightSquare
}

// pieceLetter is a piece's letter as the plain tokens write it: capitals for
// White, lower case for Black, and P for the pawn, which the sprites leave
// unmarked.
func pieceLetter(p sprite.Piece) string {
	l := "KQRBNP"[p.Kind()]
	if !p.White() {
		l += 'a' - 'A'
	}
	return string(l)
}

// drawToken paints a token sprite, sprite.Width by sprite.Height cells, with its
// top-left at x,y, and its marks (the notches that show focus) over it. Where
// there is no art it draws the plain stand-in in the same footprint.
func drawToken(cv *canvas.Canvas, a theme.Appearance, x, y int, p sprite.Piece, marks sprite.Marks) {
	if tokenArt(cv, a) {
		sprite.Draw(cv, x, y, sprite.Square{Bg: tokenSquare(a, p), Piece: p, Letters: true, Marks: marks}, spriteLook(a))
		return
	}
	drawPlainToken(cv, a, x, y, p, marks != 0)
}

// plainTokenWidth is the width of the stand-in for a token sprite.
const plainTokenWidth = 5

// drawPlainToken draws a piece as its letter in a three-row box:
//
//	┌───┐
//	│ B │
//	└───┘
func drawPlainToken(cv *canvas.Canvas, a theme.Appearance, x, y int, p sprite.Piece, bold bool) {
	t := a.Chrome
	s := canvas.StylesFor(t)
	edge := s.Line
	if bold {
		edge = s.Accent
	}
	cv.Box(canvas.Rect{X: x, Y: y, W: plainTokenWidth, H: sprite.Height}, t.Border, edge, "")
	letter := s.Ink
	letter.Attr |= canvas.Bold
	cv.Text(x+2, y+1, pieceLetter(p), letter)
}

// drawMiniToken draws a one-row token, three cells wide, and returns its
// width: the letter on the board's square, or in brackets without colour.
func drawMiniToken(cv *canvas.Canvas, a theme.Appearance, x, y int, p sprite.Piece) int {
	st := canvas.Style{Attr: canvas.Bold}
	open, shut := " ", " "
	if tokenArt(cv, a) {
		look := spriteLook(a)
		st.Fg, st.Bg = look.White, tokenSquare(a, p)
		if !p.White() {
			st.Fg = look.Black
		}
	} else {
		open, shut = "[", "]"
		if !cv.Plain() {
			st.Fg = a.Chrome.Ink
		}
	}
	cv.Text(x, y, open, st)
	cv.Text(x+1, y, pieceLetter(p), st)
	cv.Text(x+2, y, shut, st)
	return 3
}
