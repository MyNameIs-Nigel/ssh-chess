package component

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Band is the one-row strip across the top of a screen: the GAMBIT mark and
// version on the left, whatever the screen has to say about itself on the
// right.
type Band struct {
	Version string
	// Right is the screen's own line, right-aligned: the opponent and the
	// time control on the board, a handle and a record on a dashboard. It is
	// the first thing to give way when the row is too narrow; the mark never
	// does.
	Right string
}

// bandMargin is the gap between the band's content and the edge of the
// rectangle it is drawn in.
const bandMargin = 2

// DrawBand fills r's first row with the band colour and draws b on it. The
// fill spans all of r, so a band drawn over a full-width rectangle is a
// strip edge to edge while its content stays inside r's margins.
func DrawBand(cv *canvas.Canvas, t theme.ChromeTheme, b Band, r canvas.Rect) {
	if r.Empty() {
		return
	}
	s := canvas.StylesFor(t)
	row := canvas.Rect{X: r.X, Y: r.Y, W: r.W, H: 1}
	// A plain canvas has no colour to fill; a transparent fill keeps it blank.
	cv.FillBG(row, t.Band)

	x := r.X + bandMargin
	end := r.X + r.W - bandMargin
	mark := "GAMBIT"
	if !t.ASCIIOnly {
		mark = "♞ GAMBIT"
	}
	x = cv.Text(x, r.Y, mark, onBand(s.Accent, t))
	if b.Version != "" {
		x = cv.Text(x+1, r.Y, versionLabel(b.Version), onBand(s.Faint, t))
	}

	if b.Right != "" && end-x > 4 {
		right := ansi.Truncate(b.Right, end-x-2, t.Ellipsis())
		cv.TextRight(end, r.Y, right, onBand(s.Subtle, t))
	}
}

func versionLabel(v string) string {
	if v != "" && v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}

// onBand gives a style the band's background so text drawn on it keeps it.
func onBand(st canvas.Style, t theme.ChromeTheme) canvas.Style {
	st.Bg = t.Band
	return st
}
