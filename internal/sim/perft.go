package sim

import (
	"fmt"
	"sort"
	"strings"
)

// Perft counts the leaf nodes of the legal move tree to a given depth.
//
// It is the whole correctness argument for move generation: if the counts
// match the published ones for the six standard positions, the generator is
// right, and if they do not, nothing built on top of it is worth debugging.
func Perft(p Position, depth int) uint64 {
	if depth <= 0 {
		return 1
	}
	bufs := make([][]Move, depth+1)
	return perft(p, depth, bufs)
}

// perft reuses one move buffer per depth, so a run allocates a handful of
// slices in total rather than one per node.
func perft(p Position, depth int, bufs [][]Move) uint64 {
	moves := appendLegalMoves(bufs[depth][:0], p)
	bufs[depth] = moves
	if depth == 1 {
		return uint64(len(moves))
	}
	var n uint64
	for _, mv := range moves {
		n += perft(makeMove(p, mv), depth-1, bufs)
	}
	return n
}

// PerftDivide counts the subtree under each root move.
//
// This is the debugging tool, and it is not optional: when a total is wrong it
// is the only practical way to find where. Compare divides against a known-good
// engine and recurse into the first root move whose count differs.
func PerftDivide(p Position, depth int) map[string]uint64 {
	out := make(map[string]uint64)
	if depth <= 0 {
		return out
	}
	for _, mv := range LegalMoves(p) {
		out[UCI(mv)] = Perft(makeMove(p, mv), depth-1)
	}
	return out
}

// FormatDivide renders a divide in sorted, stable order, with the total on the
// last line. Go maps iterate randomly, so this is what a test failure prints.
func FormatDivide(divide map[string]uint64) string {
	keys := make([]string, 0, len(divide))
	var total uint64
	for k, v := range divide {
		keys = append(keys, k)
		total += v
	}
	sort.Strings(keys)
	var b strings.Builder
	for _, k := range keys {
		fmt.Fprintf(&b, "%s: %d\n", k, divide[k])
	}
	fmt.Fprintf(&b, "moves: %d nodes: %d\n", len(keys), total)
	return b.String()
}
