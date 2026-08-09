package sim

import (
	"fmt"
	"strings"
)

// Game is a position with its history: everything the match actor owns.
//
// Position is derived — it is Start with Moves applied — and is carried rather
// than recomputed because every caller wants it and replaying on each read
// would be silly. History holds the Zobrist key of every position the game has
// stood in, starting with Start, so len(History) == len(Moves)+1. It exists
// for repetition detection and nothing else.
type Game struct {
	Start    Position
	Moves    []Move
	Position Position
	Clock    Clock
	History  []uint64
}

// NewGame starts a game from the standard position under a time control.
func NewGame(tc TimeControl, startedAtMs int64) Game {
	start := StartPosition()
	return Game{
		Start:    start,
		Moves:    nil,
		Position: start,
		Clock:    NewClock(tc, startedAtMs),
		History:  []uint64{start.Hash},
	}
}

// NewGameFrom starts a game from an arbitrary position, for tests and for the
// golden corpus.
func NewGameFrom(start Position, tc TimeControl, startedAtMs int64) Game {
	return Game{
		Start:    start,
		Moves:    nil,
		Position: start,
		Clock:    NewClock(tc, startedAtMs),
		History:  []uint64{start.Hash},
	}
}

// Apply plays a move and returns the resulting game. It never mutates its
// argument — the actor holds exactly one Game and replaces it, which makes
// "who mutated this" a question nobody has to ask.
//
// The move must be legal in g.Position; anything else is ErrIllegalMove and
// the returned Game is g, unchanged.
func Apply(g Game, mv Move, nowMs int64) (Game, error) {
	if !isLegal(g.Position, mv) {
		return g, fmt.Errorf("%w: %s in %s", ErrIllegalMove, UCI(mv), FEN(g.Position))
	}
	next := makeMove(g.Position, mv)

	moves := make([]Move, len(g.Moves)+1)
	copy(moves, g.Moves)
	moves[len(g.Moves)] = mv

	history := make([]uint64, len(g.History)+1)
	copy(history, g.History)
	history[len(g.History)] = next.Hash

	return Game{
		Start:    g.Start,
		Moves:    moves,
		Position: next,
		Clock:    OnMove(g.Clock, g.Position.ToMove, nowMs),
		History:  history,
	}, nil
}

// WithClock returns the game with a different clock, for the store to restore
// the authoritative one after a replay.
func (g Game) WithClock(c Clock) Game {
	g.Clock = c
	return g
}

// Ply is how many moves have been played.
func (g Game) Ply() int { return len(g.Moves) }

// MoveNumber is the full-move number the game currently stands at.
func (g Game) MoveNumber() int { return g.Position.FullMove }

// Replay rebuilds a game from the persisted UCI move list.
//
// This is the single load path in the system: resume, reconnect, spectator
// join, archive playback and PGN export are all this function
// (docs/01-multiplayer-first-architecture.md, "the move list is the save").
//
// Every move is applied at nowMs = 0, so the clock it returns reflects only
// the increments — the caller restores the authoritative clock from storage
// with WithClock. That keeps Replay a pure function of its arguments, which is
// what makes Replay(start, UCIList(g), tc) reproduce g exactly.
func Replay(start Position, uciList string, tc TimeControl) (Game, error) {
	return ReplayAt(start, uciList, tc, 0)
}

// ReplayAt is Replay with an explicit timestamp for every applied move.
func ReplayAt(start Position, uciList string, tc TimeControl, nowMs int64) (Game, error) {
	g := NewGameFrom(start, tc, nowMs)
	for i, tok := range strings.Fields(uciList) {
		mv, err := ParseUCI(g.Position, tok)
		if err != nil {
			return Game{}, fmt.Errorf("sim: replay ply %d (%q): %w", i+1, tok, err)
		}
		g, err = Apply(g, mv, nowMs)
		if err != nil {
			return Game{}, fmt.Errorf("sim: replay ply %d (%q): %w", i+1, tok, err)
		}
	}
	return g, nil
}

// Positions replays the game into the position after every ply, starting with
// the position before the first move. Archive playback steps through this
// slice rather than re-replaying on each keypress (phase3/04).
func Positions(g Game) []Position {
	out := make([]Position, 0, len(g.Moves)+1)
	p := g.Start
	out = append(out, p)
	for _, mv := range g.Moves {
		p = makeMove(p, mv)
		out = append(out, p)
	}
	return out
}

func isLegal(p Position, mv Move) bool {
	for _, cand := range LegalMoves(p) {
		if cand == mv {
			return true
		}
	}
	return false
}
