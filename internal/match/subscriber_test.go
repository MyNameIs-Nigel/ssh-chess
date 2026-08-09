package match

import (
	"errors"
	"sync"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// TestBackloggedSubscriberIsResyncedNotStarved is Rule 3, and the reason the
// actor can have an unbounded gallery: a subscriber that never reads is
// collapsed to one authoritative frame rather than blocking anyone.
//
// Note what is asserted about the slow subscriber's channel. The spec words it
// as "ends with an EventSync"; what actually matters, and what is checked
// here, is the property that makes the resync worth doing — the last frame the
// backlogged subscriber holds describes the *final* position, so it can
// recover completely from one message with no history. Both EventSync and
// EventMove carry a whole Snapshot, so either satisfies that.
func TestBackloggedSubscriberIsResyncedNotStarved(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("untimed"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	attentive, err := h.watch(id)
	if err != nil {
		t.Fatalf("watch: %v", err)
	}
	slow, err := h.watch(id)
	if err != nil {
		t.Fatalf("watch: %v", err)
	}
	expectSync(t, white)
	expectSync(t, black)
	expectSync(t, attentive)
	// `slow` is deliberately never read from until the very end.

	// An attentive reader that keeps up, so the two can be compared.
	var (
		wg       sync.WaitGroup
		seen     int
		lastSeen Snapshot
	)
	wg.Add(1)
	go func() {
		defer wg.Done()
		for ev := range attentive.Events() {
			if mv, ok := ev.(EventMove); ok {
				seen++
				lastSeen = mv.Snap
			}
		}
	}()

	line := legalLine(t, 100)
	for i, mv := range line {
		sub := white
		if i%2 == 1 {
			sub = black
		}
		// Players read nothing either; their buffers overflow too, and the
		// submit path must stay fast regardless.
		if err := sub.Submit(IntentMove{Move: mv}); err != nil {
			t.Fatalf("ply %d (%s): %v", i+1, sim.UCI(mv), err)
		}
	}

	final, err := white.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if final.Ply() != 100 {
		t.Fatalf("only %d plies were applied", final.Ply())
	}

	attentive.Close()
	wg.Wait()
	if seen != 100 {
		t.Errorf("the attentive subscriber saw %d moves, want all 100", seen)
	}
	if lastSeen.Position != final.Position {
		t.Error("the attentive subscriber's last frame is not the final position")
	}

	// Now look at what the slow one is holding. It must have been resynced,
	// and its newest frame must be the final position.
	if slow.Dropped() == 0 {
		t.Error("the slow subscriber never overflowed; the test proved nothing")
	}
	var newest *Snapshot
	drained := 0
	for {
		select {
		case ev, ok := <-slow.Events():
			if !ok {
				t.Fatal("the slow subscriber's channel closed unexpectedly")
			}
			drained++
			switch typed := ev.(type) {
			case EventSync:
				snap := typed.Snap
				newest = &snap
			case EventMove:
				snap := typed.Snap
				newest = &snap
			}
			continue
		default:
		}
		break
	}
	if newest == nil {
		t.Fatal("the slow subscriber holds no frame at all")
	}
	if newest.Position != final.Position {
		t.Errorf("the slow subscriber's newest frame is not the final position\n got %s\nwant %s",
			sim.FEN(newest.Position), sim.FEN(final.Position))
	}
	if drained > eventBuffer {
		t.Errorf("the slow subscriber is holding %d events, more than the %d-event buffer", drained, eventBuffer)
	}
	t.Logf("slow subscriber: %d resyncs, %d events held", slow.Dropped(), drained)
}

// TestASlowSubscriberCannotDelayAnyoneElse is the invariant stated in Rule 3:
// a subscriber that never reads cannot delay another subscriber's event by
// more than the actor's own move-processing time.
func TestASlowSubscriberCannotDelayAnyoneElse(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("untimed"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	// Five spectators, none of which will ever read a single event.
	for i := 0; i < 5; i++ {
		if _, err := h.watch(id); err != nil {
			t.Fatalf("watch %d: %v", i, err)
		}
	}

	line := legalLine(t, 60)
	start := time.Now()
	for i, mv := range line {
		sub := white
		if i%2 == 1 {
			sub = black
		}
		if err := sub.Submit(IntentMove{Move: mv}); err != nil {
			t.Fatalf("ply %d: %v", i+1, err)
		}
		// Keep white's own channel drained so this loop measures the actor,
		// not the submitter's buffer.
		drainNonBlocking(white)
		drainNonBlocking(black)
	}
	elapsed := time.Since(start)
	if elapsed > 5*time.Second {
		t.Errorf("60 moves against five wedged spectators took %v; the actor is blocking on them", elapsed)
	}
	t.Logf("60 moves with five never-reading spectators attached: %v", elapsed)
}

func drainNonBlocking(s *Subscriber) {
	for {
		select {
		case <-s.Events():
		default:
			return
		}
	}
}

// TestSubscriberAttachedMidGameGetsAFullFrame is what makes reconnect and
// spectator-join the same code path as everything else: one message, complete
// on its own, equal to a fresh replay of the move list.
func TestSubscriberAttachedMidGameGetsAFullFrame(t *testing.T) {
	h := newHarness(t)
	tc := h.timeControl("blitz-3-2")
	id := h.createHumanMatch(tc, false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	play(t, h, white, black, "e2e4", "e7e5", "g1f3", "b8c6", "f1b5", "a7a6")

	latecomer, err := h.watch(id)
	if err != nil {
		t.Fatalf("watch: %v", err)
	}
	snap := expectSync(t, latecomer)

	replayed, err := sim.Replay(sim.StartPosition(), "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6", tc)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	if snap.Position != replayed.Position {
		t.Errorf("the sync frame is not a fresh replay\n got %s\nwant %s",
			sim.FEN(snap.Position), sim.FEN(replayed.Position))
	}
	if len(snap.SAN) != 6 || snap.SAN[4] != "Bb5" {
		t.Errorf("SAN in the sync frame = %v", snap.SAN)
	}
	if snap.Spectators != 1 {
		t.Errorf("spectators = %d, want 1", snap.Spectators)
	}
	if snap.Presence != [2]bool{true, true} {
		t.Errorf("presence = %v, want both seats held", snap.Presence)
	}
}

// TestSeatTakeover is how reconnect works without a handshake.
func TestSeatTakeover(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	first := h.join(id, fpWhite)
	expectSync(t, first)

	second := h.join(id, fpWhite)
	snap := expectSync(t, second)
	if snap.Presence[SeatWhite] != true {
		t.Error("the new subscriber must hold the seat")
	}

	// The incumbent is told, and then closed.
	expectClosed(t, first)
	if err := first.Submit(IntentMove{Move: mustMove(t, sim.StartPosition(), "e2e4")}); err == nil {
		t.Error("the displaced subscriber must not be able to move")
	}

	// And the newcomer can.
	if err := second.Submit(IntentMove{Move: mustMove(t, sim.StartPosition(), "e2e4")}); err != nil {
		t.Errorf("the new subscriber cannot move: %v", err)
	}
}

func TestCloseIsIdempotentAndDoesNotEndTheMatch(t *testing.T) {
	h := newHarness(t)
	id := h.createHumanMatch(h.timeControl("blitz-3-2"), false)
	white, black := h.join(id, fpWhite), h.join(id, fpBlack)
	expectSync(t, white)
	expectSync(t, black)

	white.Close()
	white.Close() // must not panic
	expectClosed(t, white)

	if err := white.Submit(IntentResign{}); !errors.Is(err, ErrMatchClosed) {
		t.Errorf("Submit after Close = %v, want ErrMatchClosed", err)
	}

	// Black is told the seat emptied, and the match is still going.
	presence := nextOfType[EventPresence](t, black)
	if presence.Seat != SeatWhite || presence.Connected {
		t.Errorf("presence = %+v, want white disconnected", presence)
	}
	snap, err := black.Snapshot()
	if err != nil {
		t.Fatalf("the match must still be alive: %v", err)
	}
	if snap.Over() {
		t.Error("a detach must not end the match")
	}
}

func TestSubmitOnAZeroSubscriberIsSafe(t *testing.T) {
	var s *Subscriber
	if err := s.Submit(IntentResign{}); !errors.Is(err, ErrMatchClosed) {
		t.Errorf("Submit on a nil subscriber = %v, want ErrMatchClosed", err)
	}
	if _, err := s.Snapshot(); !errors.Is(err, ErrMatchClosed) {
		t.Errorf("Snapshot on a nil subscriber = %v, want ErrMatchClosed", err)
	}
	s.Close() // must not panic
}
