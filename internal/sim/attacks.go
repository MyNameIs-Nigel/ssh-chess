package sim

// Step offsets, as (file, rank) deltas. Working in file/rank rather than in
// raw square indices means wrap-around across the h/a file boundary is
// impossible by construction rather than by remembering a mask.
var (
	knightSteps = [8][2]int{{1, 2}, {2, 1}, {2, -1}, {1, -2}, {-1, -2}, {-2, -1}, {-2, 1}, {-1, 2}}
	kingSteps   = [8][2]int{{0, 1}, {1, 1}, {1, 0}, {1, -1}, {0, -1}, {-1, -1}, {-1, 0}, {-1, 1}}
	rookDirs    = [4][2]int{{0, 1}, {1, 0}, {0, -1}, {-1, 0}}
	bishopDirs  = [4][2]int{{1, 1}, {1, -1}, {-1, -1}, {-1, 1}}
)

// pawnPush is the rank delta of a forward pawn move for each colour.
func pawnPush(c Color) int {
	if c == White {
		return 1
	}
	return -1
}

// Attacked reports whether side `by` attacks square sq.
//
// It backs check detection, castling legality and the make-then-filter
// legality pass, so it is the single place the geometry of every piece is
// written down. "Attacks" means "could capture there if an enemy man stood on
// it", which is why pawns are handled by their capture diagonals and not by
// their pushes.
func Attacked(p Position, sq int, by Color) bool {
	if !OnBoard(sq) {
		return false
	}
	f, r := FileOf(sq), RankOf(sq)

	// Pawns. A pawn of colour `by` attacking sq stands one rank *behind* it
	// from that pawn's point of view.
	back := r - pawnPush(by)
	for _, df := range [2]int{-1, 1} {
		if s := Square(f+df, back); s >= 0 {
			if pc := p.Squares[s]; pc.Type == Pawn && pc.Color == by {
				return true
			}
		}
	}

	// Knights.
	for _, st := range knightSteps {
		if s := Square(f+st[0], r+st[1]); s >= 0 {
			if pc := p.Squares[s]; pc.Type == Knight && pc.Color == by {
				return true
			}
		}
	}

	// Kings.
	for _, st := range kingSteps {
		if s := Square(f+st[0], r+st[1]); s >= 0 {
			if pc := p.Squares[s]; pc.Type == King && pc.Color == by {
				return true
			}
		}
	}

	// Sliders: rooks and queens orthogonally, bishops and queens diagonally.
	if slidingAttack(p, f, r, by, rookDirs, Rook) {
		return true
	}
	return slidingAttack(p, f, r, by, bishopDirs, Bishop)
}

// slidingAttack walks each direction until it leaves the board or hits a man,
// and reports whether that man is an enemy slider of the right kind.
func slidingAttack(p Position, f, r int, by Color, dirs [4][2]int, kind PieceType) bool {
	for _, d := range dirs {
		for step := 1; ; step++ {
			s := Square(f+d[0]*step, r+d[1]*step)
			if s < 0 {
				break
			}
			pc := p.Squares[s]
			if pc.IsEmpty() {
				continue
			}
			if pc.Color == by && (pc.Type == kind || pc.Type == Queen) {
				return true
			}
			break
		}
	}
	return false
}

// InCheck reports whether the side to move is in check.
func InCheck(p Position) bool { return colorInCheck(p, p.ToMove) }

// colorInCheck reports whether c's king is attacked. A position with no king
// of that colour is never in check — ParseFEN accepts fragments and the engine
// must not panic on one.
func colorInCheck(p Position, c Color) bool {
	ks := p.KingSquare(c)
	if ks < 0 {
		return false
	}
	return Attacked(p, ks, c.Opposite())
}
