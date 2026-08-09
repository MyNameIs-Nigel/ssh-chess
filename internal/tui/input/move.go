// Package input turns key presses and mouse clicks into moves.
//
// It knows nothing about chess rules. Everything it needs from the engine
// arrives through LegalMoveSource, which phase2/01's engine satisfies and
// which Phase 1 tests with a fake — that is what lets move input be finished
// and tested before a single rule exists.
//
// The package deliberately does not import bubbletea. Key presses arrive as
// this package's own Key values, translated by internal/tui, so the whole
// state machine and the notation parser are testable as pure functions.
package input

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Move is a coordinate move: where from, where to, and what a pawn became.
//
// phase2/01's sim.Move supersedes this type. The fields are chosen to match it
// so that swap is a type change at the boundary rather than a rewrite here.
type Move struct {
	From, To    int
	Promotion   view.PieceType
	IsPromotion bool
}

// UCI renders the move in coordinate notation: "e2e4", "e7e8q".
//
// This is the wire format the match actor persists (01-multiplayer-first-
// architecture.md, "the move list is the save"), so it has to be exact.
func (m Move) UCI() string {
	s := view.SquareName(m.From) + view.SquareName(m.To)
	if m.IsPromotion {
		s += string(promotionLetter(m.Promotion))
	}
	return s
}

func (m Move) String() string { return m.UCI() }

// LegalMoveSource is the whole of what this package needs from the engine.
type LegalMoveSource interface {
	// LegalMoves returns every legal move in the current position.
	LegalMoves() []Move
	// PieceAt reports what stands on a square, if anything.
	PieceAt(sq int) (view.Piece, bool)
	// SideToMove is whose turn it is.
	SideToMove() view.Color
}

// legalFrom returns every legal move starting at sq.
func legalFrom(src LegalMoveSource, sq int) []Move {
	if src == nil {
		return nil
	}
	var out []Move
	for _, m := range src.LegalMoves() {
		if m.From == sq {
			out = append(out, m)
		}
	}
	return out
}

// legalBetween returns every legal move from one square to another. More than
// one means a promotion choice, and nothing else.
func legalBetween(src LegalMoveSource, from, to int) []Move {
	var out []Move
	for _, m := range legalFrom(src, from) {
		if m.To == to {
			out = append(out, m)
		}
	}
	return out
}

// ownPieceAt reports whether the side to move has a piece on sq.
func ownPieceAt(src LegalMoveSource, sq int) bool {
	if src == nil {
		return false
	}
	p, ok := src.PieceAt(sq)
	return ok && !p.IsEmpty() && p.Color() == src.SideToMove()
}

// LegalDestinations lists where the piece on sq may go, for BoardView.LegalTo.
func LegalDestinations(src LegalMoveSource, sq int) []int {
	seen := make(map[int]bool)
	var out []int
	for _, m := range legalFrom(src, sq) {
		if seen[m.To] {
			continue // a promotion contributes four moves to one square
		}
		seen[m.To] = true
		out = append(out, m.To)
	}
	return out
}

func promotionLetter(t view.PieceType) rune {
	switch t {
	case view.Queen:
		return 'q'
	case view.Rook:
		return 'r'
	case view.Bishop:
		return 'b'
	case view.Knight:
		return 'n'
	}
	return 'q'
}

func pieceLetter(t view.PieceType) string {
	switch t {
	case view.King:
		return "K"
	case view.Queen:
		return "Q"
	case view.Rook:
		return "R"
	case view.Bishop:
		return "B"
	case view.Knight:
		return "N"
	}
	return "" // pawns are named by their file alone
}

func promotionFromLetter(r rune) (view.PieceType, bool) {
	switch r {
	case 'q', 'Q':
		return view.Queen, true
	case 'r', 'R':
		return view.Rook, true
	case 'b', 'B':
		return view.Bishop, true
	case 'n', 'N':
		return view.Knight, true
	}
	return 0, false
}

func pieceFromLetter(r rune) (view.PieceType, bool) {
	switch r {
	case 'K':
		return view.King, true
	case 'Q':
		return view.Queen, true
	case 'R':
		return view.Rook, true
	case 'B':
		return view.Bishop, true
	case 'N':
		return view.Knight, true
	}
	return 0, false
}

// describe renders a move in enough SAN to be unambiguous within candidates.
// It exists for the "did you mean" list in an ambiguity error, so it only has
// to disambiguate against the moves actually in contention.
func describe(m Move, candidates []Move, src LegalMoveSource) string {
	p, _ := src.PieceAt(m.From)
	letter := pieceLetter(p.Type())

	same := make([]Move, 0, len(candidates))
	for _, c := range candidates {
		if c.From == m.From && c.To == m.To {
			continue
		}
		same = append(same, c)
	}

	disamb := ""
	if len(same) > 0 {
		fileClash, rankClash := false, false
		for _, c := range same {
			if view.FileOf(c.From) == view.FileOf(m.From) {
				fileClash = true
			}
			if view.RankOf(c.From) == view.RankOf(m.From) {
				rankClash = true
			}
		}
		switch {
		case !fileClash:
			disamb = string(view.SquareName(m.From)[0])
		case !rankClash:
			disamb = string(view.SquareName(m.From)[1])
		default:
			disamb = view.SquareName(m.From)
		}
	}

	out := letter + disamb + view.SquareName(m.To)
	if m.IsPromotion {
		out += "=" + pieceLetter(m.Promotion)
	}
	return out
}

func joinCandidates(moves []Move, src LegalMoveSource) string {
	names := make([]string, 0, len(moves))
	for _, m := range moves {
		names = append(names, describe(m, moves, src))
	}
	switch len(names) {
	case 0:
		return ""
	case 1:
		return names[0]
	case 2:
		return names[0] + " or " + names[1]
	}
	out := ""
	for i, n := range names[:len(names)-1] {
		if i > 0 {
			out += ", "
		}
		out += n
	}
	return fmt.Sprintf("%s or %s", out, names[len(names)-1])
}
