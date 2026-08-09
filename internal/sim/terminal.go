package sim

// Result is how a game finished, from White's point of view.
type Result uint8

// The four results. ResultOngoing renders as PGN's "*", which is also what an
// abandoned game keeps — PGN already has a marker for "no result", so the
// archive and the exporter need no special case.
const (
	ResultOngoing Result = iota
	WhiteWins
	BlackWins
	Draw
)

// String renders the PGN result tag.
func (r Result) String() string {
	switch r {
	case WhiteWins:
		return "1-0"
	case BlackWins:
		return "0-1"
	case Draw:
		return "1/2-1/2"
	}
	return "*"
}

// ParseResult reads a PGN result tag back. It is the store's decoder.
func ParseResult(s string) (Result, bool) {
	switch s {
	case "1-0":
		return WhiteWins, true
	case "0-1":
		return BlackWins, true
	case "1/2-1/2":
		return Draw, true
	case "*":
		return ResultOngoing, true
	}
	return ResultOngoing, false
}

// Termination is why a game finished.
type Termination uint8

// Every way a GAMBIT game can end.
const (
	TerminationNone Termination = iota
	Checkmate
	Stalemate
	Timeout
	Resignation
	Agreement
	ThreefoldRepetition
	FiftyMove
	InsufficientMaterial
	// TimeoutVsInsufficientMaterial is a flag fall where the *other* side
	// could not have mated anyway. It is a draw, not a win.
	TimeoutVsInsufficientMaterial
	// Abandoned is a match retired after the process was down longer than
	// CHESS_MATCH_STALE_AFTER. Its result is "*".
	Abandoned
)

var terminationNames = map[Termination]string{
	TerminationNone:               "",
	Checkmate:                     "checkmate",
	Stalemate:                     "stalemate",
	Timeout:                       "time",
	Resignation:                   "resignation",
	Agreement:                     "agreement",
	ThreefoldRepetition:           "threefold",
	FiftyMove:                     "fifty-move",
	InsufficientMaterial:          "insufficient",
	TimeoutVsInsufficientMaterial: "time-vs-insufficient",
	Abandoned:                     "abandoned",
}

// String is the stable persisted spelling. These strings reach SQLite and PGN,
// so changing one is a data migration.
func (t Termination) String() string { return terminationNames[t] }

// ParseTermination reads a persisted termination back.
func ParseTermination(s string) (Termination, bool) {
	for t, name := range terminationNames {
		if name == s {
			return t, true
		}
	}
	return TerminationNone, false
}

// Status reports whether the game is over by a rule that applies
// automatically, with no claim from either player.
//
// It knows nothing about clocks, resignations or draw offers: those are the
// match actor's to decide, and it composes them with this. The bool is the one
// to branch on — a Draw with TerminationNone is not a thing this returns.
func Status(g Game) (Result, Termination, bool) {
	p := g.Position

	// Mate and stalemate first: a checkmate delivered on the seventy-fifth
	// consecutive quiet move is still a checkmate.
	if len(LegalMoves(p)) == 0 {
		if InCheck(p) {
			if p.ToMove == White {
				return BlackWins, Checkmate, true
			}
			return WhiteWins, Checkmate, true
		}
		return Draw, Stalemate, true
	}
	if IsInsufficientMaterial(p) {
		return Draw, InsufficientMaterial, true
	}
	if RepetitionCount(g) >= 5 {
		return Draw, ThreefoldRepetition, true
	}
	if p.HalfMove >= 150 {
		return Draw, FiftyMove, true
	}
	return ResultOngoing, TerminationNone, false
}

// RepetitionCount is how many times the current position has occurred in this
// game, including now. Positions differing in side to move, castling rights or
// en-passant target are different positions, which the Zobrist key already
// encodes.
func RepetitionCount(g Game) int {
	if len(g.History) == 0 {
		return 0
	}
	want := g.History[len(g.History)-1]
	n := 0
	for _, h := range g.History {
		if h == want {
			n++
		}
	}
	return n
}

// CanClaimThreefold reports whether either player may claim a draw by
// repetition. Five occurrences end the game automatically; see Status.
func CanClaimThreefold(g Game) bool { return RepetitionCount(g) >= 3 }

// CanClaimFiftyMove reports whether either player may claim the fifty-move
// draw. Seventy-five moves end the game automatically; see Status.
func CanClaimFiftyMove(g Game) bool { return g.Position.HalfMove >= 100 }

// IsInsufficientMaterial reports a dead position: one where neither side could
// mate even with the other's cooperation. K vs K, K+minor vs K, and K+B vs K+B
// with both bishops on squares of the same colour.
//
// K+N+N vs K is deliberately *not* here: two knights cannot force mate but can
// deliver one against a cooperating king, so FIDE does not call it dead.
func IsInsufficientMaterial(p Position) bool {
	var (
		minors   [2]int
		bishops  [2]int
		bishopSq [2]int
	)
	for sq := range p.Squares {
		pc := p.Squares[sq]
		switch pc.Type {
		case NoPiece, King:
			continue
		case Pawn, Rook, Queen:
			return false
		case Bishop:
			bishops[pc.Color]++
			bishopSq[pc.Color] = sq
			minors[pc.Color]++
		case Knight:
			minors[pc.Color]++
		}
	}
	switch {
	case minors[White] == 0 && minors[Black] == 0:
		return true // bare kings
	case minors[White] <= 1 && minors[Black] == 0:
		return true
	case minors[Black] <= 1 && minors[White] == 0:
		return true
	case bishops[White] == 1 && bishops[Black] == 1 && minors[White] == 1 && minors[Black] == 1:
		return lightSquare(bishopSq[White]) == lightSquare(bishopSq[Black])
	}
	return false
}

// HasMatingMaterial reports whether c could deliver mate by *some* series of
// legal moves, the FIDE test used when the other side's flag falls.
//
// A lone king cannot, and neither can a king with a single minor piece.
// Everything else can, including two knights — which cannot force mate but can
// mate a cooperating king, and cooperation is all Article 6.9 requires.
func HasMatingMaterial(p Position, c Color) bool {
	minors := 0
	for sq := range p.Squares {
		pc := p.Squares[sq]
		if pc.IsEmpty() || pc.Color != c {
			continue
		}
		switch pc.Type {
		case Pawn, Rook, Queen:
			return true
		case Bishop, Knight:
			minors++
		}
	}
	return minors >= 2
}

// TimeoutResult decides a flag fall. The flagged side loses — unless their
// opponent could not have mated them anyway, in which case it is a draw.
//
// Skipping that second clause produces a result that is obviously wrong the
// first time a player with a bare king wins on time.
func TimeoutResult(p Position, flagged Color) (Result, Termination) {
	if !HasMatingMaterial(p, flagged.Opposite()) {
		return Draw, TimeoutVsInsufficientMaterial
	}
	if flagged == White {
		return BlackWins, Timeout
	}
	return WhiteWins, Timeout
}

// ResignResult decides a resignation: the resigning side loses, always.
func ResignResult(resigned Color) (Result, Termination) {
	if resigned == White {
		return BlackWins, Resignation
	}
	return WhiteWins, Resignation
}
