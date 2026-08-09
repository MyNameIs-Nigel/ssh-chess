package match

import (
	"context"
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

func TestCreateAndActiveFor(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)

	got, ok := h.mgr.ActiveFor(t.Context(), fpWhite)
	if !ok || got != id {
		t.Errorf("ActiveFor(white) = %q, %v; want %q", got, ok, id)
	}
	if got, ok := h.mgr.ActiveFor(t.Context(), fpBlack); !ok || got != id {
		t.Errorf("ActiveFor(black) = %q, %v; want %q", got, ok, id)
	}
	if _, ok := h.mgr.ActiveFor(t.Context(), "SHA256:nobody"); ok {
		t.Error("ActiveFor for a stranger must be false")
	}

	white := h.join(id, fpWhite)
	expectSync(t, white)
	if err := white.Submit(IntentResign{}); err != nil {
		t.Fatalf("resign: %v", err)
	}
	if _, ok := h.mgr.ActiveFor(t.Context(), fpWhite); ok {
		t.Error("a finished match must not show as active")
	}
}

func TestJoinRefusesAStranger(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)

	if _, err := h.mgr.Join(t.Context(), id, "SHA256:nobody"); !errors.Is(err, ErrSeatTaken) {
		t.Errorf("Join by a stranger = %v, want ErrSeatTaken", err)
	}
	if _, err := h.mgr.Join(t.Context(), id, ""); !errors.Is(err, ErrSeatTaken) {
		t.Errorf("Join with no fingerprint = %v, want ErrSeatTaken", err)
	}
	if _, err := h.mgr.Join(t.Context(), "no-such-match", fpWhite); !errors.Is(err, ErrNotFound) {
		t.Errorf("Join to a missing match = %v, want ErrNotFound", err)
	}
}

func TestWatchRefusesPrivateMatchesAndRespectsTheLimit(t *testing.T) {
	h := newHarness(t)

	private := h.createHumanMatch(h.timeControl("blitz-3-2"), true)
	if _, err := h.watch(private); !errors.Is(err, ErrNotWatchable) {
		t.Errorf("watching a private match = %v, want ErrNotWatchable", err)
	}

	public := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	for i := 0; i < 8; i++ { // the harness allows eight
		if _, err := h.watch(public); err != nil {
			t.Fatalf("spectator %d: %v", i+1, err)
		}
	}
	if _, err := h.watch(public); !errors.Is(err, ErrNotWatchable) {
		t.Errorf("the ninth spectator = %v, want ErrNotWatchable", err)
	}
}

// TestAnEmptySeatDoesNotStopTheActor is the lifecycle rule that most separates
// this from ssh-farm, where an actor stops as soon as its last session leaves.
func TestAnEmptySeatDoesNotStopTheActor(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)
	play(t, h, white, black, "e2e4")

	white.Close()
	black.Close()
	expectClosed(t, white)
	expectClosed(t, black)

	h.mgr.mu.Lock()
	_, resident := h.mgr.actors[id]
	h.mgr.mu.Unlock()
	if !resident {
		t.Fatal("the actor stopped when both seats emptied; an unattended game must keep running")
	}

	// And the clock is still running for whoever is on move.
	h.clock.advance(5 * time.Second)
	rejoined := h.join(id, fpBlack)
	snap := expectSync(t, rejoined)
	if snap.BlackMs != 175_000 {
		t.Errorf("black's clock = %d, want 175000 — an empty seat does not pause the clock", snap.BlackMs)
	}
	if snap.Ply() != 1 {
		t.Errorf("the game lost its move: ply %d", snap.Ply())
	}
}

// TestAFinishedMatchWithNobodyWatchingStops is the other half of the rule.
func TestAFinishedMatchWithNobodyWatchingStops(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	if err := white.Submit(IntentResign{}); err != nil {
		t.Fatalf("resign: %v", err)
	}
	_ = nextOfType[EventResult](t, black)

	white.Close()
	black.Close()
	expectClosed(t, white)
	expectClosed(t, black)

	deadline := time.Now().Add(3 * time.Second)
	for {
		h.mgr.mu.Lock()
		_, resident := h.mgr.actors[id]
		h.mgr.mu.Unlock()
		if !resident {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("a finished match with no subscribers was never retired")
		}
		time.Sleep(5 * time.Millisecond)
	}

	// And it cannot be rejoined: it is over.
	if _, err := h.mgr.Join(t.Context(), id, fpWhite); !errors.Is(err, ErrMatchOver) {
		t.Errorf("joining a finished match = %v, want ErrMatchOver", err)
	}
}

// TestShutdownFlushesAndAFreshManagerResumes is the redeploy-loses-nothing
// test, ported from ../ssh-farm/internal/game/game_test.go's
// TestShutdownFlushesAndKicksEveryone.
func TestShutdownFlushesAndAFreshManagerResumes(t *testing.T) {
	h := newHarness(t)
	tc := h.timeControl("blitz-3-2")
	id := h.createHumanMatch(tc, false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	// Play, spending real clock time, so there is something to lose.
	h.clock.advance(4 * time.Second)
	play(t, h, white, black, "e2e4")
	h.clock.advance(3 * time.Second)
	play(t, h, white, black, "e7e5")
	h.clock.advance(2 * time.Second)
	play(t, h, white, black, "g1f3")

	before, err := white.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}

	if err := h.mgr.Shutdown(t.Context()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	// Everyone's channel closed, and nobody was told the game ended, because
	// it did not.
	expectClosed(t, white)
	expectClosed(t, black)

	// New attaches are refused while the listener is still up.
	if _, err := h.mgr.Join(t.Context(), id, fpWhite); !errors.Is(err, ErrShuttingDown) {
		t.Errorf("Join during shutdown = %v, want ErrShuttingDown", err)
	}
	if _, err := h.mgr.Watch(t.Context(), id); !errors.Is(err, ErrShuttingDown) {
		t.Errorf("Watch during shutdown = %v, want ErrShuttingDown", err)
	}
	if _, err := h.mgr.Create(t.Context(), Spec{TimeControl: tc}, h.clock.now()); !errors.Is(err, ErrShuttingDown) {
		t.Errorf("Create during shutdown = %v, want ErrShuttingDown", err)
	}

	// A fresh manager over the same file resumes at the same position and the
	// same clock.
	next := h.reopen(t)
	resumed := next.join(id, fpWhite)
	after := expectSync(t, resumed)

	if after.Position != before.Position {
		t.Errorf("resumed position\n got %s\nwant %s", sim.FEN(after.Position), sim.FEN(before.Position))
	}
	if after.Clock.WhiteMs != before.Clock.WhiteMs || after.Clock.BlackMs != before.Clock.BlackMs {
		t.Errorf("resumed clock = %d/%d, want %d/%d",
			after.Clock.WhiteMs, after.Clock.BlackMs, before.Clock.WhiteMs, before.Clock.BlackMs)
	}
	if after.Clock.TurnStartedAtMs != before.Clock.TurnStartedAtMs {
		t.Errorf("resumed turn start = %d, want %d", after.Clock.TurnStartedAtMs, before.Clock.TurnStartedAtMs)
	}
	if after.Clock.IncrementMs != 2_000 {
		t.Errorf("resumed increment = %d, want 2000 — the time control must be resolved from its id", after.Clock.IncrementMs)
	}
	if len(after.SAN) != 3 || after.SAN[2] != "Nf3" {
		t.Errorf("resumed SAN = %v", after.SAN)
	}

	// And the resumed match is playable.
	blackAgain := next.join(id, fpBlack)
	expectSync(t, blackAgain)
	if err := blackAgain.Submit(IntentMove{Move: mustMove(t, after.Position, "b8c6")}); err != nil {
		t.Errorf("the resumed match will not accept a move: %v", err)
	}
}

func TestShutdownIsBoundedByItsContext(t *testing.T) {
	h := newHarness(t)
	h.createHumanMatch(h.timeControl("blitz-3-2"), false)

	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	// Already-cancelled: Shutdown must return rather than block, whether or
	// not the flush managed to finish first.
	done := make(chan error, 1)
	go func() { done <- h.mgr.Shutdown(ctx) }()
	select {
	case <-done:
	case <-time.After(3 * time.Second):
		t.Fatal("Shutdown ignored a cancelled context")
	}
}

func TestResumeOfACorruptRowRetiresItRatherThanFailingTheProcess(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	if err := h.mgr.Shutdown(t.Context()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}

	next := h.reopen(t)
	if err := next.store.SaveMatch(t.Context(), id, "e2e4 e7e5 e2e4", 1, 2, 3, 4); err != nil {
		t.Fatalf("write a corrupt move list: %v", err)
	}

	if _, err := next.mgr.Join(t.Context(), id, fpWhite); err == nil {
		t.Fatal("joining a match whose move list does not replay must fail")
	}
	row, err := next.store.LoadMatch(t.Context(), id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !row.Ended() || row.Termination != TerminationCorrupt || row.Result != "*" {
		t.Errorf("corrupt row = %+v, want it retired with result '*'", row)
	}

	// The manager is still perfectly usable.
	other, err := next.mgr.Create(t.Context(), Spec{
		White:       Occupant{Fingerprint: fpWhite},
		Black:       Occupant{Engine: &EngineSpec{Level: 3}},
		TimeControl: next.timeControl("blitz-3-2"),
	}, next.clock.now())
	if err != nil {
		t.Fatalf("the manager stopped working after one bad row: %v", err)
	}
	expectSync(t, next.join(other, fpWhite))
}

func TestLiveListsResidentMatches(t *testing.T) {
	h := newHarness(t)
	tc := h.timeControl("blitz-3-2")
	id, err := h.mgr.Create(t.Context(), Spec{
		White:       Occupant{Fingerprint: fpWhite},
		Black:       Occupant{Engine: &EngineSpec{Level: 5}},
		TimeControl: tc,
	}, h.clock.now())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	white := h.join(id, fpWhite)
	expectSync(t, white)

	live := h.mgr.Live()
	if len(live) != 1 {
		t.Fatalf("Live() = %d matches, want 1", len(live))
	}
	got := live[0]
	if got.ID != id || got.WhiteFP != fpWhite || got.BlackFP != "" || got.BlackLevel != 5 {
		t.Errorf("listing = %+v", got)
	}
	if got.TimeControl != "blitz-3-2" || got.ToMove != sim.White || got.Ply != 0 {
		t.Errorf("listing = %+v", got)
	}
}

// TestSeatAttachesADriverWithoutAFingerprint is the hook phase2/03 uses. The
// actor cannot tell this subscriber from the human one beside it.
func TestSeatAttachesADriverWithoutAFingerprint(t *testing.T) {
	h := newHarness(t)
	tc := h.timeControl("blitz-3-2")
	id, err := h.mgr.Create(t.Context(), Spec{
		White:       Occupant{Fingerprint: fpWhite},
		Black:       Occupant{Engine: &EngineSpec{Level: 2}},
		TimeControl: tc,
	}, h.clock.now())
	if err != nil {
		t.Fatalf("create: %v", err)
	}

	human := h.join(id, fpWhite)
	driver, err := h.mgr.Seat(t.Context(), id, SeatBlack)
	if err != nil {
		t.Fatalf("seat: %v", err)
	}
	expectSync(t, human)
	expectSync(t, driver)

	if driver.Role() != RoleBlack {
		t.Errorf("driver role = %v, want black", driver.Role())
	}
	play(t, h, human, driver, "e2e4", "e7e5")

	snap, err := human.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Ply() != 2 {
		t.Errorf("ply = %d, want both moves applied", snap.Ply())
	}
	// The row records the level, but the actor never consulted it.
	row, err := h.store.LoadMatch(t.Context(), id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if row.BlackBot != 2 || row.BlackFP != "" {
		t.Errorf("stored seat = level %d, fingerprint %q", row.BlackBot, row.BlackFP)
	}
}

// TestConcurrentDriversAndSpectators is the -race test the spec asks for: two
// drivers and three spectators against one actor, all at once.
func TestConcurrentDriversAndSpectators(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("untimed"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	line := legalLine(t, 40)

	var wg sync.WaitGroup
	stop := make(chan struct{})

	// Three spectators, reading hard.
	for i := 0; i < 3; i++ {
		sub, err := h.watch(id)
		if err != nil {
			t.Fatalf("watch %d: %v", i, err)
		}
		wg.Add(1)
		go func(s *Subscriber) {
			defer wg.Done()
			for range s.Events() {
				// Also poke the pull side, so reads and pushes overlap.
				_, _ = s.Snapshot()
			}
		}(sub)
	}

	// Two drivers taking turns, each looping on its own event channel in
	// exactly the shape phase2/03's driver and phase2/05's model both use.
	drive := func(sub *Subscriber, seat Seat) {
		defer wg.Done()
		for {
			select {
			case <-stop:
				return
			case ev, ok := <-sub.Events():
				if !ok {
					return
				}
				snap := frameOf(ev)
				if snap == nil || snap.ToMove != seat.Color() {
					continue
				}
				ply := snap.Ply()
				if ply >= len(line) {
					return
				}
				_ = sub.Submit(IntentMove{Move: line[ply]})
			}
		}
	}
	wg.Add(2)
	go drive(white, SeatWhite)
	go drive(black, SeatBlack)

	// Kick the first driver: white is on move but has already read its sync.
	if err := white.Submit(IntentMove{Move: line[0]}); err != nil {
		t.Fatalf("opening move: %v", err)
	}

	deadline := time.Now().Add(10 * time.Second)
	for {
		snap, err := mustSnapshot(h, id)
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		if snap.Ply() >= len(line) {
			break
		}
		if time.Now().After(deadline) {
			t.Fatalf("stalled at ply %d of %d", snap.Ply(), len(line))
		}
		time.Sleep(5 * time.Millisecond)
	}

	close(stop)
	if err := h.mgr.Shutdown(t.Context()); err != nil {
		t.Fatalf("shutdown: %v", err)
	}
	wg.Wait()

	row, err := h.store.LoadMatch(context.Background(), id)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	replayed, err := sim.Replay(sim.StartPosition(), row.Moves, sim.TimeControl{Untimed: true})
	if err != nil {
		t.Fatalf("the persisted move list does not replay: %v", err)
	}
	if replayed.Ply() != len(line) {
		t.Errorf("persisted %d plies, want %d", replayed.Ply(), len(line))
	}
}

// frameOf pulls the snapshot out of whichever event carries one.
func frameOf(ev Event) *Snapshot {
	switch typed := ev.(type) {
	case EventSync:
		return &typed.Snap
	case EventMove:
		return &typed.Snap
	case EventResult:
		return &typed.Snap
	}
	return nil
}

// mustSnapshot reads a frame straight off the actor, without a subscriber.
func mustSnapshot(h *harness, id string) (Snapshot, error) {
	h.mgr.mu.Lock()
	a, ok := h.mgr.actors[id]
	h.mgr.mu.Unlock()
	if !ok {
		return Snapshot{}, store.ErrNotFound
	}
	var snap Snapshot
	if !a.do(func() { snap = a.snapshot(h.mgr.now()) }) {
		return Snapshot{}, ErrMatchClosed
	}
	return snap, nil
}
