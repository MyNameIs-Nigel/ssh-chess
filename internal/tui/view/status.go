package view

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// variantOf is the chip variant a tone is drawn in.
func variantOf(t Tone) component.Variant {
	switch t {
	case ToneAccent:
		return component.Primary
	case ToneGood:
		return component.Success
	case ToneWarn:
		return component.Warning
	case ToneDanger:
		return component.Danger
	}
	return component.Ordinary
}

// drawStatus paints the status row under the board: the chip that says whose
// turn it is or how the game ended, then one plain sentence about what is
// happening. The chip is always drawn whole or not at all; the sentence is
// the part that gives way.
func drawStatus(cv *canvas.Canvas, a theme.Appearance, r canvas.Rect, v BoardView) {
	s := canvas.StylesFor(a.Chrome)
	x := r.X
	if v.Status != "" {
		x = component.DrawChipTruncated(cv, a.Chrome, x, r.Y, v.Status, variantOf(v.StatusTone), r.W) + 2
	}
	detail := v.Detail
	if detail == "" {
		detail = cursorDetail(v)
	}
	if room := r.X + r.W - x; room > 0 && detail != "" {
		cv.Text(x, r.Y, ansi.Truncate(detail, room, a.Chrome.Ellipsis()), s.Subtle)
	}
}

// Name is the piece type spelled out: "Knight".
func (t PieceType) Name() string {
	switch t {
	case King:
		return "King"
	case Queen:
		return "Queen"
	case Rook:
		return "Rook"
	case Bishop:
		return "Bishop"
	case Knight:
		return "Knight"
	}
	return "Pawn"
}

// cursorDetail says what is at the cursor, or what is selected, from nothing
// but the view's own fields. A caller that knows more (the live model knows
// how many of the moves are captures) sets BoardView.Detail and this is
// never used.
func cursorDetail(v BoardView) string {
	if v.Selected >= 0 && v.Selected < 64 && !v.Board[v.Selected].Piece.IsEmpty() {
		p := v.Board[v.Selected].Piece
		noun := "moves"
		if len(v.LegalTo) == 1 {
			noun = "move"
		}
		return fmt.Sprintf("%s %s selected · %d %s", p.Type().Name(), SquareName(v.Selected), len(v.LegalTo), noun)
	}
	if v.Cursor >= 0 && v.Cursor < 64 {
		if p := v.Board[v.Cursor].Piece; !p.IsEmpty() {
			return fmt.Sprintf("%s %s on %s", titleCase(sideWord(p.Color())),
				strings.ToLower(p.Type().Name()), SquareName(v.Cursor))
		}
		return SquareName(v.Cursor) + " is empty"
	}
	return ""
}
