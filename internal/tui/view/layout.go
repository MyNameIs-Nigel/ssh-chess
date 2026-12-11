package view

const (
	// MinWidth and MinHeight are the smallest terminal GAMBIT will draw on.
	// Below either, every renderer paints the resize prompt rather than a
	// broken frame — a sheared board is worse than an instruction.
	MinWidth  = 80
	MinHeight = 24

	// MaxContentWidth caps the frame so an ultrawide terminal gets a longer
	// move list rather than a stretched board.
	MaxContentWidth = 120

	// RankGutter is the width of the rank label column, "8 ".
	RankGutter = 2

	// BoardGap separates the board from the side panel.
	BoardGap = 2
)

// Fits reports whether the terminal is large enough to render a screen.
func Fits(w, h int) bool { return w >= MinWidth && h >= MinHeight }

// contentWidth clamps the frame to the 120-column cap.
func contentWidth(w int) int {
	if w > MaxContentWidth {
		return MaxContentWidth
	}
	return w
}
