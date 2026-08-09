package view

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Screen names one renderable screen. The string values are the gallery's
// -screen flag and the golden-file basenames, so they are stable.
type Screen string

// The six screens.
const (
	ScreenTitle   Screen = "title"
	ScreenLobby   Screen = "lobby"
	ScreenBoard   Screen = "board"
	ScreenResult  Screen = "result"
	ScreenArchive Screen = "archive"
	ScreenProfile Screen = "profile"
)

// Screens lists every screen in display order.
func Screens() []Screen {
	return []Screen{ScreenTitle, ScreenLobby, ScreenBoard, ScreenResult, ScreenArchive, ScreenProfile}
}

// Description is the one-line summary `chess-gallery -list` prints.
func (s Screen) Description() string {
	switch s {
	case ScreenTitle:
		return "Splash, version, and the top-level menu"
	case ScreenLobby:
		return "Mode select, resume card, and watchable games"
	case ScreenBoard:
		return "The flagship: board, clocks, move list, status"
	case ScreenResult:
		return "Game over — headline, final position, what next"
	case ScreenArchive:
		return "Finished games, with PGN for the selected row"
	case ScreenProfile:
		return "Your handle, record, and lifetime stats"
	}
	return ""
}

// Render dispatches to the renderer for one screen. It is the gallery's entry
// point; the live TUI calls the typed functions directly.
//
// A mismatched view struct is an error rather than a panic: the gallery is a
// developer tool and a clear message beats a stack trace.
func Render(screen Screen, v any, t theme.Theme, w, h int, reg ...*hitbox.Registry) (string, error) {
	switch screen {
	case ScreenTitle:
		tv, ok := v.(TitleView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a TitleView, got %T", screen, v)
		}
		return RenderTitle(tv, t, w, h, reg...), nil
	case ScreenLobby:
		lv, ok := v.(LobbyView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a LobbyView, got %T", screen, v)
		}
		return RenderLobby(lv, t, w, h, reg...), nil
	case ScreenBoard:
		bv, ok := v.(BoardView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a BoardView, got %T", screen, v)
		}
		return RenderBoard(bv, t, w, h, reg...), nil
	case ScreenResult:
		rv, ok := v.(ResultView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a ResultView, got %T", screen, v)
		}
		return RenderResult(rv, t, w, h, reg...), nil
	case ScreenArchive:
		av, ok := v.(ArchiveView)
		if !ok {
			return "", fmt.Errorf("screen %q needs an ArchiveView, got %T", screen, v)
		}
		return RenderArchive(av, t, w, h, reg...), nil
	case ScreenProfile:
		pv, ok := v.(ProfileView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a ProfileView, got %T", screen, v)
		}
		return RenderProfile(pv, t, w, h, reg...), nil
	}
	return "", fmt.Errorf("unknown screen %q", screen)
}

// RenderTitle draws the splash. It is the first thing a player sees after the
// arcade bridge hands them over, so it stays well inside one screen and never
// scrolls.
func RenderTitle(v TitleView, t theme.Theme, w, h int, reg ...*hitbox.Registry) string {
	return frame(t, "GAMBIT", w, h, func(inner, rows int) []string {
		out := []string{""}

		out = append(out, centreText(t, t.HeadingStyle().Render(t.Headline("GAMBIT")), inner))
		out = append(out, centreText(t, t.AccentStyle().Render(strings.Repeat(t.Border.H, 24)), inner))

		version := v.Version
		if version != "" {
			version = "v" + version
		}
		if v.Channel != "" {
			version = strings.TrimSpace(version + " " + v.Channel)
		}
		out = append(out, centreText(t, t.DimStyle().Render(version), inner))
		out = append(out, "")
		if v.Tagline != "" {
			out = append(out, centreText(t, t.InkStyle().Render(v.Tagline), inner))
		}
		out = append(out, "")
		if v.Handle != "" {
			out = append(out, centreText(t,
				t.DimStyle().Render("playing as ")+t.AccentStyle().Render(v.Handle), inner))
		}
		out = append(out, "")

		out = append(out, centreRowsH(t, menuRows(t, v.Menu, v.Selected, inner-2), inner)...)

		out = padTo(out, rows-1)
		out = append(out, centreText(t, t.DimStyle().Render(hint(t, "↑↓ move", "enter select", "q quit")), inner))
		return out
	})
}

// RenderLobby draws mode select. The resume card is deliberately the loudest
// thing on it: walking away from an unfinished game with a running clock is
// the one thing a player must not miss.
func RenderLobby(v LobbyView, t theme.Theme, w, h int, reg ...*hitbox.Registry) string {
	return frame(t, "LOBBY", w, h, func(inner, rows int) []string {
		out := []string{""}

		handle := v.Handle
		if handle == "" {
			handle = "UNKNOWN"
		}
		out = append(out, t.Fill(1)+t.DimStyle().Render("PLAYING AS")+t.Fill(2)+t.AccentStyle().Render(handle))
		out = append(out, "")

		if v.Resume != nil {
			card := resumeCardRows(t, *v.Resume, min(inner-2, 56))
			for _, row := range card {
				out = append(out, t.Fill(1)+row)
			}
			out = append(out, "")
		}

		for _, row := range menuRows(t, v.Modes, v.Selected, inner-2) {
			out = append(out, t.Fill(1)+row)
		}
		out = append(out, "")

		if len(v.Watchable) > 0 {
			out = append(out, t.Fill(1)+t.DimStyle().Render("WATCHING NOW"))
			for _, row := range v.Watchable {
				line := fmt.Sprintf("%s vs %s", row.White, row.Black)
				meta := strings.Join([]string{
					row.TimeControl,
					fmt.Sprintf("move %d", row.Move),
					fmt.Sprintf("%d watching", row.Spectators),
				}, sep(t))
				out = append(out, t.Fill(1)+spread(t, t.Fill(2)+t.InkStyle().Render(line), t.DimStyle().Render(meta), inner-2))
			}
		}

		out = padTo(out, rows-1)
		out = append(out, t.Fill(1)+t.DimStyle().Render(hint(t, "↑↓ move", "enter select", "q quit")))
		return out
	})
}

// resumeCardRows draws the unfinished-game card as its own bordered box, in
// the warn colour, so it reads as an interruption rather than a menu row.
func resumeCardRows(t theme.Theme, r ResumeCard, w int) []string {
	turn := "their move"
	if r.YourMove {
		turn = "YOUR MOVE"
	}
	body := strings.Join([]string{
		fmt.Sprintf("vs %s", r.Opponent),
		r.TimeControl,
		fmt.Sprintf("move %d", r.Move),
		FormatClock(r.ClockMs, r.Untimed, t.ASCIIOnly),
		turn,
	}, sep(t))
	panel := theme.Panel(t, "RESUME", w, 3, t.Fill(1)+t.WarnStyle().Render(body), t.Warn)
	return strings.Split(panel, "\n")
}

// RenderBoard draws the flagship screen: the board on the left, player cards,
// move list and clocks on the right, status and keys along the bottom.
func RenderBoard(v BoardView, t theme.Theme, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return frame(t, "GAMBIT", w, h, func(inner, rows int) []string {
		side := inner - BoardWidth - BoardGap
		if side < 1 {
			side = 1
		}
		// Two rows are reserved at the foot for status and keys, and one row
		// of padding above the board keeps it off the panel's top border.
		colRows := rows - 3
		if colRows < BoardHeight {
			colRows = BoardHeight
		}

		bx, by := boardOrigin(w, colRows)
		registerSquares(r, v, bx, by)

		board := centreRows(boardBlock(v, t), colRows)
		panel := sidePanel(v, t, side, colRows, w >= TrayMinWidth, w >= SpectatorMinWidth)

		out := []string{""}
		out = append(out, joinColumns(t, board, panel, BoardWidth, BoardGap)...)

		status := v.Status
		if v.Offer != "" {
			status = v.Offer
		}
		styled := t.InkStyle().Render(status)
		if v.Offer != "" {
			styled = t.WarnStyle().Bold(true).Render(status)
		} else if v.CheckAt >= 0 {
			styled = t.DangerStyle().Render(status)
		}
		out = padTo(out, rows-2)
		out = append(out, t.Fill(1)+styled)
		out = append(out, t.Fill(1)+t.DimStyle().Render(v.Keybar))
		return out
	})
}

// RenderResult draws the game-over screen: what happened, the final position,
// and what to do next.
func RenderResult(v ResultView, t theme.Theme, w, h int, reg ...*hitbox.Registry) string {
	return frame(t, "GAME OVER", w, h, func(inner, rows int) []string {
		side := inner - BoardWidth - BoardGap
		if side < 1 {
			side = 1
		}
		// The headline spans the full width above both columns. Hanging it in
		// the right-hand column instead leaves it floating beside blank board
		// rows, which reads as a rendering fault rather than a layout.
		out := []string{""}
		out = append(out, centreText(t, t.HeadingStyle().Render(t.Headline(v.Headline)), inner))
		out = append(out, centreText(t, t.DimStyle().Render(v.Detail), inner))
		out = append(out, "")

		colRows := rows - len(out) - 1
		if colRows < BoardHeight {
			colRows = BoardHeight
		}

		right := []string{
			t.DimStyle().Render("RECORD"),
			t.InkStyle().Render(formatRecord(t, v.Record)),
			"",
		}
		right = append(right, menuRows(t, v.Actions, v.Selected, side)...)

		board := padTo(boardBlock(v.Board, t), colRows)
		out = append(out, joinColumns(t, board, padTo(right, colRows), BoardWidth, BoardGap)...)

		out = padTo(out, rows-1)
		out = append(out, t.Fill(1)+t.DimStyle().Render(hint(t, "↑↓ move", "enter select")))
		return out
	})
}

// RenderArchive draws finished games with the selected row's PGN beneath.
func RenderArchive(v ArchiveView, t theme.Theme, w, h int, reg ...*hitbox.Registry) string {
	return frame(t, "ARCHIVE", w, h, func(inner, rows int) []string {
		out := []string{""}

		header := fmt.Sprintf("  %-6s %-18s %-6s %-8s %-12s %-9s %s",
			"ID", "OPPONENT", "TC", "RESULT", "TERMINATION", "MOVES", "WHEN")
		out = append(out, t.Fill(1)+t.DimStyle().Render(t.PadRow(header, inner-2)))

		listRows := max(1, (rows-10)/1)
		if listRows > len(v.Rows) {
			listRows = len(v.Rows)
		}
		for i := 0; i < listRows; i++ {
			r := v.Rows[i]
			line := fmt.Sprintf("%-6s %-18s %-6s %-8s %-12s %-9d %s",
				r.ID, r.Opponent, r.TimeControl, r.Result, r.Termination, r.Moves, r.Age)
			marker := t.Fill(2)
			styled := t.InkStyle().Render(line)
			if i == v.Selected {
				marker = t.AccentStyle().Render(t.Glyph("arrow")) + t.Fill(1)
				styled = t.SelectedStyle().Render(line)
			}
			out = append(out, t.Fill(1)+t.PadRow(marker+styled, inner-2))
		}

		if v.Pages > 0 {
			out = append(out, "")
			out = append(out, t.Fill(1)+t.DimStyle().Render(fmt.Sprintf("page %d of %d", v.Page, v.Pages)))
		}

		out = append(out, "")
		pgnRows := rows - len(out) - 2
		if pgnRows > 2 {
			body := padTo(wrapPGN(t, v.PGN, inner-4), pgnRows-2)
			panel := theme.Panel(t, "PGN", inner-2, pgnRows, strings.Join(body, "\n"), t.Dim)
			for _, row := range strings.Split(panel, "\n") {
				out = append(out, t.Fill(1)+row)
			}
		}

		out = padTo(out, rows-1)
		out = append(out, t.Fill(1)+t.DimStyle().Render(hint(t, "↑↓ select", "select the text to copy it", "q back")))
		return out
	})
}

// wrapPGN breaks movetext at width without splitting a token.
func wrapPGN(t theme.Theme, pgn string, w int) []string {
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
				out = append(out, t.InkStyle().Render(line))
				line = word
			}
		}
		if line != "" {
			out = append(out, t.InkStyle().Render(line))
		}
	}
	return out
}

// RenderProfile draws the player's handle, record and lifetime stats.
func RenderProfile(v ProfileView, t theme.Theme, w, h int, reg ...*hitbox.Registry) string {
	return frame(t, "PROFILE", w, h, func(inner, rows int) []string {
		out := []string{""}

		handle := v.Handle
		if handle == "" {
			handle = "UNKNOWN"
		}
		out = append(out, t.Fill(1)+t.HeadingStyle().Render(t.Headline(handle)))
		if v.Since != "" {
			out = append(out, t.Fill(1)+t.DimStyle().Render("playing since "+v.Since))
		}
		out = append(out, "")
		out = append(out, t.Fill(1)+t.InkStyle().Render(formatRecord(t, v.Record)))
		out = append(out, "")

		for _, s := range v.Stats {
			out = append(out, t.Fill(1)+spread(t,
				t.Fill(2)+t.DimStyle().Render(s.Label),
				t.InkStyle().Render(s.Value), inner-2))
		}

		out = padTo(out, rows-1)
		out = append(out, t.Fill(1)+t.DimStyle().Render(hint(t, "q back")))
		return out
	})
}

// hint joins keybar entries, using ASCII arrows for ASCII-only themes.
func hint(t theme.Theme, parts ...string) string {
	joined := strings.Join(parts, sep(t))
	if t.ASCIIOnly {
		r := strings.NewReplacer("↑↓", "up/down", "←→", "left/right", "↑", "up", "↓", "down")
		joined = r.Replace(joined)
	}
	return joined
}
