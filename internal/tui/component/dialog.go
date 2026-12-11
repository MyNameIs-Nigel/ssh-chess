package component

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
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
//
// It is the string form of DialogCanvas.
func RenderDialog(t theme.ChromeTheme, d Dialog, w, h int) (string, []DialogActionRect) {
	cv, rects := DialogCanvas(t, d, w, h)
	return t.Fold(cv.String()), rects
}

// DialogCanvas draws d onto a fresh w-by-h canvas, ready to be placed over a
// screen with Canvas.Overlay, and returns each action's rectangle relative to
// that canvas.
func DialogCanvas(t theme.ChromeTheme, d Dialog, w, h int) (*canvas.Canvas, []DialogActionRect) {
	cv := canvas.NewFor(t, w, h)
	s := canvas.StylesFor(t)
	accent := dialogAccent(t, d.Variant)
	border := canvas.Style{Fg: accent}
	cv.Box(canvas.Rect{W: w, H: h}, t.Border, border, "")
	if w >= 4 && h >= 3 && d.Title != "" {
		label := t.Border.TitleOpen + d.Title + t.Border.TitleClose
		label = ansi.Truncate(label, w-2, t.Ellipsis())
		cv.Text(1, 0, label, canvas.Style{Fg: accent, Attr: canvas.Bold})
	}

	iw := max(0, w-2)
	rows := max(0, h-2)

	actionRows := 0
	var layout []actionCell
	if len(d.Actions) > 0 && rows >= 4 {
		layout = layoutDialogActions(d.Actions, iw, d.Columns, d.ActionHeight)
		for _, a := range layout {
			actionRows = max(actionRows, a.y+a.h)
		}
	}

	bodyBudget := max(0, rows-actionRows)
	for i, line := range wrapLines(t, d.Body, max(0, iw-2), bodyBudget) {
		cv.Text(2, 1+i, line, s.Ink)
	}

	// Actions sit below the body block, offset one cell for the left border
	// and by however many rows the body budget claimed plus the top border.
	var rects []DialogActionRect
	for _, a := range layout {
		r := canvas.Rect{X: 1 + a.x, Y: 1 + bodyBudget + a.y, W: a.w, H: a.h}
		DrawControl(cv, t, a.c, r)
		rects = append(rects, DialogActionRect{ID: a.c.ID, X: r.X, Y: r.Y, W: r.W, H: r.H})
	}
	return cv, rects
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

// actionCell is one dialog action's place in the action block, relative to the
// block's own top-left corner.
type actionCell struct {
	c          Control
	x, y, w, h int
}

// layoutDialogActions places every action as an equal-width Control, either
// as one row (columns <= 1 or columns >= len(actions)) or as a grid of the
// given column count — so a dialog's buttons are always full-control mouse
// targets exactly like a dashboard card, whichever layout it uses.
func layoutDialogActions(actions []Control, width, columns, height int) []actionCell {
	if len(actions) == 0 || width <= 0 {
		return nil
	}
	rowH := 3
	if height > rowH {
		rowH = height
	}
	if columns < 1 || columns >= len(actions) {
		columns = len(actions)
	}
	each := max(4, width/columns)
	out := make([]actionCell, 0, len(actions))
	for i, a := range actions {
		out = append(out, actionCell{c: a, x: (i % columns) * each, y: (i / columns) * rowH, w: each, h: rowH})
	}
	return out
}
