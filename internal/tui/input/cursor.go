package input

import "github.com/mynameis-nigel/ssh-chess/internal/tui/view"

// Direction is a cursor step, in the player's frame of reference.
type Direction uint8

// The four directions, as the player sees them on screen.
const (
	Up Direction = iota
	Down
	Left
	Right
)

// MoveCursor steps the cursor one square, clamped at the edges.
//
// Two things matter here. First, the board does not wrap: a cursor at a1
// pressing left or down stays at a1. Wrapping round a chessboard is
// disorienting in a way it is not in a list, because the board has a fixed
// geometry the player is holding in their head.
//
// Second, flipped is honoured. "Left" means one square left *on screen*, which
// is a file lower normally and a file higher when Black is at the bottom. This
// is the only place in the codebase where flipping affects anything other than
// drawing, and it is confined to converting a keystroke into a square index —
// the index itself is always in the a1 = 0 frame.
func MoveCursor(sq int, d Direction, flipped bool) int {
	if sq < 0 || sq > 63 {
		return clampSquare(sq)
	}
	file, rank := view.FileOf(sq), view.RankOf(sq)

	step := 1
	if flipped {
		step = -1
	}
	switch d {
	case Up:
		rank += step
	case Down:
		rank -= step
	case Left:
		file -= step
	case Right:
		file += step
	}

	return view.SquareIndex(clamp(file, 0, 7), clamp(rank, 0, 7))
}

func clamp(v, lo, hi int) int {
	if v < lo {
		return lo
	}
	if v > hi {
		return hi
	}
	return v
}

func clampSquare(sq int) int { return clamp(sq, 0, 63) }
