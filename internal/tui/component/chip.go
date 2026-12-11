package component

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// ChipWidth is the width DrawChip uses for text: the text and a cell of
// padding on each side.
func ChipWidth(text string) int { return canvas.Width(text) + 2 }

// DrawChip draws text as a chip at x,y and returns the column after it: bold
// ground-coloured text on a block of the variant's colour, with a cell of
// padding on each side.
//
// A chip is how the screen says "this is a state, not a control": YOUR MOVE,
// the latest move in a list. It is never inverted video. Where there is no
// colour to fill it with (a plain canvas) the padding becomes brackets, so
// the chip is the same width and still reads as a chip.
func DrawChip(cv *canvas.Canvas, t theme.ChromeTheme, x, y int, text string, v Variant) int {
	st := canvas.Style{Attr: canvas.Bold}
	open, shut := " ", " "
	if cv.Plain() {
		open, shut = "[", "]"
	} else {
		st.Fg, st.Bg = t.Bg, chipColour(t, v)
	}
	x = cv.Text(x, y, open, st)
	x = cv.Text(x, y, text, st)
	return cv.Text(x, y, shut, st)
}

// chipColour is the fill of a chip. An ordinary chip is quiet: the border
// colour behind muted text rather than an accent.
func chipColour(t theme.ChromeTheme, v Variant) theme.Color {
	switch v {
	case Primary:
		return t.Accent
	case Warning:
		return t.Warn
	case Danger:
		return t.Danger
	case Success:
		return t.Good
	}
	return t.Dim
}

// DrawChipTruncated is DrawChip with the text cut to fit max cells including
// its padding; it draws nothing when not even a cell of text would fit.
func DrawChipTruncated(cv *canvas.Canvas, t theme.ChromeTheme, x, y int, text string, v Variant, max int) int {
	if max < 3 {
		return x
	}
	return DrawChip(cv, t, x, y, ansi.Truncate(text, max-2, t.Ellipsis()), v)
}
