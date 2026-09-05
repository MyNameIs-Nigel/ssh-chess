package component

import (
	"charm.land/lipgloss/v2"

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
	const sep = "  "

	cur := ""
	for _, h := range hints {
		seg := h.Key
		if h.Label != "" {
			seg += " " + h.Label
		}
		candidate := seg
		if cur != "" {
			candidate = cur + sep + seg
		}
		if lipgloss.Width(candidate) > width {
			break
		}
		cur = candidate
	}
	return t.Fold(t.PadRow(t.DimStyle().Render(cur), width))
}
