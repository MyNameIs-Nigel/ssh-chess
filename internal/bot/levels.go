package bot

import (
	"context"
	"log/slog"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/bot/native"
	"github.com/mynameis-nigel/ssh-chess/internal/bot/uci"
	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// Engine is the external engine, as a level needs it. *uci.Pool satisfies it;
// tests substitute a fake.
type Engine interface {
	Available() bool
	Best(ctx context.Context, g sim.Game, opt uci.Options) (sim.Move, error)
}

// thinkDivisor is what fraction of its own remaining time a bot will spend on
// one move: a thirtieth. It is the standard rough answer to "how long should I
// think", and it is what stops a bot from spending eight seconds on a 1+0
// bullet game.
const thinkDivisor = 30

// levelBot is one configured opponent: an external engine when it is available
// and the level asks for it, and the native search otherwise.
type levelBot struct {
	level  content.BotLevel
	engine Engine
	native native.Engine
	log    *slog.Logger

	// now is the clock used to budget thinking time. It is a field so tests
	// can pin it; nothing about *which* move is chosen depends on it.
	now func() int64
}

// New builds the opponent for a level.
//
// seed makes a match reproducible: derive it from the match id and a given
// game replays identically, while different games differ. engine may be nil,
// which is the same as an unavailable one.
func New(level content.BotLevel, engine Engine, seed uint64, log *slog.Logger) Bot {
	if log == nil {
		log = slog.Default()
	}
	return &levelBot{
		level:  level,
		engine: engine,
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

// Move picks a move, preferring the external engine and falling back without
// drama.
//
// Every failure mode of the engine — missing, exhausted, hung, crashed,
// talking nonsense, suggesting an illegal move — arrives here as an error and
// leaves as a native move. That is rule 2 of phase2/03: an engine failure
// degrades bot strength and nothing else. The player sees a slightly weaker
// move; they do not see a lost game, and they never see an error.
func (b *levelBot) Move(ctx context.Context, g sim.Game, seat sim.Color) (sim.Move, error) {
	budget := b.budgetMs(g.Clock, seat)

	if b.level.UsesStockfish() && b.engine != nil && b.engine.Available() {
		mv, err := b.engine.Best(ctx, g, uci.Options{
			MoveTimeMs: budget,
			Elo:        b.level.UCIElo,
		})
		if err == nil {
			return mv, nil
		}
		if ctx.Err() != nil {
			// The whole move was cancelled, not just the engine. Answering
			// with a native move would be answering a question nobody is
			// waiting for.
			return sim.NullMove, ctx.Err()
		}
		b.log.Warn("falling back to the native engine for this move",
			"level", b.level.ID, "name", b.level.Name, "error", err)
	}

	// The native search gets the same budget, so a fallback move arrives on
	// roughly the same schedule as an engine one would have.
	searchCtx, cancel := context.WithTimeout(ctx, time.Duration(budget)*time.Millisecond)
	defer cancel()
	return b.native.Best(searchCtx, g)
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
