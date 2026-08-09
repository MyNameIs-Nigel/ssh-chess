package view

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// files and ranks name squares. a1 = 0, h1 = 7, a8 = 56, h8 = 63 — the
// standard little-endian rank-file mapping, identical to the one phase2/01's
// engine uses, so no translation layer between engine and renderer ever
// exists.
const files = "abcdefgh"

// SquareIndex builds a square index from a file and rank, both 0-based.
func SquareIndex(file, rank int) int { return rank*8 + file }

// FileOf is the 0-based file of a square.
func FileOf(sq int) int { return sq % 8 }

// RankOf is the 0-based rank of a square.
func RankOf(sq int) int { return sq / 8 }

// SquareName is the algebraic name of a square: 12 is "e2".
func SquareName(sq int) string {
	if sq < 0 || sq > 63 {
		return "??"
	}
	return fmt.Sprintf("%c%d", files[FileOf(sq)], RankOf(sq)+1)
}

// squareIsLight reports whether a square is a light one. a1 is dark.
func squareIsLight(sq int) bool { return (FileOf(sq)+RankOf(sq))%2 == 1 }

// boardBlock draws the fixed BoardWidth x BoardHeight grid: eight rank rows
// and a file legend.
//
// Flipped is presentation only. Rendering iterates display positions and maps
// them to square indices; nothing outside this function ever sees a flipped
// coordinate. A flipped board that leaks into move handling is the classic
// bug in a terminal chess client, and the mapping living in exactly one place
// is what prevents it.
func boardBlock(v BoardView, t theme.Theme) []string {
	rows := make([]string, 0, BoardHeight)

	for dr := 0; dr < 8; dr++ {
		rank := 7 - dr
		if v.Flipped {
			rank = dr
		}
		var b strings.Builder
		b.WriteString(t.DimStyle().Render(fmt.Sprintf("%d", rank+1)))
		b.WriteString(" ")
		for dc := 0; dc < 8; dc++ {
			file := dc
			if v.Flipped {
				file = 7 - dc
			}
			b.WriteString(renderCell(v, t, SquareIndex(file, rank)))
		}
		rows = append(rows, b.String())
	}

	var legend strings.Builder
	legend.WriteString(strings.Repeat(" ", RankGutter))
	for dc := 0; dc < 8; dc++ {
		file := dc
		if v.Flipped {
			file = 7 - dc
		}
		legend.WriteString(t.DimStyle().Render(" " + string(files[file]) + " "))
	}
	rows = append(rows, legend.String())

	return rows
}

// renderCell draws one square: three display columns, always.
//
// phase1/04 layers the six-level highlight precedence (check, selection,
// legal destination, last move, cursor, base) on top of this. Here a square
// shows its base treatment and whatever stands on it, which is what the
// theme's SquareStyle is choosing between.
func renderCell(v BoardView, t theme.Theme, sq int) string {
	p := v.Board[sq].Piece
	light := squareIsLight(sq)

	glyph := t.Pieces.Empty
	fg := t.Dim
	if !p.IsEmpty() {
		white := p.Color() == White
		glyph = t.Piece(int(p.Type()), white)
		fg = t.PieceColor(white)
	}

	switch t.Squares {
	case theme.SquareBracketed:
		// Brackets, not colour, carry light-vs-dark — so the board survives a
		// terminal with no colour at all.
		if light {
			return " " + glyph + " "
		}
		return "[" + glyph + "]"

	case theme.SquareDotted:
		// No backgrounds. Empty dark squares get a dot so the grid stays
		// readable without them.
		if p.IsEmpty() {
			if light {
				return "   "
			}
			return " " + t.DimStyle().Render(t.Pieces.Empty) + " "
		}
		return " " + t.Fg(fg).Render(glyph) + " "

	default:
		bg := t.DarkSquare
		if light {
			bg = t.LightSquare
		}
		return t.FgBg(fg, bg).Render(" " + glyph + " ")
	}
}

// playerCard renders one side's two-row identity block.
func playerCard(t theme.Theme, side Color, c PlayerCard, w int, showTray bool) []string {
	head := presence(t, c.Connected) + " " + t.Fg(t.Accent).Render(side.String())
	clock := clockStyle(t, c.ClockMs, c.Untimed, c.Active)
	if c.Active {
		clock = t.Fg(t.Accent).Render(t.Glyph("arrow")) + " " + clock
	} else {
		clock = "  " + clock
	}

	handle := c.Handle
	if handle == "" {
		handle = "—"
		if t.ASCIIOnly {
			handle = "-"
		}
	}
	tray := ""
	if showTray {
		tray = capturedTray(t, c.Captured)
	}

	return []string{
		spread(t, head, clock, w),
		spread(t, "  "+t.InkStyle().Render(handle), tray, w),
	}
}

// spread puts left at the start of a w-wide row and right at its end.
func spread(t theme.Theme, left, right string, w int) string {
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	if rw == 0 {
		return t.PadRow(left, w)
	}
	if lw+1+rw > w {
		return t.PadRow(left+" "+right, w)
	}
	return left + strings.Repeat(" ", w-lw-rw) + right
}

// moveListRows renders the move list, two plies per numbered row, pinned to
// the latest move. When earlier rows do not fit, the count of hidden ones is
// shown rather than silently dropped.
//
// phase1/04 adds scrollback and its "↓ N MORE" affordance; the pinning rule
// stays.
func moveListRows(t theme.Theme, moves []MovePair, w, rows int) []string {
	if rows <= 0 {
		return nil
	}
	out := make([]string, 0, rows)

	start := 0
	if len(moves) > rows {
		start = len(moves) - rows
	}
	if start > 0 {
		out = append(out, t.DimStyle().Render(fmt.Sprintf("%s %d earlier", t.Glyph("dash"), start)))
		start++
	}
	for _, m := range moves[start:] {
		row := fmt.Sprintf("%3d. %-8s %-8s", m.Number, m.White, m.Black)
		out = append(out, t.PadRow(t.InkStyle().Render(row), w))
		if len(out) == rows {
			break
		}
	}
	return out
}

// sidePanel builds the column beside the board: both player cards, the move
// list between them, and the time control.
//
// The card at the top is whichever side sits at the top of the board, so the
// panel agrees with the board when it is flipped. Player cards, the move list
// and the status line are never dropped, however narrow the terminal gets;
// trays and the spectator count are, and the caller decides that from the
// terminal width rather than this panel's own.
func sidePanel(v BoardView, t theme.Theme, w, rows int, showTray, showSpectators bool) []string {
	topSide, botSide := Black, White
	topCard, botCard := v.Black, v.White
	if v.Flipped {
		topSide, botSide = White, Black
		topCard, botCard = v.White, v.Black
	}

	head := playerCard(t, topSide, topCard, w, showTray)
	foot := playerCard(t, botSide, botCard, w, showTray)

	meta := t.DimStyle().Render(v.TimeControl)
	if v.Spectators > 0 && showSpectators {
		meta = spread(t, meta,
			t.DimStyle().Render(fmt.Sprintf("%d watching", v.Spectators)), w)
	}

	// 2 card rows top, 1 rule, 1 meta, 1 rule, 2 card rows bottom.
	listRows := rows - len(head) - len(foot) - 3
	if listRows < 0 {
		listRows = 0
	}

	out := make([]string, 0, rows)
	out = append(out, head...)
	out = append(out, t.Rule(w, t.Dim))
	out = append(out, padTo(moveListRows(t, v.Moves, w, listRows), listRows)...)
	out = append(out, meta)
	out = append(out, t.Rule(w, t.Dim))
	out = append(out, foot...)
	return padTo(out, rows)
}
