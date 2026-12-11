package component

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// TabRect is where one tab was drawn: exactly the cells of its chip, and so
// exactly its hitbox.
type TabRect struct {
	ID   focus.ID
	Rect canvas.Rect
}

// Tab spacing, in cells. A tab's focus marker lives in the gap before it, so
// focusing one never moves a chip.
const (
	tabIndent = 2 // from the strip's left edge to the first chip
	tabGap    = 3 // between one chip and the next, marker slot included
)

// DrawTabs draws the tab strip on the first row of r as a row of chips and
// returns each chip's rectangle, in the canvas's own coordinates.
//
// The active tab is a brass chip with the ground's ink, the others plain muted
// text, so what is chosen is the loudest thing on the row. A tab with a Key
// names it first ("1 PLAY"): the number that switches to it. The focused tab is
// marked with a ▸ in the gap before its chip and bolded, so focus does not
// depend on colour and never changes a chip's size. On a plain canvas the
// active chip is bracketed, as every chip is.
//
// A strip that does not fit drops the keys, then stops after the last whole
// chip: the labels are the part that is never cut.
func DrawTabs(cv *canvas.Canvas, t theme.ChromeTheme, tabs []Tab, r canvas.Rect) []TabRect {
	if r.Empty() || len(tabs) == 0 {
		return nil
	}
	s := canvas.StylesFor(t)
	keys := tabsWidth(tabs, true)+tabIndent <= r.W

	out := make([]TabRect, 0, len(tabs))
	x := r.X + tabIndent
	for _, tb := range tabs {
		text := tabText(tb, keys)
		w := canvas.Width(text) + 2 // a cell of padding each side
		if x+w > r.X+r.W {
			break
		}
		chip := canvas.Rect{X: x, Y: r.Y, W: w, H: 1}
		drawTab(cv, t, s, tb, text, chip)
		out = append(out, TabRect{ID: tb.ID, Rect: chip})
		x += w + tabGap
	}
	return out
}

// tabText is the words on a chip: "1 PLAY", or "PLAY" when the strip is too
// narrow for the keys or the tab has none.
func tabText(tb Tab, keys bool) string {
	if tb.Key == "" || !keys {
		return tb.Label
	}
	return tb.Key + " " + tb.Label
}

// tabsWidth is the strip's width without its indent.
func tabsWidth(tabs []Tab, keys bool) int {
	w := 0
	for i, tb := range tabs {
		if i > 0 {
			w += tabGap
		}
		w += canvas.Width(tabText(tb, keys)) + 2
	}
	return w
}

func drawTab(cv *canvas.Canvas, t theme.ChromeTheme, s canvas.Styles, tb Tab, text string, chip canvas.Rect) {
	switch {
	case tb.Active:
		// The same chip as everywhere else: ground ink on the accent, brackets
		// where there is no colour to fill it with.
		DrawChip(cv, t, chip.X, chip.Y, text, Primary)
	default:
		st := s.Dim
		switch {
		case tb.Locked:
			st = s.Faint
		case tb.Focused:
			st = s.Accent
		}
		if tb.Focused {
			st.Attr |= canvas.Bold
		}
		cv.Text(chip.X+1, chip.Y, ansi.Truncate(text, chip.W-2, ""), st)
	}
	if tb.Focused {
		cv.Text(chip.X-1, chip.Y, t.Glyph("arrow"), s.Accent)
	}
}
