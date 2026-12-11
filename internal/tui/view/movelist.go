package view

import (
	"fmt"
	"strconv"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The move list's columns, in cells from the box's left edge.
const (
	moveNumberCol = 3  // "%3d." — the move number, faint
	moveWhiteCol  = 10 // white's SAN, with the room for the latest move's chip before it
	moveColumnGap = 14 // from white's column to black's, narrowed in a narrow box
	moveMaxSAN    = 7  // the longest SAN a move can have: "exd8=Q+"
	moveNoteCol   = 40 // the quiet right-hand column, when the box is wide enough
	moveNoteWidth = 13 // the longest note: "material even"
)

// drawMoves paints the boxed move list into r: numbered rows pinned to the
// latest move, the latest ply as a brass chip, and a count of the rows scrolled
// out of sight rather than letting them vanish. When the box is wide enough a
// quiet column to the right says whose move it is and where the material
// stands — both read straight off the position, nothing is guessed.
func drawMoves(cv *canvas.Canvas, a theme.Appearance, r canvas.Rect, v GameplayView) {
	t := a.Chrome
	s := canvas.StylesFor(t)
	cv.Box(r, t.Border, s.Line, t.Panel)

	title := s.Subtle
	title.Attr |= canvas.Bold
	cv.Text(r.X+2, r.Y, " MOVES ", title)

	bv := v.Board
	rows := max(0, r.H-2)
	first := max(0, len(bv.Moves)-rows)
	if first > 0 {
		cv.TextRight(r.X+r.W-2, r.Y, " "+t.Glyph("up")+" "+strconv.Itoa(first)+" earlier ", s.Faint)
	}

	if len(bv.Moves) == 0 {
		cv.Text(r.X+moveNumberCol, r.Y+1, "no moves yet", s.Faint)
	}

	gap := min(moveColumnGap, max(moveMaxSAN+2, r.W-2-moveWhiteCol-moveMaxSAN))
	lastPly := 2*len(bv.Moves) - 1
	if n := len(bv.Moves); n > 0 && bv.Moves[n-1].Black == "" {
		lastPly--
	}
	for i := 0; i < rows && first+i < len(bv.Moves); i++ {
		y := r.Y + 1 + i
		pair := bv.Moves[first+i]
		cv.Text(r.X+moveNumberCol, y, fmt.Sprintf("%3d.", pair.Number), s.Faint)
		for side, san := range [2]string{pair.White, pair.Black} {
			if san == "" {
				continue
			}
			x := r.X + moveWhiteCol + side*gap
			if 2*(first+i)+side == lastPly {
				component.DrawChip(cv, t, x-1, y, san, component.Primary)
			} else {
				cv.Text(x, y, san, s.Ink)
			}
		}
	}

	if r.W >= moveNoteCol+moveNoteWidth+2 {
		y := r.Y + 2
		if v.Mode == ModeLive || v.Mode == ModeSpectator {
			cv.Text(r.X+moveNoteCol, y, sideWord(bv.ToMove)+" to move", s.Dim)
			y++
		}
		cv.Text(r.X+moveNoteCol, y, materialNote(bv), s.Dim)
	}
}

// sideWord is a side as a lower-case word.
func sideWord(c Color) string {
	if c == Black {
		return "black"
	}
	return "white"
}

// materialLead is how many points White is ahead by: negative when Black is.
// It is what each side has captured, so it needs nothing but the two trays.
func materialLead(v BoardView) int {
	return materialOf(v.White.Captured) - materialOf(v.Black.Captured)
}

// materialNote says who is ahead on material, or that no one is.
func materialNote(v BoardView) string {
	switch lead := materialLead(v); {
	case lead > 0:
		return "white +" + strconv.Itoa(lead)
	case lead < 0:
		return "black +" + strconv.Itoa(-lead)
	}
	return "material even"
}
