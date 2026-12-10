// Package bot is the computer opponent: an interface, budgeted native search,
// and the loop that connects one to a match.
//
// The loop is the important part. Drive reads events and submits intents, and
// it is deliberately the same shape internal/tui runs
// (docs/01-multiplayer-first-architecture.md, Rule 1) — same channel, same
// intents, same validation. The match actor cannot tell the two apart, which
// is what makes phase 3 a matter of replacing this driver with a second person
// rather than of rewriting the actor.
//
// The dependency runs one way, and a test enforces it: internal/bot imports
// internal/match, and internal/match must never import internal/bot.
package bot

import (
	"context"
	"errors"
	"log/slog"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// Bot chooses moves.
type Bot interface {
	// Move returns the move to play in g. It must always return a legal move
	// or an error; the actor rejects anything else, but a bot that relies on
	// that is a bot that has already lost the argument.
	Move(ctx context.Context, g sim.Game, seat sim.Color) (sim.Move, error)
	// Name is the player-facing label: "ROOK · LEVEL 4".
	Name() string
}

// Drive is a bot's entire integration with a match.
//
// Compare internal/tui's model: it waits on the same channel, applies the same
// events and submits the same intents. The only difference is what decides the
// move. Two rules that look like details and are not:
//
//   - Re-read after every event. This loop does it by looping; the Bubble Tea
//     model does it by returning waitEvent() from Update. Getting it wrong
//     gives you exactly one opponent move and then silence, and it is the most
//     commonly made mistake when porting ssh-farm's waitKick.
//   - Treat a snapshot as a replacement. Every frame here is authoritative and
//     complete; nothing is accumulated across events.
//
// Drive returns when the match ends, when the channel closes, or when ctx is
// cancelled. It survives ErrNotYourTurn — a race between an EventSync and a
// move being applied can produce one legitimately — by logging at debug and
// waiting for the next event.
func Drive(ctx context.Context, sub *match.Subscriber, b Bot, seat match.Seat, log *slog.Logger) error {
	if log == nil {
		log = slog.Default()
	}
	if sub == nil {
		return match.ErrMatchClosed
	}
	colour := seat.Color()

	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-sub.Events():
			if !ok {
				return nil
			}
			snap, over := interpret(ev)
			if over {
				return nil
			}
			if snap == nil || snap.Over() || snap.ToMove != colour {
				continue
			}

			mv, err := b.Move(ctx, gameFrom(*snap), colour)
			if err != nil {
				if ctx.Err() != nil {
					return ctx.Err()
				}
				log.Error("bot could not choose a move",
					"bot", b.Name(), "match", snap.ID, "error", err)
				return err
			}

			switch err := sub.Submit(match.IntentMove{Move: mv}); {
			case err == nil:
			case errors.Is(err, match.ErrNotYourTurn):
				// The position moved under us between the event and the
				// submit. Harmless: the next event carries the new one.
				log.Debug("bot move arrived late", "bot", b.Name(), "match", snap.ID, "move", sim.UCI(mv))
			case errors.Is(err, match.ErrMatchOver), errors.Is(err, match.ErrMatchClosed):
				return nil
			default:
				log.Error("bot move rejected",
					"bot", b.Name(), "match", snap.ID, "move", sim.UCI(mv), "error", err)
				return err
			}
		}
	}
}

// interpret pulls the frame out of an event, and reports whether the match is
// finished. Events that carry no frame — a clock tick, a presence change — are
// nothing for a bot to act on.
func interpret(ev match.Event) (*match.Snapshot, bool) {
	switch typed := ev.(type) {
	case match.EventSync:
		return &typed.Snap, false
	case match.EventMove:
		return &typed.Snap, false
	case match.EventResult:
		return nil, true
	}
	return nil, false
}

// gameFrom rebuilds a sim.Game from a snapshot.
//
// The snapshot carries the position and the move list but not the repetition
// history, so the moves are replayed to reconstruct it. That costs one
// movegen per ply — tens of microseconds for a long game, against a bot that
// is about to think for at least 250 ms — and it means the bot sees exactly
// the game the actor holds rather than an approximation of it.
func gameFrom(snap match.Snapshot) sim.Game {
	g := sim.NewGameFrom(sim.StartPosition(), sim.TimeControl{
		InitialMs:   snap.Clock.InitialMs,
		IncrementMs: snap.Clock.IncrementMs,
		Untimed:     snap.Clock.Untimed,
	}, snap.Clock.TurnStartedAtMs)

	for _, mv := range snap.Moves {
		next, err := sim.Apply(g, mv, snap.Clock.TurnStartedAtMs)
		if err != nil {
			// The actor only ever fans out moves it applied itself, so this
			// cannot happen without a bug elsewhere. Fall back to the frame's
			// own position rather than handing the search a wrong board.
			g.Position = snap.Position
			g.Clock = snap.Clock
			return g
		}
		g = next
	}
	return g.WithClock(snap.Clock)
}
