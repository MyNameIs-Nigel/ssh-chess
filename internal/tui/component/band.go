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
	// time control on the board. It is the first thing to give way when the row
	// is too narrow; the mark never does.
	Right string
	// Handle and Record are the dashboard's right side instead of Right: who
	// is playing, in bold ink, and their tally in muted, with the record the
	// first of the two to be dropped when they do not both fit.
	Handle, Record string
}

// bandMargin is the gap between the band's content and the edge of the
// rectangle it is drawn in.
const bandMargin = 2

// DrawBand fills r's first row with the band colour and draws b on it. The
// fill spans all of r, so a band drawn over a full-width rectangle is a
// strip edge to edge while its content stays inside r's margins.
func DrawBand(cv *canvas.Canvas, t theme.Look, b Band, r canvas.Rect) {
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
	if !t.Plain {
		mark = "♞ GAMBIT"
	}
	x = cv.Text(x, r.Y, mark, onBand(s.Accent, t))
	if b.Version != "" {
		x = cv.Text(x+1, r.Y, VersionLabel(b.Version), onBand(s.Faint, t))
	}

	room := end - x - 2 // what the right side may use: a gap after the version
	if room < 3 {
		return
	}
	switch {
	case b.Handle != "" || b.Record != "":
		drawIdentity(cv, t, s, b, end, r.Y, room)
	case b.Right != "":
		cv.TextRight(end, r.Y, ansi.Truncate(b.Right, room, t.Ellipsis()), onBand(s.Subtle, t))
	}
}

// drawIdentity draws the handle and record right-aligned to end. Who is playing
// matters more than their tally, so the record is drawn only when the whole
// handle fits beside it; otherwise it goes, and the handle is cut with an
// ellipsis only when it alone is too long.
func drawIdentity(cv *canvas.Canvas, t theme.Look, s canvas.Styles, b Band, end, y, room int) {
	const gap = 2
	if b.Record != "" {
		if rw := canvas.Width(b.Record); b.Handle == "" || rw+gap+canvas.Width(b.Handle) <= room {
			cv.TextRight(end, y, b.Record, onBand(s.Dim, t))
			end -= rw + gap
			room -= rw + gap
		}
	}
	if b.Handle != "" && room >= 3 {
		st := onBand(s.Ink, t)
		st.Attr |= canvas.Bold
		cv.TextRight(end, y, ansi.Truncate(b.Handle, room, t.Ellipsis()), st)
	}
}

// VersionLabel is a version as it is written beside the mark: "v1.4.0", and
// "dev" as it is.
func VersionLabel(v string) string {
	if v != "" && v[0] >= '0' && v[0] <= '9' {
		return "v" + v
	}
	return v
}

// onBand gives a style the band's background so text drawn on it keeps it.
func onBand(st canvas.Style, t theme.Look) canvas.Style {
	st.Bg = t.Band
	return st
}
