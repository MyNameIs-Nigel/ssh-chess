package match

// Compliance with docs/01-multiplayer-first-architecture.md § Compliance
// checklist. Every box, and what proves it:
//
//	No `if isBot` / `if isSpectator` branching inside move handling
//	    → TestNoEngineAwarenessInThisPackage (the grep, as a test)
//	    → applyMove branches on Role.Seat() and on nothing else
//	Every consumer of Events() re-arms its read after each event
//	    → not this package's to enforce; the helpers here loop, and
//	      phase2/03's driver and phase2/05's model each have their own test.
//	      events.go's doc comment states the rule at the point of use.
//	Every consumer treats EventSync as a replacement, never an increment
//	    → TestBackloggedSubscriberIsResyncedNotStarved shows the frame a
//	      resynced subscriber recovers from is complete on its own
//	No code path decrements a clock
//	    → TestNoClockArithmeticOutsideSim (the grep, as a test)
//	    → the actor reads sim.Remaining / sim.Flagged / sim.UntilFlag only
//	The 1 Hz tick mutates nothing
//	    → no tick exists here; the actor's autosave tick persists and pushes a
//	      derived EventClock, asserted by TestAutosaveHeartbeatDoesNotMutate
//	No board, FEN or position struct is persisted
//	    → TestOnlyTheMoveListIsPersisted
//	internal/sim contains no time.Now and no unseeded randomness
//	    → internal/sim/purity_test.go
//	Fan-out sends are non-blocking and resync on overflow
//	    → TestBackloggedSubscriberIsResyncedNotStarved,
//	      TestASlowSubscriberCannotDelayAnyoneElse
//	Stockfish's output is a suggestion, validated by internal/sim
//	    → sim.Apply is the only way a move reaches the board, and it rejects
//	      an illegal one: TestIllegalMoveIsRejectedAndChangesNothing

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// TestNoEngineAwarenessInThisPackage is phase2/02's grep, run by CI instead of
// by hand. A seat is occupied by a driver; this package must not be able to
// tell what kind.
func TestNoEngineAwarenessInThisPackage(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	banned := []string{"isBot", "IsBot", "bot."}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") {
			continue
		}
		// This file names the forbidden strings in order to forbid them.
		if entry.Name() == "actor_test.go" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(".", entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		for _, needle := range banned {
			if strings.Contains(string(raw), needle) {
				t.Errorf("%s contains %q — internal/match must not know what kind of driver holds a seat",
					entry.Name(), needle)
			}
		}
	}
}

// TestNoClockArithmeticOutsideSim guards Rule 4 mechanically: this package
// reads clocks through internal/sim and never does the subtraction itself.
func TestNoClockArithmeticOutsideSim(t *testing.T) {
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read package dir: %v", err)
	}
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".go") || strings.HasSuffix(entry.Name(), "_test.go") {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(".", entry.Name()))
		if err != nil {
			t.Fatalf("read %s: %v", entry.Name(), err)
		}
		for _, needle := range []string{"WhiteMs -", "BlackMs -", "WhiteMs--", "BlackMs--", "WhiteMs -=", "BlackMs -="} {
			if strings.Contains(string(raw), needle) {
				t.Errorf("%s contains %q — clocks are derived, never decremented", entry.Name(), needle)
			}
		}
	}
}

func TestFirstEventIsASyncWithTheStartingPosition(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)

	snap := expectSync(t, h.join(id, fpWhite))
	if snap.ID != id {
		t.Errorf("snapshot id = %q, want %q", snap.ID, id)
	}
	if sim.FEN(snap.Position) != sim.StartFEN {
		t.Errorf("position = %s, want the start position", sim.FEN(snap.Position))
	}
	if snap.WhiteMs != 180_000 || snap.BlackMs != 180_000 {
		t.Errorf("clock = %d/%d, want the initial time on both sides", snap.WhiteMs, snap.BlackMs)
	}
	if snap.Presence != [2]bool{true, false} {
		t.Errorf("presence = %v, want white present and black absent", snap.Presence)
	}
	if snap.Over() {
		t.Error("a fresh match must not read as over")
	}
}

func TestMoveIsFannedOutToEveryone(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	spectator, err := h.watch(id)
	if err != nil {
		t.Fatalf("watch: %v", err)
	}
	expectSync(t, white)
	expectSync(t, black)
	expectSync(t, spectator)

	mv := mustMove(t, sim.StartPosition(), "e2e4")
	if err := white.Submit(IntentMove{Move: mv}); err != nil {
		t.Fatalf("submit: %v", err)
	}

	for name, sub := range map[string]*Subscriber{"white": white, "black": black, "spectator": spectator} {
		got := nextOfType[EventMove](t, sub)
		if got.SAN != "e4" {
			t.Errorf("%s saw SAN %q, want e4", name, got.SAN)
		}
		if got.Snap.Ply() != 1 || got.Snap.ToMove != sim.Black {
			t.Errorf("%s saw ply %d to move %v", name, got.Snap.Ply(), got.Snap.ToMove)
		}
	}
}

func TestSpectatorsCannotAct(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	spectator, err := h.watch(id)
	if err != nil {
		t.Fatalf("watch: %v", err)
	}
	expectSync(t, spectator)

	// Every intent type, because "spectators cannot act" is not a property of
	// moves in particular.
	for _, in := range []Intent{
		IntentMove{Move: mustMove(t, sim.StartPosition(), "e2e4")},
		IntentResign{},
		IntentOfferDraw{},
		IntentRespondDraw{Accept: true},
		IntentClaimDraw{Kind: ClaimThreefold},
		IntentRematch{},
	} {
		if err := spectator.Submit(in); !errors.Is(err, ErrNotAPlayer) {
			t.Errorf("Submit(%T) = %v, want ErrNotAPlayer", in, err)
		}
	}

	// And the board did not move.
	white := h.join(id, fpWhite)
	if snap := expectSync(t, white); snap.Ply() != 0 {
		t.Errorf("a spectator changed the position: ply %d", snap.Ply())
	}
}

func TestMoveFromTheWrongSideIsRefusedAndChangesNothing(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	// Black tries to move first.
	mv := mustMove(t, sim.StartPosition(), "e2e4")
	if err := black.Submit(IntentMove{Move: mv}); !errors.Is(err, ErrNotYourTurn) {
		t.Fatalf("Submit from the wrong side = %v, want ErrNotYourTurn", err)
	}

	snap, err := white.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Ply() != 0 || sim.FEN(snap.Position) != sim.StartFEN {
		t.Errorf("a refused move changed the game: %s", sim.FEN(snap.Position))
	}
	if snap.Clock.WhiteMs != 180_000 || snap.Clock.BlackMs != 180_000 {
		t.Errorf("a refused move touched the clock: %+v", snap.Clock)
	}
}

func TestIllegalMoveIsRejectedAndChangesNothing(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white := h.join(id, fpWhite)
	expectSync(t, white)

	// e2e5 is well-formed and not legal. This is also the guard that makes a
	// misbehaving engine harmless: sim.Apply is the only way onto the board.
	illegal := sim.Move{From: 12, To: 36, Promotion: sim.NoPiece}
	err := white.Submit(IntentMove{Move: illegal})
	if !errors.Is(err, ErrIllegalMove) {
		t.Fatalf("Submit(illegal) = %v, want ErrIllegalMove", err)
	}
	snap, _ := white.Snapshot()
	if snap.Ply() != 0 {
		t.Errorf("an illegal move was applied: ply %d", snap.Ply())
	}
}

func TestResignationEndsTheMatch(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	if err := white.Submit(IntentResign{}); err != nil {
		t.Fatalf("resign: %v", err)
	}
	got := nextOfType[EventResult](t, black)
	if got.Result != sim.BlackWins || got.Termination != sim.Resignation {
		t.Errorf("result = %v/%v, want black wins by resignation", got.Result, got.Termination)
	}

	// The row records it, and a second intent is refused.
	row, err := h.store.LoadMatch(context.Background(), id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.Result != "0-1" || row.Termination != "resignation" || !row.Ended() {
		t.Errorf("stored row = %+v", row)
	}
	if err := black.Submit(IntentResign{}); !errors.Is(err, ErrMatchOver) {
		t.Errorf("resigning a finished match = %v, want ErrMatchOver", err)
	}
}

func TestCheckmateEndsTheMatch(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	// Fool's mate.
	play(t, h, white, black, "f2f3", "e7e5", "g2g4", "d8h4")

	got := nextOfType[EventResult](t, white)
	if got.Result != sim.BlackWins || got.Termination != sim.Checkmate {
		t.Errorf("result = %v/%v, want black wins by checkmate", got.Result, got.Termination)
	}
	if got.Snap.SAN[3] != "Qh4#" {
		t.Errorf("final SAN = %q, want Qh4#", got.Snap.SAN[3])
	}
}

// TestOnlyTheMoveListIsPersisted is the storage half of "the move list is the
// save": what lands in SQLite is UCI text and three clock integers, and it
// replays back to exactly the position the actor holds.
func TestOnlyTheMoveListIsPersisted(t *testing.T) {
	h := newHarness(t)
	tc := h.timeControl("blitz-3-2")
	id := h.createHumanMatch(tc, false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	play(t, h, white, black, "e2e4", "e7e5", "g1f3", "b8c6")

	// Autosave is an hour away in this harness, so force the write the way a
	// detach does.
	white.Close()
	expectClosed(t, white)

	row, err := h.store.LoadMatch(context.Background(), id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.Moves != "e2e4 e7e5 g1f3 b8c6" {
		t.Errorf("stored moves = %q", row.Moves)
	}
	replayed, err := sim.Replay(sim.StartPosition(), row.Moves, tc)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	live, err := black.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if replayed.Position != live.Position {
		t.Errorf("the stored game replays to a different position\n got %s\nwant %s",
			sim.FEN(replayed.Position), sim.FEN(live.Position))
	}
}

func TestAutosaveHeartbeatDoesNotMutate(t *testing.T) {
	h := newHarnessWithAutosave(t, 20*time.Millisecond)
	tc := h.timeControl("blitz-3-2")
	id := h.createHumanMatch(tc, false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)
	play(t, h, white, black, "e2e4")

	before, err := black.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	// Let several ticks land. The clock is frozen, so nothing about the game
	// may change across them — the tick persists and reports, and that is all.
	time.Sleep(120 * time.Millisecond)
	after, err := black.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if after.Position != before.Position || after.Clock != before.Clock {
		t.Errorf("the autosave tick mutated the game\n got %+v\nwas %+v", after.Clock, before.Clock)
	}

	// It does push a derived clock reading, and it does write the heartbeat.
	_ = nextOfType[EventClock](t, black)
	row, err := h.store.LoadMatch(context.Background(), id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.LastSeenAtMs < h.clock.now() {
		t.Errorf("last_seen_at = %d, want it caught up to %d", row.LastSeenAtMs, h.clock.now())
	}
}

func TestDrawOfferIsClearedByTheNextMove(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	if err := white.Submit(IntentOfferDraw{}); err != nil {
		t.Fatalf("offer: %v", err)
	}
	offer := nextOfType[EventOffer](t, black)
	if !offer.Active || offer.From != SeatWhite || offer.Kind != OfferDraw {
		t.Fatalf("offer event = %+v", offer)
	}

	// White then moves, which withdraws the offer with the position it was
	// about.
	play(t, h, white, black, "e2e4")

	if err := black.Submit(IntentRespondDraw{Accept: true}); !errors.Is(err, ErrNoOffer) {
		t.Fatalf("accepting a stale offer = %v, want ErrNoOffer", err)
	}
	snap, _ := black.Snapshot()
	if snap.Offer != nil {
		t.Errorf("offer survived a move: %+v", snap.Offer)
	}
	if snap.Over() {
		t.Error("a stale acceptance must not have drawn the game")
	}
}

func TestDrawOfferAcceptedAndDeclined(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	if err := white.Submit(IntentOfferDraw{}); err != nil {
		t.Fatalf("offer: %v", err)
	}
	// Both sides see the offer go up, the offerer included — a client needs to
	// know its own offer landed.
	_ = nextOfType[EventOffer](t, black)
	if up := nextOfType[EventOffer](t, white); !up.Active {
		t.Fatalf("the offerer's own event = %+v, want it active", up)
	}

	// Only one offer at a time, and the offerer cannot answer themselves.
	if err := black.Submit(IntentOfferDraw{}); !errors.Is(err, ErrOfferOutstanding) {
		t.Errorf("second offer = %v, want ErrOfferOutstanding", err)
	}
	if err := white.Submit(IntentRespondDraw{Accept: true}); !errors.Is(err, ErrNoOffer) {
		t.Errorf("answering your own offer = %v, want ErrNoOffer", err)
	}

	if err := black.Submit(IntentRespondDraw{Accept: false}); err != nil {
		t.Fatalf("decline: %v", err)
	}
	down := nextOfType[EventOffer](t, white)
	if down.Active {
		t.Error("declining must take the offer down")
	}

	// A fresh offer from the same player is rate-limited: one per ten plies.
	if err := white.Submit(IntentOfferDraw{}); !errors.Is(err, ErrOfferTooSoon) {
		t.Errorf("immediate re-offer = %v, want ErrOfferTooSoon", err)
	}
	// The other player is not.
	if err := black.Submit(IntentOfferDraw{}); err != nil {
		t.Fatalf("the other player's first offer: %v", err)
	}
	if err := white.Submit(IntentRespondDraw{Accept: true}); err != nil {
		t.Fatalf("accept: %v", err)
	}
	got := nextOfType[EventResult](t, white)
	if got.Result != sim.Draw || got.Termination != sim.Agreement {
		t.Errorf("result = %v/%v, want a draw by agreement", got.Result, got.Termination)
	}
}

func TestClaimDraw(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	if err := white.Submit(IntentClaimDraw{Kind: ClaimThreefold}); !errors.Is(err, ErrNotClaimable) {
		t.Fatalf("claiming threefold on move one = %v, want ErrNotClaimable", err)
	}

	// Two knight cycles bring the start position up to its third occurrence.
	play(t, h, white, black,
		"g1f3", "g8f6", "f3g1", "f6g8",
		"g1f3", "g8f6", "f3g1", "f6g8")

	if err := white.Submit(IntentClaimDraw{Kind: ClaimThreefold}); err != nil {
		t.Fatalf("claim: %v", err)
	}
	got := nextOfType[EventResult](t, black)
	if got.Result != sim.Draw || got.Termination != sim.ThreefoldRepetition {
		t.Errorf("result = %v/%v, want a draw by repetition", got.Result, got.Termination)
	}
}

func TestRematchNeedsAFinishedGame(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	if err := white.Submit(IntentRematch{}); !errors.Is(err, ErrMatchLive) {
		t.Fatalf("rematch mid-game = %v, want ErrMatchLive", err)
	}

	if err := white.Submit(IntentResign{}); err != nil {
		t.Fatalf("resign: %v", err)
	}
	_ = nextOfType[EventResult](t, black)

	if err := white.Submit(IntentRematch{}); err != nil {
		t.Fatalf("rematch: %v", err)
	}
	got := nextOfType[EventOffer](t, black)
	if got.Kind != OfferRematch || !got.Active || got.From != SeatWhite {
		t.Errorf("rematch offer = %+v", got)
	}
}

// mustMove resolves UCI against a position, failing the test if it is not
// legal there.
func mustMove(t *testing.T, p sim.Position, uci string) sim.Move {
	t.Helper()
	mv, err := sim.ParseUCI(p, uci)
	if err != nil {
		t.Fatalf("ParseUCI(%q): %v", uci, err)
	}
	return mv
}

// play submits a sequence of moves, resolving each against the actor's own
// current position and sending it from whichever seat is on the move. Picking
// the seat from the position rather than from the loop index means a caller
// can break a line across several play calls without having to remember whose
// turn it left off on.
func play(t *testing.T, h *harness, white, black *Subscriber, moves ...string) {
	t.Helper()
	for i, uci := range moves {
		snap, err := white.Snapshot()
		if err != nil {
			t.Fatalf("ply %d snapshot: %v", i+1, err)
		}
		sub := white
		if snap.ToMove == sim.Black {
			sub = black
		}
		mv := mustMove(t, snap.Position, uci)
		if err := sub.Submit(IntentMove{Move: mv}); err != nil {
			t.Fatalf("ply %d (%s): %v", i+1, uci, err)
		}
	}
}
