package sim

import (
	"errors"
	"fmt"
	"strings"
)

// Errors the engine returns to callers that hand it a move from outside.
var (
	// ErrIllegalMove means the move is well-formed but not legal here. The
	// match actor turns this into a rejected intent; the Stockfish driver
	// turns it into "fall back to the native bot".
	ErrIllegalMove = errors.New("sim: illegal move")
	// ErrBadNotation means the string is not coordinate notation at all.
	ErrBadNotation = errors.New("sim: unreadable notation")
)

// UCI renders a move in coordinate notation: "e2e4", "e7e8q".
//
// This is the only serialisation format in the whole system: it is what a
// match persists (phase2/04), what Stockfish is fed (phase2/03) and what PGN
// export replays from (phase3/04).
func UCI(mv Move) string {
	if !OnBoard(mv.From) || !OnBoard(mv.To) {
		return "0000"
	}
	s := SquareName(mv.From) + SquareName(mv.To)
	if mv.IsPromotion() {
		s += string(promotionLetter(mv.Promotion))
	}
	return s
}

// ParseUCI resolves coordinate notation against the position's legal moves.
//
// It narrows the engine's own move list rather than reconstructing a move from
// the string, so a parsed move is legal by construction and carries the right
// flags. That is what lets phase2/03 treat Stockfish's answer as a suggestion:
// an engine that returns nonsense gets ErrIllegalMove, never a bad board.
func ParseUCI(p Position, s string) (Move, error) {
	s = strings.TrimSpace(s)
	if len(s) != 4 && len(s) != 5 {
		return NullMove, fmt.Errorf("%w: %q", ErrBadNotation, s)
	}
	from, okFrom := ParseSquareName(strings.ToLower(s[:2]))
	to, okTo := ParseSquareName(strings.ToLower(s[2:4]))
	if !okFrom || !okTo {
		return NullMove, fmt.Errorf("%w: %q", ErrBadNotation, s)
	}
	promo := NoPiece
	if len(s) == 5 {
		pt, ok := promotionFromLetter(s[4])
		if !ok {
			return NullMove, fmt.Errorf("%w: %q is not a promotion piece", ErrBadNotation, string(s[4]))
		}
		promo = pt
	}

	for _, mv := range LegalMoves(p) {
		if mv.From != from || mv.To != to {
			continue
		}
		if mv.IsPromotion() != (promo != NoPiece) {
			continue
		}
		if mv.IsPromotion() && mv.Promotion != promo {
			continue
		}
		return mv, nil
	}
	return NullMove, fmt.Errorf("%w: %q", ErrIllegalMove, s)
}

// UCIList renders a game's moves as the persisted space-separated string:
// "e2e4 e7e5 g1f3".
func UCIList(g Game) string {
	if len(g.Moves) == 0 {
		return ""
	}
	parts := make([]string, len(g.Moves))
	for i, mv := range g.Moves {
		parts[i] = UCI(mv)
	}
	return strings.Join(parts, " ")
}

func promotionLetter(t PieceType) byte {
	switch t {
	case Queen:
		return 'q'
	case Rook:
		return 'r'
	case Bishop:
		return 'b'
	case Knight:
		return 'n'
	}
	return '?'
}

func promotionFromLetter(c byte) (PieceType, bool) {
	switch c {
	case 'q', 'Q':
		return Queen, true
	case 'r', 'R':
		return Rook, true
	case 'b', 'B':
		return Bishop, true
	case 'n', 'N':
		return Knight, true
	}
	return NoPiece, false
}
