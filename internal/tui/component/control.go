package component

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Control layout, inside the border (every offset is in cells):
//
//	┌──────────────────────────────┐
//	│ ▸ TITLE            meta  ⚿ ✓ │   title row: marker, title, then state
//	│   description wraps here     │   description rows
//	│   and here                   │
//	└──────────────────────────────┘
//
//	┌──────────────────────────────┐
//	│ ▸ TITLE  what it does     r  │   three rows tall: the description goes on
//	└──────────────────────────────┘   the title row, and the shortcut is a badge
//
// The title lives on its own row inside the card, not in the border, so
// nothing that marks state can crowd it out: the focus marker has a two-cell
// slot of its own that is reserved whether or not it is shown (so focusing a
// card never moves its text), and the lock, cross and tick sit at the right
// edge. The shortcut is a badge to the left of those, and meta text to the left
// of that. A card with no room for description rows puts its description after
// the title instead, as many clauses of it as fit.
//
// Focus is three cues at once, so it survives a terminal with no colour: the
// ▸ marker, a bold accent border, and a lifted fill. No text is ever
// reverse-videoed.

// RenderControl draws c as an exact w-by-h bordered rectangle. w and h
// include the border, so the smallest card with a title is (w>=4, h>=3): the
// border plus one title row. h==4 adds one description line, h==5 two.
//
// It is the string form of DrawControl, for callers (and tests) that want the
// rectangle on its own; a screen being composed draws straight onto its
// canvas instead.
func RenderControl(t theme.Look, c Control, w, h int) string {
	return t.Fold(ControlCanvas(t, c, w, h).String())
}

// ControlCanvas draws c onto a fresh w-by-h canvas.
func ControlCanvas(t theme.Look, c Control, w, h int) *canvas.Canvas {
	cv := canvas.NewFor(t, w, h)
	DrawControl(cv, t, c, canvas.Rect{W: w, H: h})
	return cv
}

// DrawControl paints c into r on cv. Content is wrapped and truncated to the
// rectangle; nothing is drawn outside it.
func DrawControl(cv *canvas.Canvas, t theme.Look, c Control, r canvas.Rect) {
	if r.Empty() {
		return
	}
	s := canvas.StylesFor(t)

	fill := t.Panel
	if c.Focused {
		fill = t.Lift
	}
	cv.Fill(r, canvas.Style{Fg: cv.Ground().Fg, Bg: fill})
	border := canvas.Style{Fg: controlBorder(t, c)}
	if c.Focused {
		border.Attr = canvas.Bold
	}
	cv.Box(r, t.Border, border, "")

	// The interior, less one cell of padding each side when there is room.
	iw := r.W - 2
	if iw < 3 || r.H < 3 {
		return
	}
	pad := 1
	if iw < 8 {
		pad = 0
	}
	left := r.X + 1 + pad
	right := r.X + r.W - 1 - pad // exclusive
	y := r.Y + 1

	// Marker slot: reserved even when empty so text never shifts on focus.
	if c.Focused {
		cv.Text(left, y, t.Glyph("arrow"), s.Accent)
	}
	titleX := left + 2

	// Right edge, built leftward: state glyphs first (they are the markers
	// that must never be lost), then meta and shortcut if there is room.
	edge := right
	var glyphs []string
	if c.Disabled {
		glyphs = append(glyphs, t.Glyph("cross"))
	}
	if c.Locked {
		glyphs = append(glyphs, t.Glyph("lock"))
	}
	if c.Chosen {
		glyphs = append(glyphs, t.Glyph("check"))
	}
	if len(glyphs) > 0 {
		g := strings.Join(glyphs, " ")
		edge -= canvas.Width(g)
		st := s.Dim
		if c.Chosen && !c.Locked && !c.Disabled {
			st = s.Accent
		}
		cv.Text(edge, y, g, st)
		edge-- // a gap before whatever sits to its left
	}

	title := c.Title
	titleW := canvas.Width(title)
	// The title is entitled to all of its width plus a two-cell gap before the
	// shortcut and the meta get what is left; a badge with no room is dropped.
	if c.Shortcut != "" {
		if x := edge - BadgeWidth(c.Shortcut); x >= titleX+titleW+2 {
			DrawBadge(cv, t, x, y, c.Shortcut)
			edge = x - 1
		}
	}
	if info := c.Meta; info != "" {
		// The title is entitled to all of its width plus a two-cell gap; meta
		// takes what is left, truncated, and is dropped when too little
		// remains.
		room := edge - (titleX + titleW) - 2
		if room >= 3 {
			info = ansi.Truncate(info, room, t.Ellipsis())
			edge -= canvas.Width(info)
			cv.Text(edge, y, info, controlMetaStyle(s, c))
			edge--
		}
	}

	if avail := edge - titleX; titleW > avail {
		title = ansi.Truncate(title, max(0, avail), t.Ellipsis())
	}
	cv.Text(titleX, y, title, controlTitleStyle(s, c))

	// Description rows below the title, or after it when there are none.
	rows := r.H - 3
	if c.Description == "" {
		return
	}
	body := s.Subtle
	switch {
	case (c.Locked || c.Disabled) && c.Focused:
		body = s.Dim // Faint is too quiet on the lifted fill
	case c.Locked || c.Disabled:
		body = s.Faint
	}
	if rows <= 0 {
		x := titleX + canvas.Width(title) + 2
		if note := fitClauses(c.Description, edge-x); note != "" {
			cv.Text(x, y, note, body)
		}
		return
	}
	for i, line := range wrapLines(t, c.Description, right-titleX, rows) {
		cv.Text(titleX, y+1+i, line, body)
	}
}

// controlBorder picks the border colour. Disabled wins, then the semantic
// variants (a destructive action stays red even while focused: the marker,
// weight and fill carry the focus), then focus, then a primary card at rest.
func controlBorder(t theme.Look, c Control) theme.Color {
	switch {
	case c.Disabled:
		return t.Line
	case c.Variant == Danger:
		return t.Danger
	case c.Variant == Warning:
		return t.Warn
	case c.Focused:
		return t.Accent
	case c.Variant == Primary:
		return t.AccentDim
	}
	return t.Line
}

func controlTitleStyle(s canvas.Styles, c Control) canvas.Style {
	var st canvas.Style
	switch {
	case c.Locked || c.Disabled:
		st = s.Dim
	case c.Variant == Danger:
		st = s.Danger
	case c.Variant == Warning:
		st = s.Warn
	case c.Focused:
		st = s.Accent
	default:
		st = s.Ink
	}
	st.Attr |= canvas.Bold
	return st
}

func controlMetaStyle(s canvas.Styles, c Control) canvas.Style {
	switch {
	case c.Locked || c.Disabled:
		return s.Faint
	case c.Variant == Danger:
		return s.Danger
	case c.Variant == Warning:
		return s.Warn
	}
	return s.Dim
}
