package view

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// SpriteSheetView is the piece sheet: nothing to configure. It exists so the
// sheet is a screen like the others, rendered through the same Render
// dispatch and the same totality tests.
type SpriteSheetView struct{}

// The squares the sheet draws on, a1 (dark) and b1 (light), and the geometry
// it draws at: the one the sprites belong to.
const (
	sheetDark  = 0
	sheetLight = 1
)

// stateExample is one square state the sheet shows, and how to set a board up
// to be in it.
type stateExample struct {
	label string
	piece Piece
	set   func(v *BoardView, sq int)
}

// stateExamples are the states of a Large square: every overlay the board can
// draw, each on a man where it applies and on an empty square where it does.
var stateExamples = []stateExample{
	{"selected", WhiteKnight, func(v *BoardView, sq int) { v.Selected = sq }},
	{"legal", Empty, func(v *BoardView, sq int) { v.LegalTo = []int{sq} }},
	{"capture", BlackPawn, func(v *BoardView, sq int) { v.LegalTo = []int{sq} }},
	{"last move", WhiteBishop, func(v *BoardView, sq int) { v.LastTo = sq }},
	{"check", BlackKing, func(v *BoardView, sq int) { v.CheckAt = sq }},
	{"cursor", BlackQueen, func(v *BoardView, sq int) { v.Cursor = sq }},
	{"sel + cursor", WhiteRook, func(v *BoardView, sq int) { v.Selected, v.Cursor = sq, sq }},
}

// RenderSpriteSheet draws every man on both square colours and every square
// state on both, through exactly the code the board draws with. It is the
// reference for what a piece set looks like, and what a player of one with
// colour vision that tells brass from walnut apart will and will not see.
func RenderSpriteSheet(v SpriteSheetView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintSpriteSheet(v, a, w, h, reg...).String()
}

// PaintSpriteSheet is RenderSpriteSheet as a Frame.
func PaintSpriteSheet(_ SpriteSheetView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	optionalRegistry(reg)
	if !Fits(w, h) {
		return resizeFrame(a, w, h)
	}
	f := newFrame(a, w, h)
	cv := f.cv
	s := canvas.StylesFor(a.Look)
	cw := contentWidth(w)
	ox := (w - cw) / 2
	component.DrawBand(cv, a.Look, component.Band{Right: "pieces"}, canvas.Rect{X: ox, W: cw, H: 1})

	g := LargeBoardGeometry()
	painter := func(v BoardView) *boardPainter {
		return &boardPainter{
			cv: cv, v: v, a: a, g: g, cw: g.CellWidth, ch: g.CellHeight,
			styles: s, look: spriteLook(a),
		}
	}
	// piece draws one man on the dark or light square.
	piece := func(x, y int, p Piece, light bool, set func(*BoardView, int)) {
		sq := sheetDark
		if light {
			sq = sheetLight
		}
		v := NewBoardView()
		v.Board[sq].Piece = p
		if set != nil {
			set(&v, sq)
		}
		painter(v).square(x, y, sq)
	}

	x0, step := ox+gameplayMargin, sheetSquareStep
	cv.Text(x0, 2, "MEN", s.Subtle)
	for i, k := range []PieceType{King, Queen, Rook, Bishop, Knight, Pawn} {
		x := x0 + i*step
		piece(x, 3, NewPiece(k, White), true, nil)
		piece(x, 6, NewPiece(k, White), false, nil)
		piece(x, 9, NewPiece(k, Black), true, nil)
		piece(x, 12, NewPiece(k, Black), false, nil)
		cv.Text(x, 15, k.Name(), s.Dim)
	}

	cv.Text(x0, 17, "SQUARE STATES", s.Subtle)
	for i, ex := range stateExamples {
		x := x0 + i*step
		piece(x, 18, ex.piece, true, ex.set)
		piece(x, 21, ex.piece, false, ex.set)
		cv.Text(x, 24, ex.label, s.Dim)
	}
	return f
}

// sheetSquareStep is the distance between squares on the sheet: a square and
// enough ground for the longest label under it.
const sheetSquareStep = 12
