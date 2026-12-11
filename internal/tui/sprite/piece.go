// Package sprite is GAMBIT's pixel art: the six chess pieces as 12x6 bitmaps
// drawn with quadrant blocks, the square-state overlays that sit on them, a
// 7-pixel display font, and a thumbnail of a whole position.
//
// It is data and draw functions onto a canvas.Canvas and nothing else: no
// Bubble Tea, no match state, no layout. The caller decides where a square
// goes and what colour its background is for the state it is in; this package
// decides what a king looks like.
//
// # Anatomy of a square
//
// A square is 6x3 cells. A cell holds two colours, so a piece is flat: the
// piece colour wherever a quadrant is set, the square's colour elsewhere. The
// 2x2 quadrants per cell make the sprite 12x6 pixels, which doubles the
// horizontal detail where chess silhouettes differ: crenellations, the
// knight's ears, crown points, the cross.
//
// With letters on, a piece also carries its bold SAN letter (K Q R B N; pawns
// plain, as in notation) in the middle of its body, and the sprite moves one
// sub-pixel right so the letter sits centred on it.
package sprite

import "github.com/mynameis-nigel/ssh-chess/internal/tui/theme"

// The size of a square, in cells.
const (
	Width  = 6
	Height = 3
)

// Kind is a piece's type. The order is K Q R B N P, the order of the bitmaps
// below and of sim.PieceType.
type Kind uint8

// The six kinds.
const (
	King Kind = iota
	Queen
	Rook
	Bishop
	Knight
	Pawn
)

// Letter is the SAN letter of a kind, or 0 for the pawn, which notation
// leaves unmarked.
func (k Kind) Letter() byte {
	if k == Pawn {
		return 0
	}
	return "KQRBN"[k]
}

// Piece is one man, or None. The numbering is deliberately the same as
// view.Piece's, so a position converts with a cast and no table: None, then
// the white king to white pawn, then the black king to black pawn.
type Piece uint8

// The twelve men.
const (
	None Piece = iota
	WhiteKing
	WhiteQueen
	WhiteRook
	WhiteBishop
	WhiteKnight
	WhitePawn
	BlackKing
	BlackQueen
	BlackRook
	BlackBishop
	BlackKnight
	BlackPawn
)

// Of builds a piece from a kind and a side.
func Of(k Kind, white bool) Piece {
	p := Piece(k) + 1
	if !white {
		p += 6
	}
	return p
}

// Kind is the piece's type. It is meaningless for None.
func (p Piece) Kind() Kind { return Kind((p - 1) % 6) }

// White reports whether the piece is white. It is meaningless for None.
func (p Piece) White() bool { return p != None && p < BlackKing }

// Look is the palette a sprite square is drawn in.
type Look struct {
	// White and Black are the piece fills. The letter on a piece is inked in
	// the other side's fill, which is always the best contrast available.
	White, Black theme.Color
	// Selected colours the picked-up piece's corner notches.
	Selected theme.Color
}

// CursorInk is the colour of the cursor's corner notches: a white a shade off
// pure, so it is the brightest thing on any board in the palette.
const CursorInk theme.Color = "#fffdf5"

// LookOf is the Look of a board theme.
func LookOf(b theme.BoardPalette) Look {
	return Look{White: b.LightPiece, Black: b.DarkPiece, Selected: b.Selected}
}

// fill is the colour a piece of the given side is drawn in.
func (l Look) fill(white bool) theme.Color {
	if white {
		return l.White
	}
	return l.Black
}

// ink is the colour of a piece's letter: the other side's fill.
func (l Look) ink(white bool) theme.Color { return l.fill(!white) }
