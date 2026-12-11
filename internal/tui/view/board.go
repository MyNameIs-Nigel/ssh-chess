package view

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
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

// ParseSquare reads an algebraic square name. The bool is false for anything
// that is not one, including the right letters in the wrong order.
func ParseSquare(s string) (int, bool) {
	if len(s) != 2 {
		return 0, false
	}
	file := int(s[0] - 'a')
	rank := int(s[1] - '1')
	if file < 0 || file > 7 || rank < 0 || rank > 7 {
		return 0, false
	}
	return SquareIndex(file, rank), true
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
func boardBlock(v BoardView, a theme.Appearance) []string {
	rows := make([]string, 0, BoardHeight)

	for dr := 0; dr < 8; dr++ {
		rank := 7 - dr
		if v.Flipped {
			rank = dr
		}
		var b strings.Builder
		b.WriteString(a.Chrome.DimStyle().Render(fmt.Sprintf("%d", rank+1)))
		b.WriteString(a.Chrome.Fill(1))
		for dc := 0; dc < 8; dc++ {
			file := dc
			if v.Flipped {
				file = 7 - dc
			}
			b.WriteString(renderCell(v, a, SquareIndex(file, rank)))
		}
		rows = append(rows, b.String())
	}

	var legend strings.Builder
	legend.WriteString(a.Chrome.Fill(RankGutter))
	for dc := 0; dc < 8; dc++ {
		file := dc
		if v.Flipped {
			file = 7 - dc
		}
		legend.WriteString(a.Chrome.DimStyle().Render(" " + string(files[file]) + " "))
	}
	rows = append(rows, legend.String())

	return rows
}

// squareState is a square's highlight treatment. Higher wins: a square gets
// exactly one of these, whatever else is also true of it.
type squareState uint8

const (
	stateBase       squareState = iota // the square's own colour
	stateCursorOnly                    // the cursor, with nothing underneath it
	stateLastMove                      // either end of the previous move
	stateLegal                         // a destination for the selected piece
	stateSelected                      // the piece currently picked up
	stateCheck                         // the king in check. Nothing may hide it
)

// stateOf resolves the highlight precedence for one square, and separately
// reports whether the cursor is on it.
//
// The cursor is returned separately because it is drawn *over* whatever else
// applies rather than replacing it — you must never lose sight of the
// highlight you were aiming at. stateCursorOnly is the case where there is
// nothing underneath, which is the only time the cursor needs a treatment of
// its own.
func stateOf(v BoardView, sq int) (st squareState, cursor bool) {
	cursor = sq == v.Cursor
	switch {
	case sq == v.CheckAt:
		return stateCheck, cursor
	case sq == v.Selected:
		return stateSelected, cursor
	case containsSquare(v.LegalTo, sq):
		return stateLegal, cursor
	case sq == v.LastFrom || sq == v.LastTo:
		return stateLastMove, cursor
	case cursor:
		return stateCursorOnly, cursor
	}
	return stateBase, cursor
}

func containsSquare(list []int, sq int) bool {
	for _, s := range list {
		if s == sq {
			return true
		}
	}
	return false
}

// markers are the two frame characters for a state, used by the themes that
// cannot rely on colour. Each pair is distinct, so all six states survive
// ansi.Strip — that is the accessibility contract for the brutalist theme,
// and it is the reason the base dark square is ":" rather than "[", which
// would collide with the cursor.
func markers(st squareState, light bool) (string, string) {
	switch st {
	case stateCheck:
		return "*", "*"
	case stateSelected:
		return "(", ")"
	case stateLegal:
		return "+", "+"
	case stateLastMove:
		return "-", "-"
	case stateCursorOnly:
		return "[", "]"
	}
	if light {
		return " ", " "
	}
	return ":", ":"
}

// stateColor is the background a tinted board paints for a state. occupied
// is whether a piece stands on the square.
//
// A board with TintStates mixes each square toward the state's colour, so the
// light/dark checker survives under every highlight and the piece glyph keeps
// the contrast it had on the plain square: selected 55%, last move 38%, check
// 75%. A legal destination is left alone when empty (it carries a dot) and
// washed 30% toward LegalMove when a piece stands on it, so a capture is still
// marked. Other boards paint the state's flat colour.
func stateColor(a theme.Appearance, st squareState, light, occupied bool) theme.Color {
	base := a.Board.DarkSquare
	if light {
		base = a.Board.LightSquare
	}
	if a.Board.TintStates {
		switch st {
		case stateCheck:
			return theme.Mix(base, a.Board.CheckSquare, 0.75)
		case stateSelected:
			return theme.Mix(base, a.Board.Selected, 0.55)
		case stateLastMove:
			return theme.Mix(base, a.Board.LastMove, 0.38)
		case stateLegal:
			if occupied {
				return theme.Mix(base, a.Board.LegalMove, 0.30)
			}
		}
		return base
	}
	switch st {
	case stateCheck:
		return a.Board.CheckSquare
	case stateSelected:
		return a.Board.Selected
	case stateLegal:
		return a.Board.LegalMove
	case stateLastMove:
		return a.Board.LastMove
	}
	return base
}

// legalDotInk is the colour of the dot on an empty legal destination: the
// board's LegalMove colour on a flat board, and on a tinted one the square
// itself darkened, which reads on light and dark squares alike.
func legalDotInk(a theme.Appearance, bg theme.Color) theme.Color {
	if a.Board.TintStates {
		return theme.Mix(bg, "#000000", 0.45)
	}
	return a.Board.LegalMove
}

// cursorInk is the colour of the cursor's brackets: whichever piece colour
// reads better on the square, so they show on every tint.
func cursorInk(a theme.Appearance, bg theme.Color) theme.Color {
	return theme.Contrasting(bg, a.Board.LightPiece, a.Board.DarkPiece)
}

// renderCell draws one square: three display columns, always.
//
// The six-level precedence is check > selected > legal destination > last move
// > cursor > base square, resolved by stateOf. How that precedence is
// *expressed* is the resolved SquareStyle: a background colour for tinted
// boards, frame characters for the others. The cursor is a reverse-video
// overlay regardless, which is the one emphasis available with colour
// switched off, so it never costs you the highlight underneath.
func renderCell(v BoardView, a theme.Appearance, sq int) string {
	p := v.Board[sq].Piece
	light := squareIsLight(sq)
	st, cursor := stateOf(v, sq)

	glyph := a.Board.Pieces.Empty
	fg := a.Chrome.Dim
	empty := p.IsEmpty()
	if !empty {
		white := p.Color() == White
		glyph = a.Piece(int(p.Type()), white)
		fg = a.PieceColor(white)
	} else if st == stateLegal {
		// An empty legal destination shows a dot, so where you may go reads at
		// a glance rather than only as a tint.
		glyph = a.Chrome.Glyph("dot")
		fg = legalDotInk(a, stateColor(a, st, light, false))
	}

	// The reverse attribute is threaded into each style rather than wrapped
	// around the finished cell: lipgloss ends every styled run with a full SGR
	// reset, so an outer reverse would be cancelled by the first inner one.
	switch a.SquareStyle() {
	case theme.SquareBracketed:
		// Frame characters, not colour, carry every state — so the board
		// survives a terminal with no colour at all.
		l, r := markers(st, light)
		return lipgloss.NewStyle().Reverse(cursor).Render(l + glyph + r)

	case theme.SquareDotted:
		// No backgrounds. Frame characters mark the states; empty dark squares
		// keep a dot so the grid stays readable without them.
		if empty && st == stateBase && light {
			glyph = " "
		}
		body := a.BoardFg(fg).Reverse(cursor).Render(glyph)
		if st == stateBase {
			pad := lipgloss.NewStyle().Reverse(cursor).Render(" ")
			return pad + body + pad
		}
		l, r := markers(st, light)
		frame := a.BoardFg(stateAccent(a, st)).Reverse(cursor)
		return frame.Render(l) + body + frame.Render(r)

	default:
		bg := stateColor(a, st, light, !empty)
		if cursor {
			// The cursor is a pair of brackets, never reverse video: inverting
			// swaps the piece and square colours and hides the piece.
			ink := cursorInk(a, bg)
			return a.BoardFgBg(ink, bg).Bold(true).Render("[") + a.BoardFgBg(fg, bg).Render(glyph) +
				a.BoardFgBg(ink, bg).Bold(true).Render("]")
		}
		return a.BoardFgBg(fg, bg).Render(" " + glyph + " ")
	}
}

// stateAccent is the ink a background-free board uses for a state's frame.
func stateAccent(a theme.Appearance, st squareState) theme.Color {
	switch st {
	case stateCheck:
		return a.Board.CheckSquare
	case stateSelected:
		return a.Board.Selected
	case stateLegal:
		return a.Board.LegalMove
	case stateLastMove:
		return a.Board.LastMove
	}
	return a.Chrome.Dim
}

// registerSquares records a click region for every square of the board.
//
// x0,y0 is the top-left cell of the grid in terminal coordinates. Regions are
// registered in display order, so the mapping from a click to a square index
// goes through exactly the same flip logic that drew it — which is what stops
// a flipped board from resolving clicks to the wrong squares.
func registerSquares(reg *hitbox.Registry, v BoardView, x0, y0 int) {
	if reg == nil {
		return
	}
	for dr := 0; dr < 8; dr++ {
		rank := 7 - dr
		if v.Flipped {
			rank = dr
		}
		for dc := 0; dc < 8; dc++ {
			file := dc
			if v.Flipped {
				file = 7 - dc
			}
			sq := SquareIndex(file, rank)
			reg.Add(hitbox.Box{
				X:  x0 + RankGutter + dc*CellWidth,
				Y:  y0 + dr,
				W:  CellWidth,
				H:  1,
				ID: "square:" + SquareName(sq),
				// Data is the square index, so a click resolves without the
				// caller having to parse the ID back.
				Data: sq,
			})
		}
	}
}

// optionalRegistry unwraps the trailing variadic registry the Render*
// functions accept, and clears it.
//
// Clearing here rather than trusting the caller is what makes a stale hitbox
// impossible: a region that was not drawn this frame cannot be clicked this
// frame, whatever the caller forgot to do.
func optionalRegistry(reg []*hitbox.Registry) *hitbox.Registry {
	if len(reg) == 0 || reg[0] == nil {
		return nil
	}
	reg[0].Clear()
	return reg[0]
}

// boardOrigin is where the board grid's top-left cell lands on screen, given
// the terminal width and the number of rows the board column was given.
//
// It retraces the frame's own arithmetic: the centring pad, the panel's left
// border, the panel's top border, the one blank row above the columns, and
// centreRows' vertical offset. Keeping it beside boardBlock means the two
// cannot drift apart without a test noticing.
func boardOrigin(w, colRows int) (x, y int) {
	cw := contentWidth(w)
	pad := 0
	if cw < w {
		pad = (w - cw) / 2
	}
	return pad + 1, 2 + max(0, colRows-BoardHeight)/2
}

// boardOriginFor is boardOrigin generalised to any geometry's own board
// block height, for the scalable side-by-side gameplay layout — the x
// formula is identical (the board always sits at the panel's left edge
// regardless of geometry), only the height a short colRows centres against
// changes.
func boardOriginFor(g BoardGeometry, w, colRows int) (x, y int) {
	x, _ = shellOrigin(w)
	_, bh := boardBlockSize(g)
	return x, 2 + max(0, colRows-bh)/2
}

// playerCard renders one side's two-row identity block.
func playerCard(a theme.Appearance, side Color, c PlayerCard, w int, showTray bool) []string {
	head := presence(a, c.Connected) + a.Chrome.Fill(1) + a.Chrome.AccentStyle().Render(side.String())
	clock := clockStyle(a, c.ClockMs, c.Untimed, c.Active)
	if c.Active {
		clock = a.Chrome.AccentStyle().Render(a.Chrome.Glyph("arrow")) + a.Chrome.Fill(1) + clock
	} else {
		clock = a.Chrome.Fill(2) + clock
	}

	handle := c.Handle
	if handle == "" {
		handle = "—"
		if a.ASCIIOnly() {
			handle = "-"
		}
	}
	tray := ""
	if showTray {
		tray = capturedTray(a, c.Captured)
	}

	return []string{
		spread(a, head, clock, w),
		spread(a, a.Chrome.Fill(2)+a.Chrome.InkStyle().Render(handle), tray, w),
	}
}

// spread puts left at the start of a w-wide row and right at its end.
func spread(a theme.Appearance, left, right string, w int) string {
	lw, rw := lipgloss.Width(left), lipgloss.Width(right)
	if rw == 0 {
		return a.Chrome.PadRow(left, w)
	}
	if lw+1+rw > w {
		return a.Chrome.PadRow(left+a.Chrome.Fill(1)+right, w)
	}
	return left + a.Chrome.Fill(w-lw-rw) + right
}

// moveListRows renders the move list, two plies per numbered row, pinned to
// the latest move. When earlier rows do not fit, the count of hidden ones is
// shown rather than silently dropped.
//
// phase1/04 adds scrollback and its "↓ N MORE" affordance; the pinning rule
// stays.
func moveListRows(a theme.Appearance, moves []MovePair, w, rows int) []string {
	if rows <= 0 {
		return nil
	}
	out := make([]string, 0, rows)

	start := 0
	if len(moves) > rows {
		start = len(moves) - rows
	}
	if start > 0 {
		out = append(out, a.Chrome.DimStyle().Render(fmt.Sprintf("%s %d earlier", a.Chrome.Glyph("dash"), start)))
		start++
	}
	for _, m := range moves[start:] {
		row := fmt.Sprintf("%3d. %-8s %-8s", m.Number, m.White, m.Black)
		out = append(out, a.Chrome.PadRow(a.Chrome.InkStyle().Render(row), w))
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
func sidePanel(v BoardView, a theme.Appearance, w, rows int, showTray, showSpectators bool) []string {
	topSide, botSide := Black, White
	topCard, botCard := v.Black, v.White
	if v.Flipped {
		topSide, botSide = White, Black
		topCard, botCard = v.White, v.Black
	}

	head := playerCard(a, topSide, topCard, w, showTray)
	foot := playerCard(a, botSide, botCard, w, showTray)

	meta := a.Chrome.DimStyle().Render(v.TimeControl)
	if v.Spectators > 0 && showSpectators {
		meta = spread(a, meta,
			a.Chrome.DimStyle().Render(fmt.Sprintf("%d watching", v.Spectators)), w)
	}

	// 2 card rows top, 1 rule, 1 meta, 1 rule, 2 card rows bottom.
	listRows := rows - len(head) - len(foot) - 3
	if listRows < 0 {
		listRows = 0
	}

	out := make([]string, 0, rows)
	out = append(out, head...)
	out = append(out, a.Chrome.Rule(w, a.Chrome.Line))
	out = append(out, padTo(moveListRows(a, v.Moves, w, listRows), listRows)...)
	out = append(out, meta)
	out = append(out, a.Chrome.Rule(w, a.Chrome.Line))
	out = append(out, foot...)
	return padTo(out, rows)
}
