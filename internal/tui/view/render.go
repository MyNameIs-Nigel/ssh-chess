package view

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// RenderTitle draws the splash. It is the first thing a player sees after the
// arcade bridge hands them over, so it stays well inside one screen and never
// scrolls.
func RenderTitle(v TitleView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return frame(a, "GAMBIT", w, h, func(inner, rows int) []string {
		out := []string{""}

		out = append(out, centreText(a, a.Look.HeadingStyle().Render("GAMBIT"), inner))
		out = append(out, centreText(a, a.Look.AccentStyle().Render(strings.Repeat(a.Look.Border.H, 24)), inner))

		version := v.Version
		if version != "" {
			version = "v" + version
		}
		out = append(out, centreText(a, a.Look.DimStyle().Render(version), inner))
		out = append(out, "")
		if v.Tagline != "" {
			out = append(out, centreText(a, a.Look.InkStyle().Render(v.Tagline), inner))
		}
		out = append(out, "")
		if v.Handle != "" {
			out = append(out, centreText(a,
				a.Look.DimStyle().Render("playing as ")+a.Look.AccentStyle().Render(v.Handle), inner))
		}
		out = append(out, "")

		out = append(out, centreRowsH(a, menuRows(a, v.Menu, v.Selected, inner-2), inner)...)

		out = padTo(out, rows-1)
		out = append(out, centreText(a, a.Look.DimStyle().Render(hint(a, "↑↓ move", "enter select", "q quit")), inner))
		return out
	})
}

// RenderLobby draws mode select. The resume card is deliberately the loudest
// thing on it: walking away from an unfinished game with a running clock is
// the one thing a player must not miss.
func RenderLobby(v LobbyView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return frame(a, "LOBBY", w, h, func(inner, rows int) []string {
		out := []string{""}

		handle := v.Handle
		if handle == "" {
			handle = "UNKNOWN"
		}
		out = append(out, a.Look.Fill(1)+a.Look.DimStyle().Render("PLAYING AS")+a.Look.Fill(2)+a.Look.AccentStyle().Render(handle))
		out = append(out, "")

		if v.Resume != nil {
			card := resumeCardRows(a, *v.Resume, min(inner-2, 56))
			for _, row := range card {
				out = append(out, a.Look.Fill(1)+row)
			}
			out = append(out, "")
		}

		for _, row := range menuRows(a, v.Modes, v.Selected, inner-2) {
			out = append(out, a.Look.Fill(1)+row)
		}
		out = append(out, "")

		if len(v.Watchable) > 0 {
			out = append(out, a.Look.Fill(1)+a.Look.DimStyle().Render("WATCHING NOW"))
			for _, row := range v.Watchable {
				line := fmt.Sprintf("%s vs %s", row.White, row.Black)
				meta := strings.Join([]string{
					row.TimeControl,
					fmt.Sprintf("move %d", row.Move),
					fmt.Sprintf("%d watching", row.Spectators),
				}, sep(a))
				out = append(out, a.Look.Fill(1)+spread(a, a.Look.Fill(2)+a.Look.InkStyle().Render(line), a.Look.DimStyle().Render(meta), inner-2))
			}
		}

		out = padTo(out, rows-1)
		out = append(out, a.Look.Fill(1)+a.Look.DimStyle().Render(hint(a, "↑↓ move", "enter select", "q quit")))
		return out
	})
}

// resumeCardRows draws the unfinished-game card as its own bordered box, in
// the warn colour, so it reads as an interruption rather than a menu row.
func resumeCardRows(a theme.Appearance, r ResumeCard, w int) []string {
	turn := "their move"
	if r.YourMove {
		turn = "YOUR MOVE"
	}
	body := strings.Join([]string{
		fmt.Sprintf("vs %s", r.Opponent),
		r.TimeControl,
		fmt.Sprintf("move %d", r.Move),
		FormatClock(r.ClockMs, r.Untimed, a.Plain()),
		turn,
	}, sep(a))
	panel := theme.Panel(a.Look, "RESUME", w, 3, a.Look.Fill(1)+a.Look.WarnStyle().Render(body), a.Look.Warn)
	return strings.Split(panel, "\n")
}

// RenderArchive draws finished games with the selected row's PGN beneath.
func RenderArchive(v ArchiveView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return frame(a, "ARCHIVE", w, h, func(inner, rows int) []string {
		out := []string{""}

		header := fmt.Sprintf("  %-6s %-18s %-6s %-8s %-12s %-9s %s",
			"ID", "OPPONENT", "TC", "RESULT", "TERMINATION", "MOVES", "WHEN")
		out = append(out, a.Look.Fill(1)+a.Look.DimStyle().Render(a.Look.PadRow(header, inner-2)))

		listRows := max(1, (rows-10)/1)
		if listRows > len(v.Rows) {
			listRows = len(v.Rows)
		}
		for i := 0; i < listRows; i++ {
			r := v.Rows[i]
			line := fmt.Sprintf("%-6s %-18s %-6s %-8s %-12s %-9d %s",
				r.ID, r.Opponent, r.TimeControl, r.Result, r.Termination, r.Moves, r.Age)
			marker := a.Look.Fill(2)
			styled := a.Look.InkStyle().Render(line)
			if i == v.Selected {
				marker = a.Look.AccentStyle().Render(a.Look.Glyph("arrow")) + a.Look.Fill(1)
				styled = a.Look.SelectedStyle().Render(line)
			}
			out = append(out, a.Look.Fill(1)+a.Look.PadRow(marker+styled, inner-2))
		}

		if v.Pages > 0 {
			out = append(out, "")
			out = append(out, a.Look.Fill(1)+a.Look.DimStyle().Render(fmt.Sprintf("page %d of %d", v.Page, v.Pages)))
		}

		out = append(out, "")
		pgnRows := rows - len(out) - 2
		if pgnRows > 2 {
			body := padTo(wrapPGN(a, v.PGN, inner-4), pgnRows-2)
			panel := theme.Panel(a.Look, "PGN", inner-2, pgnRows, strings.Join(body, "\n"), a.Look.Dim)
			for _, row := range strings.Split(panel, "\n") {
				out = append(out, a.Look.Fill(1)+row)
			}
		}

		out = padTo(out, rows-1)
		out = append(out, a.Look.Fill(1)+a.Look.DimStyle().Render(hint(a, "↑↓ select", "select the text to copy it", "q back")))
		return out
	})
}

// wrapPGN breaks movetext at width without splitting a token.
func wrapPGN(a theme.Appearance, pgn string, w int) []string {
	if pgn == "" || w <= 0 {
		return nil
	}
	var out []string
	for _, para := range strings.Split(pgn, "\n") {
		if para == "" {
			out = append(out, "")
			continue
		}
		line := ""
		for _, word := range strings.Fields(para) {
			switch {
			case line == "":
				line = word
			case lipgloss.Width(line)+1+lipgloss.Width(word) <= w:
				line += " " + word
			default:
				out = append(out, a.Look.InkStyle().Render(line))
				line = word
			}
		}
		if line != "" {
			out = append(out, a.Look.InkStyle().Render(line))
		}
	}
	return out
}

// hint joins keybar entries, using ASCII arrows in plain mode.
func hint(a theme.Appearance, parts ...string) string {
	joined := strings.Join(parts, sep(a))
	if a.Plain() {
		r := strings.NewReplacer("↑↓", "up/down", "←→", "left/right", "↑", "up", "↓", "down")
		joined = r.Replace(joined)
	}
	return joined
}
