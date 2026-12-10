// Package native implements the in-process chess opponent.
package native

import (
	"context"
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// Engine is a configured native opponent. It holds no mutable state, so one
// value can serve any number of concurrent matches.
type Engine struct {
	// Depth is the maximum completed search depth for this difficulty.
	Depth int
	// BlunderPct is the chance, per move, of playing something other than the
	// best move found. It is what makes level 1 lose material believably.
	BlunderPct int
	// Seed makes a given match reproducible while different matches differ.
	Seed uint64
}

// Best returns the move to play.
//
// A cancelled context truncates the deepening loop rather than failing: the
// caller gets the best move from the deepest completed iteration, which is
// always a legal move. Only a position with no legal moves at all is an error.
func (e Engine) Best(ctx context.Context, g sim.Game) (sim.Move, error) {
	move, _, err := e.Search(ctx, g)
	return move, err
}

// Search returns the move and deepest fully evaluated iteration.
func (e Engine) Search(ctx context.Context, g sim.Game) (sim.Move, int, error) {
	p := g.Position
	legal := sim.LegalMoves(p)
	if len(legal) == 0 {
		return sim.NullMove, 0, fmt.Errorf("native: no legal moves in %s", sim.FEN(p))
	}

	depth := e.Depth
	if depth < 1 {
		depth = 1
	}

	// One RNG stream per position, derived from the seed and the position's
	// own Zobrist hash. Deriving it from the position rather than carrying a
	// counter means the choice is reproducible however many times it is asked
	// and in whatever order.
	rng := newRNG(e.Seed, p.Hash, uint64(len(g.Moves)))

	if e.BlunderPct > 0 && int(rng.next()%100) < e.BlunderPct {
		if mv, ok := pickSafe(ctx, p, legal, rng); ok {
			return mv, 0, nil
		}
		// Every legal move allows mate. Nothing to be gained by blundering;
		// fall through and play properly.
	}

	best, _, reached := bestAtDepth(ctx, p, depth)
	if len(best) == 0 {
		best = legal[:1]
	}

	// A shallow search cannot see a mate reply coming, so the weakest level
	// gets a safety net: a bot that hangs mate in one is not weak, it is
	// broken. Deeper searches already avoid it and are not made to pay for
	// the check.
	if depth < 2 {
		if safe := withoutMateInOne(ctx, p, best); len(safe) > 0 {
			best = safe
		}
	}
	return best[int(rng.next()%uint64(len(best)))], reached, nil
}

// Name is how the level introduces itself. The bot package supplies the
// player-facing label; this is the engine's own name, for logs.
func (e Engine) Name() string { return fmt.Sprintf("native depth %d", e.Depth) }

// pickSafe chooses a random legal move that does not allow mate in one.
//
// This is the blunder: it plays something other than the best move, which will
// usually hang material. What it will not do is hang mate — a bot that loses
// on the spot every third move is not a beginner, it is a broken opponent.
func pickSafe(ctx context.Context, p sim.Position, legal []sim.Move, rng *rng) (sim.Move, bool) {
	safe := withoutMateInOne(ctx, p, legal)
	if len(safe) == 0 {
		return sim.NullMove, false
	}
	return safe[int(rng.next()%uint64(len(safe)))], true
}

// withoutMateInOne filters out moves after which the opponent has mate in one.
func withoutMateInOne(ctx context.Context, p sim.Position, moves []sim.Move) []sim.Move {
	out := make([]sim.Move, 0, len(moves))
	for _, mv := range moves {
		if ctx.Err() != nil {
			break
		}
		if !allowsMateInOne(p, mv) {
			out = append(out, mv)
		}
	}
	return out
}

// allowsMateInOne reports whether the opponent can mate immediately after mv.
func allowsMateInOne(p sim.Position, mv sim.Move) bool {
	after := sim.Make(p, mv)
	for _, reply := range sim.LegalMoves(after) {
		next := sim.Make(after, reply)
		if sim.InCheck(next) && len(sim.LegalMoves(next)) == 0 {
			return true
		}
	}
	return false
}

// rng is the same seeded splitmix64 the engine uses for Zobrist keys, and the
// same one ../ssh-moonminer/internal/sim/rng.go uses. Deterministic, seeded,
// and deliberately not math/rand: a bot whose choices depend on a global
// generator is a bot whose games cannot be reproduced.
type rng struct{ state uint64 }

func newRNG(seed, hash, ply uint64) *rng {
	// Mix all three so that the same position reached in two different games,
	// or at two different plies, does not produce the same tie-break.
	s := seed ^ (hash * 0x9E3779B97F4A7C15) ^ (ply * 0xBF58476D1CE4E5B9)
	r := &rng{state: s}
	r.next() // discard the first value; splitmix64's first output is close to its seed
	return r
}

func (r *rng) next() uint64 {
	r.state += 0x9E3779B97F4A7C15
	z := r.state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}
