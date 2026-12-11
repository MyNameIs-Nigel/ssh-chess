package component

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Card is a bordered panel whose body the caller draws: the dashboard's
// Resume, Play a Bot and Multiplayer cards and each of setup's choices. It has
// the anatomy of a Control — border, fill, a marker slot, a title on its own
// row — but not its content rules, which is what lets a card hold a clock, a
// board thumbnail or a row of pieces.
type Card struct {
	Title string
	// Chip is a state chip at the right end of the title row ("YOUR MOVE"),
	// drawn in ChipVariant. Badge is the same place held by a quiet label
	// ("IN BETA") for a state that is not asking for anything.
	Chip        string
	ChipVariant Variant
	Badge       string

	Focused bool
	// Chosen is a choice that is currently picked: a brass-dim border and a
	// tick at the right of the title row. It is not focus; a card can be either,
	// both or neither.
	Chosen bool
	// Locked dims the card to the faint end of the ladder; it stays focusable.
	Locked bool
}

// Card geometry. The marker slot is two cells wide and reserved whether or not
// a marker is drawn, so focusing a card never moves its text.
const (
	// CardInsetX is how far the title and the body start from the card's left
	// edge: the border, a cell of air and the two-cell marker slot.
	CardInsetX = 4
	// CardInsetRight is the room kept at the right: the border and a cell of air.
	CardInsetRight = 2

	cardPadX = CardInsetX
	cardPadR = CardInsetRight
)

// DrawCardFrame paints only a card's fill and border, for a card whose inside
// is the caller's own: the fill is the lifted one when focused, the border
// accent and bold when focused and brass-dim when chosen.
func DrawCardFrame(cv *canvas.Canvas, t theme.ChromeTheme, c Card, r canvas.Rect) {
	fill := t.Panel
	if c.Focused {
		fill = t.Lift
	}
	cv.Fill(r, canvas.Style{Fg: cv.Ground().Fg, Bg: fill})
	border := canvas.Style{Fg: cardBorder(t, c)}
	if c.Focused {
		border.Attr = canvas.Bold
	}
	cv.Box(r, t.Border, border, "")
}

// DrawCard paints the card into r and returns the rectangle the body may use:
// from the column the title starts at, from the row under the title, to one
// cell inside the right border and the row above the bottom one. The body of a
// card too small to have one is empty.
//
// Focus is three cues so it survives without colour: a bold accent border, the
// lifted fill, and a ▸ in the marker slot. A chosen card carries ✓ at the
// right of its title row, and a locked one ⚿ (unless its badge already says
// why).
func DrawCard(cv *canvas.Canvas, t theme.ChromeTheme, c Card, r canvas.Rect) canvas.Rect {
	if r.Empty() {
		return canvas.Rect{}
	}
	s := canvas.StylesFor(t)
	DrawCardFrame(cv, t, c, r)
	if r.W < cardPadX+cardPadR+2 || r.H < 3 {
		return canvas.Rect{}
	}

	y := r.Y + 1
	right := r.X + r.W - cardPadR // exclusive end of the title row's usable cells
	if c.Focused {
		cv.Text(r.X+2, y, t.Glyph("arrow"), s.Accent)
	}
	switch {
	case c.Locked && c.Chip == "" && c.Badge == "":
		// A locked card says so with its lock, unless a badge already does.
		right--
		cv.Text(right, y, t.Glyph("lock"), s.Dim)
		right-- // a gap before whatever sits to its left
	case c.Chosen && !c.Locked:
		right--
		cv.Text(right, y, t.Glyph("check"), s.Accent)
		right--
	}
	switch {
	case c.Chip != "":
		w := ChipWidth(c.Chip)
		if x := right - w; x >= r.X+cardPadX {
			DrawChip(cv, t, x, y, c.Chip, c.ChipVariant)
			right = x - 1
		}
	case c.Badge != "":
		w := BadgeWidth(c.Badge)
		if x := right - w; x >= r.X+cardPadX {
			DrawBadge(cv, t, x, y, c.Badge)
			right = x - 1
		}
	}
	title := ansi.Truncate(c.Title, max(0, right-(r.X+cardPadX)), t.Ellipsis())
	cv.Text(r.X+cardPadX, y, title, cardTitleStyle(s, c))

	return canvas.Rect{X: r.X + cardPadX, Y: r.Y + 2, W: r.W - cardPadX - cardPadR, H: r.H - 3}
}

// cardBorder is the border colour: focus wins, then a chosen card's brass-dim,
// then the quiet line every card rests on.
func cardBorder(t theme.ChromeTheme, c Card) theme.Color {
	switch {
	case c.Focused:
		return t.Accent
	case c.Chosen:
		return t.AccentDim
	}
	return t.Line
}

func cardTitleStyle(s canvas.Styles, c Card) canvas.Style {
	var st canvas.Style
	switch {
	case c.Locked:
		st = s.Dim
	case c.Focused:
		st = s.Accent
	default:
		st = s.Ink
	}
	st.Attr |= canvas.Bold
	return st
}
