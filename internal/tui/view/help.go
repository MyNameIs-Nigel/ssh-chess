package view

import (
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// HelpGroup is one block of the Help page: a heading and, under it, rows of a
// key and what it does.
type HelpGroup struct {
	Title string
	Keys  []component.KeyHint
}

// HelpView is the Help tab: the keys, laid out as columns with the keys in brass;
// what build this is and how the terminal is doing; where release information
// lives; and the Disconnect action.
type HelpView struct {
	Shell ShellView
	// Groups stand side by side, the first on the left.
	Groups []HelpGroup

	// Version is the build's own ("1.4.0", or "dev") and Build says what kind of
	// build that is ("RELEASE", "DEV BUILD"), drawn as a badge beside it.
	Version, Build string
	// RTT is the terminal round-trip line as the model measures it.
	RTT string
	// ReleaseNotes is where release information lives (a place, not an address
	// for help: there is no support address, and none is made up). Empty says
	// nothing about it.
	ReleaseNotes string

	Disconnect component.Control
}

// The Help page's fixed geometry, in cells.
const (
	helpMaxW      = 116 // the columns do not stretch past this
	helpGap       = 6   // between the two columns
	helpKeyColMin = 8   // the least width of a column of keys
	helpActionH   = 3   // the Disconnect card
)

// helpRects is where each part of the Help page sits.
type helpRects struct {
	Cols       []canvas.Rect // one per group: the heading, its rule and the rows
	KeyCol     int           // the width of the column of keys in every group
	Disconnect canvas.Rect
	About      canvas.Rect
}

// layoutHelp places the groups as columns and, under them, the Disconnect card on
// the left with the build's details on the right, in the rows page has: a
// little above its middle, so a tall terminal is composed and not top-heavy.
func layoutHelp(v HelpView, page canvas.Rect, plain bool) helpRects {
	if plain {
		page.H-- // a card on the page's last row would double the rule under it
	}
	w := min(page.W, helpMaxW)
	x := page.X + (page.W-w)/2
	n := max(1, len(v.Groups))
	gap := helpGap
	if w < 90 {
		gap = 4
	}
	cw := (w - gap*(n-1)) / n

	keyCol, rows := helpKeyColMin, 0
	for _, g := range v.Groups {
		rows = max(rows, len(g.Keys))
		for _, k := range g.Keys {
			keyCol = max(keyCol, canvas.Width(k.Key)+2)
		}
	}
	colRows := 2 + rows // the heading and its rule
	// Two rows of air between the keys and the card, or one where the page is tight.
	air := 2
	if colRows+air+helpActionH > page.H {
		air = 1
	}
	total := colRows + air + helpActionH
	y := page.Y + max(0, page.H-total)/3

	hr := helpRects{KeyCol: keyCol}
	for i := range v.Groups {
		hr.Cols = append(hr.Cols, canvas.Rect{X: x + i*(cw+gap), Y: y, W: cw, H: colRows})
	}
	by := y + colRows + air
	hr.Disconnect = canvas.Rect{X: x, Y: by, W: cw, H: helpActionH}
	hr.About = canvas.Rect{X: x + (cw+gap)*min(1, n-1), Y: by, W: cw, H: helpActionH}
	return hr
}

// RenderHelp is PaintHelp as the string a terminal is sent.
func RenderHelp(v HelpView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintHelp(v, a, w, h, reg...).String()
}

// PaintHelp paints the Help tab.
func PaintHelp(v HelpView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	return paintDashboard(a, v.Shell, w, h, r, func(cv *canvas.Canvas, sr shellRects) {
		page := canvas.Rect{
			X: sr.X0 + shellMargin, Y: sr.Page.Y + 1,
			W: sr.CW - 2*shellMargin, H: max(0, sr.Page.H-1),
		}
		hr := layoutHelp(v, page, a.Plain())
		t, s := a.Look, canvas.StylesFor(a.Look)
		ell := t.Ellipsis()

		heading := s.Ink
		heading.Attr |= canvas.Bold
		for i, g := range v.Groups {
			c := hr.Cols[i]
			cv.Text(c.X, c.Y, ansi.Truncate(g.Title, c.W, ell), heading)
			cv.HRule(c.X, c.Y+1, c.W, t.Border.H, s.Line)
			for j, k := range g.Keys {
				cv.Text(c.X, c.Y+2+j, ansi.Truncate(k.Key, hr.KeyCol-1, ell), s.Accent)
				cv.Text(c.X+hr.KeyCol, c.Y+2+j, ansi.Truncate(k.Label, max(0, c.W-hr.KeyCol), ell), s.Subtle)
			}
		}

		d := v.Disconnect
		if d.ID == "" {
			d.ID = "footer.disconnect"
		}
		if d.Title == "" {
			d.Title = "DISCONNECT"
		}
		if d.Variant == component.Ordinary {
			d.Variant = component.Danger
		}
		component.DrawControl(cv, t, d, hr.Disconnect)
		if r != nil {
			r.AddRect(string(d.ID), hr.Disconnect.X, hr.Disconnect.Y, hr.Disconnect.W, hr.Disconnect.H, nil)
		}

		drawAbout(cv, a, v, hr.About)
	})
}

// drawAbout draws the build's details, three rows level with the Disconnect card:
// which build this is, how the terminal is doing and where release information
// lives. A line with nothing to say is not drawn.
func drawAbout(cv *canvas.Canvas, a theme.Appearance, v HelpView, r canvas.Rect) {
	t, s := a.Look, canvas.StylesFor(a.Look)
	name := s.Ink
	name.Attr |= canvas.Bold
	x := cv.Text(r.X, r.Y, ansi.Truncate(joinParts(" ", "GAMBIT", component.VersionLabel(v.Version)), r.W, t.Ellipsis()), name)
	if v.Build != "" && x+1+component.BadgeWidth(v.Build) <= r.X+r.W {
		component.DrawBadge(cv, t, x+1, r.Y, v.Build)
	}
	if v.RTT != "" {
		cv.Text(r.X, r.Y+1, ansi.Truncate(v.RTT, r.W, t.Ellipsis()), s.Dim)
	}
	if notes := releaseLine(v.ReleaseNotes, r.W); notes != "" {
		cv.Text(r.X, r.Y+2, notes, s.Subtle)
	}
}

// releaseLine is "Releases: github.com/…" when the whole address fits in w cells,
// and "Releases: on GitHub" when it does not: a place a player can find, never
// half an address.
func releaseLine(where string, w int) string {
	if where == "" {
		return ""
	}
	return firstFit(w, "Releases: "+where, "Releases: on GitHub")
}
