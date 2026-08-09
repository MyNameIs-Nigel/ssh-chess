package sim

// Fixture generation. Both generators here are tests rather than cmd/ tools so
// they can reach package internals and so a fixture lives next to the code
// that reads it. Both are skipped on an ordinary run — the fixtures are
// checked in, and a test that rewrites its own fixtures on every run cannot
// fail.
//
//	go test ./internal/sim -run TestGenerateFENCorpus -regen.corpus
//	go test ./internal/sim -run TestGenerateGoldens   -regen.golden
//
// The gates are test flags rather than environment variables because
// internal/config owns every environment read in this repo, and
// internal/config/envscan_test.go enforces that over the whole tree.

import (
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"
)

var (
	regenCorpus = flag.Bool("regen.corpus", false, "rewrite testdata/positions.fen")
	regenGolden = flag.Bool("regen.golden", false, "rewrite testdata/golden/*.json")
)

// handWrittenCorpus are positions chosen for a reason rather than stumbled
// into by a random walk: each one exercises something the round-trip tests
// would otherwise never see.
var handWrittenCorpus = []string{
	// Disambiguation. Three knights to f3 with two of them on the d-file, so
	// SAN needs a file hint for one and a rank hint for another.
	"4k3/8/8/6N1/3N4/8/3N4/4K3 w - - 0 1",
	// Three queens to e4: one needs a rank, one needs the whole square.
	"4k3/8/8/8/7Q/8/8/K3Q2Q w - - 0 1",
	// Rooks on the same file and the same rank.
	"4k3/8/8/8/8/R7/8/R3K2R w KQ - 0 1",
	// Two pawns able to take the same man.
	"4k3/8/8/4p3/3P1P2/8/8/4K3 w - - 0 1",
	// Two knights to the same square from the same rank.
	"4k3/8/8/8/1N3N2/8/8/4K3 w - - 0 1",

	// En-passant targets on both sides.
	"4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1",
	"4k3/8/8/8/3Pp3/8/8/4K3 b - d3 0 1",
	"rnbqkbnr/pp1ppppp/8/2p5/4P3/8/PPPP1PPP/RNBQKBNR w KQkq c6 0 2",
	// The en-passant pin along the rank.
	"8/8/8/8/k1pP3R/8/8/4K3 b - d3 0 1",

	// Partial castling rights, in every combination that is not all or none.
	"r3k2r/8/8/8/8/8/8/R3K2R w K - 0 1",
	"r3k2r/8/8/8/8/8/8/R3K2R w Q - 0 1",
	"r3k2r/8/8/8/8/8/8/R3K2R b k - 0 1",
	"r3k2r/8/8/8/8/8/8/R3K2R b q - 0 1",
	"r3k2r/8/8/8/8/8/8/R3K2R w KQk - 0 1",
	"r3k2r/8/8/8/8/8/8/R3K2R w Qkq - 0 1",
	"r3k2r/8/8/8/8/8/8/R3K2R w - - 0 1",

	// High counters, which is where a lazy parser drops a field.
	"8/8/8/4k3/8/4K3/8/8 w - - 99 150",
	"8/8/8/4k3/8/4K3/8/8 b - - 149 200",
	"8/8/8/4k3/8/4K3/8/8 w - - 0 999",

	// Promotions, quiet and capturing, for both colours.
	"1n2k3/2P5/8/8/8/8/8/4K3 w - - 0 1",
	"4k3/8/8/8/8/8/2p5/1N2K3 b - - 0 1",
	"r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq - 0 1",

	// The standard perft positions, so the round-trip corpus and the perft
	// corpus overlap.
	StartFEN,
	"r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1",
	"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
	"rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8",
	"r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10",

	// Sparse endgames: check, mate-in-one and near-stalemate shapes.
	"7k/5Q2/6K1/8/8/8/8/8 b - - 0 1",
	"8/8/8/8/8/5K2/6Q1/7k b - - 0 1",
	"4k3/8/4K3/8/8/8/8/7R w - - 0 1",
	"8/8/8/8/8/2k5/8/K1B5 w - - 0 1",
	"8/8/8/8/8/2k5/8/K1N5 w - - 0 1",
	"8/8/8/2b5/8/2k5/8/K1B5 w - - 0 1",
}

func TestGenerateFENCorpus(t *testing.T) {
	if !*regenCorpus {
		t.Skip("pass -regen.corpus to rewrite testdata/positions.fen")
	}

	seen := map[string]bool{}
	var out []string
	add := func(fen string) {
		p, err := ParseFEN(fen)
		if err != nil {
			t.Fatalf("hand-written corpus entry %q: %v", fen, err)
		}
		canonical := FEN(p)
		if seen[canonical] {
			return
		}
		seen[canonical] = true
		out = append(out, canonical)
	}

	for _, fen := range handWrittenCorpus {
		add(fen)
	}

	// Random legal walks, seeded so the corpus is reproducible. Sampling every
	// third ply across several independent games gives openings, middlegames
	// and endgames rather than 200 variations on move four.
	state := uint64(0xC0FFEE)
	for game := 0; game < 24; game++ {
		g := NewGame(untimed, 0)
		for ply := 0; ply < 90; ply++ {
			if _, _, over := Status(g); over {
				break
			}
			moves := LegalMoves(g.Position)
			mv := moves[int(splitmix64(&state)%uint64(len(moves)))]
			var err error
			if g, err = Apply(g, mv, 0); err != nil {
				t.Fatalf("random walk: %v", err)
			}
			if ply%3 == 0 {
				add(FEN(g.Position))
			}
		}
	}

	if len(out) < 200 {
		t.Fatalf("corpus has %d positions, want at least 200", len(out))
	}
	sort.Strings(out[len(handWrittenCorpus):])

	var b strings.Builder
	b.WriteString("# FEN round-trip corpus. One position per line; '#' starts a comment.\n")
	b.WriteString("#\n")
	b.WriteString("# Every line is canonical six-field FEN as this engine writes it, so\n")
	b.WriteString("# FEN(ParseFEN(line)) must be byte-identical to the line. The corpus also\n")
	b.WriteString("# drives the SAN and UCI round-trips over every legal move of every\n")
	b.WriteString("# position, which is what actually catches disambiguation bugs.\n")
	b.WriteString("#\n")
	b.WriteString("# The head of the file is hand-written: disambiguation shapes, en-passant\n")
	b.WriteString("# targets and pins, every partial castling-rights combination, high move\n")
	b.WriteString("# counters, promotions and the standard perft positions. The tail is a\n")
	b.WriteString("# seeded random legal walk.\n")
	b.WriteString("#\n")
	b.WriteString("# Regenerate with:\n")
	b.WriteString("#   go test ./internal/sim -run TestGenerateFENCorpus -regen.corpus\n")
	b.WriteString("# Add hand-written positions to handWrittenCorpus in gencorpus_test.go.\n")
	for _, fen := range out {
		b.WriteString(fen)
		b.WriteByte('\n')
	}
	if err := os.WriteFile("testdata/positions.fen", []byte(b.String()), 0o644); err != nil {
		t.Fatalf("write corpus: %v", err)
	}
	t.Logf("wrote %d positions to testdata/positions.fen", len(out))
}

// loadFENCorpus reads the checked-in corpus.
func loadFENCorpus(t *testing.T) []string {
	t.Helper()
	raw, err := os.ReadFile("testdata/positions.fen")
	if err != nil {
		t.Fatalf("read corpus: %v", err)
	}
	var out []string
	for _, line := range strings.Split(string(raw), "\n") {
		line = strings.TrimRight(line, "\r")
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	if len(out) < 200 {
		t.Fatalf("corpus has %d positions, want at least 200", len(out))
	}
	return out
}

// goldenSources are the recorded games, by their inputs only. Everything else
// in the JSON — end position, result, termination, SAN — is derived by the
// engine when the corpus is generated, which is what makes a golden a
// regression test: it pins today's behaviour so tomorrow's change has to
// justify itself.
//
// The one externally-verified entry is scholars-mate, whose end position is
// transcribed from docs/tests/01 and asserted separately in replay_test.go.
var goldenSources = []struct{ name, start, timeControl, moves string }{
	{"scholars-mate", StartFEN, "blitz-3-2", "e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7"},
	{"fools-mate", StartFEN, "bullet-1-0", "f2f3 e7e5 g2g4 d8h4"},
	{"stalemate-queen-and-king", "7k/5Q2/8/6K1/8/8/8/8 w - - 0 1", "untimed", "g5g6"},
	{"insufficient-material-bare-kings", "4k3/8/8/8/8/8/4r3/4K3 w - - 0 1", "untimed", "e1e2"},
	{"fivefold-repetition", StartFEN, "rapid-10-0", strings.TrimSpace(strings.Repeat("g1f3 g8f6 f3g1 f6g8 ", 4))},
	{"fifty-move-rule", "4k3/8/8/8/8/8/8/R3K3 w - - 149 100", "untimed", "a1a2"},
	{"castling-kingside-both-sides", StartFEN, "blitz-5-0", "e2e4 e7e5 g1f3 g8f6 f1c4 f8c5 e1g1 e8g8"},
	{"castling-queenside-both-sides", StartFEN, "blitz-5-0", "d2d4 d7d5 c1f4 c8f5 b1c3 b8c6 d1d2 d8d7 e1c1 e8c8"},
	{"en-passant", StartFEN, "blitz-3-2", "e2e4 a7a6 e4e5 d7d5 e5d6"},
	{"promotion-queen", "4k3/1P6/8/8/8/8/8/6K1 w - - 0 1", "untimed", "b7b8q"},
	{"promotion-rook", "4k3/1P6/8/8/8/8/8/6K1 w - - 0 1", "untimed", "b7b8r"},
	{"promotion-bishop", "4k3/1P6/8/8/8/8/8/6K1 w - - 0 1", "untimed", "b7b8b"},
	{"promotion-knight", "4k3/1P6/8/8/8/8/8/6K1 w - - 0 1", "untimed", "b7b8n"},
	{"capture-promotion-with-check", "1n2k3/2P5/8/8/8/8/8/6K1 w - - 0 1", "untimed", "c7b8q"},
}

func TestGenerateGoldens(t *testing.T) {
	if !*regenGolden {
		t.Skip("pass -regen.golden to rewrite testdata/golden/*.json")
	}

	type source struct{ name, start, timeControl, moves string }
	sources := make([]source, 0, len(goldenSources)+1)
	for _, s := range goldenSources {
		sources = append(sources, source(s))
	}
	sources = append(sources, source{"long-game-random-walk", StartFEN, "rapid-10-0", longRandomGame(t, 96)})

	for _, src := range sources {
		start, err := ParseFEN(src.start)
		if err != nil {
			t.Fatalf("%s: start FEN: %v", src.name, err)
		}
		g, err := Replay(start, src.moves, TimeControl{ID: src.timeControl, Untimed: true})
		if err != nil {
			t.Fatalf("%s: replay: %v", src.name, err)
		}
		result, term, _ := Status(g)
		rec := golden{
			Name:        src.name,
			Start:       FEN(start),
			TimeControl: src.timeControl,
			Moves:       UCIList(g),
			EndFEN:      FEN(g.Position),
			Result:      result.String(),
			Termination: term.String(),
			SAN:         SANList(g),
		}
		raw, err := json.MarshalIndent(rec, "", "  ")
		if err != nil {
			t.Fatalf("%s: marshal: %v", src.name, err)
		}
		path := filepath.Join("testdata", "golden", src.name+".json")
		if err := os.WriteFile(path, append(raw, '\n'), 0o644); err != nil {
			t.Fatalf("%s: write: %v", src.name, err)
		}
		t.Logf("wrote %s (%d plies, %s/%s)", path, len(g.Moves), rec.Result, rec.Termination)
	}
}

// longRandomGame plays a seeded random legal game of at least minPly plies, so
// the corpus has one entry long enough to shake out replay bugs that only show
// up deep into a game.
func longRandomGame(t *testing.T, minPly int) string {
	t.Helper()
	for seed := uint64(1); seed < 1000; seed++ {
		state := seed
		g := NewGame(untimed, 0)
		for ply := 0; ply < minPly; ply++ {
			if _, _, over := Status(g); over {
				break
			}
			moves := LegalMoves(g.Position)
			var err error
			if g, err = Apply(g, moves[int(splitmix64(&state)%uint64(len(moves)))], 0); err != nil {
				t.Fatalf("random walk: %v", err)
			}
		}
		if len(g.Moves) >= minPly {
			return UCIList(g)
		}
	}
	t.Fatalf("no seed produced a game of %d plies", minPly)
	return ""
}
