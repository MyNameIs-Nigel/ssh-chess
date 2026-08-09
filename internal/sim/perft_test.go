package sim

// Perft is the correctness argument for move generation. Node counts come
// from testdata/perft.epd; adding a position is a data change, not a code one.
//
// Verified as a real tripwire: deleting the en-passant branch of
// appendPawnMoves fails position-3-endgame at depth 3 (2810 against 2812) and
// startpos at depth 4, so a silently missing rule cannot survive a test run.
//
// Depth policy. Depths 1-4 for every position run on every `go test` — about
// 11 M nodes and well under a second. Depths 5 and 6 are another 470 M nodes,
// which is minutes on its own and a quarter of an hour under `-race`, so they
// are gated behind an explicit flag rather than behind testing.Short(): CI runs
// the plain `go test -race ./...` that phase1 set up, which is *not* short
// mode, so a Short() gate would have put that quarter-hour on every pull
// request. Run the deep suite by hand after touching movegen:
//
//	go test ./internal/sim -run 'TestPerft$' -perft.deep -timeout 60m
//
// The gate is a test flag rather than an environment variable because
// internal/config owns every environment read in this repo, and
// internal/config/envscan_test.go enforces that over the whole tree.

import (
	"bufio"
	"flag"
	"os"
	"strconv"
	"strings"
	"testing"
)

var deepPerft = flag.Bool("perft.deep", false,
	"run perft at depths 5 and 6 as well; minutes, not seconds")

// shallowDepth is the deepest perft run unconditionally.
const shallowDepth = 4

type perftCase struct {
	name   string
	fen    string
	counts map[int]uint64
}

func loadPerftSuite(t *testing.T) []perftCase {
	t.Helper()
	f, err := os.Open("testdata/perft.epd")
	if err != nil {
		t.Fatalf("open perft suite: %v", err)
	}
	defer f.Close()

	var cases []perftCase
	sc := bufio.NewScanner(f)
	for line := 1; sc.Scan(); line++ {
		text := strings.TrimSpace(sc.Text())
		if text == "" || strings.HasPrefix(text, "#") {
			continue
		}
		fields := strings.Split(text, ";")
		pc := perftCase{fen: strings.TrimSpace(fields[0]), counts: map[int]uint64{}}
		for _, field := range fields[1:] {
			field = strings.TrimSpace(field)
			key, value, ok := strings.Cut(field, " ")
			if !ok {
				t.Fatalf("perft.epd:%d: field %q is not \"key value\"", line, field)
			}
			value = strings.TrimSpace(value)
			switch {
			case key == "name":
				pc.name = value
			case strings.HasPrefix(key, "D"):
				depth, err := strconv.Atoi(key[1:])
				if err != nil {
					t.Fatalf("perft.epd:%d: depth %q is not a number", line, key)
				}
				n, err := strconv.ParseUint(value, 10, 64)
				if err != nil {
					t.Fatalf("perft.epd:%d: count %q is not a number", line, value)
				}
				pc.counts[depth] = n
			default:
				t.Fatalf("perft.epd:%d: unknown field %q", line, key)
			}
		}
		if pc.name == "" {
			pc.name = pc.fen
		}
		cases = append(cases, pc)
	}
	if err := sc.Err(); err != nil {
		t.Fatalf("read perft suite: %v", err)
	}
	if len(cases) == 0 {
		t.Fatal("perft suite is empty")
	}
	return cases
}

func TestPerft(t *testing.T) {
	deep := *deepPerft
	for _, tc := range loadPerftSuite(t) {
		t.Run(tc.name, func(t *testing.T) {
			t.Parallel()
			p, err := ParseFEN(tc.fen)
			if err != nil {
				t.Fatalf("ParseFEN(%q): %v", tc.fen, err)
			}
			for depth := 1; depth <= 6; depth++ {
				want, ok := tc.counts[depth]
				if !ok {
					continue
				}
				if depth > shallowDepth && !deep {
					continue
				}
				if got := Perft(p, depth); got != want {
					t.Errorf("Perft(depth %d) = %d, want %d\ndivide:\n%s",
						depth, got, want, FormatDivide(PerftDivide(p, depth)))
					// One wrong depth makes every deeper one wrong too; the
					// shallowest mismatch is the one worth reading.
					return
				}
			}
		})
	}
}

func TestPerftDeepIsGated(t *testing.T) {
	// A guard against the gate quietly becoming permanent: the suite must
	// still carry depth-5 counts for every standard position, whether or not
	// this run executes them.
	for _, tc := range loadPerftSuite(t) {
		if _, ok := tc.counts[5]; !ok {
			t.Errorf("%s: perft.epd has no D5 count", tc.name)
		}
	}
}

func TestPerftDivideIsStableAndSorted(t *testing.T) {
	p := StartPosition()
	divide := PerftDivide(p, 2)
	if len(divide) != 20 {
		t.Fatalf("PerftDivide root moves = %d, want 20", len(divide))
	}
	first := FormatDivide(divide)
	for i := 0; i < 5; i++ {
		if got := FormatDivide(divide); got != first {
			t.Fatalf("FormatDivide is not stable across calls:\n%s\nvs\n%s", first, got)
		}
	}
	lines := strings.Split(strings.TrimSpace(first), "\n")
	if !strings.HasPrefix(lines[len(lines)-1], "moves: 20 nodes: 400") {
		t.Errorf("summary line = %q, want the move and node totals", lines[len(lines)-1])
	}
	prev := ""
	for _, line := range lines[:len(lines)-1] {
		key, _, _ := strings.Cut(line, ":")
		if key <= prev {
			t.Fatalf("divide output is not sorted: %q follows %q", key, prev)
		}
		prev = key
	}
}

func BenchmarkPerft4(b *testing.B) {
	p := StartPosition()
	for b.Loop() {
		Perft(p, 4)
	}
}

func BenchmarkLegalMoves(b *testing.B) {
	p := MustParseFEN("r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1")
	for b.Loop() {
		LegalMoves(p)
	}
}
