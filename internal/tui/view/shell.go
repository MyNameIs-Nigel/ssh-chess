package view

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The dashboard shell: what Play, Games, Profile, Help and setup share. It has
// no frame. Reading down the screen:
//
//	row 0         the header band, edge to edge
//	row 1         air
//	row 2         the tab chips
//	row 3         a rule, edge to edge
//	rows 4 …      the page
//	row h-2       a rule, edge to edge
//	row h-1       the key hints
//
// The band and the rules run the full width of the terminal. Everything that
// is content (the band's text, the chips, the page, the hints) sits in one
// column no wider than dashboardMaxWidth, centred, so an ultrawide terminal
// gets a composed page with a long band and long rules rather than a stretched
// one.
const (
	// dashboardMaxWidth caps the content column.
	dashboardMaxWidth = 132

	// shellMargin is the air between the content column's edge and the page.
	shellMargin = 2

	// shellTopRows is what the shell takes above the page: the band, a row of
	// air, the tabs and their rule. shellFootRows is the rule and the hints.
	shellTopRows  = 4
	shellFootRows = 2
)

// shellRects is where the parts of the shell sit at one terminal size.
type shellRects struct {
	W, H int
	// X0 and CW are the content column: x0 columns of ground, then cw of page.
	X0, CW int
	Band   canvas.Rect // the column's share of row 0
	Tabs   canvas.Rect // the column's share of row 2
	Page   canvas.Rect // the rows between the two rules, the whole column
	Foot   canvas.Rect // the rule and the hints, in the column
}

// layoutShell measures the shell for a terminal of w by h, which must already
// have passed Fits.
func layoutShell(w, h int) shellRects {
	cw := min(w, dashboardMaxWidth)
	x0 := (w - cw) / 2
	return shellRects{
		W: w, H: h, X0: x0, CW: cw,
		Band: canvas.Rect{X: x0, Y: 0, W: cw, H: 1},
		Tabs: canvas.Rect{X: x0, Y: 2, W: cw, H: 1},
		Page: canvas.Rect{X: x0, Y: shellTopRows, W: cw, H: h - shellTopRows - shellFootRows},
		Foot: canvas.Rect{X: x0, Y: h - shellFootRows, W: cw, H: shellFootRows},
	}
}

// drawShell paints the band, the tabs, both rules and the hints, and registers
// each tab's hitbox. The page is the caller's.
func drawShell(cv *canvas.Canvas, a theme.Appearance, sh ShellView, r shellRects, reg *hitbox.Registry) {
	t := a.Chrome
	s := canvas.StylesFor(t)

	// The band's strip is edge to edge; its text is in the column.
	cv.FillBG(canvas.Rect{W: r.W, H: 1}, t.Band)
	handle := sh.Handle
	if handle == "" {
		handle = "UNKNOWN"
	}
	component.DrawBand(cv, t, component.Band{
		Version: sh.Version, Handle: handle, Record: formatBandRecord(sh.Record),
	}, r.Band)

	for _, tr := range component.DrawTabs(cv, t, sh.Tabs, r.Tabs) {
		if reg != nil {
			reg.AddRect(string(tr.ID), tr.Rect.X, tr.Rect.Y, tr.Rect.W, tr.Rect.H, nil)
		}
	}
	cv.HRule(0, shellTopRows-1, r.W, t.Border.H, s.Line)

	component.DrawKeybar(cv, t, sh.Hints, r.Foot)
	// DrawKeybar's rule stops at the column; carry it to both edges.
	cv.HRule(0, r.Foot.Y, r.X0, t.Border.H, s.Line)
	cv.HRule(r.X0+r.CW, r.Foot.Y, r.W-r.X0-r.CW, t.Border.H, s.Line)
}

// formatBandRecord is the tally in the band: "0W 2L 0D".
func formatBandRecord(r RecordLine) string {
	return fmt.Sprintf("%dW %dL %dD", r.Wins, r.Losses, r.Draws)
}

// renderShell draws the shell around a page that is a plain surface: the page
// is the column less its margins, starting a row below the rule.
//
// Play and setup, which compose their own pages, use renderDashboard instead.
func renderShell(a theme.Appearance, sh ShellView, w, h int, reg *hitbox.Registry, body func(s surface)) string {
	return renderDashboard(a, sh, w, h, reg, func(cv *canvas.Canvas, r shellRects) {
		page := canvas.Rect{
			X: r.X0 + shellMargin, Y: r.Page.Y + 1,
			W: r.CW - 2*shellMargin, H: max(0, r.Page.H-1),
		}
		body(newSurface(a, cv.Window(page), reg))
	})
}

// renderDashboard is the whole of a dashboard frame: the ground-filled canvas,
// the shell, and whatever paint draws onto the page.
func renderDashboard(a theme.Appearance, sh ShellView, w, h int, reg *hitbox.Registry, paint func(cv *canvas.Canvas, r shellRects)) string {
	if !Fits(w, h) {
		return ResizePrompt(a, w, h)
	}
	cv := newScreen(a, w, h)
	r := layoutShell(w, h)
	drawShell(cv, a, sh, r, reg)
	paint(cv, r)
	// Fold last, on the composed frame, so nothing that entered from outside
	// this package can smuggle a non-ASCII rune into an ASCII-only theme.
	return a.Fold(cv.String())
}
