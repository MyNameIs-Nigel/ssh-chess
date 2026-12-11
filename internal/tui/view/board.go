package view

import (
	"fmt"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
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
// is whether a wash should mark a man standing on a legal destination.
//
// A board with TintStates mixes each square toward the state's colour, so the
// light/dark checker survives under every highlight and the piece glyph keeps
// the contrast it had on the plain square: selected 55%, last move 38%, check
// 75%. A legal destination is left alone when empty (it carries a dot) and,
// on the figurine boards, washed 30% toward LegalMove when a man stands on it,
// so a capture is still marked. The pixel board marks a capture with corner
// notches instead and passes occupied=false. Other boards paint the state's
// flat colour.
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
// itself darkened, which reads on light and dark squares alike. It is the
// same shade the pixel board draws its dots and capture notches in.
func legalDotInk(a theme.Appearance, bg theme.Color) theme.Color {
	if a.Board.TintStates {
		return sprite.Shade(bg)
	}
	return a.Board.LegalMove
}

// cursorInk is the colour of the cursor's brackets: whichever piece colour
// reads better on the square, so they show on every tint.
func cursorInk(a theme.Appearance, bg theme.Color) theme.Color {
	return theme.Contrasting(bg, a.Board.LightPiece, a.Board.DarkPiece)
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
