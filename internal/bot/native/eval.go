package native

import "github.com/mynameis-nigel/ssh-chess/internal/sim"

// Evaluation, in centipawns, always from White's point of view. negamax flips
// the sign for Black.
//
// Three terms and no more: material, piece-square tables, and a small mobility
// bonus. This engine's jobs are to be weak on demand, deterministic, and
// present when Stockfish is not — none of which is helped by a cleverer
// evaluation, and all of which are hurt by a slower one.
const (
	// MateScore is the value of being mated. Kept well inside int range so
	// that mate-distance adjustments cannot overflow.
	MateScore = 100_000
	// mateThreshold is how close to MateScore a score has to be to mean mate.
	mateThreshold = MateScore - 1_000
)

var pieceValue = [7]int{
	sim.King:    0,
	sim.Queen:   900,
	sim.Rook:    500,
	sim.Bishop:  330,
	sim.Knight:  320,
	sim.Pawn:    100,
	sim.NoPiece: 0,
}

// Piece-square tables, written from White's point of view with rank 1 at the
// bottom, and mirrored for Black by flipping the rank. Values are the
// well-worn "simplified evaluation" set: they encode centralisation, knights
// hating the rim, pawns wanting to advance, and a king wanting to be tucked
// away in the middlegame.
var (
	pawnPST = [64]int{
		0, 0, 0, 0, 0, 0, 0, 0,
		5, 10, 10, -20, -20, 10, 10, 5,
		5, -5, -10, 0, 0, -10, -5, 5,
		0, 0, 0, 20, 20, 0, 0, 0,
		5, 5, 10, 25, 25, 10, 5, 5,
		10, 10, 20, 30, 30, 20, 10, 10,
		50, 50, 50, 50, 50, 50, 50, 50,
		0, 0, 0, 0, 0, 0, 0, 0,
	}
	knightPST = [64]int{
		-50, -40, -30, -30, -30, -30, -40, -50,
		-40, -20, 0, 5, 5, 0, -20, -40,
		-30, 5, 10, 15, 15, 10, 5, -30,
		-30, 0, 15, 20, 20, 15, 0, -30,
		-30, 5, 15, 20, 20, 15, 5, -30,
		-30, 0, 10, 15, 15, 10, 0, -30,
		-40, -20, 0, 0, 0, 0, -20, -40,
		-50, -40, -30, -30, -30, -30, -40, -50,
	}
	bishopPST = [64]int{
		-20, -10, -10, -10, -10, -10, -10, -20,
		-10, 5, 0, 0, 0, 0, 5, -10,
		-10, 10, 10, 10, 10, 10, 10, -10,
		-10, 0, 10, 10, 10, 10, 0, -10,
		-10, 5, 5, 10, 10, 5, 5, -10,
		-10, 0, 5, 10, 10, 5, 0, -10,
		-10, 0, 0, 0, 0, 0, 0, -10,
		-20, -10, -10, -10, -10, -10, -10, -20,
	}
	rookPST = [64]int{
		0, 0, 0, 5, 5, 0, 0, 0,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		-5, 0, 0, 0, 0, 0, 0, -5,
		5, 10, 10, 10, 10, 10, 10, 5,
		0, 0, 0, 0, 0, 0, 0, 0,
	}
	queenPST = [64]int{
		-20, -10, -10, -5, -5, -10, -10, -20,
		-10, 0, 5, 0, 0, 0, 0, -10,
		-10, 5, 5, 5, 5, 5, 0, -10,
		0, 0, 5, 5, 5, 5, 0, -5,
		-5, 0, 5, 5, 5, 5, 0, -5,
		-10, 0, 5, 5, 5, 5, 0, -10,
		-10, 0, 0, 0, 0, 0, 0, -10,
		-20, -10, -10, -5, -5, -10, -10, -20,
	}
	kingPST = [64]int{
		20, 30, 10, 0, 0, 10, 30, 20,
		20, 20, 0, 0, 0, 0, 20, 20,
		-10, -20, -20, -20, -20, -20, -20, -10,
		-20, -30, -30, -40, -40, -30, -30, -20,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
		-30, -40, -40, -50, -50, -40, -40, -30,
	}
)

func pst(t sim.PieceType) *[64]int {
	switch t {
	case sim.Pawn:
		return &pawnPST
	case sim.Knight:
		return &knightPST
	case sim.Bishop:
		return &bishopPST
	case sim.Rook:
		return &rookPST
	case sim.Queen:
		return &queenPST
	case sim.King:
		return &kingPST
	}
	return nil
}

// mobilityWeight is deliberately small. A larger one makes the engine shuffle
// pieces to open lines instead of doing anything.
const mobilityWeight = 2

// Evaluate scores a position in centipawns from White's point of view.
func Evaluate(p sim.Position) int { return evaluate(p, len(sim.LegalMoves(p))) }

func evaluate(p sim.Position, legalCount int) int {
	score := 0
	for sq := 0; sq < 64; sq++ {
		pc := p.Squares[sq]
		if pc.IsEmpty() {
			continue
		}
		value := pieceValue[pc.Type]
		if table := pst(pc.Type); table != nil {
			// Black reads the same table from the other end of the board.
			idx := sq
			if pc.Color == sim.Black {
				idx = sim.Square(sim.FileOf(sq), 7-sim.RankOf(sq))
			}
			value += table[idx]
		}
		if pc.Color == sim.White {
			score += value
		} else {
			score -= value
		}
	}

	// Mobility, counted for the side to move only — counting both means
	// generating moves for a position it is not their turn in, which costs a
	// second full generation for very little.
	mobility := legalCount * mobilityWeight
	if p.ToMove == sim.White {
		score += mobility
	} else {
		score -= mobility
	}
	return score
}

// evaluateForSideToMove is Evaluate from the mover's point of view, which is
// what negamax wants.
func evaluateForSideToMove(p sim.Position, legalCount int) int {
	score := evaluate(p, legalCount)
	if p.ToMove == sim.Black {
		return -score
	}
	return score
}
