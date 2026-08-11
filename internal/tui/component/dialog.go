package component

import (
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// RenderDialog draws d as an exact w-by-h panel: wrapped body copy, then its
// actions rendered through RenderControl — the same control system the rest
// of the interface uses, per redesign/01's "Dialogs use the same Control for
// actions rather than a separate button type." Zero actions is valid and
// renders sensibly, for an error dialog that only dismisses on Escape.
func RenderDialog(t theme.ChromeTheme, d Dialog, w, h int) string {
	iw := max(0, w-2)
	rows := max(0, h-2)

	actionRows := 0
	var actionLines []string
	if len(d.Actions) > 0 && rows >= 4 {
		actionLines = renderDialogActions(t, d.Actions, iw)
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

	accent := dialogAccent(t, d.Variant)
	return t.Fold(theme.Panel(t, d.Title, w, h, strings.Join(out, "\n"), accent))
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

// renderDialogActions renders every action as an equal-width Control and
// joins them left to right, so a dialog's buttons are full-control mouse
// targets exactly like a dashboard card.
func renderDialogActions(t theme.ChromeTheme, actions []Control, width int) []string {
	if len(actions) == 0 || width <= 0 {
		return nil
	}
	each := max(4, width/len(actions))
	blocks := make([]string, len(actions))
	for i, a := range actions {
		blocks[i] = RenderControl(t, a, each, 3)
	}
	joined := lipgloss.JoinHorizontal(lipgloss.Top, blocks...)
	lines := strings.Split(joined, "\n")
	for i := range lines {
		lines[i] = t.PadRow(lines[i], width)
	}
	return lines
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
