package component

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// DialogActionRect is one dialog action's rectangle within the panel
// RenderDialog returned, in coordinates relative to that panel's own
// top-left corner (border included) — the same convention TabRect uses for
// RenderTabs, so a caller adds its own origin and registers a hitbox exactly
// the way it already does for tabs.
type DialogActionRect struct {
	ID         focus.ID
	X, Y, W, H int
}

// RenderDialog draws d as an exact w-by-h panel: wrapped body copy, then its
// actions rendered through RenderControl — the same control system the rest
// of the interface uses, per redesign/01's "Dialogs use the same Control for
// actions rather than a separate button type." Zero actions is valid and
// renders sensibly, for an error dialog that only dismisses on Escape.
//
// d.Columns lays actions out in a grid rather than a single row when it is
// greater than 1 and less than len(d.Actions) — redesign/05's setup choosers
// (six opponent levels, five time controls) need more than one row to stay
// readable; every other dialog leaves Columns at its zero value and keeps
// the original single-row behaviour.
func RenderDialog(t theme.ChromeTheme, d Dialog, w, h int) (string, []DialogActionRect) {
	iw := max(0, w-2)
	rows := max(0, h-2)

	actionRows := 0
	var actionLines []string
	var rects []DialogActionRect
	if len(d.Actions) > 0 && rows >= 4 {
		actionLines, rects = renderDialogActions(t, d.Actions, iw, d.Columns)
		actionRows = len(actionLines)
	}

	bodyBudget := max(0, rows-actionRows)
	var out []string
	out = append(out, wrapLines(t, d.Body, iw, bodyBudget)...)
	for len(out) < bodyBudget {
		out = append(out, "")
	}
	out = append(out, actionLines...)
	out = padLines(out, rows)

	// Action rects were computed relative to the action block's own top-left
	// corner; offset them by where that block actually landed — one column
	// for the panel's left border, one row for its top border plus however
	// many body rows precede the actions.
	for i := range rects {
		rects[i].X += 1
		rects[i].Y += 1 + bodyBudget
	}

	accent := dialogAccent(t, d.Variant)
	panel := t.Fold(theme.Panel(t, d.Title, w, h, strings.Join(out, "\n"), accent))
	return panel, rects
}

func dialogAccent(t theme.ChromeTheme, v Variant) theme.Color {
	switch v {
	case Danger:
		return t.Danger
	case Warning:
		return t.Warn
	default:
		return t.Accent
	}
}

// renderDialogActions renders every action as an equal-width Control, either
// as one row (columns <= 1 or columns >= len(actions)) or as a grid of the
// given column count — so a dialog's buttons are always full-control mouse
// targets exactly like a dashboard card, whichever layout it uses.
func renderDialogActions(t theme.ChromeTheme, actions []Control, width, columns int) ([]string, []DialogActionRect) {
	if len(actions) == 0 || width <= 0 {
		return nil, nil
	}
	if columns < 1 || columns >= len(actions) {
		return renderDialogActionRow(t, actions, width, 0)
	}

	rowsN := (len(actions) + columns - 1) / columns
	var out []string
	var rects []DialogActionRect
	for r := 0; r < rowsN; r++ {
		start := r * columns
		end := min(start+columns, len(actions))
		rowLines, rowRects := renderDialogActionRow(t, actions[start:end], width, len(out))
		out = append(out, rowLines...)
		rects = append(rects, rowRects...)
	}
	return out, rects
}

// renderDialogActionRow renders one row of actions at equal width, returning
// rects with Y offset by yOffset — the number of rows already emitted by
// earlier grid rows, so a multi-row grid's rects land on the right line.
func renderDialogActionRow(t theme.ChromeTheme, actions []Control, width, yOffset int) ([]string, []DialogActionRect) {
	if len(actions) == 0 || width <= 0 {
		return nil, nil
	}
	const rowH = 3
	each := max(4, width/len(actions))
	blocks := make([]string, len(actions))
	rects := make([]DialogActionRect, len(actions))
	x := 0
	for i, a := range actions {
		blocks[i] = RenderControl(t, a, each, rowH)
		rects[i] = DialogActionRect{ID: a.ID, X: x, Y: yOffset, W: each, H: rowH}
		x += each
	}
	joined := lipgloss.JoinHorizontal(lipgloss.Top, blocks...)
	lines := strings.Split(joined, "\n")
	for i := range lines {
		lines[i] = t.PadRow(lines[i], width)
	}
	return lines, rects
}

func padLines(lines []string, n int) []string {
	if n < 0 {
		n = 0
	}
	if len(lines) > n {
		return lines[:n]
	}
	for len(lines) < n {
		lines = append(lines, "")
	}
	return lines
}
