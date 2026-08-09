package input

import "github.com/mynameis-nigel/ssh-chess/internal/tui/view"

// fakeSource is a hand-written LegalMoveSource. phase2/01's engine will
// satisfy the same interface; until it exists, this is what lets move input be
// finished and tested without a single chess rule being implemented.
//
// The position is chosen to exercise the parser rather than to be reachable:
// three white knights all bearing on d2 and two white rooks on the a-file give
// every level of SAN disambiguation — file, rank and full square — in one
// fixture. The move list is supplied, not derived, which is the whole point:
// the parser narrows what the engine offers and never decides legality itself.
type fakeSource struct {
	pieces map[int]view.Piece
	moves  []Move
	side   view.Color
}

func (f *fakeSource) LegalMoves() []Move { return f.moves }

func (f *fakeSource) PieceAt(sq int) (view.Piece, bool) {
	p, ok := f.pieces[sq]
	if !ok {
		return view.Empty, false
	}
	return p, true
}

func (f *fakeSource) SideToMove() view.Color { return f.side }

// sq is a compile-time-checked square name, so the fixture reads as chess
// rather than as arithmetic.
func sq(name string) int {
	s, ok := view.ParseSquare(name)
	if !ok {
		panic("bad square in fixture: " + name)
	}
	return s
}

func newFake() *fakeSource {
	f := &fakeSource{
		side:   view.White,
		pieces: map[int]view.Piece{},
	}
	white := map[string]view.Piece{
		"e1": view.WhiteKing,
		"a1": view.WhiteRook, "a5": view.WhiteRook,
		"b1": view.WhiteKnight, "f3": view.WhiteKnight, "f1": view.WhiteKnight,
		"h4": view.WhiteQueen,
		"e4": view.WhitePawn, "b2": view.WhitePawn, "b7": view.WhitePawn,
	}
	black := map[string]view.Piece{
		"e8": view.BlackKing, "a8": view.BlackRook, "c8": view.BlackBishop,
		"d5": view.BlackPawn,
	}
	for name, p := range white {
		f.pieces[sq(name)] = p
	}
	for name, p := range black {
		f.pieces[sq(name)] = p
	}

	add := func(from, to string) {
		f.moves = append(f.moves, Move{From: sq(from), To: sq(to)})
	}
	addPromos := func(from, to string) {
		for _, pt := range []view.PieceType{view.Queen, view.Rook, view.Bishop, view.Knight} {
			f.moves = append(f.moves, Move{
				From: sq(from), To: sq(to), Promotion: pt, IsPromotion: true,
			})
		}
	}

	// Three knights to d2: file, rank and full-square disambiguation.
	add("b1", "d2")
	add("f3", "d2")
	add("f1", "d2")
	// Two rooks to a3: rank disambiguation.
	add("a1", "a3")
	add("a5", "a3")
	// Pawn moves, quiet and capturing.
	add("e4", "e5")
	add("e4", "d5")
	add("b2", "b4")
	add("b2", "b3")
	// Promotions, quiet and capturing.
	addPromos("b7", "b8")
	addPromos("b7", "a8")
	// Queen and king.
	add("h4", "h5")
	add("h4", "e7")
	add("e1", "e2")
	// Castling, both sides.
	add("e1", "g1")
	add("e1", "c1")

	return f
}

// emptySource has no legal moves at all — a stalemated or finished position.
type emptySource struct{ fakeSource }

func newEmpty() *emptySource {
	e := &emptySource{}
	e.side = view.White
	e.pieces = map[int]view.Piece{sq("e1"): view.WhiteKing}
	return e
}
