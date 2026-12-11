package component

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// WrapLines greedily word-wraps s into at most maxLines rows of at most
// width display columns each, marking the last row with the theme's
// ellipsis if any words were left over. It never returns a row wider than
// width, so the panel that pads each row afterward never has to truncate
// one itself.
//
// A single word wider than width is hard-cut rather than left to overflow —
// description copy is trusted English prose, not user input, but a renderer
// that assumes well-formed input is a renderer that can be crashed by a
// content typo.
func WrapLines(t theme.Look, s string, width, maxLines int) []string {
	if width <= 0 || maxLines <= 0 {
		return nil
	}
	words := strings.Fields(s)
	if len(words) == 0 {
		return nil
	}

	var lines []string
	cur := ""
	i := 0
	for i < len(words) && len(lines) < maxLines {
		w := words[i]
		candidate := w
		if cur != "" {
			candidate = cur + " " + w
		}
		if lipgloss.Width(candidate) <= width {
			cur = candidate
			i++
			continue
		}
		if cur == "" {
			lines = append(lines, ansi.Truncate(w, width, t.Ellipsis()))
			i++
			continue
		}
		lines = append(lines, cur)
		cur = ""
	}
	if cur != "" && len(lines) < maxLines {
		lines = append(lines, cur)
	}

	if i < len(words) && len(lines) > 0 {
		ell := t.Ellipsis()
		room := width - lipgloss.Width(ell)
		if room < 0 {
			room = 0
		}
		last := lines[len(lines)-1]
		if lipgloss.Width(last) > room {
			last = ansi.Truncate(last, room, "")
		}
		lines[len(lines)-1] = strings.TrimRight(last, " ") + ell
	}
	return lines
}

// fitClauses fits a sentence of comma-separated clauses into w columns by
// dropping clauses from its end ("colours swapped, same bot and clock" becomes
// "colours swapped."), and returns "" when not even the first fits: a cut
// clause says nothing.
func fitClauses(s string, w int) string {
	for lipgloss.Width(s) > w {
		i := strings.LastIndex(s, ", ")
		if i < 0 {
			return ""
		}
		s = s[:i] + "."
	}
	return s
}
