package component

import (
	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// RenderKeybar draws the context bar from hints, in priority order: the
// caller is expected to place activation, back/cancel and help first, since
// this function fills left to right and simply stops adding hints once the
// next one would not fit — the lowest-priority hints are the ones a narrow
// terminal drops. It never wraps; the result is always exactly one row of
// width columns.
func RenderKeybar(t theme.ChromeTheme, hints []KeyHint, width int) string {
	if width <= 0 {
		return ""
	}
	cur := ""
	for _, h := range hints {
		seg := h.Key
		if h.Label != "" {
			seg += " " + h.Label
		}
		candidate := seg
		if cur != "" {
			candidate = cur + "  " + seg
		}
		if lipgloss.Width(candidate) > width {
			break
		}
		cur = candidate
	}
	return t.Fold(t.PadRow(t.DimStyle().Render(cur), width))
}

// keyGap is the space between two hints on the footer.
const keyGap = 3

// DrawKeybar draws the footer into r: the key hints on its last row, each key
// in bold accent and its label muted, so the thing to press is what the eye
// finds, and a rule across the row above them when r is tall enough to have
// one.
//
// Hints go in priority order and the footer keeps as many as fit, whole: it
// stops at the first hint that would not, and never draws half of one. It is
// the native counterpart of RenderKeybar; the dashboards still use that one
// until they adopt this.
func DrawKeybar(cv *canvas.Canvas, t theme.ChromeTheme, hints []KeyHint, r canvas.Rect) {
	if r.W <= 0 || r.H < 1 {
		return
	}
	s := canvas.StylesFor(t)
	row := r.Y + r.H - 1
	if r.H >= 2 {
		cv.HRule(r.X, r.Y, r.W, t.Border.H, s.Line)
	}
	const margin = 2
	x, end := r.X+margin, r.X+r.W-margin
	for i, h := range hints {
		w := canvas.Width(h.Key)
		if h.Label != "" {
			w += 1 + canvas.Width(h.Label)
		}
		if i > 0 {
			x += keyGap
		}
		if x+w > end {
			return
		}
		x = cv.Text(x, row, h.Key, s.Accent)
		if h.Label != "" {
			x = cv.Text(x+1, row, h.Label, s.Dim)
		}
	}
}
