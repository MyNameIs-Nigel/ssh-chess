package native

import (
	"context"
	"slices"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

func gameFrom(t *testing.T, fen string) sim.Game {
	t.Helper()
	p, err := sim.ParseFEN(fen)
	if err != nil {
		t.Fatalf("ParseFEN(%q): %v", fen, err)
	}
	return sim.NewGameFrom(p, sim.TimeControl{Untimed: true}, 0)
}

// TestDeterminism is the hard requirement: same position, same depth, same
// seed, same move. A thousand runs, because the way this breaks is a map
// iteration or a sort that only occasionally reorders equal elements.
func TestDeterminism(t *testing.T) {
	// Two positions rather than a dozen, and depth 2 rather than 4: a
	// thousand runs of each is what makes this test worth having, and under
	// CI's -race every extra position costs the whole suite a minute.
	// TestDeterminismAtFullDepth covers the expensive end separately.
	for _, fen := range []string{
		sim.StartFEN,
		"8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1",
	} {
		g := gameFrom(t, fen)
		// Depth 2 for the thousand-run loop: the property under test is that
		// nothing about the answer varies between identical calls, and a
		// deeper search tests the same property more slowly.
		e := Engine{Depth: 2, Seed: 0xC0FFEE}
		want, err := e.Best(t.Context(), g)
		if err != nil {
			t.Fatalf("%s: %v", fen, err)
		}
		for i := 0; i < 1000; i++ {
			got, err := e.Best(t.Context(), g)
			if err != nil {
				t.Fatalf("%s run %d: %v", fen, i, err)
			}
			if got != want {
				t.Fatalf("%s run %d: %s, want %s — the search is not deterministic",
					fen, i, sim.UCI(got), sim.UCI(want))
			}
		}
	}
}

// TestDeterminismAtFullDepth is the same property at the depth the strongest
// fallback actually uses, over fewer runs because it is far more expensive.
func TestDeterminismAtFullDepth(t *testing.T) {
	g := gameFrom(t, "r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5Q2/PPPP1PPP/RNB1K1NR w KQkq - 4 4")
	e := Engine{Depth: 4, Seed: 0xBEEF}
	want, err := e.Best(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	for i := 0; i < 6; i++ {
		got, err := e.Best(t.Context(), g)
		if err != nil {
			t.Fatal(err)
		}
		if got != want {
			t.Fatalf("run %d: %s, want %s", i, sim.UCI(got), sim.UCI(want))
		}
	}
}

// TestDifferentSeedsCanDiffer: determinism must not have been bought by
// ignoring the seed altogether. Two seeds must disagree somewhere.
func TestDifferentSeedsCanDiffer(t *testing.T) {
	g := gameFrom(t, sim.StartFEN)
	seen := map[string]bool{}
	for seed := uint64(0); seed < 64; seed++ {
		mv, err := Engine{Depth: 1, Seed: seed}.Best(t.Context(), g)
		if err != nil {
			t.Fatal(err)
		}
		seen[sim.UCI(mv)] = true
	}
	if len(seen) < 2 {
		t.Errorf("64 seeds all produced %v; the seed is not reaching the tie-break", seen)
	}
}

// mateInOneFixtures are positions with a mate in one for the side to move.
// The test derives the mating moves rather than listing them, so a fixture
// that turns out not to be mate fails as a bad fixture rather than as an
// engine bug — which is exactly the confusion that cost time writing them.
var mateInOneFixtures = []string{
	"6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1",
	"6k1/5ppp/8/8/8/8/5PPP/1R4K1 w - - 0 1",
	"7k/5ppp/8/8/8/8/8/KR6 w - - 0 1",
	"k7/8/1K6/8/8/8/8/7R w - - 0 1",
	"7k/6pp/8/8/8/8/8/K5RQ w - - 0 1",
	"4k3/8/4K3/8/8/8/8/7R w - - 0 1",
	"3k4/8/3K4/8/8/8/8/7R w - - 0 1",
	"2k5/8/2K5/8/8/8/8/7R w - - 0 1",
	"5k2/8/5K2/8/8/8/8/R7 w - - 0 1",
	"6k1/8/6K1/8/8/8/8/R7 w - - 0 1",
	"k7/8/K7/8/8/8/8/7R w - - 0 1",
	"8/8/8/8/8/1k6/2q5/K7 b - - 0 1",
	"8/8/8/8/8/1K6/2Q5/k7 w - - 0 1",
	"7k/8/7K/8/8/8/8/R7 w - - 0 1",
	"1k6/1P6/1K6/8/8/8/8/7R w - - 0 1",
	"k7/7R/1K6/8/8/8/8/8 w - - 0 1",
	"6k1/5ppp/8/8/8/8/8/K2Q4 w - - 0 1",
	"3k4/8/3K4/8/8/8/8/R7 w - - 0 1",
	"1k6/8/1K6/8/8/8/8/7R w - - 0 1",
	"4k3/8/4K3/8/8/8/8/R7 w - - 0 1",
	"2k5/8/2K5/8/8/8/8/R7 w - - 0 1",
	"5k2/8/5K2/8/8/8/8/7R w - - 0 1",
}

// mateInOneMoves is every move in p that delivers immediate mate.
func mateInOneMoves(p sim.Position) []string {
	var out []string
	for _, mv := range sim.LegalMoves(p) {
		after := sim.Make(p, mv)
		if len(sim.LegalMoves(after)) == 0 && sim.InCheck(after) {
			out = append(out, sim.UCI(mv))
		}
	}
	return out
}

// TestFindsMateInOne is the floor for calling this a chess engine at all.
//
// It is also the test that caught the search's worst bug. Narrowing the root
// window made every losing move report a *bound* equal to the mate's score, so
// all twenty-odd moves joined the tie set and the seeded tie-break picked one
// at random. The engine found the mate and then threw it away.
func TestFindsMateInOne(t *testing.T) {
	if len(mateInOneFixtures) < 20 {
		t.Fatalf("only %d fixtures; the spec asks for 20", len(mateInOneFixtures))
	}
	for _, fen := range mateInOneFixtures {
		t.Run(fen, func(t *testing.T) {
			g := gameFrom(t, fen)
			want := mateInOneMoves(g.Position)
			if len(want) == 0 {
				t.Fatalf("bad fixture: %s has no mate in one", fen)
			}
			// Depth 2 is the shallowest that can see there is no reply.
			mv, err := Engine{Depth: 2, Seed: 1}.Best(t.Context(), g)
			if err != nil {
				t.Fatalf("%v", err)
			}
			if !slices.Contains(want, sim.UCI(mv)) {
				t.Errorf("played %s, want one of %v", sim.UCI(mv), want)
			}
		})
	}
}

// TestNeverHangsMateInOne, for both a clean engine and one that blunders every
// single move. A bot that loses on the spot is not a beginner, it is broken.
func TestNeverHangsMateInOne(t *testing.T) {
	// White to move. Several moves allow ...Qg2#/...Qb1#-style replies; at
	// least one does not.
	positions := []string{
		"r1b1k1nr/pppp1ppp/2n5/2b1p3/2B1P1q1/5P2/PPPP2PP/RNBQK1NR w KQkq - 0 1",
		"rnb1kbnr/pppp1ppp/8/4p3/6Pq/5P2/PPPPP2P/RNBQKBNR w KQkq - 0 1",
		"6k1/8/8/8/8/7q/8/6K1 w - - 0 1",
	}
	asserted := 0
	for _, blunder := range []int{0, 100} {
		for _, fen := range positions {
			g := gameFrom(t, fen)
			legal := sim.LegalMoves(g.Position)
			if len(withoutMateInOne(t.Context(), g.Position, legal)) == 0 {
				// Every move loses on the spot. There is nothing to demand of
				// the engine here — skip this position, not the whole test.
				continue
			}
			asserted++
			for seed := uint64(0); seed < 40; seed++ {
				e := Engine{Depth: 2, BlunderPct: blunder, Seed: seed}
				mv, err := e.Best(t.Context(), g)
				if err != nil {
					t.Fatalf("%s: %v", fen, err)
				}
				if allowsMateInOne(g.Position, mv) {
					t.Fatalf("blunder_pct %d, seed %d, %s: played %s, which allows mate in one",
						blunder, seed, fen, sim.UCI(mv))
				}
			}
		}
	}
	if asserted == 0 {
		t.Fatal("every fixture was hopeless; the test asserted nothing")
	}
	t.Logf("checked %d position/blunder combinations", asserted)
}

// TestBlunderActuallyBlunders: the safety net must not have turned the blunder
// off. At 100 % the engine must usually not play its best move.
func TestBlunderActuallyBlunders(t *testing.T) {
	g := gameFrom(t, "rnbqkbnr/ppp1pppp/8/3p4/4P3/8/PPPP1PPP/RNBQKBNR w KQkq d6 0 2")
	clean := Engine{Depth: 2, Seed: 1}
	best, err := clean.Best(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	differed := 0
	for seed := uint64(0); seed < 50; seed++ {
		mv, err := Engine{Depth: 2, BlunderPct: 100, Seed: seed}.Best(t.Context(), g)
		if err != nil {
			t.Fatal(err)
		}
		if mv != best {
			differed++
		}
	}
	if differed < 25 {
		t.Errorf("a bot blundering every move played its best move %d times in 50", 50-differed)
	}
}

func TestAlwaysReturnsALegalMove(t *testing.T) {
	for _, depth := range []int{0, 1, 2, 3} {
		for _, blunder := range []int{0, 50, 100} {
			g := gameFrom(t, sim.StartFEN)
			for ply := 0; ply < 10; ply++ {
				mv, err := Engine{Depth: depth, BlunderPct: blunder, Seed: uint64(ply)}.Best(t.Context(), g)
				if err != nil {
					t.Fatalf("depth %d blunder %d ply %d: %v", depth, blunder, ply, err)
				}
				next, err := sim.Apply(g, mv, 0)
				if err != nil {
					t.Fatalf("depth %d blunder %d ply %d: illegal move %s: %v",
						depth, blunder, ply, sim.UCI(mv), err)
				}
				g = next
			}
		}
	}
}

func TestNoLegalMovesIsAnError(t *testing.T) {
	// Black is checkmated; there is nothing to play.
	g := gameFrom(t, "6k1/5ppp/8/8/8/8/8/R5K1 b - - 0 1")
	g, err := sim.Replay(g.Start, "", sim.TimeControl{Untimed: true})
	if err != nil {
		t.Fatal(err)
	}
	mated := gameFrom(t, "R5k1/5ppp/8/8/8/8/8/6K1 b - - 0 1")
	if len(sim.LegalMoves(mated.Position)) != 0 {
		t.Skip("fixture is not actually mate")
	}
	if _, err := (Engine{Depth: 2, Seed: 1}).Best(t.Context(), mated); err == nil {
		t.Error("a position with no legal moves must be an error")
	}
}

// TestCancelledContextStillAnswers: a deadline changes how deep the search
// got, never whether it produced a legal move.
func TestCancelledContextStillAnswers(t *testing.T) {
	g := gameFrom(t, "r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5Q2/PPPP1PPP/RNB1K1NR w KQkq - 4 4")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	mv, err := Engine{Depth: 4, Seed: 7}.Best(ctx, g)
	if err != nil {
		t.Fatalf("a cancelled search must still answer: %v", err)
	}
	if _, err := sim.Apply(g, mv, 0); err != nil {
		t.Errorf("a cancelled search returned an illegal move %s: %v", sim.UCI(mv), err)
	}
}

func TestSearchRespectsADeadline(t *testing.T) {
	g := gameFrom(t, "r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5Q2/PPPP1PPP/RNB1K1NR w KQkq - 4 4")
	ctx, cancel := context.WithTimeout(context.Background(), 40*time.Millisecond)
	defer cancel()
	start := time.Now()
	if _, err := (Engine{Depth: 20, Seed: 1}).Best(ctx, g); err != nil {
		t.Fatalf("%v", err)
	}
	if elapsed := time.Since(start); elapsed > 3*time.Second {
		t.Errorf("a depth-20 search with a 40 ms deadline took %v", elapsed)
	}
}

func TestEvaluateIsFromWhitesPointOfView(t *testing.T) {
	// The start position is material-level. It is not *score*-level, because
	// mobility is counted for the side to move: twenty legal moves at two
	// centipawns each is a forty-point tempo bonus for White. That asymmetry
	// is intentional and small; what matters is that it is nowhere near a
	// pawn.
	even := sim.StartPosition()
	if score := Evaluate(even); score < 0 || score > 100 {
		t.Errorf("the start position evaluates to %d, want a small tempo edge for White", score)
	}

	whiteUpAQueen := sim.MustParseFEN("4k3/8/8/8/8/8/8/3QK3 w - - 0 1")
	if score := Evaluate(whiteUpAQueen); score < 500 {
		t.Errorf("white a queen up evaluates to %d, want a large positive score", score)
	}
	blackUpAQueen := sim.MustParseFEN("3qk3/8/8/8/8/8/8/4K3 w - - 0 1")
	if score := Evaluate(blackUpAQueen); score > -500 {
		t.Errorf("black a queen up evaluates to %d, want a large negative score", score)
	}
}

// TestPrefersTheFasterMate: without the ply term in the mate score, an engine
// with a forced mate dawdles because every mate scores the same.
func TestPrefersTheFasterMate(t *testing.T) {
	// Mate in one with the rook, or a slower win.
	g := gameFrom(t, "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1")
	mv, err := Engine{Depth: 3, Seed: 3}.Best(t.Context(), g)
	if err != nil {
		t.Fatal(err)
	}
	after := sim.Make(g.Position, mv)
	if !(len(sim.LegalMoves(after)) == 0 && sim.InCheck(after)) {
		t.Errorf("played %s instead of the mate in one", sim.UCI(mv))
	}
}

func BenchmarkBestDepth3(b *testing.B) {
	p := sim.MustParseFEN("r1bqkbnr/pppp1ppp/2n5/4p3/2B1P3/5Q2/PPPP1PPP/RNB1K1NR w KQkq - 4 4")
	g := sim.NewGameFrom(p, sim.TimeControl{Untimed: true}, 0)
	e := Engine{Depth: 3, Seed: 1}
	for b.Loop() {
		if _, err := e.Best(context.Background(), g); err != nil {
			b.Fatal(err)
		}
	}
}
