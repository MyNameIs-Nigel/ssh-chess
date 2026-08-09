package sim

// castleRightsLost maps a square to the rights that vanish when a man leaves
// it *or* is captured on it.
//
// The second half is the case everyone forgets: capturing a rook on its home
// square must remove that rook's castling right, and it is the destination
// square rather than the origin that says so. Indexing both From and To
// through one table makes the two cases the same line of code.
//
// The king squares are in the table too, so a king move clears both of its
// side's rights without a special case. A rook moving *onto* e1 would also
// clear White's rights, which is correct: the only way e1 is free for a rook
// is that the king already left, and White's rights went with it.
var castleRightsLost = func() [64]CastleRights {
	var t [64]CastleRights
	t[0] = WhiteQueenside                 // a1
	t[7] = WhiteKingside                  // h1
	t[4] = WhiteKingside | WhiteQueenside // e1
	t[56] = BlackQueenside                // a8
	t[63] = BlackKingside                 // h8
	t[60] = BlackKingside | BlackQueenside
	return t
}()

// castleRookSquares gives the rook's origin and destination for a castling
// move, identified by where the king lands.
func castleRookSquares(kingTo int) (from, to int) {
	switch kingTo {
	case 6: // g1
		return 7, 5
	case 2: // c1
		return 0, 3
	case 62: // g8
		return 63, 61
	case 58: // c8
		return 56, 59
	}
	return -1, -1
}

// makeMove applies a move and returns the new position. It assumes the move
// came from the generator for this position; it validates nothing.
//
// Position is a value type, so "unmake" is simply keeping the old copy — there
// is no undo stack to get wrong, and make/unmake symmetry is structural.
func makeMove(p Position, mv Move) Position {
	np := p
	h := p.Hash

	// Retire the old en-passant and castling contributions up front; the new
	// ones go back in once the move has settled.
	h ^= epKey(p.EnPassant)
	h ^= zobrist.castle[p.Castling&0xF]

	mover := np.Squares[mv.From]

	switch {
	case mv.Flags.Has(FlagEnPassant):
		// The captured pawn is beside the destination, not on it.
		capSq := Square(FileOf(mv.To), RankOf(mv.From))
		if capSq >= 0 {
			h ^= pieceKey(np.Squares[capSq], capSq)
			np.Squares[capSq] = Empty
		}
	default:
		if captured := np.Squares[mv.To]; !captured.IsEmpty() {
			h ^= pieceKey(captured, mv.To)
		}
	}

	h ^= pieceKey(mover, mv.From)
	np.Squares[mv.From] = Empty

	placed := mover
	if mv.IsPromotion() {
		placed = Piece{Type: mv.Promotion, Color: mover.Color}
	}
	np.Squares[mv.To] = placed
	h ^= pieceKey(placed, mv.To)

	if mv.Flags.Has(FlagCastle) {
		rookFrom, rookTo := castleRookSquares(mv.To)
		if rookFrom >= 0 {
			rook := np.Squares[rookFrom]
			h ^= pieceKey(rook, rookFrom)
			np.Squares[rookFrom] = Empty
			np.Squares[rookTo] = rook
			h ^= pieceKey(rook, rookTo)
		}
	}

	np.Castling &^= castleRightsLost[mv.From] | castleRightsLost[mv.To]
	h ^= zobrist.castle[np.Castling&0xF]

	np.EnPassant = -1
	if mv.Flags.Has(FlagDoublePush) {
		np.EnPassant = Square(FileOf(mv.From), (RankOf(mv.From)+RankOf(mv.To))/2)
	}
	h ^= epKey(np.EnPassant)

	if mover.Type == Pawn || mv.Flags.Has(FlagCapture) {
		np.HalfMove = 0
	} else {
		np.HalfMove = p.HalfMove + 1
	}
	if p.ToMove == Black {
		np.FullMove = p.FullMove + 1
	}

	np.ToMove = p.ToMove.Opposite()
	h ^= zobrist.side

	np.Hash = h
	return np
}

// Make applies a move to a position without checking it, for callers that
// already hold a move from LegalMoves. Everything that takes a move from
// outside the engine goes through Apply or ParseUCI instead, both of which
// check legality first.
func Make(p Position, mv Move) Position { return makeMove(p, mv) }
