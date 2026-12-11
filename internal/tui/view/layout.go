package view

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The layout budget, and where every number in it comes from.
//
// The board is 8 rows of 8 cells at cell width 3 (" ♞ "), which is 24
// columns, plus a 2-column rank gutter ("8 ") and a file legend row: a fixed
// 26x9 block. At the 80-column floor the outer panel takes 2 columns of
// border and the gap between board and panel takes 2, which leaves
// 80 - 2 - 26 - 2 = 50 columns for the side panel. Every other layout
// decision in this package follows from that 50.
const (
	// MinWidth and MinHeight are the smallest terminal GAMBIT will draw on.
	// Below either, every renderer returns the resize prompt rather than a
	// broken frame — a sheared board is worse than an instruction.
	MinWidth  = 80
	MinHeight = 24

	// MaxContentWidth caps the frame so an ultrawide terminal gets a longer
	// move list rather than a stretched board.
	MaxContentWidth = 120

	// CellWidth is the display width of one square, " ♞ ".
	CellWidth = 3
	// RankGutter is the width of the rank label column, "8 ".
	RankGutter = 2
	// BoardWidth is RankGutter + 8*CellWidth.
	BoardWidth = RankGutter + 8*CellWidth
	// BoardHeight is 8 rank rows plus the file legend.
	BoardHeight = 9

	// BoardGap separates the board from the side panel.
	BoardGap = 2

	// TrayMinWidth is the terminal width at which capture trays appear, and
	// SpectatorMinWidth the width at which the spectator count does. Both are
	// the first things dropped when the terminal narrows; player cards, the
	// move list and the status line are never dropped.
	TrayMinWidth      = 92
	SpectatorMinWidth = 88
)

// Fits reports whether the terminal is large enough to render a screen.
func Fits(w, h int) bool { return w >= MinWidth && h >= MinHeight }

// ResizePrompt is what every renderer returns below the minimum size.
func ResizePrompt(a theme.Appearance, w, h int) string {
	msg := fmt.Sprintf("RESIZE TERMINAL %s need %dx%d, have %dx%d",
		a.Chrome.Glyph("dash"), MinWidth, MinHeight, w, h)
	styled := a.Chrome.DangerStyle().Render(msg)
	if w > 0 && lipgloss.Width(msg) > w {
		return a.Fold(ansi.Truncate(styled, w, a.Chrome.Ellipsis()))
	}
	return a.Fold(centreBlock(a, styled, w))
}

// contentWidth clamps the frame to the 120-column cap.
func contentWidth(w int) int {
	if w > MaxContentWidth {
		return MaxContentWidth
	}
	return w
}

// centreBlock centres every line in w columns, painting both margins with
// the theme's canvas ground colour rather than leaving them blank.
//
// The left pad is (w-bw)/2 — the same division boardOrigin in board.go uses
// to place the board's hitboxes — so a click still resolves to the square it
// visually sits on. Only the fill added on each side may change; that split
// itself must not, or the two would drift apart silently.
func centreBlock(a theme.Appearance, s string, w int) string {
	bw := lipgloss.Width(s)
	if bw >= w {
		return s
	}
	left := (w - bw) / 2
	right := w - bw - left
	lines := strings.Split(s, "\n")
	for i := range lines {
		lines[i] = a.Chrome.CanvasFill(left) + lines[i] + a.Chrome.CanvasFill(right)
	}
	return strings.Join(lines, "\n")
}

// centreText centres one line within w columns, panel-filling both margins.
func centreText(a theme.Appearance, s string, w int) string {
	sw := lipgloss.Width(s)
	if sw >= w {
		return s
	}
	return a.Chrome.Fill((w-sw)/2) + s
}

// centreRowsH centres a group of lines as one block, using a single left pad
// derived from the widest of them.
//
// Centring each line on its own instead is the bug this exists to prevent: a
// menu whose rows are individually centred has its labels and hints stepping
// left and right down the screen, and reads as broken rather than centred.
//
// Every row here already arrives PadRow-filled to its caller's full width
// (menuRows pads every row it returns), so "widest" has to mean the visible
// content width, not the padded one, or every row would measure as the same
// width and nothing would centre. Measuring through ansi.Strip is what makes
// that work now that the fill is itself an SGR span rather than plain
// spaces: strings.TrimRight can no longer see past it to the spaces
// underneath. ansi.Truncate cuts each row back to that content width the
// same ANSI-safe way, before the shared pad goes on the front.
func centreRowsH(a theme.Appearance, rows []string, w int) []string {
	widest := 0
	for _, r := range rows {
		widest = max(widest, lipgloss.Width(strings.TrimRight(ansi.Strip(r), " ")))
	}
	if widest >= w {
		return rows
	}
	pad := a.Chrome.Fill((w - widest) / 2)
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, pad+ansi.Truncate(r, widest, ""))
	}
	return out
}

// padTo grows rows to exactly n entries, trimming any excess. Renderers build
// a body of exactly the height the panel expects so the frame is never ragged.
func padTo(rows []string, n int) []string {
	if n < 0 {
		n = 0
	}
	if len(rows) > n {
		return rows[:n]
	}
	for len(rows) < n {
		rows = append(rows, "")
	}
	return rows
}

// centreRows pads above and below so a short block sits vertically centred in
// n rows. The board uses it: at the 24-row floor it fills its column, but on
// a tall terminal a top-aligned board hangs off the ceiling while the side
// panel's lower card sits at the foot, and the pair stop looking like one
// screen.
func centreRows(rows []string, n int) []string {
	if len(rows) >= n {
		return padTo(rows, n)
	}
	top := (n - len(rows)) / 2
	out := make([]string, 0, n)
	for i := 0; i < top; i++ {
		out = append(out, "")
	}
	out = append(out, rows...)
	return padTo(out, n)
}

// joinColumns places right beside left with gap columns between them. left is
// padded to leftW so the right column starts at the same offset on every row,
// including rows where the left column has run out.
func joinColumns(a theme.Appearance, left, right []string, leftW, gap int) []string {
	n := max(len(left), len(right))
	spacer := a.Chrome.Fill(gap)
	out := make([]string, 0, n)
	for i := 0; i < n; i++ {
		l, r := "", ""
		if i < len(left) {
			l = left[i]
		}
		if i < len(right) {
			r = right[i]
		}
		row := a.Chrome.PadRow(l, leftW) + spacer + r
		out = append(out, strings.TrimRight(row, " "))
	}
	return out
}

// newScreen returns the canvas a whole frame is painted on: every cell the
// colour of the screen ground (or a plain canvas for an ASCII-only theme), so
// nothing the layout forgets to paint can show the terminal's own background.
func newScreen(a theme.Appearance, w, h int) *canvas.Canvas {
	if a.ASCIIOnly() {
		return canvas.NewPlain(w, h)
	}
	return canvas.New(w, h, canvas.Style{Fg: a.Chrome.Ink, Bg: a.Chrome.Bg})
}

// paintFrame draws the chrome every screen shares — size guard, width cap,
// the titled panel centred in the terminal — onto a ground-filled canvas and
// hands paint the interior rectangle in screen coordinates. It returns the
// serialised frame.
func paintFrame(a theme.Appearance, title string, w, h int, paint func(cv *canvas.Canvas, in canvas.Rect)) string {
	if !Fits(w, h) {
		return ResizePrompt(a, w, h)
	}
	t := a.Chrome
	s := canvas.StylesFor(t)
	cv := newScreen(a, w, h)

	cw := contentWidth(w)
	panel := canvas.Rect{X: (w - cw) / 2, W: cw, H: h}
	cv.Fill(panel, canvas.Style{Fg: t.Ink, Bg: t.Panel})
	cv.Box(panel, t.Border, s.Line, "")
	if title != "" {
		label := ansi.Truncate(t.Border.TitleOpen+title+t.Border.TitleClose, panel.W-2, t.Ellipsis())
		cv.Text(panel.X+1, 0, label, s.Heading)
	}

	paint(cv, panel.Inset(1))
	// Fold last, on the composed frame, so nothing that entered from outside
	// this package can smuggle a non-ASCII rune into an ASCII-only theme.
	return a.Fold(cv.String())
}

// frame is paintFrame for a body built as styled string rows: build receives
// the interior width and row count and returns the rows. The rows are pasted
// onto the panel, so a run the string left on the default background takes the
// panel's, and a row that overruns is clipped instead of breaking the border.
//
// It is the bridge for screens still assembled as strings (the board and the
// legacy menus); the dashboard draws straight onto its canvas instead.
func frame(a theme.Appearance, title string, w, h int, build func(inner, rows int) []string) string {
	return paintFrame(a, title, w, h, func(cv *canvas.Canvas, in canvas.Rect) {
		for i, row := range padTo(build(in.W, in.H), in.H) {
			// A row that overruns ends in the theme's ellipsis, as it always has.
			if lipgloss.Width(row) > in.W {
				row = ansi.Truncate(row, in.W, a.Chrome.Ellipsis())
			}
			cv.PasteANSIIn(canvas.Rect{X: in.X, Y: in.Y + i, W: in.W, H: 1}, row)
		}
	})
}

// menuRows renders a selectable list. Locked items are dimmed, carry the
// theme's lock glyph, and show their LockNote in place of their hint —
// phase2/05 renders MULTIPLAYER this way until the multiplayer rollout.
//
// The hint column is derived from the widest label rather than fixed, so a
// menu never truncates its own hints just because one entry is long.
func menuRows(a theme.Appearance, items []MenuItem, selected, w int) []string {
	hintCol := 0
	for _, it := range items {
		lw := lipgloss.Width(it.Label)
		if it.Locked {
			lw += 1 + lipgloss.Width(a.Chrome.Glyph("lock"))
		}
		hintCol = max(hintCol, lw)
	}
	hintCol += 4 // two columns of marker, two of gap

	out := make([]string, 0, len(items))
	for i, it := range items {
		marker := a.Chrome.Fill(2)
		if i == selected {
			marker = a.Chrome.AccentStyle().Render(a.Chrome.Glyph("arrow")) + a.Chrome.Fill(1)
		}

		label := it.Label
		hint := it.Hint
		if it.Locked {
			label += " " + a.Chrome.Glyph("lock")
			if it.LockNote != "" {
				hint = it.LockNote
			}
		}

		var styled string
		switch {
		case it.Locked:
			styled = a.Chrome.DimStyle().Render(label)
		case i == selected:
			styled = a.Chrome.SelectedStyle().Render(label)
		default:
			styled = a.Chrome.InkStyle().Render(label)
		}

		row := marker + styled
		if hint != "" {
			row += a.Chrome.Fill(max(1, hintCol-lipgloss.Width(row))) + a.Chrome.DimStyle().Render(hint)
		}
		out = append(out, a.Chrome.PadRow(row, w))
	}
	return out
}
