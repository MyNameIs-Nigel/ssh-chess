package component

import (
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// RenderControl draws c as an exact w-by-h bordered rectangle. w and h
// include the border, so the smallest legal call is (w>=4, h>=3): one row
// of title, no description. h==4 fits one description line, h==5 fits two
// plus a meta/status row — the caller picks h from its own layout plan, this
// function only ever fits within whatever it is given.
//
// Content is wrapped and truncated with x/ansi before theme.Panel places it,
// never with lipgloss's Style.Width, which would wrap unpredictably and
// change the row's height instead of just its content.
func RenderControl(t theme.ChromeTheme, c Control, w, h int) string {
	body := strings.Join(controlBody(t, c, w-2, h-2), "\n")
	title := controlTitle(t, c)
	accent := controlAccent(t, c)
	return t.Fold(theme.Panel(t, title, w, h, body, accent))
}

// controlTitle prefixes the redundant, colour-independent state markers this
// package's contract requires (redesign/01: "Focused may not be expressed
// by colour alone") directly into the title row, since that is the one row
// theme.Panel always keeps visible down to a four-column interior.
//
// The four markers are order-independent booleans, so every combination —
// including the two the spec calls out by name, Focused+Chosen and
// Focused+Locked — produces a distinct string even after colour is
// stripped.
func controlTitle(t theme.ChromeTheme, c Control) string {
	marker := ""
	if c.Disabled {
		marker += t.Glyph("cross")
	}
	if c.Locked {
		marker += t.Glyph("lock")
	}
	if c.Focused {
		marker += t.Glyph("arrow")
	}
	title := c.Title
	if marker != "" {
		title = marker + " " + title
	}
	if c.Chosen {
		title += " " + t.Glyph("check")
	}
	return title
}

func controlAccent(t theme.ChromeTheme, c Control) theme.Color {
	switch {
	case c.Disabled:
		return t.Dim
	case c.Variant == Danger:
		return t.Danger
	case c.Variant == Warning:
		return t.Warn
	case c.Focused:
		return t.Accent
	case c.Variant == Primary:
		return t.Accent
	default:
		return t.Dim
	}
}

// controlBody lays out description and meta text within iw-by-rows: up to
// two description lines (one if a meta row must also fit), then the meta
// row last, per redesign/01's "Meta/status sits on the final interior row
// when present."
func controlBody(t theme.ChromeTheme, c Control, iw, rows int) []string {
	if rows <= 0 {
		return nil
	}

	meta := controlMeta(c)
	metaRows := 0
	if meta != "" {
		metaRows = 1
	}
	descBudget := min(2, rows-metaRows)
	if descBudget < 0 {
		descBudget = 0
	}

	textStyle := t.InkStyle()
	if c.Locked || c.Disabled {
		textStyle = t.DimStyle()
	}
	if c.Focused {
		textStyle = textStyle.Reverse(true)
	}

	out := make([]string, 0, rows)
	for _, d := range wrapLines(t, c.Description, iw, descBudget) {
		out = append(out, textStyle.Render(d))
	}
	for len(out) < rows-metaRows {
		out = append(out, "")
	}

	if metaRows == 1 {
		metaStyle := t.DimStyle()
		switch c.Variant {
		case Danger:
			metaStyle = t.DangerStyle()
		case Warning:
			metaStyle = t.WarnStyle()
		}
		if c.Focused {
			metaStyle = metaStyle.Reverse(true)
		}
		out = append(out, metaStyle.Render(ansi.Truncate(meta, iw, t.Ellipsis())))
	}
	return out
}

func controlMeta(c Control) string {
	meta := c.Meta
	if c.Shortcut != "" {
		if meta != "" {
			meta += "  "
		}
		meta += "[" + c.Shortcut + "]"
	}
	return meta
}
