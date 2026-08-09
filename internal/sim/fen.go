package sim

import (
	"fmt"
	"strconv"
	"strings"
)

// FEN renders the position in Forsyth-Edwards notation, always with all six
// fields. ParseFEN accepts the four-field short form that perft suites use, so
// FEN(ParseFEN(s)) is byte-identical only for six-field input — which is what
// the round-trip corpus contains.
func FEN(p Position) string {
	var b strings.Builder
	b.Grow(90)
	for rank := 7; rank >= 0; rank-- {
		gap := 0
		for file := 0; file < 8; file++ {
			pc := p.Squares[rank*8+file]
			if pc.IsEmpty() {
				gap++
				continue
			}
			if gap > 0 {
				b.WriteByte(byte('0' + gap))
				gap = 0
			}
			b.WriteByte(pc.FENChar())
		}
		if gap > 0 {
			b.WriteByte(byte('0' + gap))
		}
		if rank > 0 {
			b.WriteByte('/')
		}
	}
	b.WriteByte(' ')
	if p.ToMove == Black {
		b.WriteByte('b')
	} else {
		b.WriteByte('w')
	}
	b.WriteByte(' ')
	b.WriteString(p.Castling.String())
	b.WriteByte(' ')
	if OnBoard(p.EnPassant) {
		b.WriteString(SquareName(p.EnPassant))
	} else {
		b.WriteByte('-')
	}
	fmt.Fprintf(&b, " %d %d", p.HalfMove, p.FullMove)
	return b.String()
}

// ParseFEN reads a FEN string. The halfmove and fullmove fields may be
// omitted, defaulting to 0 and 1, because the standard perft positions are
// published in that short form.
func ParseFEN(s string) (Position, error) {
	fields := strings.Fields(s)
	if len(fields) < 4 {
		return Position{}, fmt.Errorf("sim: fen %q has %d fields, want at least 4", s, len(fields))
	}

	p := EmptyBoard()

	ranks := strings.Split(fields[0], "/")
	if len(ranks) != 8 {
		return Position{}, fmt.Errorf("sim: fen board %q has %d ranks, want 8", fields[0], len(ranks))
	}
	for i, row := range ranks {
		rank := 7 - i
		file := 0
		for _, r := range row {
			switch {
			case r >= '1' && r <= '8':
				file += int(r - '0')
			default:
				pc, ok := pieceFromFENChar(byte(r))
				if !ok {
					return Position{}, fmt.Errorf("sim: fen board has unknown piece %q", string(r))
				}
				if file > 7 {
					return Position{}, fmt.Errorf("sim: fen rank %q overflows", row)
				}
				p.Squares[rank*8+file] = pc
				file++
			}
		}
		if file != 8 {
			return Position{}, fmt.Errorf("sim: fen rank %q covers %d files, want 8", row, file)
		}
	}

	switch fields[1] {
	case "w":
		p.ToMove = White
	case "b":
		p.ToMove = Black
	default:
		return Position{}, fmt.Errorf("sim: fen side %q must be w or b", fields[1])
	}

	if fields[2] != "-" {
		for _, r := range fields[2] {
			switch r {
			case 'K':
				p.Castling |= WhiteKingside
			case 'Q':
				p.Castling |= WhiteQueenside
			case 'k':
				p.Castling |= BlackKingside
			case 'q':
				p.Castling |= BlackQueenside
			default:
				return Position{}, fmt.Errorf("sim: fen castling %q has unknown right %q", fields[2], string(r))
			}
		}
	}

	if fields[3] != "-" {
		sq, ok := ParseSquareName(fields[3])
		if !ok {
			return Position{}, fmt.Errorf("sim: fen en-passant %q is not a square", fields[3])
		}
		p.EnPassant = sq
	}

	if len(fields) >= 5 {
		n, err := strconv.Atoi(fields[4])
		if err != nil || n < 0 {
			return Position{}, fmt.Errorf("sim: fen halfmove %q is not a count", fields[4])
		}
		p.HalfMove = n
	}
	if len(fields) >= 6 {
		n, err := strconv.Atoi(fields[5])
		if err != nil || n < 1 {
			return Position{}, fmt.Errorf("sim: fen fullmove %q is not a move number", fields[5])
		}
		p.FullMove = n
	}

	p.Hash = ComputeHash(p)
	return p, nil
}

// MustParseFEN is ParseFEN for compile-time-known strings. It panics on a bad
// FEN, which can only ever be a programming error.
func MustParseFEN(s string) Position {
	p, err := ParseFEN(s)
	if err != nil {
		panic(err)
	}
	return p
}

func pieceFromFENChar(c byte) (Piece, bool) {
	color := White
	if c >= 'a' && c <= 'z' {
		color = Black
		c -= 'a' - 'A'
	}
	for t := King; t <= Pawn; t++ {
		if pieceLetters[t] == c {
			return Piece{Type: t, Color: color}, true
		}
	}
	return Empty, false
}
