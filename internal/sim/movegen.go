package sim

// Move generation is pseudo-legal generation followed by a make-and-filter
// legality pass: generate everything the piece geometry allows, play each
// move, and throw away the ones that leave your own king attacked.
//
// Generating strictly legal moves directly is faster and considerably harder
// to get right — pins, discovered checks and en passant along a rank all have
// to be reasoned about up front. The filter approach can only be wrong if
// Attacked is wrong, and Attacked is thirty lines. Perft says which of those
// trade-offs we bought.

// promotionTargets is the four things a pawn may become, in the order SAN
// conventionally lists them. Generation order is fixed so move lists are
// deterministic, which is what makes golden replays possible.
var promotionTargets = [4]PieceType{Queen, Rook, Bishop, Knight}

// LegalMoves returns every legal move in the position.
func LegalMoves(p Position) []Move {
	return appendLegalMoves(make([]Move, 0, 48), p)
}

// PseudoLegalMoves returns every move the piece geometry allows, without
// checking whether it leaves the mover's king en prise. Exported for tests and
// for perft debugging; nothing in the game should use it.
func PseudoLegalMoves(p Position) []Move {
	return appendPseudoLegalMoves(make([]Move, 0, 48), p)
}

// appendLegalMoves filters pseudo-legal moves in place on dst's tail, so a
// caller reusing a buffer allocates nothing per node.
func appendLegalMoves(dst []Move, p Position) []Move {
	start := len(dst)
	dst = appendPseudoLegalMoves(dst, p)
	out := dst[:start]
	for _, mv := range dst[start:] {
		if !colorInCheck(makeMove(p, mv), p.ToMove) {
			out = append(out, mv)
		}
	}
	return out
}

func appendPseudoLegalMoves(dst []Move, p Position) []Move {
	us := p.ToMove
	for from := 0; from < 64; from++ {
		pc := p.Squares[from]
		if pc.IsEmpty() || pc.Color != us {
			continue
		}
		switch pc.Type {
		case Pawn:
			dst = appendPawnMoves(dst, p, from, us)
		case Knight:
			dst = appendStepMoves(dst, p, from, us, knightSteps[:])
		case King:
			dst = appendStepMoves(dst, p, from, us, kingSteps[:])
			dst = appendCastles(dst, p, us)
		case Bishop:
			dst = appendSlideMoves(dst, p, from, us, bishopDirs[:])
		case Rook:
			dst = appendSlideMoves(dst, p, from, us, rookDirs[:])
		case Queen:
			dst = appendSlideMoves(dst, p, from, us, rookDirs[:])
			dst = appendSlideMoves(dst, p, from, us, bishopDirs[:])
		}
	}
	return dst
}

func appendStepMoves(dst []Move, p Position, from int, us Color, steps [][2]int) []Move {
	f, r := FileOf(from), RankOf(from)
	for _, st := range steps {
		to := Square(f+st[0], r+st[1])
		if to < 0 {
			continue
		}
		target := p.Squares[to]
		switch {
		case target.IsEmpty():
			dst = append(dst, quiet(from, to, 0))
		case target.Color != us:
			dst = append(dst, quiet(from, to, FlagCapture))
		}
	}
	return dst
}

func appendSlideMoves(dst []Move, p Position, from int, us Color, dirs [][2]int) []Move {
	f, r := FileOf(from), RankOf(from)
	for _, d := range dirs {
		for step := 1; ; step++ {
			to := Square(f+d[0]*step, r+d[1]*step)
			if to < 0 {
				break
			}
			target := p.Squares[to]
			if target.IsEmpty() {
				dst = append(dst, quiet(from, to, 0))
				continue
			}
			if target.Color != us {
				dst = append(dst, quiet(from, to, FlagCapture))
			}
			break
		}
	}
	return dst
}

func appendPawnMoves(dst []Move, p Position, from int, us Color) []Move {
	f, r := FileOf(from), RankOf(from)
	dir := pawnPush(us)
	startRank, promoRank := 1, 7
	if us == Black {
		startRank, promoRank = 6, 0
	}

	if one := Square(f, r+dir); one >= 0 && p.Squares[one].IsEmpty() {
		if RankOf(one) == promoRank {
			dst = appendPromotions(dst, from, one, 0)
		} else {
			dst = append(dst, quiet(from, one, 0))
			if r == startRank {
				if two := Square(f, r+2*dir); two >= 0 && p.Squares[two].IsEmpty() {
					dst = append(dst, quiet(from, two, FlagDoublePush))
				}
			}
		}
	}

	for _, df := range [2]int{-1, 1} {
		to := Square(f+df, r+dir)
		if to < 0 {
			continue
		}
		target := p.Squares[to]
		if !target.IsEmpty() {
			if target.Color == us {
				continue
			}
			if RankOf(to) == promoRank {
				dst = appendPromotions(dst, from, to, FlagCapture)
			} else {
				dst = append(dst, quiet(from, to, FlagCapture))
			}
			continue
		}
		// En passant. The victim stands beside us, on our own rank; checking
		// it is there keeps a malformed FEN from producing a capture of thin
		// air. Whether the capture is legal — the two-pawns-leave-the-rank
		// discovered check — is settled by the make-and-filter pass, which is
		// exactly why that pass is worth its cost.
		if to == p.EnPassant {
			victim := Square(f+df, r)
			if victim >= 0 {
				if v := p.Squares[victim]; v.Type == Pawn && v.Color != us {
					dst = append(dst, quiet(from, to, FlagCapture|FlagEnPassant))
				}
			}
		}
	}
	return dst
}

func appendPromotions(dst []Move, from, to int, flags MoveFlags) []Move {
	for _, t := range promotionTargets {
		dst = append(dst, Move{From: from, To: to, Promotion: t, Flags: flags})
	}
	return dst
}

// The four castling moves, spelled out. Between must be empty; Safe must be
// unattacked — note that the queenside b-file square is in Between but not in
// Safe, because the king never crosses it.
var castleSpecs = [4]struct {
	Color                    Color
	Right                    CastleRights
	KingFrom, KingTo, RookAt int
	Between                  [3]int
	NumBetween, NumSafe      int
	Safe                     [3]int
}{
	{White, WhiteKingside, 4, 6, 7, [3]int{5, 6, -1}, 2, 3, [3]int{4, 5, 6}},
	{White, WhiteQueenside, 4, 2, 0, [3]int{1, 2, 3}, 3, 3, [3]int{4, 3, 2}},
	{Black, BlackKingside, 60, 62, 63, [3]int{61, 62, -1}, 2, 3, [3]int{60, 61, 62}},
	{Black, BlackQueenside, 60, 58, 56, [3]int{57, 58, 59}, 3, 3, [3]int{60, 59, 58}},
}

func appendCastles(dst []Move, p Position, us Color) []Move {
	for _, spec := range castleSpecs {
		if spec.Color != us || !p.Castling.Has(spec.Right) {
			continue
		}
		// Rights should already imply both men are home, but a hand-written
		// FEN can claim otherwise and must not crash or castle a ghost.
		if k := p.Squares[spec.KingFrom]; k.Type != King || k.Color != us {
			continue
		}
		if rk := p.Squares[spec.RookAt]; rk.Type != Rook || rk.Color != us {
			continue
		}
		clear := true
		for _, sq := range spec.Between[:spec.NumBetween] {
			if !p.Squares[sq].IsEmpty() {
				clear = false
				break
			}
		}
		if !clear {
			continue
		}
		safe := true
		for _, sq := range spec.Safe[:spec.NumSafe] {
			if Attacked(p, sq, us.Opposite()) {
				safe = false
				break
			}
		}
		if !safe {
			continue
		}
		dst = append(dst, quiet(spec.KingFrom, spec.KingTo, FlagCastle))
	}
	return dst
}
