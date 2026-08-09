package match

import (
	"errors"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// TestMoveAfterTheFlagHasFallenEndsOnTimeAndDoesNotApply is the ordering rule
// from the spec: authorise, then check the clock, then check legality. A
// player whose flag fell while they were thinking must not be able to sneak a
// move in under it.
//
// Adjudicated with a synthetic clock rather than by sleeping, so the assertion
// is exact and the test takes no time at all.
func TestMoveAfterTheFlagHasFallenEndsOnTimeAndDoesNotApply(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("bullet-1-0"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	mv := mustMove(t, sim.StartPosition(), "e2e4")

	// A whole minute and a bit passes with white on the clock.
	h.clock.advance(61 * time.Second)

	if err := white.Submit(IntentMove{Move: mv}); !errors.Is(err, ErrMatchOver) {
		t.Fatalf("moving after flagging = %v, want ErrMatchOver", err)
	}

	got := nextOfType[EventResult](t, black)
	if got.Result != sim.BlackWins || got.Termination != sim.Timeout {
		t.Errorf("result = %v/%v, want black wins on time", got.Result, got.Termination)
	}
	if got.Snap.Ply() != 0 {
		t.Errorf("the move was applied anyway: ply %d", got.Snap.Ply())
	}
	if got.Snap.WhiteMs != 0 {
		t.Errorf("white's clock reads %d, want 0", got.Snap.WhiteMs)
	}
}

// TestTheTimeoutVerdictComesFromSim: a flag fall is not automatically a loss —
// against an opponent who could never have mated it is a draw — and that call
// belongs to internal/sim, which tests every material combination for it. What
// the actor owes is to ask rather than to decide, and that is what this
// pins: whatever sim.TimeoutResult says for the position on the board is
// exactly what the match reports.
func TestTheTimeoutVerdictComesFromSim(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("bullet-1-0"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	// Get a few moves in so the position is not the one the match started
	// from, then let white run out.
	play(t, h, white, black, "e2e4", "e7e5", "g1f3")
	before, err := black.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	h.clock.advance(2 * time.Minute)
	if err := black.Submit(IntentMove{Move: mustMove(t, before.Position, "b8c6")}); !errors.Is(err, ErrMatchOver) {
		t.Fatalf("moving after flagging = %v, want ErrMatchOver", err)
	}

	got := nextOfType[EventResult](t, white)
	wantResult, wantTerm := sim.TimeoutResult(before.Position, sim.Black)
	if got.Result != wantResult || got.Termination != wantTerm {
		t.Errorf("result = %v/%v, want sim's own verdict %v/%v",
			got.Result, got.Termination, wantResult, wantTerm)
	}
	if got.Snap.Ply() != 3 {
		t.Errorf("the flagging player's move was applied anyway: ply %d", got.Snap.Ply())
	}
}

// TestTheFlagTimerFiresWithNobodyAttached is the lifecycle rule that most
// distinguishes this actor from ssh-farm's: an empty seat does not pause a
// match. The clock runs, the timer fires, and the game ends on time with
// nobody there to see it.
func TestTheFlagTimerFiresWithNobodyAttached(t *testing.T) {
	h := newHarness(t)
	// A 150 ms time control, and a clock that tracks wall time, because this
	// test is about the timer rather than about the arithmetic.
	tc := sim.TimeControl{ID: "test-150ms", InitialMs: 150}
	h.clock.run()
	id := h.createHumanMatch(tc, false)

	white := h.join(id, fpWhite)
	expectSync(t, white)
	white.Close()
	expectClosed(t, white)

	// Nobody is attached now. Wait for the actor to end the match on its own.
	deadline := time.Now().Add(3 * time.Second)
	for {
		row, err := h.store.LoadMatch(t.Context(), id)
		if err != nil {
			t.Fatalf("load: %v", err)
		}
		if row.Ended() {
			if row.Result != "0-1" || row.Termination != "time" {
				t.Errorf("stored result = %q/%q, want black winning on time", row.Result, row.Termination)
			}
			return
		}
		if time.Now().After(deadline) {
			t.Fatal("the flag timer never fired for an unattended match")
		}
		time.Sleep(10 * time.Millisecond)
	}
}

// TestTheFlagTimerRearmsOnEveryMove: the timer is armed for the side to move,
// so a move hands it to the other side rather than leaving it pointed at the
// player who just moved.
func TestTheFlagTimerRearmsOnEveryMove(t *testing.T) {
	h := newHarness(t)
	tc := h.timeControl("blitz-3-2")
	id := h.createHumanMatch(tc, false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	// White thinks for ten seconds, then moves. The increment gives two back.
	h.clock.advance(10 * time.Second)
	play(t, h, white, black, "e2e4")

	snap, err := black.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Clock.WhiteMs != 172_000 {
		t.Errorf("white's stored clock = %d, want 180000 - 10000 + 2000", snap.Clock.WhiteMs)
	}
	if snap.WhiteMs != 172_000 {
		t.Errorf("white's derived clock = %d; white is no longer on the move and must stop spending", snap.WhiteMs)
	}
	if snap.BlackMs != 180_000 {
		t.Errorf("black's derived clock = %d, want the full 180000", snap.BlackMs)
	}

	// Now black is the one spending.
	h.clock.advance(3 * time.Second)
	snap, err = black.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.WhiteMs != 172_000 || snap.BlackMs != 177_000 {
		t.Errorf("clocks = %d/%d, want only black to have spent", snap.WhiteMs, snap.BlackMs)
	}
}

func TestAnUntimedMatchNeverFlags(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("untimed"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	h.clock.advance(300 * 24 * time.Hour)
	play(t, h, white, black, "e2e4")

	snap, err := black.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Over() {
		t.Errorf("an untimed game ended: %v/%v", snap.Result, snap.Termination)
	}
	if snap.Ply() != 1 {
		t.Errorf("the move was not applied: ply %d", snap.Ply())
	}
}

// TestSnapshotClocksAreAlreadyDerived: a consumer must be able to read the
// numbers rather than recompute them, and the two must agree.
func TestSnapshotClocksAreAlreadyDerived(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white := h.join(id, fpWhite)
	expectSync(t, white)

	h.clock.advance(7500 * time.Millisecond)
	snap, err := white.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	wantWhite, wantBlack := sim.Remaining(snap.Clock, snap.ToMove, snap.AsOfMs)
	if snap.WhiteMs != wantWhite || snap.BlackMs != wantBlack {
		t.Errorf("derived clocks = %d/%d, want %d/%d", snap.WhiteMs, snap.BlackMs, wantWhite, wantBlack)
	}
	if snap.WhiteMs != 172_500 {
		t.Errorf("white = %d, want 172500", snap.WhiteMs)
	}
	if snap.AsOfMs != h.clock.now() {
		t.Errorf("AsOfMs = %d, want %d", snap.AsOfMs, h.clock.now())
	}
}
