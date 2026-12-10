package bot

import (
	"context"
	"fmt"
	"log/slog"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/bot/native"
	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// thinkDivisor is what fraction of its own remaining time a bot will spend on
// one move: a thirtieth. It is the standard rough answer to "how long should I
// think", and it is what stops a bot from spending eight seconds on a 1+0
// bullet game.
const thinkDivisor = 30

// levelBot shares search capacity with all other bot matches.
type levelBot struct {
	level  content.BotLevel
	native native.Engine
	log    *slog.Logger

	// now is the clock used to budget thinking time. It is a field so tests
	// can pin it; nothing about *which* move is chosen depends on it.
	now func() int64
}

// New builds the opponent for a level.
//
// seed makes a match reproducible: derive it from the match id and a given
// different games use different tie breaks.
func New(level content.BotLevel, seed uint64, log *slog.Logger) Bot {
	if log == nil {
		log = slog.Default()
	}
	return &levelBot{
		level: level,
		native: native.Engine{
			Depth:      level.NativeDepth,
			BlunderPct: level.BlunderPct,
			Seed:       seed,
		},
		log: log,
		now: func() int64 { return time.Now().UnixMilli() },
	}
}

// Name is the player-facing label.
func (b *levelBot) Name() string { return b.level.Label() }

// A single worker slot limits search CPU across all matches.
var searchSlot = make(chan struct{}, 1)

func (b *levelBot) Move(ctx context.Context, g sim.Game, seat sim.Color) (sim.Move, error) {
	start := time.Now()
	budget := time.Duration(b.budgetMs(g.Clock, seat)) * time.Millisecond
	deadline, cancel := context.WithTimeout(ctx, budget)
	defer cancel()
	select {
	case searchSlot <- struct{}{}:
		defer func() { <-searchSlot }()
	case <-deadline.Done():
		if ctx.Err() != nil {
			return sim.NullMove, ctx.Err()
		}
		moves := sim.LegalMoves(g.Position)
		if len(moves) == 0 {
			return sim.NullMove, fmt.Errorf("no legal moves")
		}
		b.log.Debug("bot queue budget exhausted", "level", b.level.Name, "wait", time.Since(start))
		return moves[0], nil
	}
	began := time.Now()
	move, reached, err := b.native.Search(deadline, g)
	b.log.Debug("bot search", "level", b.level.Name, "queue", began.Sub(start), "depth", reached, "elapsed", time.Since(began), "budget", budget)
	if ctx.Err() != nil {
		return sim.NullMove, ctx.Err()
	}
	return move, err
}

// budgetMs is how long this move may take: a thirtieth of the bot's own
// remaining time, clamped into the level's range.
//
// Budgeting from the bot's own clock — which it is spending — is what makes a
// bot feel right in both directions. Answering instantly reads as a lookup
// table; a floor of a few hundred milliseconds fixes that. Thinking for eight
// seconds in a bullet game is a bug; dividing the remaining time fixes that.
func (b *levelBot) budgetMs(clock sim.Clock, seat sim.Color) int64 {
	if clock.Untimed {
		return b.level.MaxThinkMs
	}
	whiteMs, blackMs := sim.Remaining(clock, seat, b.now())
	remaining := whiteMs
	if seat == sim.Black {
		remaining = blackMs
	}
	budget := remaining / thinkDivisor
	if budget < b.level.MinThinkMs {
		budget = b.level.MinThinkMs
	}
	if budget > b.level.MaxThinkMs {
		budget = b.level.MaxThinkMs
	}
	if budget < 1 {
		budget = 1
	}
	return budget
}
