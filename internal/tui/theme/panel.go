package theme

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// Ellipsis is the truncation marker, kept inside the theme so ASCII-only
// output never smuggles a U+2026 through.
func (t ChromeTheme) Ellipsis() string {
	if t.ASCIIOnly {
		return "~"
	}
	return "…"
}

// PadRow fits one row to exactly w display columns: truncated with the
// theme's ellipsis when too long, panel-ground-filled when too short.
//
// Truncation goes through ansi.Truncate rather than lipgloss's own
// Style.Width(), which word-wraps instead of cutting and would spill a long
// row onto extra lines with no border down the side of them. Width-correct
// cutting of styled text is exactly what x/ansi exists for.
func (t ChromeTheme) PadRow(row string, w int) string {
	if w <= 0 {
		return ""
	}
	if lipgloss.Width(row) > w {
		row = ansi.Truncate(row, w, t.Ellipsis())
	}
	if pad := w - lipgloss.Width(row); pad > 0 {
		return row + t.Fill(pad)
	}
	return row
}

// Rule draws a horizontal separator w columns wide.
func (t ChromeTheme) Rule(w int, accent Color) string {
	if w <= 0 {
		return ""
	}
	if accent == "" {
		accent = t.Line
	}
	return t.FgBg(accent, t.Panel).Render(strings.Repeat(t.Border.H, w))
}

// Panel draws a titled box exactly w columns by h rows, with body laid inside
// it. Rows beyond h-2 are dropped and short bodies are padded, so the caller
// always gets a rectangle of the size it asked for — every layout in
// internal/tui/view depends on that being exact.
//
// An empty accent falls back to the theme's own accent colour.
func Panel(t ChromeTheme, title string, w, h int, body string, accent Color) string {
	if w < 4 || h < 3 {
		return body
	}
	if accent == "" {
		accent = t.Accent
	}
	border := t.FgBg(accent, t.Panel)
	b := t.Border

	var out []string
	out = append(out, panelTop(t, title, w, accent))

	lines := strings.Split(body, "\n")
	for i := 0; i < h-2; i++ {
		row := ""
		if i < len(lines) {
			row = lines[i]
		}
		out = append(out, border.Render(b.V)+t.PadRow(row, w-2)+border.Render(b.V))
	}

	out = append(out, border.Render(b.BL+strings.Repeat(b.H, w-2)+b.BR))
	return strings.Join(out, "\n")
}

func panelTop(t ChromeTheme, title string, w int, accent Color) string {
	b := t.Border
	border := t.FgBg(accent, t.Panel)
	if title == "" {
		return border.Render(b.TL + strings.Repeat(b.H, w-2) + b.TR)
	}

	label := b.TitleOpen + title + b.TitleClose
	if lipgloss.Width(label) > w-2 {
		label = ansi.Truncate(label, w-2, t.Ellipsis())
	}
	styled := t.FgBg(accent, t.Panel).Bold(true).Render(label)
	dashes := max(0, w-2-lipgloss.Width(label))
	return border.Render(b.TL) + styled + border.Render(strings.Repeat(b.H, dashes)) + border.Render(b.TR)
}
