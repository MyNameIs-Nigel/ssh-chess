package native

import (
	"context"
	"slices"
	"strings"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// Negamax with alpha-beta, iterative deepening, MVV-LVA capture ordering and a
// quiescence search.
//
// Determinism is a hard requirement here, not a nicety: the same position,
// depth and seed must produce the same move in every process and every
// release, because golden tests and reproducible games depend on it. Two
// things threaten that and both are handled explicitly:
//
//   - Move ordering must be a total order. Scores tie constantly, so ties are
//     broken by the move's UCI text rather than left to sort.Slice's
//     unspecified behaviour on equal elements.
//   - Equal-scoring root moves are chosen by the seeded RNG, never by map
//     iteration order — the classic accidental non-determinism in Go.
//
// A cancelled context stops the deepening loop between iterations, so the
// answer is whatever the last completed depth found. That makes a deadline
// affect *how deep* the search got, never how it chose among what it saw.

// maxQuiescenceDepth stops a long capture sequence from recursing forever.
const maxQuiescenceDepth = 6

type searcher struct {
	ctx      context.Context
	nodes    int
	stopped  bool
	deadline time.Time
}

// stop checks the context every 32 nodes. Checking every node costs
// more than the search saves.
func (s *searcher) stop() bool {
	if s.stopped {
		return true
	}
	s.nodes++
	if s.nodes%32 != 1 {
		return false
	}
	if !s.deadline.IsZero() && !time.Now().Before(s.deadline) {
		s.stopped = true
		return true
	}
	select {
	case <-s.ctx.Done():
		s.stopped = true
		return true
	default:
		return false
	}
}

// bestAtDepth runs iterative deepening and returns the best move, the moves
// that tied with it, and the deepest ply actually completed.
func bestAtDepth(ctx context.Context, p sim.Position, depth int) (best []sim.Move, score, reached int) {
	moves := orderedMoves(p, sim.NullMove)
	if len(moves) == 0 {
		return nil, 0, 0
	}
	// Depth zero or a cancelled context still has to answer something legal.
	best, score, reached = moves[:1], 0, 0

	deadline, _ := ctx.Deadline()
	for d := 1; d <= depth; d++ {
		s := &searcher{ctx: ctx, deadline: deadline}
		iterationBest, iterationScore, ok := rootSearch(s, p, moves, d)
		if !ok {
			// The iteration is incomplete, so its partial ordering is not
			// trustworthy. Keep the previous depth's answer.
			break
		}
		best, score, reached = iterationBest, iterationScore, d

		// Search the previous best first next time round: it is the single
		// cheapest ordering improvement there is.
		moves = promote(moves, best[0])
	}
	return best, score, reached
}

// rootSearch scores every root move and returns the moves that genuinely tie
// for best.
//
// It runs in two passes, and the second one is not optional. A value produced
// under a narrowed alpha-beta window is a *bound*, not a score, and a bound can
// come back exactly equal to the best score — at which point a losing move
// joins the tie set and the seeded tie-break may pick it. That is not a
// theoretical worry: it made the engine find mate in one and then play
// something else, because every losing move fell out of the search reporting
// the mate's own score.
//
// So pass one prunes hard to establish what the best score is, and pass two
// re-scores only the candidates that reached it, with a full window, to find
// out which of them really did.
func rootSearch(s *searcher, p sim.Position, moves []sim.Move, depth int) ([]sim.Move, int, bool) {
	const inf = MateScore * 2

	type scored struct {
		mv    sim.Move
		value int
	}
	scores := make([]scored, 0, len(moves))
	alpha := -inf
	for _, mv := range moves {
		value := -s.negamax(sim.Make(p, mv), depth-1, -inf, -alpha, 1)
		if s.stopped {
			return nil, 0, false
		}
		scores = append(scores, scored{mv, value})
		if value > alpha {
			alpha = value
		}
	}

	top := scores[0].value
	for _, sc := range scores[1:] {
		if sc.value > top {
			top = sc.value
		}
	}

	var (
		best      []sim.Move
		bestScore = -inf
	)
	for _, sc := range scores {
		if sc.value < top {
			continue // a bound below the best is below the best; no re-search needed
		}
		exact := -s.negamax(sim.Make(p, sc.mv), depth-1, -inf, inf, 1)
		if s.stopped {
			return nil, 0, false
		}
		switch {
		case exact > bestScore:
			bestScore = exact
			best = []sim.Move{sc.mv}
		case exact == bestScore:
			best = append(best, sc.mv)
		}
	}
	if len(best) == 0 {
		return nil, 0, false
	}
	return best, bestScore, true
}

func (s *searcher) negamax(p sim.Position, depth, alpha, beta, ply int) int {
	if s.stop() {
		return 0 // unfinished iterations are discarded
	}

	moves := sim.LegalMoves(p)
	if len(moves) == 0 {
		if sim.InCheck(p) {
			// Prefer a mate that arrives sooner, and a loss that arrives
			// later; without the ply term the engine dawdles over a forced
			// mate because every mate scores the same.
			return -MateScore + ply
		}
		return 0 // stalemate
	}
	if p.HalfMove >= 100 {
		return 0 // a claimable fifty-move draw is not worth playing on for
	}
	if depth <= 0 {
		return s.quiescence(p, moves, alpha, beta, ply, 0)
	}

	best := -MateScore * 2
	for _, mv := range orderMoves(p, moves, sim.NullMove) {
		value := -s.negamax(sim.Make(p, mv), depth-1, -beta, -alpha, ply+1)
		if s.stopped {
			return 0
		}
		if value > best {
			best = value
		}
		if value > alpha {
			alpha = value
		}
		if alpha >= beta {
			break
		}
	}
	return best
}

// quiescence resolves the capture sequence at the horizon, so the engine does
// not evaluate a position halfway through an exchange and conclude it is a
// queen up.
func (s *searcher) quiescence(p sim.Position, moves []sim.Move, alpha, beta, ply, qdepth int) int {
	if s.stop() {
		return 0
	}
	if moves == nil {
		moves = sim.LegalMoves(p)
	}
	if qdepth >= maxQuiescenceDepth {
		return evaluateForSideToMove(p, len(moves))
	}
	if len(moves) == 0 {
		if sim.InCheck(p) {
			return -MateScore + ply
		}
		return 0
	}

	// Fail-soft: the best value actually seen is returned, not the window
	// bound. Returning `beta` or `alpha` verbatim makes a fail-low
	// indistinguishable from a real score of exactly alpha, which is how the
	// root came to believe every move tied with a mate.
	best := evaluateForSideToMove(p, len(moves)) // stand pat: nobody is forced to capture
	if best >= beta {
		return best
	}
	if best > alpha {
		alpha = best
	}

	captures := moves[:0]
	for _, mv := range moves {
		if mv.IsCapture() || mv.IsPromotion() {
			captures = append(captures, mv)
		}
	}
	for _, mv := range orderMoves(p, captures, sim.NullMove) {
		value := -s.quiescence(sim.Make(p, mv), nil, -beta, -alpha, ply+1, qdepth+1)
		if s.stopped {
			return 0
		}
		if value > best {
			best = value
		}
		if value > alpha {
			alpha = value
		}
		if alpha >= beta {
			break
		}
	}
	return best
}

// orderedMoves is the legal move list, ordered.
func orderedMoves(p sim.Position, first sim.Move) []sim.Move {
	return orderMoves(p, sim.LegalMoves(p), first)
}

// orderMoves sorts by a cheap static score: the previous best move, then
// promotions, then captures by MVV-LVA, then everything else. Ties break on
// the move's UCI text so the order is total and therefore reproducible.
func orderMoves(p sim.Position, moves []sim.Move, first sim.Move) []sim.Move {
	// The input is a freshly generated move list. Sort in place. File then
	// rank reproduces lexical UCI order without formatting square names.
	slices.SortFunc(moves, func(a, b sim.Move) int {
		if diff := staticScore(p, b, first) - staticScore(p, a, first); diff != 0 {
			return diff
		}
		if a.From != b.From {
			return squareOrder(a.From) - squareOrder(b.From)
		}
		if a.To != b.To {
			return squareOrder(a.To) - squareOrder(b.To)
		}
		return strings.Compare(sim.UCI(a), sim.UCI(b))
	})
	return moves
}

func squareOrder(square int) int { return sim.FileOf(square)*8 + sim.RankOf(square) }

func staticScore(p sim.Position, mv, first sim.Move) int {
	if !first.IsNull() && mv == first {
		return 1 << 20
	}
	score := 0
	if mv.IsPromotion() {
		score += 800_000 + pieceValue[mv.Promotion]
	}
	if mv.IsCapture() {
		victim := pieceValue[p.At(mv.To).Type]
		if mv.Flags.Has(sim.FlagEnPassant) {
			victim = pieceValue[sim.Pawn]
		}
		attacker := pieceValue[p.At(mv.From).Type]
		// Most Valuable Victim, Least Valuable Attacker: taking a queen with a
		// pawn is the move to look at first.
		score += 500_000 + victim*10 - attacker
	}
	return score
}

// promote moves one move to the front, preserving the rest of the order.
func promote(moves []sim.Move, first sim.Move) []sim.Move {
	out := make([]sim.Move, 0, len(moves))
	out = append(out, first)
	for _, mv := range moves {
		if mv != first {
			out = append(out, mv)
		}
	}
	return out
}
