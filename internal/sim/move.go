package sim

// MoveFlags records what kind of move this is. The flags are descriptive, not
// authoritative: legality is decided by the generator, and make.go re-derives
// nothing from a flag it did not set itself.
type MoveFlags uint8

// The four kinds of special move.
const (
	// FlagCapture is set on any move that removes an enemy man, including en
	// passant.
	FlagCapture MoveFlags = 1 << iota
	// FlagDoublePush is a pawn's two-square opening move; it is what sets the
	// en-passant target.
	FlagDoublePush
	// FlagEnPassant is a pawn capture onto an empty square.
	FlagEnPassant
	// FlagCastle is a king's two-square move; the rook travels with it.
	FlagCastle
)

// Has reports whether every flag in want is set.
func (f MoveFlags) Has(want MoveFlags) bool { return f&want == want }

// Move is one ply: where from, where to, and what a pawn became.
//
// Promotion is NoPiece on an ordinary move. Note that PieceType's zero value
// is King, so a bare Move{} is not a valid "no promotion" move — always build
// moves through the generator, which is the only thing that ever should.
type Move struct {
	From, To  int
	Promotion PieceType
	Flags     MoveFlags
}

// NullMove is the explicit "no move" value. It is not a legal move and never
// appears in a move list; it exists so callers have something unambiguous to
// return alongside an error.
var NullMove = Move{From: -1, To: -1, Promotion: NoPiece}

// IsPromotion reports whether the move promotes a pawn.
//
// Only the four real promotion targets count, which means a zero-valued Move
// (whose Promotion field reads King) is correctly *not* a promotion.
func (m Move) IsPromotion() bool {
	switch m.Promotion {
	case Queen, Rook, Bishop, Knight:
		return true
	}
	return false
}

// IsCapture reports whether the move removes an enemy man.
func (m Move) IsCapture() bool { return m.Flags.Has(FlagCapture) }

// IsNull reports whether this is the NullMove sentinel.
func (m Move) IsNull() bool { return !OnBoard(m.From) || !OnBoard(m.To) }

// String renders the move in UCI, which is how it is persisted and logged.
func (m Move) String() string { return UCI(m) }

// quiet builds an ordinary non-capturing, non-promoting move.
func quiet(from, to int, flags MoveFlags) Move {
	return Move{From: from, To: to, Promotion: NoPiece, Flags: flags}
}
