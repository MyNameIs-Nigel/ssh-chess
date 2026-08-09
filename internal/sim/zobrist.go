package sim

// Zobrist hashing, used for threefold repetition and as a cheap integrity
// check on incremental position updates.
//
// The key table is generated at init from a hard-coded splitmix64 seed rather
// than from math/rand, for the same reason everything else here is pure: the
// hashes end up in golden test data and in repetition decisions inside saved
// games, so they must be identical in every process, on every platform, in
// every release. Changing zobristSeed changes every stored golden — don't.
const zobristSeed uint64 = 0x9E3779B97F4A7C15

// splitmix64 is the reference SplitMix64 generator. It is deterministic and
// seeded; ../ssh-moonminer/internal/sim/rng.go uses the same one.
func splitmix64(state *uint64) uint64 {
	*state += 0x9E3779B97F4A7C15
	z := *state
	z = (z ^ (z >> 30)) * 0xBF58476D1CE4E5B9
	z = (z ^ (z >> 27)) * 0x94D049BB133111EB
	return z ^ (z >> 31)
}

type zobristTable struct {
	// pieces is indexed [color][type][square]. NoPiece has no key.
	pieces [2][6][64]uint64
	// side is mixed in when it is Black to move.
	side uint64
	// castle is indexed by the whole four-bit rights value.
	castle [16]uint64
	// ep is indexed by the file of the en-passant target square. The rank is
	// implied by the side to move, so it carries no information.
	ep [8]uint64
}

var zobrist = newZobristTable(zobristSeed)

func newZobristTable(seed uint64) *zobristTable {
	state := seed
	t := &zobristTable{}
	for c := range t.pieces {
		for pt := range t.pieces[c] {
			for sq := range t.pieces[c][pt] {
				t.pieces[c][pt][sq] = splitmix64(&state)
			}
		}
	}
	t.side = splitmix64(&state)
	for i := range t.castle {
		t.castle[i] = splitmix64(&state)
	}
	for i := range t.ep {
		t.ep[i] = splitmix64(&state)
	}
	return t
}

// pieceKey is the key for a man on a square, or 0 for an empty square.
func pieceKey(p Piece, sq int) uint64 {
	if p.IsEmpty() {
		return 0
	}
	return zobrist.pieces[p.Color][p.Type][sq]
}

// epKey is the key for an en-passant target, or 0 when there is none.
//
// The target is mixed in whenever it is set, not only when a capture is
// actually available. That matches how phase2/01 defines repetition ("same
// position, side to move, castling rights and en-passant target included")
// and how FEN is written, so a repetition decision and a FEN comparison can
// never disagree.
func epKey(ep int) uint64 {
	if !OnBoard(ep) {
		return 0
	}
	return zobrist.ep[FileOf(ep)]
}

// ComputeHash derives a position's Zobrist hash from scratch.
//
// makeMove maintains Position.Hash incrementally; this is the reference the
// incremental path is tested against after every ply of a perft walk.
func ComputeHash(p Position) uint64 {
	var h uint64
	for sq := range p.Squares {
		h ^= pieceKey(p.Squares[sq], sq)
	}
	if p.ToMove == Black {
		h ^= zobrist.side
	}
	h ^= zobrist.castle[p.Castling&0xF]
	h ^= epKey(p.EnPassant)
	return h
}
