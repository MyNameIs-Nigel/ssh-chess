package input

import (
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

func TestMoveCursor(t *testing.T) {
	cases := []struct {
		name    string
		from    string
		dir     Direction
		flipped bool
		want    string
	}{
		{"up from e4", "e4", Up, false, "e5"},
		{"down from e4", "e4", Down, false, "e3"},
		{"left from e4", "e4", Left, false, "d4"},
		{"right from e4", "e4", Right, false, "f4"},

		// Flipped: the direction is what the player sees, not what the index
		// does. Up the screen is down the board when Black is at the bottom.
		{"up from e4, flipped", "e4", Up, true, "e3"},
		{"down from e4, flipped", "e4", Down, true, "e5"},
		{"left from e4, flipped", "e4", Left, true, "f4"},
		{"right from e4, flipped", "e4", Right, true, "d4"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := MoveCursor(sq(c.from), c.dir, c.flipped)
			if got != sq(c.want) {
				t.Fatalf("MoveCursor(%s, %v, flipped=%v) = %s, want %s",
					c.from, c.dir, c.flipped, view.SquareName(got), c.want)
			}
		})
	}
}

// TestCursorClampsAtEveryEdge: the board does not wrap. Wrapping round a
// chessboard is disorienting in a way it is not in a list, because the player
// is holding a fixed geometry in their head.
func TestCursorClampsAtEveryEdge(t *testing.T) {
	cases := []struct {
		corner  string
		dir     Direction
		flipped bool
	}{
		{"a1", Left, false},
		{"a1", Down, false},
		{"h1", Right, false},
		{"h1", Down, false},
		{"a8", Left, false},
		{"a8", Up, false},
		{"h8", Right, false},
		{"h8", Up, false},
		// The same corners are still corners when the board is flipped; only
		// which key reaches them changes.
		{"a1", Right, true},
		{"a1", Up, true},
		{"h8", Left, true},
		{"h8", Down, true},
	}

	for _, c := range cases {
		got := MoveCursor(sq(c.corner), c.dir, c.flipped)
		if got != sq(c.corner) {
			t.Errorf("MoveCursor(%s, %v, flipped=%v) = %s, want it to stay put",
				c.corner, c.dir, c.flipped, view.SquareName(got))
		}
	}
}

func TestMoveCursorClampsOutOfRangeInput(t *testing.T) {
	for _, in := range []int{-5, 64, 1000} {
		got := MoveCursor(in, Up, false)
		if got < 0 || got > 63 {
			t.Fatalf("MoveCursor(%d) = %d, want a square on the board", in, got)
		}
	}
}

// TestCursorReachesEverySquare walks the board with the arrow keys and checks
// nothing is unreachable, flipped or not.
func TestCursorReachesEverySquare(t *testing.T) {
	for _, flipped := range []bool{false, true} {
		seen := map[int]bool{}
		cur := sq("a1")
		if flipped {
			cur = sq("h8")
		}
		for row := 0; row < 8; row++ {
			for col := 0; col < 8; col++ {
				seen[cur] = true
				cur = MoveCursor(cur, Right, flipped)
			}
			// Back to the left edge, then up one.
			for col := 0; col < 8; col++ {
				cur = MoveCursor(cur, Left, flipped)
			}
			cur = MoveCursor(cur, Up, flipped)
		}
		if len(seen) != 64 {
			t.Fatalf("flipped=%v: reached %d squares, want all 64", flipped, len(seen))
		}
	}
}
