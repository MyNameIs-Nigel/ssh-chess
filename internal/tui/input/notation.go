package input

import (
	"errors"
	"fmt"
	"strings"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Errors ParseMove returns. They are sentinels so the TUI can tell "you typed
// something impossible" from "you typed something that needs narrowing down"
// without matching on message text.
var (
	// ErrEmpty means nothing was typed.
	ErrEmpty = errors.New("no move entered")
	// ErrNoMatch means the input parsed but matches no legal move.
	ErrNoMatch = errors.New("no legal move matches")
	// ErrAmbiguous means the input matches more than one legal move.
	ErrAmbiguous = errors.New("ambiguous")
	// ErrUnreadable means the input is not notation at all.
	ErrUnreadable = errors.New("unreadable")
)

// ParseMove resolves typed notation against the legal move list.
//
// The parser never reimplements the rules: it narrows the engine's own legal
// moves down to the one the player named. That makes it correct by
// construction — it cannot disagree with the engine about what is legal,
// because it only ever picks from what the engine offered.
//
// Accepted: SAN with any disambiguation ("e4", "Nf3", "Nbd2", "R1a3",
// "Qh4e1"), captures with the x optional ("exd5", "ed5"), promotions with the
// = optional ("e8=Q", "e8Q"), castling in every spelling ("O-O", "0-0", "oo"),
// and UCI coordinates ("e2e4", "e7e8q"). Trailing +, #, ! and ? are ignored.
//
// Files, castling and promotion pieces are case-insensitive. Piece letters are
// NOT: "b" is a file and "B" is a bishop, and guessing between them is worse
// than failing.
func ParseMove(in string, src LegalMoveSource) (Move, error) {
	if src == nil {
		return Move{}, ErrNoMatch
	}
	raw := strings.TrimSpace(in)
	s := strings.TrimRight(raw, "+#!?")
	s = strings.TrimSpace(s)
	if s == "" {
		return Move{}, ErrEmpty
	}

	if m, err, handled := parseCastle(s, src); handled {
		return m, err
	}

	// Promotion suffix, in either spelling.
	promo, hasPromo := view.PieceType(0), false
	if len(s) >= 3 && s[len(s)-2] == '=' {
		p, ok := promotionFromLetter(rune(s[len(s)-1]))
		if !ok {
			return Move{}, fmt.Errorf("%w: %q — %s is not a piece to promote to",
				ErrUnreadable, raw, string(s[len(s)-1]))
		}
		promo, hasPromo = p, true
		s = s[:len(s)-2]
	} else if len(s) >= 3 && isRank(rune(s[len(s)-2])) {
		if p, ok := promotionFromLetter(rune(s[len(s)-1])); ok {
			promo, hasPromo = p, true
			s = s[:len(s)-1]
		}
	}

	if m, err, handled := parseUCI(s, promo, hasPromo, src); handled {
		return m, err
	}
	return parseSAN(raw, s, promo, hasPromo, src)
}

// parseCastle handles every spelling of the two castling moves. It resolves
// against the legal list too: a king stepping two files is the only thing that
// can be castling, so no rule knowledge is needed here either.
func parseCastle(s string, src LegalMoveSource) (Move, error, bool) {
	norm := strings.ToLower(strings.ReplaceAll(s, "0", "o"))
	norm = strings.ReplaceAll(norm, "-", "")

	var wantFile int
	switch norm {
	case "ooo":
		wantFile = 2 // c-file
	case "oo":
		wantFile = 6 // g-file
	default:
		return Move{}, nil, false
	}

	for _, m := range src.LegalMoves() {
		p, ok := src.PieceAt(m.From)
		if !ok || p.IsEmpty() || p.Type() != view.King {
			continue
		}
		if abs(view.FileOf(m.To)-view.FileOf(m.From)) == 2 && view.FileOf(m.To) == wantFile {
			return m, nil, true
		}
	}
	return Move{}, fmt.Errorf("%w: %q", ErrNoMatch, s), true
}

// parseUCI handles the coordinate form, which is always accepted.
func parseUCI(s string, promo view.PieceType, hasPromo bool, src LegalMoveSource) (Move, error, bool) {
	if len(s) != 4 {
		return Move{}, nil, false
	}
	from, okFrom := view.ParseSquare(s[:2])
	to, okTo := view.ParseSquare(s[2:])
	if !okFrom || !okTo {
		return Move{}, nil, false
	}

	candidates := legalBetween(src, from, to)
	if len(candidates) == 0 {
		return Move{}, fmt.Errorf("%w: %q", ErrNoMatch, s), true
	}
	m, err := pickPromotion(candidates, promo, hasPromo, s, src)
	return m, err, true
}

// parseSAN handles algebraic notation with optional disambiguation.
func parseSAN(raw, s string, promo view.PieceType, hasPromo bool, src LegalMoveSource) (Move, error) {
	body := []rune(s)

	// Piece letter, uppercase only.
	pieceType, hasPiece := view.Pawn, false
	if len(body) > 0 {
		if pt, ok := pieceFromLetter(body[0]); ok {
			pieceType, hasPiece = pt, true
			body = body[1:]
		}
	}

	if len(body) < 2 {
		return Move{}, fmt.Errorf("%w: %q is not a move", ErrUnreadable, raw)
	}
	to, ok := view.ParseSquare(strings.ToLower(string(body[len(body)-2:])))
	if !ok {
		return Move{}, fmt.Errorf("%w: %q is not a move", ErrUnreadable, raw)
	}

	// Whatever is left over is disambiguation, with an optional capture x.
	middle := strings.ToLower(strings.ReplaceAll(string(body[:len(body)-2]), "x", ""))
	fromFile, fromRank := -1, -1
	for _, r := range middle {
		switch {
		case isFile(r):
			if fromFile >= 0 {
				return Move{}, fmt.Errorf("%w: %q is not a move", ErrUnreadable, raw)
			}
			fromFile = int(r - 'a')
		case isRank(r):
			if fromRank >= 0 {
				return Move{}, fmt.Errorf("%w: %q is not a move", ErrUnreadable, raw)
			}
			fromRank = int(r - '1')
		default:
			return Move{}, fmt.Errorf("%w: %q is not a move", ErrUnreadable, raw)
		}
	}

	var candidates []Move
	for _, m := range src.LegalMoves() {
		if m.To != to {
			continue
		}
		p, ok := src.PieceAt(m.From)
		if !ok || p.IsEmpty() || p.Color() != src.SideToMove() {
			continue
		}
		if hasPiece {
			if p.Type() != pieceType {
				continue
			}
		} else if p.Type() != view.Pawn {
			continue
		}
		if fromFile >= 0 && view.FileOf(m.From) != fromFile {
			continue
		}
		if fromRank >= 0 && view.RankOf(m.From) != fromRank {
			continue
		}
		candidates = append(candidates, m)
	}

	if len(candidates) == 0 {
		return Move{}, fmt.Errorf("%w %q", ErrNoMatch, raw)
	}
	return pickPromotion(candidates, promo, hasPromo, raw, src)
}

// pickPromotion narrows a candidate set, applying a stated promotion piece and
// reporting a genuine ambiguity with the moves that caused it.
func pickPromotion(candidates []Move, promo view.PieceType, hasPromo bool, raw string, src LegalMoveSource) (Move, error) {
	if hasPromo {
		var kept []Move
		for _, m := range candidates {
			if m.IsPromotion && m.Promotion == promo {
				kept = append(kept, m)
			}
		}
		if len(kept) == 0 {
			return Move{}, fmt.Errorf("%w %q", ErrNoMatch, raw)
		}
		candidates = kept
	}

	if len(candidates) == 1 {
		return candidates[0], nil
	}
	return Move{}, fmt.Errorf("%w: %q is ambiguous — try %s",
		ErrAmbiguous, raw, joinCandidates(candidates, src))
}

func isFile(r rune) bool { return r >= 'a' && r <= 'h' }
func isRank(r rune) bool { return r >= '1' && r <= '8' }

func abs(v int) int {
	if v < 0 {
		return -v
	}
	return v
}
