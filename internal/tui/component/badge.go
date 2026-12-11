package component

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// BadgeWidth is the width DrawBadge uses for text: the text and a cell of
// padding on each side.
func BadgeWidth(text string) int { return canvas.Width(text) + 2 }

// DrawBadge draws text as a quiet badge at x,y and returns the column after
// it: the muted ink on the border's own colour, a label for a state that asks
// nothing of the player ("IN BETA"), where a chip is for one that does. Where
// there is no colour the padding becomes brackets.
func DrawBadge(cv *canvas.Canvas, t theme.Look, x, y int, text string) int {
	st := canvas.Style{Fg: t.Dim, Bg: t.Line}
	open, shut := " ", " "
	if cv.Plain() {
		st = canvas.Style{}
		open, shut = "[", "]"
	}
	x = cv.Text(x, y, open, st)
	x = cv.Text(x, y, text, st)
	return cv.Text(x, y, shut, st)
}
