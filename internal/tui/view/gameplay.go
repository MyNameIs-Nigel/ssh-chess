package view

import (
	"strconv"
	"strings"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// RenderBoard draws the flagship live screen: the board at the largest fit
// permits, the two player plates and the move list beside it (or a strip above
// and below it when the terminal is too narrow for a side column), the status
// under the board and the keys along the foot.
//
// PaintBoard paints the flagship live screen: the board at the largest fit
// permits, the two player plates and the move list beside it (or a strip above
// and below it when the terminal is too narrow for a side column), the status
// under the board and the keys along the foot. The Frame is one a dialog can be
// laid over.
//
// It is a thin ModeLive entry point over PaintGameplay, which is what lets
// production and the gallery's spectator/playback/result fixtures share one
// composition rather than internal/tui growing a second copy of it.
func PaintBoard(v BoardView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	return PaintGameplay(GameplayView{Board: v, Mode: ModeLive}, a, w, h, reg...)
}

// RenderGameplay draws the flagship board screen at any GameplayView.Mode.
//
// It derives a fresh BoardFit from a.Size and the terminal on every call —
// never cached, never ticked — and renders exactly the layout that fit chose:
// the "compute layout, then render exactly that layout" rule 00-ux-vision
// states for every responsive surface in this codebase.
//
// PaintGameplay paints the flagship board screen at any GameplayView.Mode.
//
// It derives a fresh BoardFit from a.Size and the terminal on every call —
// never cached, never ticked — and paints exactly the layout that fit chose:
// the "compute layout, then render exactly that layout" rule 00-ux-vision
// states for every responsive surface in this codebase.
//
// The screen has no frame. The board is the page: one header band above it,
// one footer below, and the ground everywhere else.
func PaintGameplay(v GameplayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	if !Fits(w, h) {
		return resizeFrame(a, w, h)
	}
	f := newFrame(a, w, h)
	fit := fitFor(a, w, h)
	drawGameplay(f.cv, v, a, layoutGameplay(fit.Layout, v.Board, a, w, h), r)
	return f
}

// gameplayRects is where every part of the gameplay screen sits at one
// terminal size. Everything that draws, registers a hitbox, or is asserted on
// by a test reads it from here, so there is exactly one place that knows the
// geometry.
type gameplayRects struct {
	Plan     GameplayPlan
	Geometry BoardGeometry
	Tier     plateTier

	Band   canvas.Rect
	Board  canvas.Rect // the board block: labels and squares
	Panel  canvas.Rect // the column beside the board; empty when stacked
	Top    canvas.Rect // the plate or strip for the side at the top of the board
	Moves  canvas.Rect // empty when stacked
	Bottom canvas.Rect
	Status canvas.Rect
	Footer canvas.Rect
}

// layoutGameplay measures the screen for a chosen layout at w by h.
//
// Vertically: the band, the status row and the key row are fixed. What is left
// after the board is spent in order: a row of air under the band and one
// between the board and the status (gameplayMinAir, never given up), the rule
// above the keys, a row of air between the status and the rule, and then
// whatever remains makes the column beside the board taller and keeps the board
// centred in it. At 120x32 every one of those is one row and the column is
// exactly the board's height, which is the approved mockup.
func layoutGameplay(l GameplayLayout, v BoardView, a theme.Appearance, w, h int) gameplayRects {
	cw := contentWidth(w)
	x0 := (w - cw) / 2
	g := l.Geometry
	bw, bh := boardBlockSize(g)

	rc := gameplayRects{Plan: l.Plan, Geometry: g}
	rc.Band = canvas.Rect{X: x0, Y: 0, W: cw, H: 1}

	strip := 0
	if l.Plan == PlanStacked {
		strip = 2 * stackedStripRows
	}
	slack := max(0, h-bh-strip-gameplayChromeRows)
	g1 := min(1, slack)
	g2 := min(1, slack-g1)
	rule := min(1, slack-g1-g2)
	g3 := min(1, slack-g1-g2-rule)
	extra := slack - g1 - g2 - rule - g3
	bodyTop := 1 + g1

	// The footer is the key row, with the rule above it when there is room.
	rc.Footer = canvas.Rect{X: x0, Y: h - 1 - rule, W: cw, H: 1 + rule}

	if l.Plan == PlanStacked {
		top := bodyTop + extra/2
		rc.Tier = plateStrip
		rc.Top = canvas.Rect{X: x0 + gameplayMargin, Y: top, W: cw - 2*gameplayMargin, H: stackedStripRows}
		rc.Board = canvas.Rect{X: x0 + (cw-bw)/2, Y: top + stackedStripRows, W: bw, H: bh}
		rc.Bottom = canvas.Rect{X: rc.Top.X, Y: rc.Board.Y + bh, W: rc.Top.W, H: stackedStripRows}
		rc.Status = canvas.Rect{X: x0 + gameplayMargin, Y: rc.Bottom.Y + stackedStripRows + g2, W: cw - 2*gameplayMargin, H: 1}
		return rc
	}

	rows := bh + extra
	rc.Board = canvas.Rect{X: x0 + gameplayMargin, Y: bodyTop + extra/2, W: bw, H: bh}
	panelX := rc.Board.X + bw + BoardGap
	rc.Panel = canvas.Rect{X: panelX, Y: bodyTop, W: x0 + cw - gameplayMargin - panelX, H: rows}
	rc.Status = canvas.Rect{X: x0 + gameplayMargin, Y: bodyTop + rows + g2, W: cw - 2*gameplayMargin, H: 1}

	clockW := max(bigClockWidth(a, v.White), bigClockWidth(a, v.Black))
	rc.Tier = choosePlateTier(rc.Panel.W, rows, clockW, a.Plain())
	ph, seam := rc.Tier.rows(), seamRows(a.Plain())
	rc.Top = canvas.Rect{X: panelX, Y: rc.Panel.Y, W: rc.Panel.W, H: ph}
	rc.Bottom = canvas.Rect{X: panelX, Y: rc.Panel.Y + rows - ph, W: rc.Panel.W, H: ph}
	rc.Moves = canvas.Rect{X: panelX, Y: rc.Top.Y + ph + seam, W: rc.Panel.W, H: rows - 2*ph - 2*seam}
	return rc
}

// drawGameplay paints the whole screen from its measurements, and registers
// the board's hitboxes when the mode takes move input.
func drawGameplay(cv *canvas.Canvas, v GameplayView, a theme.Appearance, rc gameplayRects, reg *hitbox.Registry) {
	bv := v.Board
	component.DrawBand(cv, a.Look, component.Band{Version: bv.Version, Right: headerMeta(v, a)}, rc.Band)

	drawBoard(cv, rc.Board.X, rc.Board.Y, bv, a, rc.Geometry)
	if v.Mode.interactive() {
		registerBoardHitboxes(reg, bv, rc.Geometry, rc.Board.X, rc.Board.Y)
	}

	top, bottom := bv.Black, bv.White
	topSide, bottomSide := Black, White
	if bv.Flipped {
		top, bottom = bv.White, bv.Black
		topSide, bottomSide = White, Black
	}
	s := canvas.StylesFor(a.Look)
	lead := materialLead(bv)
	plateOf := func(c PlayerCard, side Color) plate {
		ahead := lead
		if side == Black {
			ahead = -lead
		}
		return plate{a: a, s: s, card: c, side: side, ahead: max(0, ahead), tier: rc.Tier}
	}
	plateOf(top, topSide).draw(cv, rc.Top)
	plateOf(bottom, bottomSide).draw(cv, rc.Bottom)
	if rc.Plan == PlanSideBySide {
		drawMoves(cv, a, rc.Moves, v)
	}

	drawStatus(cv, a, rc.Status, bv)
	component.DrawKeybar(cv, a.Look, bv.Hints, rc.Footer)
}

// headerMeta is the band's right-hand line: who and what is being played, and
// how far on. Every part is read off the view; a part that is not known is not
// shown.
func headerMeta(v GameplayView, a theme.Appearance) string {
	bv := v.Board
	var parts []string
	switch {
	case v.Mode == ModeSpectator && bv.White.Handle != "" && bv.Black.Handle != "":
		parts = append(parts, bv.White.Handle+" vs "+bv.Black.Handle)
	default:
		opponent := bv.Black.Handle
		if bv.Flipped {
			opponent = bv.White.Handle
		}
		if opponent != "" {
			parts = append(parts, "vs "+opponent)
		}
	}
	if bv.TimeControl != "" {
		parts = append(parts, bv.TimeControl)
	}
	switch v.Mode {
	case ModeResult:
		parts = append(parts, "game over")
	case ModePlayback:
		parts = append(parts, "replay")
	default:
		if n := moveNumber(bv.Moves); n > 0 {
			parts = append(parts, "move "+strconv.Itoa(n))
		}
		if bv.Spectators > 0 {
			parts = append(parts, strconv.Itoa(bv.Spectators)+" watching")
		}
		if v.Mode == ModeSpectator {
			parts = append(parts, "spectating")
		}
	}
	return strings.Join(parts, sep(a))
}

// moveNumber is the number of the move being played: the one after the last
// complete pair, or the open pair's own number when only White has moved.
func moveNumber(moves []MovePair) int {
	n := len(moves)
	if n == 0 {
		return 1
	}
	if moves[n-1].Black == "" {
		return n
	}
	return n + 1
}

// bigClockWidth is the cells a card's clock takes in the pixel font: nothing
// for an untimed game, whose clock is a word that fits anywhere.
func bigClockWidth(a theme.Appearance, c PlayerCard) int {
	if c.Untimed {
		return 0
	}
	return sprite.TextWidth(clockLabel(a, c))
}
