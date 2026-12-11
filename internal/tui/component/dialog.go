package component

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// A dialog is one panel with one anatomy, whatever it says, drawn on its own
// canvas and placed over a screen:
//
//	┌──────────────────────────────────────────────────────────┐
//	│ RESIGN?                                          IN BETA │   title, bold in the variant's colour; badge
//	│                                                          │
//	│ Your opponent will win. This cannot be undone.           │   body
//	│                                                          │
//	│ arrows    move the cursor                                │   keys, in brass
//	│                                                          │
//	│ ┌────────────────────────┐ ┌───────────────────────────┐ │
//	│ │ ▸ CANCEL            esc│ │ RESIGN                  y │ │   actions: the same controls as
//	│ └────────────────────────┘ └───────────────────────────┘ │   every screen's, with their keys
//	└──────────────────────────────────────────────────────────┘
//
// The border and the title are the variant's colour (brass, amber for a locked
// feature, red for something that cannot be undone). The actions stand one cell
// inside the border and one apart, so two borders never touch: not in colour, and
// not in plain mode, where two ASCII borders side by side are a doubled rule.
// Focus on an action is the same three cues as everywhere else.
const (
	// DialogWidth is the width a dialog takes when the terminal has the room.
	DialogWidth = 60

	dialogPadX = 2 // from the panel's edge to its text
	dialogGap  = 1 // between one action and the next
	// dialogKeyCol is the least width of the column of keys.
	dialogKeyCol = 8
)

// DialogActionRect is one dialog action's rectangle within the panel
// DialogCanvas returned, in coordinates relative to that panel's own top-left
// corner (border included), so a caller adds its own origin and registers a
// hitbox exactly the way it does for tabs.
type DialogActionRect struct {
	ID         focus.ID
	X, Y, W, H int
}

// dialogRows is how many rows each part of a dialog takes at a width.
type dialogRows struct {
	body, keys, actions int
}

// total is the panel's height: the border, the title, and each part that is
// there with a row of air before it.
func (r dialogRows) total() int {
	n := 2 + 1 // the borders and the title row
	if r.body > 0 {
		n += 1 + r.body
	}
	if r.keys > 0 {
		n += 1 + r.keys
	}
	if r.actions > 0 {
		n += 1 + r.actions
	}
	return n
}

// rowsFor measures d at a panel width of w.
func rowsFor(t theme.Look, d Dialog, w int) dialogRows {
	r := dialogRows{keys: len(d.Keys)}
	if len(d.Actions) > 0 {
		r.actions = max(3, d.ActionHeight)
	}
	if d.Body != "" {
		r.body = len(WrapLines(t, d.Body, max(1, w-2*dialogPadX), 1<<10))
	}
	return r
}

// DialogSize is the panel size for d on a w-by-h terminal: DialogWidth wide, as
// tall as its parts need and no taller, so there is no dead space between a
// short sentence and its buttons. A terminal with no room for that gets the
// whole screen.
func DialogSize(t theme.Look, d Dialog, w, h int) (dw, dh int) {
	dw = min(w-4, DialogWidth)
	dh = rowsFor(t, d, dw).total()
	if dh > h-2 {
		dh = h - 2
	}
	if dw < 20 || dh < 6 {
		return w, h
	}
	return dw, dh
}

// DialogCanvas draws d onto a fresh w-by-h canvas, ready to be placed over a
// screen with Canvas.Overlay, and returns each action's rectangle relative to
// that canvas. A dialog too short for all of it drops the keys, then the body,
// before it drops an action.
func DialogCanvas(t theme.Look, d Dialog, w, h int) (*canvas.Canvas, []DialogActionRect) {
	cv := canvas.NewFor(t, w, h)
	s := canvas.StylesFor(t)
	accent := dialogAccent(t, d.Variant)
	cv.Box(canvas.Rect{W: w, H: h}, t.Border, canvas.Style{Fg: accent}, "")
	if w < 2*dialogPadX+2 || h < 3 {
		return cv, nil
	}

	left, right := dialogPadX, w-dialogPadX // the text's columns; right is exclusive
	if d.Title != "" {
		end := right
		if d.Badge != "" && BadgeWidth(d.Badge) <= right-left-canvas.Width(d.Title)-2 {
			end = right - BadgeWidth(d.Badge)
			DrawBadge(cv, t, end, 1, d.Badge)
			end--
		}
		title := canvas.Style{Fg: accent, Attr: canvas.Bold}
		cv.Text(left, 1, ansi.Truncate(d.Title, max(0, end-left), t.Ellipsis()), title)
	}

	rows := rowsFor(t, d, w)
	// What the panel cannot hold is dropped from the bottom up, keys first.
	spare := h - rows.total()
	if spare < 0 && rows.keys > 0 {
		cut := min(rows.keys+1, -spare)
		rows.keys -= cut
		if rows.keys < 0 {
			rows.keys = 0
		}
		spare = h - rows.total()
	}
	if spare < 0 && rows.body > 0 {
		rows.body = max(0, rows.body+spare)
	}

	y := 3 // under the title and a row of air
	if rows.body > 0 {
		for i, line := range WrapLines(t, d.Body, right-left, rows.body) {
			cv.Text(left, y+i, line, s.Ink)
		}
		y += rows.body + 1
	}
	if rows.keys > 0 {
		drawDialogKeys(cv, t, d.Keys[:min(rows.keys, len(d.Keys))], left, y, right)
	}

	var rects []DialogActionRect
	if len(d.Actions) > 0 && rows.actions > 0 {
		top := h - 1 - rows.actions
		each := (right - left - dialogGap*(len(d.Actions)-1)) / len(d.Actions)
		for i, a := range d.Actions {
			x := left + i*(each+dialogGap)
			wid := each
			if i == len(d.Actions)-1 {
				wid = right - x // the last takes the remainder
			}
			r := canvas.Rect{X: x, Y: top, W: wid, H: rows.actions}
			DrawControl(cv, t, a, r)
			rects = append(rects, DialogActionRect{ID: a.ID, X: r.X, Y: r.Y, W: r.W, H: r.H})
		}
	}
	return cv, rects
}

// drawDialogKeys draws one key and what it does per row: the key in bold brass
// in a column as wide as the widest, and what it does in the body ink.
func drawDialogKeys(cv *canvas.Canvas, t theme.Look, keys []KeyHint, x, y, end int) {
	s := canvas.StylesFor(t)
	col := dialogKeyCol
	for _, k := range keys {
		col = max(col, canvas.Width(k.Key)+2)
	}
	for i, k := range keys {
		cv.Text(x, y+i, k.Key, s.Accent)
		cv.Text(x+col, y+i, ansi.Truncate(k.Label, max(0, end-x-col), t.Ellipsis()), s.Subtle)
	}
}

func dialogAccent(t theme.Look, v Variant) theme.Color {
	switch v {
	case Danger:
		return t.Danger
	case Warning:
		return t.Warn
	default:
		return t.Accent
	}
}
