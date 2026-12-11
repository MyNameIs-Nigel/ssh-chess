package component

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// TabRect is one tab's rectangle within the strip RenderTabs returned, in
// coordinates relative to that strip's own top-left corner. The caller adds
// its own origin and registers it with hitbox.AddRect — the tab strip
// itself is always 2 rows tall, so a Y is unnecessary.
type TabRect struct {
	ID   focus.ID
	X, W int
}

// RenderTabs draws tabs as one connected strip: the active tab's border
// opens downward into the page body below it, inactive tabs keep a bottom
// border, and every tab returns the rectangle metadata a caller needs to
// register one full-tab hitbox — border cells included, so a click on a
// tab's box edge activates it exactly like a click on its label.
//
// It returns exactly 2 rows of width columns, padding or continuing the
// rule to fill anything past the last tab.
func RenderTabs(t theme.ChromeTheme, tabs []Tab, width int) (string, []TabRect) {
	if width <= 0 || len(tabs) == 0 {
		return "", nil
	}

	cells := fitTabCells(t, tabs, width)

	blocks := make([]string, len(cells))
	rects := make([]TabRect, len(cells))
	x := 0
	for i, c := range cells {
		row1, row2 := renderTabCell(t, c.tab, c.label, c.badge, c.w)
		blocks[i] = row1 + "\n" + row2
		rects[i] = TabRect{ID: c.tab.ID, X: x, W: c.w}
		x += c.w
	}

	strip := lipgloss.JoinHorizontal(lipgloss.Top, blocks...)
	lines := strings.Split(strip, "\n")
	for len(lines) < 2 {
		lines = append(lines, "")
	}

	if remainder := width - x; remainder > 0 {
		lines[0] += t.Fill(remainder)
		lines[1] += t.FgBg(t.Line, t.Panel).Render(strings.Repeat(t.Border.H, remainder))
	}
	lines[0] = t.PadRow(lines[0], width)
	lines[1] = t.PadRow(lines[1], width)
	return t.Fold(strings.Join(lines, "\n")), rects
}

type tabCell struct {
	tab   Tab
	label string
	badge string
	w     int
}

func tabCellWidth(label, badge string) int {
	w := lipgloss.Width(label) + 4 // 1 padding column each side + 2 edge columns.
	if badge != "" {
		w += 1 + lipgloss.Width(badge)
	}
	return w
}

// fitTabCells sizes every tab, first at full label+badge width, then
// dropping badges if the strip does not fit, then — only if it still does
// not — shrinking labels evenly. A badge disappears before its own tab's
// label is ever truncated, matching the priority order redesign/01 requires.
func fitTabCells(t theme.ChromeTheme, tabs []Tab, width int) []tabCell {
	cells := make([]tabCell, len(tabs))
	total := 0
	for i, tb := range tabs {
		cells[i] = tabCell{tab: tb, label: tb.Label, badge: tb.Badge}
		cells[i].w = tabCellWidth(cells[i].label, cells[i].badge)
		total += cells[i].w
	}
	if total <= width {
		return cells
	}

	total = 0
	for i := range cells {
		cells[i].badge = ""
		cells[i].w = tabCellWidth(cells[i].label, "")
		total += cells[i].w
	}
	if total <= width || len(cells) == 0 {
		return cells
	}

	share := max(1, width/len(cells))
	for i := range cells {
		avail := max(0, share-4)
		if lipgloss.Width(cells[i].label) > avail {
			cells[i].label = ansi.Truncate(cells[i].label, avail, t.Ellipsis())
		}
		cells[i].w = tabCellWidth(cells[i].label, "")
	}
	return cells
}

func renderTabCell(t theme.ChromeTheme, tab Tab, label, badge string, w int) (row1, row2 string) {
	labelStyle := t.InkStyle()
	switch {
	case tab.Locked:
		labelStyle = t.DimStyle()
	case tab.Active:
		labelStyle = t.AccentStyle()
	case tab.Focused:
		labelStyle = t.AccentStyle()
	}

	// Focus is a marker in the tab's own padding, never reverse video: the
	// padding cell is there on every tab, so focusing one moves nothing.
	mark := t.Fill(1)
	if tab.Focused {
		mark = t.AccentStyle().Render(t.Glyph("arrow"))
	}

	content := label
	styled := labelStyle.Render(label)
	if badge != "" {
		content += " " + badge
		styled += " " + t.DimStyle().Render(badge)
	}
	pad := max(0, w-4-lipgloss.Width(content))
	inner := styled + t.Fill(pad)

	border := t.FgBg(t.Line, t.Panel)
	if tab.Active {
		border = t.FgBg(t.Accent, t.Panel)
	}

	if tab.Active {
		row1 = border.Render(t.Border.TL) + mark + inner + t.Fill(1) + border.Render(t.Border.TR)
		row2 = t.Fill(w)
	} else {
		row1 = mark + t.Fill(1) + inner + t.Fill(2)
		row2 = border.Render(strings.Repeat(t.Border.H, w))
	}
	return row1, row2
}
