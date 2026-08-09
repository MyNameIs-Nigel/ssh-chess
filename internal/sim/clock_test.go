package sim

import (
	"testing"
	"time"
)

var (
	blitz3plus2  = TimeControl{ID: "blitz-3-2", InitialMs: 180_000, IncrementMs: 2_000}
	bullet1plus0 = TimeControl{ID: "bullet-1-0", InitialMs: 60_000}
	untimed      = TimeControl{ID: "untimed", Untimed: true}
)

func TestNewClock(t *testing.T) {
	c := NewClock(blitz3plus2, 1_000)
	if c.WhiteMs != 180_000 || c.BlackMs != 180_000 {
		t.Errorf("both sides start on the initial time, got %d/%d", c.WhiteMs, c.BlackMs)
	}
	if c.TurnStartedAtMs != 1_000 {
		t.Errorf("TurnStartedAtMs = %d, want 1000", c.TurnStartedAtMs)
	}
	if c.IncrementMs != 2_000 {
		t.Errorf("IncrementMs = %d, want 2000", c.IncrementMs)
	}
}

func TestRemaining(t *testing.T) {
	base := NewClock(blitz3plus2, 10_000)
	for _, tc := range []struct {
		name         string
		clock        Clock
		toMove       Color
		nowMs        int64
		wantW, wantB int64
	}{
		{"nothing elapsed", base, White, 10_000, 180_000, 180_000},
		{"only the mover spends", base, White, 15_000, 175_000, 180_000},
		{"black to move spends instead", base, Black, 15_000, 180_000, 175_000},
		{"clamped at zero, never negative", base, White, 400_000, 0, 180_000},
		{"a clock stamped in the future does not refund time", base, White, 5_000, 180_000, 180_000},
		{"untimed always reads the initial value", NewClock(untimed, 0), White, 9_999_999, 0, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			gotW, gotB := Remaining(tc.clock, tc.toMove, tc.nowMs)
			if gotW != tc.wantW || gotB != tc.wantB {
				t.Errorf("Remaining = %d/%d, want %d/%d", gotW, gotB, tc.wantW, tc.wantB)
			}
		})
	}
}

func TestFlagged(t *testing.T) {
	c := NewClock(bullet1plus0, 0)
	for _, tc := range []struct {
		name    string
		clock   Clock
		toMove  Color
		nowMs   int64
		wantWho Color
		wantYes bool
	}{
		{"a millisecond left", c, White, 59_999, White, false},
		{"exactly out", c, White, 60_000, White, true},
		{"well past", c, White, 61_000, White, true},
		{"the idle side never flags", c, Black, 999_999, Black, true},
		{"untimed never flags", NewClock(untimed, 0), White, 1 << 40, White, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			who, yes := Flagged(tc.clock, tc.toMove, tc.nowMs)
			if yes != tc.wantYes || (yes && who != tc.wantWho) {
				t.Errorf("Flagged = %v, %v; want %v, %v", who, yes, tc.wantWho, tc.wantYes)
			}
		})
	}
}

// TestOnlyTheSideToMoveCanFlag states the property the table above only
// implies: whoever is on move is the only clock running, so the other side's
// remaining time is untouched no matter how long the turn lasts.
func TestOnlyTheSideToMoveCanFlag(t *testing.T) {
	c := NewClock(bullet1plus0, 0)
	_, blackMs := Remaining(c, White, 10_000_000)
	if blackMs != 60_000 {
		t.Errorf("black's clock moved while white was thinking: %d", blackMs)
	}
	if _, flagged := Flagged(c, White, 10_000_000); !flagged {
		t.Error("white must have flagged")
	}
}

func TestOnMove(t *testing.T) {
	c := NewClock(blitz3plus2, 0)

	// White thinks for 5 s, then plays: 180 - 5 + 2 = 177.
	c = OnMove(c, White, 5_000)
	if c.WhiteMs != 177_000 {
		t.Errorf("white after 5 s and a 2 s increment = %d, want 177000", c.WhiteMs)
	}
	if c.BlackMs != 180_000 {
		t.Errorf("black must be untouched, got %d", c.BlackMs)
	}
	if c.TurnStartedAtMs != 5_000 {
		t.Errorf("the turn must restart at the move, got %d", c.TurnStartedAtMs)
	}

	// Black thinks for 1 s: 180 - 1 + 2 = 181, which is more than they began
	// with. That is what an increment is for.
	c = OnMove(c, Black, 6_000)
	if c.BlackMs != 181_000 {
		t.Errorf("black after 1 s and a 2 s increment = %d, want 181000", c.BlackMs)
	}
}

func TestOnMoveClampsBeforeAddingTheIncrement(t *testing.T) {
	c := NewClock(blitz3plus2, 0)
	c = OnMove(c, White, 500_000) // massively over
	if c.WhiteMs != 2_000 {
		t.Errorf("an overrun clock must clamp to zero and then take the increment, got %d", c.WhiteMs)
	}
}

func TestOnMoveUntimedOnlyRestampsTheTurn(t *testing.T) {
	c := NewClock(untimed, 0)
	c = OnMove(c, White, 12_345)
	if c.WhiteMs != 0 || c.BlackMs != 0 {
		t.Errorf("untimed clocks hold no time, got %d/%d", c.WhiteMs, c.BlackMs)
	}
	if c.TurnStartedAtMs != 12_345 {
		t.Errorf("TurnStartedAtMs = %d, want 12345", c.TurnStartedAtMs)
	}
}

func TestUntilFlag(t *testing.T) {
	c := NewClock(bullet1plus0, 1_000)
	for _, tc := range []struct {
		name   string
		clock  Clock
		toMove Color
		nowMs  int64
		want   time.Duration
	}{
		{"the whole clock", c, White, 1_000, 60 * time.Second},
		{"to the millisecond", c, White, 1_001, 59_999 * time.Millisecond},
		{"a single millisecond left", c, White, 60_999, time.Millisecond},
		{"already flagged", c, White, 61_000, 0},
		{"untimed effectively never", NewClock(untimed, 0), White, 0, NoFlagHorizon},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := UntilFlag(tc.clock, tc.toMove, tc.nowMs); got != tc.want {
				t.Errorf("UntilFlag = %v, want %v", got, tc.want)
			}
		})
	}
}

func TestUntilFlagTracksTheSideToMove(t *testing.T) {
	c := NewClock(bullet1plus0, 0)
	c.BlackMs = 10_000
	if got := UntilFlag(c, Black, 0); got != 10*time.Second {
		t.Errorf("UntilFlag for black = %v, want 10s", got)
	}
	if got := UntilFlag(c, White, 0); got != 60*time.Second {
		t.Errorf("UntilFlag for white = %v, want 60s", got)
	}
}

func TestCreditDowntime(t *testing.T) {
	c := NewClock(blitz3plus2, 1_000)

	// Without a credit, ten seconds of downtime costs the player on move ten
	// seconds they never had the chance to spend.
	if w, _ := Remaining(c, White, 11_000); w != 170_000 {
		t.Fatalf("precondition: %d", w)
	}

	credited := CreditDowntime(c, 10_000)
	if w, _ := Remaining(credited, White, 11_000); w != 180_000 {
		t.Errorf("after crediting 10 s of downtime white has %d, want 180000", w)
	}
	// Time spent while the server was up still counts.
	if w, _ := Remaining(credited, White, 16_000); w != 175_000 {
		t.Errorf("after the credit, five more seconds of thinking leaves %d, want 175000", w)
	}
	if same := CreditDowntime(c, -5); same != c {
		t.Error("a negative or zero downtime must change nothing")
	}
}
