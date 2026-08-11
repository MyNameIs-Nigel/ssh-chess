package component

import (
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// RenderBadge draws compact status text — "LOCKED", "3 LIVE", "YOUR MOVE" —
// bracketed so it reads as status rather than a button, since a badge is
// never itself a hitbox. Text carries the meaning; colour only reinforces
// it, so brutalist output is still legible.
//
// It truncates to fit maxWidth and returns "" past that point, since a
// badge that cannot show its own brackets is not worth any partial render —
// callers are expected to drop the badge entirely rather than show a
// fragment.
func RenderBadge(t theme.ChromeTheme, text string, variant Variant, maxWidth int) string {
	if text == "" || maxWidth < 3 {
		return ""
	}
	style := t.DimStyle()
	switch variant {
	case Warning:
		style = t.WarnStyle()
	case Danger:
		style = t.DangerStyle()
	case Primary:
		style = t.AccentStyle()
	}
	label := "[" + text + "]"
	if lipgloss.Width(label) > maxWidth {
		label = ansi.Truncate(label, maxWidth, t.Ellipsis())
	}
	return t.Fold(style.Render(label))
}
