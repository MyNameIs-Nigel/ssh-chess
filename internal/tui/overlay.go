package tui

import (
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// overlay is a modal panel over whichever screen is showing.
type overlay int

// The overlays.
const (
	ovNone overlay = iota
	ovHelp
	ovResignConfirm
	ovDrawOffer
	ovPromotion
	ovLocked
	ovError
)

// overlayText renders the panel for the current overlay, or "" for none.
func (g *Game) overlayText() string {
	t := g.appearance.Chrome
	switch g.overlay {
	case ovHelp:
		return theme.Panel(t, "HELP", 62, 12, g.helpBody(), t.Accent)
	case ovResignConfirm:
		body := t.InkStyle().Render("Resign this game?") + "\n\n" +
			t.DimStyle().Render("Y  resign   ·   N or ESC  keep playing")
		return theme.Panel(t, "RESIGN", 46, 4, body, t.Danger)
	case ovDrawOffer:
		body := t.WarnStyle().Bold(true).Render("Your opponent offers a draw.") + "\n\n" +
			t.DimStyle().Render("Y  accept   ·   N or ESC  decline")
		return theme.Panel(t, "DRAW OFFERED", 46, 4, body, t.Warn)
	case ovPromotion:
		body := t.InkStyle().Render("Promote to:") + "\n\n" +
			t.DimStyle().Render("Q  queen   R  rook   B  bishop   N  knight") + "\n" +
			t.DimStyle().Render("ESC  cancel")
		return theme.Panel(t, "PROMOTION", 50, 5, body, t.Accent)
	case ovLocked:
		body := t.InkStyle().Render("MULTIPLAYER arrives in beta.") + "\n\n" +
			t.DimStyle().Render("Queue for another player on this arcade, or hand\n"+
				"a friend a challenge code. Bots are ready now.") + "\n\n" +
			t.DimStyle().Render("Press any key.")
		return theme.Panel(t, "LOCKED", 56, 7, body, t.Warn)
	case ovError:
		body := t.DangerStyle().Render(g.errText) + "\n\n" + t.DimStyle().Render("Press any key.")
		return theme.Panel(t, "PROBLEM", 60, 5, body, t.Danger)
	}
	return ""
}

func (g *Game) helpBody() string {
	t := g.appearance.Chrome
	rows := []string{
		"ARROWS / HJKL   move the cursor",
		"ENTER / SPACE   pick up, then put down",
		"TYPE            e4, Nf3, exd5, O-O, e2e4",
		"/               start typing — needed for d4 and f3,",
		"                whose letters are commands out here",
		"ESC             cancel, or leave the board",
		"F               flip the board",
		"D               offer a draw",
		"R               resign",
		"?               this panel",
		"Q               quit",
	}
	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteByte('\n')
		}
		b.WriteString(t.DimStyle().Render(row))
	}
	return b.String()
}

// compositeView faints the base screen and splices the overlay panel over the
// middle of it, keeping the base visible on either side rather than blanking
// whole rows. Ported from ../ssh-moonminer/internal/tui/overlay.go.
func (g *Game) compositeView(base string) string {
	if g.overlay == ovNone {
		return base
	}
	panel := g.overlayText()
	if panel == "" {
		return base
	}

	w, h := g.termSize()
	faint := lipgloss.NewStyle().Faint(true)
	baseLines := strings.Split(base, "\n")
	for len(baseLines) < h {
		baseLines = append(baseLines, "")
	}
	for i := range baseLines {
		if i >= h {
			break
		}
		line := baseLines[i]
		if lipgloss.Width(line) < w {
			line += strings.Repeat(" ", w-lipgloss.Width(line))
		}
		baseLines[i] = faint.Render(line)
	}

	panelLines := strings.Split(panel, "\n")
	pw, ph := overlayBounds(panelLines)
	y0 := max((h-ph)/2, 0)
	x0 := max((w-pw)/2, 0)
	for i, line := range panelLines {
		row := y0 + i
		if row < 0 || row >= len(baseLines) || row >= h {
			continue
		}
		baseLines[row] = overlayLine(baseLines[row], x0, line, w)
	}
	if len(baseLines) > h {
		baseLines = baseLines[:h]
	}
	return strings.Join(baseLines, "\n")
}

func overlayBounds(lines []string) (w, h int) {
	h = len(lines)
	for _, l := range lines {
		if lw := lipgloss.Width(l); lw > w {
			w = lw
		}
	}
	return w, h
}

func overlayLine(base string, x int, insert string, termW int) string {
	if x < 0 {
		x = 0
	}
	right := min(x+lipgloss.Width(insert), termW)

	// Keep the faint base on either side of the panel rather than blanking the
	// row: the point of an overlay is that the game is still there behind it.
	left := ansi.Cut(base, 0, x)
	if lipgloss.Width(left) < x {
		left += strings.Repeat(" ", x-lipgloss.Width(left))
	}
	trail := ansi.Cut(base, right, termW)
	if want := termW - right; lipgloss.Width(trail) < want {
		trail += strings.Repeat(" ", want-lipgloss.Width(trail))
	}
	return left + insert + trail
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
