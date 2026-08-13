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

		out = append(out, centreText(a, a.Chrome.HeadingStyle().Render(a.Chrome.Headline("GAMBIT")), inner))
		out = append(out, centreText(a, a.Chrome.AccentStyle().Render(strings.Repeat(a.Chrome.Border.H, 24)), inner))

		version := v.Version
		if version != "" {
			version = "v" + version
		}
		if v.Channel != "" {
			version = strings.TrimSpace(version + " " + v.Channel)
		}
		out = append(out, centreText(a, a.Chrome.DimStyle().Render(version), inner))
		out = append(out, "")
		if v.Tagline != "" {
			out = append(out, centreText(a, a.Chrome.InkStyle().Render(v.Tagline), inner))
		}
		out = append(out, "")
		if v.Handle != "" {
			out = append(out, centreText(a,
				a.Chrome.DimStyle().Render("playing as ")+a.Chrome.AccentStyle().Render(v.Handle), inner))
		}
		out = append(out, "")

		out = append(out, centreRowsH(a, menuRows(a, v.Menu, v.Selected, inner-2), inner)...)

		out = padTo(out, rows-1)
		out = append(out, centreText(a, a.Chrome.DimStyle().Render(hint(a, "↑↓ move", "enter select", "q quit")), inner))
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
		out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render("PLAYING AS")+a.Chrome.Fill(2)+a.Chrome.AccentStyle().Render(handle))
		out = append(out, "")

		if v.Resume != nil {
			card := resumeCardRows(a, *v.Resume, min(inner-2, 56))
			for _, row := range card {
				out = append(out, a.Chrome.Fill(1)+row)
			}
			out = append(out, "")
		}

		for _, row := range menuRows(a, v.Modes, v.Selected, inner-2) {
			out = append(out, a.Chrome.Fill(1)+row)
		}
		out = append(out, "")

		if len(v.Watchable) > 0 {
			out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render("WATCHING NOW"))
			for _, row := range v.Watchable {
				line := fmt.Sprintf("%s vs %s", row.White, row.Black)
				meta := strings.Join([]string{
					row.TimeControl,
					fmt.Sprintf("move %d", row.Move),
					fmt.Sprintf("%d watching", row.Spectators),
				}, sep(a))
				out = append(out, a.Chrome.Fill(1)+spread(a, a.Chrome.Fill(2)+a.Chrome.InkStyle().Render(line), a.Chrome.DimStyle().Render(meta), inner-2))
			}
		}

		out = padTo(out, rows-1)
		out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(hint(a, "↑↓ move", "enter select", "q quit")))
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
		FormatClock(r.ClockMs, r.Untimed, a.ASCIIOnly()),
		turn,
	}, sep(a))
	panel := theme.Panel(a.Chrome, "RESUME", w, 3, a.Chrome.Fill(1)+a.Chrome.WarnStyle().Render(body), a.Chrome.Warn)
	return strings.Split(panel, "\n")
}

// RenderBoard draws the flagship live screen: the board at the largest fit
// permits, player cards, move list and clocks alongside it (or a compact
// strip above/below when the terminal is too narrow for a side panel),
// status and keys along the bottom.
//
// It is a thin ModeLive entry point over RenderGameplay, which is what lets
// production and the gallery's spectator/playback/result fixtures share one
// composition rather than internal/tui growing a second copy of it.
func RenderBoard(v BoardView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return RenderGameplay(GameplayView{Board: v, Mode: ModeLive}, a, w, h, reg...)
}

// RenderGameplay draws the flagship board screen at any GameplayView.Mode.
//
// It derives a fresh BoardFit from a.Size and the terminal on every call —
// never cached, never ticked — and renders exactly the GameplayLayout that
// fit chose: the "compute layout, then render exactly that layout" rule
// 00-ux-vision states for every responsive surface in this codebase.
func RenderGameplay(v GameplayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	fit := ComputeBoardFit(a.Size, w, h)
	return frame(a, "GAMBIT", w, h, func(inner, rows int) []string {
		if fit.Layout.Plan == PlanStacked {
			return renderStackedGameplay(v, a, fit.Layout.Geometry, inner, rows, w, r)
		}
		return renderSideBySideGameplay(v, a, fit.Layout, inner, rows, w, r)
	})
}

// renderSideBySideGameplay is the PlanSideBySide composition: the board on
// the perspective-leading (left) side, both player cards, the move list and
// status/keybar in a panel beside it.
func renderSideBySideGameplay(v GameplayView, a theme.Appearance, layout GameplayLayout, inner, rows, w int, reg *hitbox.Registry) []string {
	bv := v.Board
	g := layout.Geometry
	bw, bh := boardBlockSize(g)

	side := layout.PanelWidth
	if side < 1 {
		side = 1
	}
	// Two rows are reserved at the foot for status and keys, and one row of
	// padding above the board keeps it off the panel's top border.
	colRows := max(bh, rows-3)

	bx, by := boardOriginFor(g, w, colRows)
	if v.Mode.interactive() {
		registerBoardHitboxes(reg, bv, g, bx, by)
	}

	board := centreRows(RenderBoardGrid(bv, a, g), colRows)
	panel := sidePanel(bv, a, side, colRows, w >= TrayMinWidth, w >= SpectatorMinWidth)

	out := []string{""}
	out = append(out, joinColumns(a, board, panel, bw, BoardGap)...)

	out = padTo(out, rows-2)
	out = append(out, a.Chrome.Fill(1)+gameplayStatusLine(bv, a))
	out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(bv.Keybar))
	return out
}

// renderStackedGameplay is the PlanStacked fallback: a compact player strip
// above the board, the board, the other side's strip, then status and
// keybar. The move list is the one thing it omits — 00-ux-vision's
// required-information order trims moves before it ever trims a clock, a
// name, status or the keybar.
func renderStackedGameplay(v GameplayView, a theme.Appearance, g BoardGeometry, inner, rows, w int, reg *hitbox.Registry) []string {
	bv := v.Board
	bw, _ := boardBlockSize(g)
	pad := max(0, (inner-bw)/2)

	topSide, botSide := Black, White
	topCard, botCard := bv.Black, bv.White
	if bv.Flipped {
		topSide, botSide = White, Black
		topCard, botCard = bv.White, bv.Black
	}

	out := playerCard(a, topSide, topCard, inner, false)
	boardRow := len(out)

	for _, row := range RenderBoardGrid(bv, a, g) {
		out = append(out, a.Chrome.Fill(pad)+row)
	}
	if v.Mode.interactive() {
		x0, _ := shellOrigin(w)
		registerBoardHitboxes(reg, bv, g, x0+pad, 1+boardRow)
	}

	out = append(out, playerCard(a, botSide, botCard, inner, false)...)
	out = append(out, a.Chrome.Fill(1)+gameplayStatusLine(bv, a))
	out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(bv.Keybar))
	// frame() itself pads/truncates the builder's return to exactly rows;
	// this is a second, explicit guarantee that the stacked plan's own
	// output already has the right shape rather than relying only on that.
	return padTo(out, rows)
}

// gameplayStatusLine resolves the board's status/offer/check styling —
// shared between both gameplay plans so a draw offer or a check reads
// identically whichever one is chosen.
func gameplayStatusLine(v BoardView, a theme.Appearance) string {
	status := v.Status
	if v.Offer != "" {
		status = v.Offer
	}
	styled := a.Chrome.InkStyle().Render(status)
	if v.Offer != "" {
		styled = a.Chrome.WarnStyle().Bold(true).Render(status)
	} else if v.CheckAt >= 0 {
		styled = a.Chrome.DangerStyle().Render(status)
	}
	return styled
}

// RenderLegacyResult draws the Phase 1/2 game-over screen: what happened, the
// final position, and what to do next. It is superseded by the boxed-action
// ResultView/RenderResult in dashboard.go, which redesign/05 rewired the live
// model onto; this renderer has no production caller left.
func RenderLegacyResult(v LegacyResultView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return frame(a, "GAME OVER", w, h, func(inner, rows int) []string {
		side := inner - BoardWidth - BoardGap
		if side < 1 {
			side = 1
		}
		// The headline spans the full width above both columns. Hanging it in
		// the right-hand column instead leaves it floating beside blank board
		// rows, which reads as a rendering fault rather than a layout.
		out := []string{""}
		out = append(out, centreText(a, a.Chrome.HeadingStyle().Render(a.Chrome.Headline(v.Headline)), inner))
		out = append(out, centreText(a, a.Chrome.DimStyle().Render(v.Detail), inner))
		out = append(out, "")

		colRows := rows - len(out) - 1
		if colRows < BoardHeight {
			colRows = BoardHeight
		}

		right := []string{
			a.Chrome.DimStyle().Render("RECORD"),
			a.Chrome.InkStyle().Render(formatRecord(a, v.Record)),
			"",
		}
		right = append(right, menuRows(a, v.Actions, v.Selected, side)...)

		board := padTo(boardBlock(v.Board, a), colRows)
		out = append(out, joinColumns(a, board, padTo(right, colRows), BoardWidth, BoardGap)...)

		out = padTo(out, rows-1)
		out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(hint(a, "↑↓ move", "enter select")))
		return out
	})
}

// RenderArchive draws finished games with the selected row's PGN beneath.
func RenderArchive(v ArchiveView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return frame(a, "ARCHIVE", w, h, func(inner, rows int) []string {
		out := []string{""}

		header := fmt.Sprintf("  %-6s %-18s %-6s %-8s %-12s %-9s %s",
			"ID", "OPPONENT", "TC", "RESULT", "TERMINATION", "MOVES", "WHEN")
		out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(a.Chrome.PadRow(header, inner-2)))

		listRows := max(1, (rows-10)/1)
		if listRows > len(v.Rows) {
			listRows = len(v.Rows)
		}
		for i := 0; i < listRows; i++ {
			r := v.Rows[i]
			line := fmt.Sprintf("%-6s %-18s %-6s %-8s %-12s %-9d %s",
				r.ID, r.Opponent, r.TimeControl, r.Result, r.Termination, r.Moves, r.Age)
			marker := a.Chrome.Fill(2)
			styled := a.Chrome.InkStyle().Render(line)
			if i == v.Selected {
				marker = a.Chrome.AccentStyle().Render(a.Chrome.Glyph("arrow")) + a.Chrome.Fill(1)
				styled = a.Chrome.SelectedStyle().Render(line)
			}
			out = append(out, a.Chrome.Fill(1)+a.Chrome.PadRow(marker+styled, inner-2))
		}

		if v.Pages > 0 {
			out = append(out, "")
			out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(fmt.Sprintf("page %d of %d", v.Page, v.Pages)))
		}

		out = append(out, "")
		pgnRows := rows - len(out) - 2
		if pgnRows > 2 {
			body := padTo(wrapPGN(a, v.PGN, inner-4), pgnRows-2)
			panel := theme.Panel(a.Chrome, "PGN", inner-2, pgnRows, strings.Join(body, "\n"), a.Chrome.Dim)
			for _, row := range strings.Split(panel, "\n") {
				out = append(out, a.Chrome.Fill(1)+row)
			}
		}

		out = padTo(out, rows-1)
		out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(hint(a, "↑↓ select", "select the text to copy it", "q back")))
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
				out = append(out, a.Chrome.InkStyle().Render(line))
				line = word
			}
		}
		if line != "" {
			out = append(out, a.Chrome.InkStyle().Render(line))
		}
	}
	return out
}

// RenderLegacyProfile draws the Phase 1/2 profile screen: handle, record and
// lifetime stats, with no Appearance section. It is superseded by the
// Appearance-aware ProfileView/RenderProfile in dashboard.go; internal/tui
// still calls this one.
func RenderLegacyProfile(v LegacyProfileView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return frame(a, "PROFILE", w, h, func(inner, rows int) []string {
		out := []string{""}

		handle := v.Handle
		if handle == "" {
			handle = "UNKNOWN"
		}
		out = append(out, a.Chrome.Fill(1)+a.Chrome.HeadingStyle().Render(a.Chrome.Headline(handle)))
		if v.Since != "" {
			out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render("playing since "+v.Since))
		}
		out = append(out, "")
		out = append(out, a.Chrome.Fill(1)+a.Chrome.InkStyle().Render(formatRecord(a, v.Record)))
		out = append(out, "")

		for _, s := range v.Stats {
			out = append(out, a.Chrome.Fill(1)+spread(a,
				a.Chrome.Fill(2)+a.Chrome.DimStyle().Render(s.Label),
				a.Chrome.InkStyle().Render(s.Value), inner-2))
		}

		out = padTo(out, rows-1)
		out = append(out, a.Chrome.Fill(1)+a.Chrome.DimStyle().Render(hint(a, "q back")))
		return out
	})
}

// hint joins keybar entries, using ASCII arrows for ASCII-only themes.
func hint(a theme.Appearance, parts ...string) string {
	joined := strings.Join(parts, sep(a))
	if a.ASCIIOnly() {
		r := strings.NewReplacer("↑↓", "up/down", "←→", "left/right", "↑", "up", "↓", "down")
		joined = r.Replace(joined)
	}
	return joined
}
