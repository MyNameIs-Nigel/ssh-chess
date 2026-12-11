package view

import (
	"strconv"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// GamesView is the Games tab: the Archive, which is honest about what exists (a
// count of finished games) and what does not yet (browsing them), and Watch
// Live, which is locked.
type GamesView struct {
	Shell ShellView
	// Finished is how many finished games the player has: the number the Archive
	// card states, in big digits when there is colour and room for them.
	Finished int
	// Archive and Watch carry each card's id, title, copy and state. Watch is
	// Locked, which is a badge on its card and its copy in the faint ink; neither
	// is ever drawn as a lock glyph beside the copy.
	Archive, Watch component.Control
}

// The Games page's fixed geometry, in cells.
const (
	gamesMaxW   = 116 // the card row does not stretch past this
	gamesGap    = 2   // between two cards side by side
	gamesTwoCol = 96  // the narrowest page that puts the cards side by side
)

// gamesRichH and the heights under it are the heights a card may have, richest
// first: 11 has a row of big digits (Archive) or room to breathe (Watch), 6 is a
// count line and a note, 4 is one line of body, 3 is the title alone. The page
// takes the richest that fits, so detail goes in a fixed order and no card is
// ever clipped.
var gamesHeights = [...]int{11, 6, 4, 3}

// gamesRects is where the two cards sit.
type gamesRects struct {
	Archive, Watch canvas.Rect
	Digits         bool // Archive has room for the count in big digits
}

// layoutGames places the cards in page: side by side where the page is wide
// enough and one above the other where it is not, centred in the rows it has.
func layoutGames(page canvas.Rect, plain bool) gamesRects {
	w := min(page.W, gamesMaxW)
	x := page.X + (page.W-w)/2
	side := w >= gamesTwoCol

	var gr gamesRects
	for _, h := range gamesHeights {
		total := h
		if !side {
			total = 2*h + 1
		}
		if total > page.H || (h == gamesHeights[0] && plain) {
			continue
		}
		y := page.Y + (page.H-total)/2
		if side {
			cw := (w - gamesGap) / 2
			gr.Archive = canvas.Rect{X: x, Y: y, W: cw, H: h}
			gr.Watch = canvas.Rect{X: x + cw + gamesGap, Y: y, W: w - cw - gamesGap, H: h}
		} else {
			gr.Archive = canvas.Rect{X: x, Y: y, W: w, H: h}
			gr.Watch = canvas.Rect{X: x, Y: y + h + 1, W: w, H: h}
		}
		gr.Digits = h == gamesHeights[0]
		return gr
	}
	// Nothing fits: the leanest cards, stacked at the top, are what the floor
	// guarantees against.
	return gamesRects{
		Archive: canvas.Rect{X: x, Y: page.Y, W: w, H: 3},
		Watch:   canvas.Rect{X: x, Y: page.Y + 4, W: w, H: 3},
	}
}

// RenderGames is PaintGames as the string a terminal is sent.
func RenderGames(v GamesView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintGames(v, a, w, h, reg...).String()
}

// PaintGames paints the Games tab.
func PaintGames(v GamesView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	return paintDashboard(a, v.Shell, w, h, r, func(cv *canvas.Canvas, sr shellRects) {
		page := canvas.Rect{
			X: sr.X0 + shellMargin, Y: sr.Page.Y + 1,
			W: sr.CW - 2*shellMargin, H: max(0, sr.Page.H-1),
		}
		gr := layoutGames(page, a.Plain())
		p := gamesPainter{cv: cv, a: a, s: canvas.StylesFor(a.Look), v: v, reg: r}
		p.archive(gr.Archive, gr.Digits)
		p.watch(gr.Watch)
	})
}

// gamesPainter draws the Games page's two cards.
type gamesPainter struct {
	cv  *canvas.Canvas
	a   theme.Appearance
	s   canvas.Styles
	v   GamesView
	reg *hitbox.Registry
}

func (p gamesPainter) hit(id focus.ID, r canvas.Rect) {
	if p.reg != nil && id != "" && !r.Empty() {
		p.reg.AddRect(string(id), r.X, r.Y, r.W, r.H, nil)
	}
}

// archive draws the Archive card: how many games there are, in big digits when
// there is room, and in a quieter line what cannot be done with them yet.
func (p gamesPainter) archive(r canvas.Rect, digits bool) {
	c := p.v.Archive
	body := component.DrawCard(p.cv, p.a.Look, component.Card{Title: c.Title, Focused: c.Focused}, r)
	p.hit(c.ID, r)
	if body.Empty() {
		return
	}
	ell := p.a.Look.Ellipsis()
	count := strconv.Itoa(p.v.Finished)
	label := "finished games"
	if p.v.Finished == 1 {
		label = "finished game"
	}
	if p.v.Finished == 0 {
		count, label = "", "No finished games yet."
	}

	y := body.Y
	if digits {
		y++ // air between the title and the count
	}
	switch {
	case digits && count != "" && sprite.TextWidth(count) <= body.W/2:
		n := sprite.Text(p.cv, body.X, y, count, sprite.Solid(p.a.Look.Ink))
		p.cv.Text(body.X+n+2, y+2, label, p.s.Subtle)
		y += sprite.TextRows + 1
	case digits:
		// No digits to draw (an empty archive, or a count too wide for them): the
		// sentence stands in their place, with the same air above the note.
		line := joinParts(" ", count, label)
		st := p.s.Ink
		st.Attr |= canvas.Bold
		p.cv.Text(body.X, y+1, ansi.Truncate(line, body.W, ell), st)
		y += sprite.TextRows + 1
	default:
		line := joinParts(" ", count, label)
		st := p.s.Ink
		st.Attr |= canvas.Bold
		p.cv.Text(body.X, y, ansi.Truncate(line, body.W, ell), st)
		y++
	}
	if note := c.Description; note != "" {
		for i, line := range component.WrapLines(p.a.Look, note, body.W, max(0, body.Y+body.H-y)) {
			p.cv.Text(body.X, y+i, line, p.s.Dim)
		}
	}
}

// watch draws the locked Watch Live card: what it will be, in the faint ink, and
// an IN BETA badge that says why it cannot be used.
func (p gamesPainter) watch(r canvas.Rect) {
	c := p.v.Watch
	card := component.Card{Title: c.Title, Focused: c.Focused, Locked: c.Locked}
	if c.Locked {
		card.Badge = "IN BETA"
	}
	body := component.DrawCard(p.cv, p.a.Look, card, r)
	p.hit(c.ID, r)
	if body.Empty() || c.Description == "" {
		return
	}
	st := p.s.Faint
	if c.Focused || !c.Locked {
		st = p.s.Dim
	}
	// The description sits where the Archive's note does: under the count's row
	// on a tall card, so the two read as a pair.
	y := body.Y
	if r.H >= gamesHeights[0] {
		y += sprite.TextRows + 2
	}
	for i, line := range component.WrapLines(p.a.Look, c.Description, body.W, max(0, body.Y+body.H-y)) {
		p.cv.Text(body.X, y+i, line, st)
	}
}
