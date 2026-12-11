package view

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Outcome is how a game ended for the player looking at it, which decides what
// colour the headline is: a win is good, a loss is bad, anything else is
// neither.
type Outcome uint8

// The three outcomes.
const (
	// OutcomeDraw is a draw, or a game with no result.
	OutcomeDraw Outcome = iota
	OutcomeWin
	OutcomeLoss
)

// ResultView is the game-over screen: the final position, how the game ended in
// a word and a sentence, the facts of the game and three actions.
//
// It carries the clocks as numbers and builds its own fact list, because which
// facts there is room for is the layout's decision: a short terminal merges the
// two clocks into one line before it drops anything.
type ResultView struct {
	// Board is the final position, drawn by the live board painter. Its last
	// move is lit and, after a mate, the mated king's square is in check; the
	// cursor, a selection and legal destinations are never drawn here.
	Board   BoardView
	Outcome Outcome

	// Headline is the word the game ended in, "CHECKMATE", drawn in the big
	// font when it fits. Verdict is the sentence about the player's result and
	// Detail the quieter one about how it ended.
	Headline, Verdict, Detail string

	Opponent    string // "Bishop · level 3"
	TimeControl string // "3+2 blitz"
	// YourMs and TheirMs are the final clocks. An untimed game has none to show.
	YourMs, TheirMs int64
	Untimed         bool
	Record          RecordLine
	// Saved says the game is kept among the player's games, which the quiet line
	// under the verdict adds to how it ended when it has the room.
	Saved bool

	// Actions are the cards under the facts: three rows tall, so each puts what it
	// does after its title and its shortcut on a badge at its right end.
	Actions []component.Control
	Hints   []component.KeyHint
}

// The result screen's fixed geometry, in cells.
const (
	resultMargin = 2 // air between the content column's edge and the page
	resultGap    = 3 // between the board and the column beside it
	// resultMinSide is the narrowest the column beside the board may be: room
	// for a fact's label and a short value, and for a card's title and badge.
	resultMinSide = 30
	// resultCardRows is the height of an action card: its border and one line.
	resultCardRows = 3
	// The band is row 0 and a row of air follows it, so the page runs from row 2
	// down to the rule above the keys.
	resultTopRows    = 2
	resultFooterRows = 2
)

// resultPlan is what the column beside the board shows. The layout takes the
// richest plan that fits the rows it has, so a short terminal gives up detail in
// a fixed order (the big headline, then facts, then the air between the cards)
// and never clips a card.
type resultPlan struct {
	Big     bool // the headline in the 7-pixel font
	Facts   int  // at most this many fact rows
	CardGap int
}

// resultPlans are the plans, richest first.
var resultPlans = []resultPlan{
	{Big: true, Facts: 5, CardGap: 1},
	{Facts: 5, CardGap: 1},
	{Facts: 4, CardGap: 1},
	{Facts: 3, CardGap: 1},
	{Facts: 3, CardGap: 0},
	{Facts: 2, CardGap: 1},
	{Facts: 2, CardGap: 0},
	{Facts: 0, CardGap: 1},
	{Facts: 0, CardGap: 0},
}

// usable reports whether the plan may be chosen: the big headline needs colour
// and a column wide enough for the word, and two bordered cards in plain mode
// need a row between them, or their ASCII borders would be doubled.
func (p resultPlan) usable(v ResultView, side int, plain bool) bool {
	if p.Big && (plain || v.Headline == "" || sprite.TextWidth(v.Headline) > side) {
		return false
	}
	return p.CardGap > 0 || !plain
}

// rows is the height of the column under the plan, with a row of air between
// its groups.
func (p resultPlan) rows(v ResultView, a theme.Appearance) int {
	n := 0
	if v.Headline != "" {
		n += 2 // the headline's first row and the air under it
		if p.Big {
			n += sprite.TextRows - 1
		}
	}
	n++ // the verdict
	if v.Detail != "" {
		n++
	}
	if facts := len(resultFacts(v, p.Facts, a)); facts > 0 {
		n += 1 + facts
	}
	if cards := len(v.Actions); cards > 0 {
		n += 1 + cards*resultCardRows + (cards-1)*p.CardGap
	}
	return n
}

// chooseResultPlan is the richest plan that fits rows rows of a column side
// cells wide, or the leanest usable one when none does.
func chooseResultPlan(v ResultView, a theme.Appearance, side, rows int) resultPlan {
	var last resultPlan
	for _, p := range resultPlans {
		if !p.usable(v, side, a.Plain()) {
			continue
		}
		last = p
		if p.rows(v, a) <= rows {
			return p
		}
	}
	return last
}

// resultFacts is the fact list for a plan that has room for at most n rows. A
// short list merges the two clocks into one row before it drops the record, and
// drops the record before the time control. A fact the view was not given is not
// listed, so an untimed game has no clocks and a zero view has no facts.
func resultFacts(v ResultView, n int, a theme.Appearance) []StatLine {
	if n <= 0 {
		return nil
	}
	clock := func(ms int64) string { return clockLabel(a, PlayerCard{ClockMs: ms}) }
	left := func(ms int64) string { return clock(ms) + " left" }
	opponent := StatLine{Label: "Opponent", Value: v.Opponent}
	timeControl := StatLine{Label: "Time control", Value: v.TimeControl}
	record := StatLine{Label: "Record", Value: formatBandRecord(v.Record)}

	var all []StatLine
	switch {
	case v.Untimed:
		all = []StatLine{opponent, timeControl, record}
	case n >= 5:
		all = []StatLine{opponent, timeControl,
			{Label: "Your clock", Value: left(v.YourMs)},
			{Label: "Their clock", Value: left(v.TheirMs)}, record}
	default:
		clocks := "you " + clock(v.YourMs) + sep(a) + "them " + clock(v.TheirMs)
		all = []StatLine{opponent, timeControl, {Label: "Clocks", Value: clocks}, record}
	}
	var out []StatLine
	for _, f := range all[:min(n, len(all))] {
		if f.Value != "" {
			out = append(out, f)
		}
	}
	return out
}

// resultRects is where every part of the result screen sits at one size.
type resultRects struct {
	Geometry BoardGeometry
	Plan     resultPlan
	Facts    []StatLine

	Band, Board, Column, Footer canvas.Rect
	Headline, Verdict, Detail   canvas.Rect
	FactList                    canvas.Rect
	Cards                       []canvas.Rect
}

// layoutResult measures the result screen for v at w by h, which must already
// have passed Fits. The board is the largest the preference allows whose block
// fits beside a column of the minimum width and between the band and the keys;
// the column takes the richest plan that fits the rows and is centred on the
// board's height.
func layoutResult(v ResultView, a theme.Appearance, w, h int) resultRects {
	cw := contentWidth(w)
	x0 := (w - cw) / 2
	plain := a.Plain()
	rc := resultRects{
		Band:   canvas.Rect{X: x0, W: cw, H: 1},
		Footer: canvas.Rect{X: x0, Y: h - resultFooterRows, W: cw, H: resultFooterRows},
	}
	rows := h - resultTopRows - resultFooterRows
	if plain {
		rows-- // a card on the last row would double the rule under it
	}

	rc.Geometry = CompactBoardGeometry().framed(plain)
	for _, g := range candidateGeometries(a.Size, plain) {
		bw, bh := boardBlockSize(g)
		if bw+resultGap+resultMinSide <= cw-2*resultMargin && bh <= rows {
			rc.Geometry = g
			break
		}
	}
	bw, bh := boardBlockSize(rc.Geometry)
	rc.Board = canvas.Rect{X: x0 + resultMargin, Y: resultTopRows + max(0, rows-bh)/2, W: bw, H: bh}
	colX := rc.Board.X + bw + resultGap
	side := max(1, x0+cw-resultMargin-colX)

	rc.Plan = chooseResultPlan(v, a, side, rows)
	rc.Facts = resultFacts(v, rc.Plan.Facts, a)
	colH := min(rows, rc.Plan.rows(v, a))
	top := rc.Board.Y + (bh-colH)/2
	top = max(resultTopRows, min(top, resultTopRows+rows-colH))
	rc.Column = canvas.Rect{X: colX, Y: top, W: side, H: colH}

	y := top
	if v.Headline != "" {
		hh := 1
		if rc.Plan.Big {
			hh = sprite.TextRows
		}
		rc.Headline = canvas.Rect{X: colX, Y: y, W: side, H: hh}
		y += hh + 1
	}
	rc.Verdict = canvas.Rect{X: colX, Y: y, W: side, H: 1}
	y++
	if v.Detail != "" {
		rc.Detail = canvas.Rect{X: colX, Y: y, W: side, H: 1}
		y++
	}
	if len(rc.Facts) > 0 {
		y++
		rc.FactList = canvas.Rect{X: colX, Y: y, W: side, H: len(rc.Facts)}
		y += len(rc.Facts)
	}
	if len(v.Actions) > 0 {
		y++
		for range v.Actions {
			rc.Cards = append(rc.Cards, canvas.Rect{X: colX, Y: y, W: side, H: resultCardRows})
			y += resultCardRows + rc.Plan.CardGap
		}
	}
	return rc
}

// RenderResult draws the game-over screen: the final position on the left and,
// beside it, the headline, the sentence about the result, the facts of the game
// and the three actions.
func RenderResult(v ResultView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintResult(v, a, w, h, reg...).String()
}

// PaintResult is RenderResult as a Frame, which a dialog can be laid over.
func PaintResult(v ResultView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	if !Fits(w, h) {
		return resizeFrame(a, w, h)
	}
	f := newFrame(a, w, h)
	drawResult(f.cv, v, a, layoutResult(v, a, w, h), r)
	return f
}

// drawResult paints the screen from its measurements and registers each card's
// hitbox at its drawn rectangle.
func drawResult(cv *canvas.Canvas, v ResultView, a theme.Appearance, rc resultRects, reg *hitbox.Registry) {
	t, s := a.Look, canvas.StylesFor(a.Look)
	meta := headerMeta(GameplayView{Board: v.Board, Mode: ModeResult}, a)
	component.DrawBand(cv, t, component.Band{Version: v.Board.Version, Right: meta}, rc.Band)

	// Only the last move and the king in check mark the final position: nothing
	// is picked up and no cursor is waiting on it.
	board := v.Board
	board.Cursor, board.Selected, board.LegalTo = -1, -1, nil
	drawBoard(cv, rc.Board.X, rc.Board.Y, board, a, rc.Geometry)

	ell := t.Ellipsis()
	if !rc.Headline.Empty() {
		if rc.Plan.Big {
			sprite.Text(cv, rc.Headline.X, rc.Headline.Y, v.Headline, resultInk(t, v.Outcome))
		} else {
			cv.Text(rc.Headline.X, rc.Headline.Y, ansi.Truncate(v.Headline, rc.Headline.W, ell), resultTextStyle(s, v.Outcome))
		}
	}
	verdict := s.Ink
	verdict.Attr |= canvas.Bold
	cv.Text(rc.Verdict.X, rc.Verdict.Y, ansi.Truncate(v.Verdict, rc.Verdict.W, ell), verdict)
	if !rc.Detail.Empty() {
		cv.Text(rc.Detail.X, rc.Detail.Y, resultDetail(v, rc.Detail.W, ell), s.Dim)
	}

	labelW := 0
	for _, f := range rc.Facts {
		labelW = max(labelW, canvas.Width(f.Label))
	}
	for i, f := range rc.Facts {
		y := rc.FactList.Y + i
		cv.Text(rc.FactList.X, y, f.Label, s.Dim)
		cv.Text(rc.FactList.X+labelW+2, y, ansi.Truncate(f.Value, max(0, rc.FactList.W-labelW-2), ell), s.Ink)
	}

	for i, act := range v.Actions {
		component.DrawControl(cv, t, act, rc.Cards[i])
		if reg != nil && act.ID != "" {
			c := rc.Cards[i]
			reg.AddRect(string(act.ID), c.X, c.Y, c.W, c.H, nil)
		}
	}
	component.DrawKeybar(cv, t, v.Hints, rc.Footer)
}

// savedNote is the sentence that says the game is kept.
const savedNote = "Saved to your games."

// resultDetail is the quiet line under the verdict: how the game ended and, when
// the column has the room for the whole of it, that the game is saved. A cut
// "Saved to…" would say less than nothing, so it is added whole or not at all.
func resultDetail(v ResultView, w int, ellipsis string) string {
	if both := joinParts(" ", v.Detail, savedNote); v.Saved && canvas.Width(both) <= w {
		return both
	}
	return ansi.Truncate(v.Detail, w, ellipsis)
}

// resultInk is the gradient the big headline is drawn in: lit at the top and
// deepening toward the baseline, in the good colour for a win, the bad one for a
// loss and the ivory of the ink for anything else.
func resultInk(t theme.Look, o Outcome) sprite.Ink {
	switch o {
	case OutcomeWin:
		return sprite.Gradient(theme.Mix(t.Good, "#ffffff", 0.45), theme.Mix(t.Good, "#000000", 0.3))
	case OutcomeLoss:
		return sprite.Gradient(theme.Mix(t.Danger, "#ffffff", 0.3), theme.Mix(t.Danger, "#000000", 0.25))
	}
	// Ivory, deepening only halfway to the body ink: the whole way lands a row on a
	// pink in 256 colours.
	return sprite.Gradient(t.Ink, theme.Mix(t.Subtle, t.Ink, 0.5))
}

// resultTextStyle is the headline when it is text: bold, in the outcome's colour.
func resultTextStyle(s canvas.Styles, o Outcome) canvas.Style {
	st := s.Ink
	switch o {
	case OutcomeWin:
		st = s.Good
	case OutcomeLoss:
		st = s.Danger
	}
	st.Attr |= canvas.Bold
	return st
}
