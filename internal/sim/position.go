// Package sim is GAMBIT's chess engine, and the only authority anywhere in
// the codebase on what is legal.
//
// Purity contract (docs/README.md convention 3): nothing here reads the wall
// clock and nothing here uses an unseeded random source. Every function that
// needs the time takes a nowMs argument — unix *milliseconds*, not the fleet's
// usual seconds, because a 1+0 bullet game cannot be adjudicated at second
// resolution (docs/01-multiplayer-first-architecture.md, Rule 4). A test scans
// this package's own source to keep both promises honest; see purity_test.go.
//
// Determinism here is a storage guarantee, not merely a test convention. A
// match persists as its UCI move list and the position is *always* rebuilt by
// replaying that list (see Replay). Were move generation non-deterministic,
// saved games would decode into a different game than they encoded from.
//
// The board is a plain 8x8 mailbox with copy-on-make. That is roughly half the
// code of a bitboard engine and has far fewer places to hide an off-by-one,
// which matters more than speed: strength comes from Stockfish (phase2/03),
// while this package only ever has to be right.
package sim

import "fmt"

// Color is a side. Its values mirror view.Color so that no translation layer
// is ever needed between the engine and the renderer.
type Color uint8

// The two sides. White moves first.
const (
	White Color = iota
	Black
)

// Opposite is the other side.
func (c Color) Opposite() Color {
	if c == White {
		return Black
	}
	return White
}

func (c Color) String() string {
	if c == Black {
		return "black"
	}
	return "white"
}

// PieceType indexes theme.PieceSet and view.PieceType: K Q R B N P.
type PieceType uint8

// The six kinds of man, plus the absence of one.
const (
	King PieceType = iota
	Queen
	Rook
	Bishop
	Knight
	Pawn
	// NoPiece is the type of an empty square. It is deliberately *last* so
	// that the first six values line up with view.PieceType.
	NoPiece
)

var pieceLetters = [7]byte{'K', 'Q', 'R', 'B', 'N', 'P', ' '}

// Letter is the uppercase piece letter used by SAN and FEN. Pawns are 'P',
// which SAN never prints — san.go drops it.
func (t PieceType) Letter() byte {
	if t > NoPiece {
		return '?'
	}
	return pieceLetters[t]
}

func (t PieceType) String() string {
	switch t {
	case King:
		return "king"
	case Queen:
		return "queen"
	case Rook:
		return "rook"
	case Bishop:
		return "bishop"
	case Knight:
		return "knight"
	case Pawn:
		return "pawn"
	}
	return "none"
}

// Piece is one man on the board.
//
// Mind the zero value: phase2/01 mandates this struct shape, and King is 0, so
// a bare [64]Piece is sixty-four white kings rather than an empty board. Every
// Position therefore comes out of EmptyBoard, StartPosition or ParseFEN, all
// of which fill with Empty first.
type Piece struct {
	Type  PieceType
	Color Color
}

// Empty is the vacant square. Treat it as a constant; never assign to it.
var Empty = Piece{Type: NoPiece, Color: White}

// IsEmpty reports whether the square holds nothing.
func (p Piece) IsEmpty() bool { return p.Type == NoPiece }

// FENChar is the piece's FEN letter: uppercase for White, lowercase for Black.
func (p Piece) FENChar() byte {
	if p.IsEmpty() {
		return '.'
	}
	c := p.Type.Letter()
	if p.Color == Black {
		c += 'a' - 'A'
	}
	return c
}

// CastleRights is the four-bit castling state.
type CastleRights uint8

// The four rights, in FEN order.
const (
	WhiteKingside CastleRights = 1 << iota
	WhiteQueenside
	BlackKingside
	BlackQueenside
)

// Has reports whether every right in want is present.
func (r CastleRights) Has(want CastleRights) bool { return r&want == want }

// String renders the FEN castling field: "KQkq", or "-" when nobody may.
func (r CastleRights) String() string {
	if r == 0 {
		return "-"
	}
	out := make([]byte, 0, 4)
	if r.Has(WhiteKingside) {
		out = append(out, 'K')
	}
	if r.Has(WhiteQueenside) {
		out = append(out, 'Q')
	}
	if r.Has(BlackKingside) {
		out = append(out, 'k')
	}
	if r.Has(BlackQueenside) {
		out = append(out, 'q')
	}
	return string(out)
}

// Position is a complete chess position: everything needed to generate the
// legal moves and nothing else.
//
// It is a value type with no pointers, slices or maps, so copying it is a
// plain assignment and purity is structural rather than a convention someone
// has to remember. position_test.go asserts that by reflection.
type Position struct {
	Squares   [64]Piece
	ToMove    Color
	Castling  CastleRights
	EnPassant int // target square behind a double push, -1 when none
	HalfMove  int // plies since the last capture or pawn move (50-move rule)
	FullMove  int
	Hash      uint64 // Zobrist, maintained incrementally by makeMove
}

// StartFEN is the standard opening position.
const StartFEN = "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1"

// EmptyBoard is a legal-shaped Position with no men on it.
func EmptyBoard() Position {
	p := Position{ToMove: White, EnPassant: -1, FullMove: 1}
	for i := range p.Squares {
		p.Squares[i] = Empty
	}
	p.Hash = ComputeHash(p)
	return p
}

// StartPosition is the standard opening position.
func StartPosition() Position { return MustParseFEN(StartFEN) }

// At is the piece standing on sq, or Empty for an off-board index.
func (p Position) At(sq int) Piece {
	if !OnBoard(sq) {
		return Empty
	}
	return p.Squares[sq]
}

// KingSquare is where c's king stands, or -1 if it has none. A position with
// no king is not legal chess, but ParseFEN accepts fragments and the engine
// must not panic on one.
func (p Position) KingSquare(c Color) int {
	for sq := range p.Squares {
		pc := p.Squares[sq]
		if pc.Type == King && pc.Color == c {
			return sq
		}
	}
	return -1
}

// String renders the FEN, so a Position prints usefully in a test failure.
func (p Position) String() string { return FEN(p) }

// Board geometry. Squares are indexed a1 = 0 … h8 = 63, matching
// view.FileOf/RankOf, so an index means the same thing on both sides of the
// engine/renderer seam.

// OnBoard reports whether sq is a real square.
func OnBoard(sq int) bool { return sq >= 0 && sq < 64 }

// FileOf is the 0-based file (a = 0) of a square.
func FileOf(sq int) int { return sq % 8 }

// RankOf is the 0-based rank (rank 1 = 0) of a square.
func RankOf(sq int) int { return sq / 8 }

// Square is the index for a file and rank, or -1 if either is off the board.
func Square(file, rank int) int {
	if file < 0 || file > 7 || rank < 0 || rank > 7 {
		return -1
	}
	return rank*8 + file
}

// SquareName renders a square in algebraic coordinates: "e4".
func SquareName(sq int) string {
	if !OnBoard(sq) {
		return "-"
	}
	return fmt.Sprintf("%c%c", 'a'+FileOf(sq), '1'+RankOf(sq))
}

// ParseSquareName reads "e4" back into an index.
func ParseSquareName(s string) (int, bool) {
	if len(s) != 2 {
		return -1, false
	}
	f := int(s[0] - 'a')
	r := int(s[1] - '1')
	sq := Square(f, r)
	return sq, sq >= 0
}

// lightSquare reports whether sq is a light-coloured square. Used only by the
// same-coloured-bishops case of insufficient material.
func lightSquare(sq int) bool { return (FileOf(sq)+RankOf(sq))%2 == 1 }
