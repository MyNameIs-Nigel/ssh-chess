package view

import (
	"fmt"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Frame is a painted screen: the canvas a renderer drew on, and the appearance
// it drew with. It is what every Paint function returns and what a dialog is
// laid over, so a modal is composed from cells and never from a string that has
// to be read back.
type Frame struct {
	cv *canvas.Canvas
	a  theme.Appearance
}

// newScreen returns the canvas a whole frame is painted on: every cell the
// colour of the screen ground (or a plain canvas in plain mode).
func newScreen(a theme.Appearance, w, h int) *canvas.Canvas {
	if a.Plain() {
		return canvas.NewPlain(w, h)
	}
	return canvas.New(w, h, canvas.Style{Fg: a.Look.Ink, Bg: a.Look.Bg})
}

// newFrame is a w-by-h frame with every cell the colour of the screen ground (or
// no colour at all in plain mode), so nothing a layout forgets to paint can show
// the terminal's own background.
func newFrame(a theme.Appearance, w, h int) Frame {
	return Frame{cv: newScreen(a, w, h), a: a}
}

// String serialises the frame to what a terminal is sent. The ASCII fold is
// applied here, once, on the finished frame, so nothing that entered from
// outside this package (a handle, a status, a line of SAN) can smuggle a
// non-ASCII rune into plain mode.
func (f Frame) String() string {
	if f.cv == nil {
		return ""
	}
	return f.a.Fold(f.cv.String())
}

// ShowDialog lays d over the frame, centred, drawing on the frame's own canvas.
// When reg is given every action's whole card is registered as a hitbox at its
// true screen position, after whatever the screen registered, so on any overlap
// the dialog wins the click.
func (f *Frame) ShowDialog(d DialogView, reg *hitbox.Registry) {
	w, h := f.cv.W(), f.cv.H()
	dw, dh := dialogSize(d, w, h)
	panel, rects := component.DialogCanvas(f.a.Look, d.component(), dw, dh)
	drawDialogPieces(panel, f.a, d.Pieces, rects)
	x0, y0 := max(0, (w-dw)/2), max(0, (h-dh)/2)
	if reg != nil {
		for _, r := range rects {
			reg.AddRect(string(r.ID), x0+r.X, y0+r.Y, r.W, r.H, nil)
		}
	}
	f.cv.Overlay(panel, x0, y0)
}

// resizeFrame is the screen shown below the 80x24 floor: the brand, and what
// size is needed and what the terminal is now, so there is something to act on.
// The lines fall back to shorter wordings, and then to fewer lines, as the
// terminal shrinks; the numbers are the last thing to go.
func resizeFrame(a theme.Appearance, w, h int) Frame {
	f := newFrame(a, w, h)
	t, s := a.Look, canvas.StylesFor(a.Look)
	need := fmt.Sprintf("%dx%d", MinWidth, MinHeight)
	have := fmt.Sprintf("%dx%d", w, h)

	type line struct {
		text []string // wordings, longest first
		st   canvas.Style
	}
	brand := "♞ GAMBIT"
	if a.Plain() {
		brand = "GAMBIT"
	}
	lines := []line{
		{[]string{"Make this terminal larger."}, s.Ink},
		{[]string{"Needs at least " + need + ".", "Needs " + need + ".", need + " needed"}, s.Danger},
		{[]string{"This terminal is " + have + ".", "It is " + have + ".", have}, s.Subtle},
	}
	switch {
	case h >= 7:
		lines = append([]line{{[]string{brand}, s.Accent}, {[]string{""}, s.Ink}}, lines...)
	case h >= 5:
	case h >= 2:
		lines = lines[1:]
	default:
		lines = []line{{[]string{need + " needed, " + have, need + " not " + have, need + "?"}, s.Danger}}
	}
	top := max(0, (h-len(lines))/2)
	for i, l := range lines {
		text := l.text[len(l.text)-1]
		for _, c := range l.text {
			if canvas.Width(c) <= w {
				text = c
				break
			}
		}
		text = ansi.Truncate(text, w, t.Ellipsis())
		f.cv.TextCentred(0, top+i, w, text, l.st)
	}
	return f
}
