package component

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// RenderControl draws c as an exact w-by-h bordered rectangle, for the tests. w and h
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
