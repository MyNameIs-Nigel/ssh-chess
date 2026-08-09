// Package match owns a live game: the actor that holds one match's position
// and clocks, and the boot pass that puts unfinished matches back into a state
// worth resuming.
//
// This file is the boot pass. The actor arrives in phase2/02.
package match

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

// TerminationCorrupt marks a match whose stored move list no longer replays.
//
// It is deliberately not a sim.Termination: a row that will not decode is a
// storage fault, not a way a chess game can end, and putting it in the engine's
// enum would mean every exhaustive switch over terminations had to pretend
// otherwise. Its result is '*', which is PGN's own marker for a game with no
// result, so the archive and the exporter need no special case for it.
const TerminationCorrupt = "corrupt"

// TerminationAbandoned marks a match retired because the process was down
// longer than the staleness window. Same '*' result, same reasoning; it
// mirrors sim.Abandoned's spelling so the two read alike in the archive.
const TerminationAbandoned = "abandoned"

// ReconcileStats is what the boot pass did, for the boot log line.
type ReconcileStats struct {
	Scanned  int
	Credited int
	Retired  int
	Corrupt  int
}

// Reconcile runs once at boot, after store.Open and before the listener
// starts, over every match that has not ended.
//
// Two jobs, both about honesty:
//
// Crediting downtime. "The clock keeps running while you are disconnected" is
// the right rule for a player who walked away and the wrong one for a player
// whose game was interrupted because we redeployed — and a router restart
// drops every bridged session on the fleet at once, by design. So the actor
// heartbeats last_seen_at on every autosave, and this pass shifts
// turn_started_at forward by exactly the wall time the process was not
// running. Not a millisecond more: time the player spent disconnected while
// the server was up still counts against them, which is the intended rule
// (docs/01-multiplayer-first-architecture.md, "Downtime is credited back").
//
// Quarantining corruption. A row whose move list no longer replays cannot be
// resumed, and must not stop the process from serving everyone else. It is
// retired, logged with its id, and left for a human to look at.
//
// The pass is idempotent: a second run credits nothing, because the first one
// advanced last_seen_at to now. It is also tolerant in ssh-farm's sense — a row
// it cannot handle is logged and skipped rather than fatal.
func Reconcile(ctx context.Context, st *store.Store, nowMs int64,
	staleAfter time.Duration, log *slog.Logger) (ReconcileStats, error) {
	if log == nil {
		log = slog.Default()
	}
	rows, err := st.InProgress(ctx)
	if err != nil {
		return ReconcileStats{}, fmt.Errorf("match: reconcile: %w", err)
	}

	staleMs := staleAfter.Milliseconds()
	stats := ReconcileStats{Scanned: len(rows)}

	for _, row := range rows {
		if err := ctx.Err(); err != nil {
			return stats, err
		}

		// A stored move list that will not replay is unresumable. Check before
		// touching the clock: crediting downtime to a row that is about to be
		// retired is wasted work and a confusing audit trail.
		if _, err := sim.Replay(sim.StartPosition(), row.Moves, sim.TimeControl{Untimed: true}); err != nil {
			log.Error("match: stored move list does not replay; retiring match",
				"match", row.ID, "moves", row.Moves, "error", err)
			retire(ctx, st, log, row, TerminationCorrupt, row.LastSeenAtMs)
			stats.Corrupt++
			continue
		}

		downMs := nowMs - row.LastSeenAtMs
		if downMs < 0 {
			// The clock went backwards on us — an NTP step, or a restored
			// replica from the future. Credit nothing rather than charging the
			// player for time that has not happened.
			downMs = 0
		}

		if staleMs > 0 && downMs > staleMs {
			log.Info("match: retiring stale match",
				"match", row.ID, "down_for", time.Duration(downMs)*time.Millisecond)
			retire(ctx, st, log, row, TerminationAbandoned, row.LastSeenAtMs)
			stats.Retired++
			continue
		}

		if err := st.CreditDowntime(ctx, row.ID, row.TurnStartedAtMs+downMs, nowMs); err != nil {
			log.Error("match: could not credit downtime", "match", row.ID, "error", err)
			continue
		}
		stats.Credited++
	}

	log.Info("match: reconcile complete",
		"scanned", stats.Scanned, "credited", stats.Credited,
		"retired", stats.Retired, "corrupt", stats.Corrupt)
	return stats, nil
}

// retire ends a match with no result. endedAtMs is the last moment we know the
// match was alive, so the archive shows when it really stopped rather than
// when we happened to notice.
func retire(ctx context.Context, st *store.Store, log *slog.Logger,
	row store.MatchRow, termination string, endedAtMs int64) {
	endedAt := endedAtMs / 1000
	if endedAt <= 0 {
		endedAt = row.StartedAt
	}
	err := st.EndMatch(ctx, row.ID, sim.ResultOngoing.String(), termination, endedAt)
	if err != nil && !errors.Is(err, store.ErrAlreadyEnded) {
		log.Error("match: could not retire match", "match", row.ID, "error", err)
	}
}
