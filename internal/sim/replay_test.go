package sim

import (
	"encoding/json"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestApplyIsPure(t *testing.T) {
	g := NewGame(blitz3plus2, 1_000)
	before := g

	mv, err := ParseUCI(g.Position, "e2e4")
	if err != nil {
		t.Fatal(err)
	}
	next, err := Apply(g, mv, 3_000)
	if err != nil {
		t.Fatalf("Apply: %v", err)
	}

	if !reflect.DeepEqual(g, before) {
		t.Error("Apply mutated the game it was given")
	}
	if len(next.Moves) != 1 || UCI(next.Moves[0]) != "e2e4" {
		t.Errorf("moves = %v, want one e2e4", next.Moves)
	}
	if len(next.History) != 2 || next.History[1] != next.Position.Hash {
		t.Errorf("history = %v, want the start hash then the new one", next.History)
	}
	if next.Clock.WhiteMs != 180_000-2_000+2_000 {
		t.Errorf("white clock = %d, want two seconds spent and two given back", next.Clock.WhiteMs)
	}
	if next.Position.ToMove != Black {
		t.Error("Apply must hand the move over")
	}
}

// TestApplyDoesNotShareBackingArrays is the bug this design is built to
// prevent: two branches of the same game appending into one array would
// silently rewrite each other's move lists.
func TestApplyDoesNotShareBackingArrays(t *testing.T) {
	g := NewGame(untimed, 0)
	first, err := Apply(g, mustUCI(t, g.Position, "e2e4"), 0)
	if err != nil {
		t.Fatal(err)
	}
	branchA, err := Apply(first, mustUCI(t, first.Position, "e7e5"), 0)
	if err != nil {
		t.Fatal(err)
	}
	branchB, err := Apply(first, mustUCI(t, first.Position, "c7c5"), 0)
	if err != nil {
		t.Fatal(err)
	}
	if got := UCIList(branchA); got != "e2e4 e7e5" {
		t.Errorf("branch A = %q, want \"e2e4 e7e5\"", got)
	}
	if got := UCIList(branchB); got != "e2e4 c7c5" {
		t.Errorf("branch B = %q, want \"e2e4 c7c5\"", got)
	}
	if got := UCIList(first); got != "e2e4" {
		t.Errorf("the parent = %q, want \"e2e4\"", got)
	}
}

func TestApplyRejectsIllegalMoves(t *testing.T) {
	g := NewGame(untimed, 0)
	bad := Move{From: 12, To: 36, Promotion: NoPiece} // e2e5
	next, err := Apply(g, bad, 0)
	if err == nil {
		t.Fatal("Apply must reject an illegal move")
	}
	if !reflect.DeepEqual(next, g) {
		t.Error("a rejected move must leave the game untouched")
	}
}

// TestReplayReproducesTheGame is the storage guarantee from
// 01-multiplayer-first-architecture.md, tested directly: the move list really
// is the save, because replaying it rebuilds the game bit for bit.
func TestReplayReproducesTheGame(t *testing.T) {
	for _, tc := range []struct{ name, moves string }{
		{"an empty game", ""},
		{"one move", "e2e4"},
		{"a short game", "e2e4 e7e5 g1f3 b8c6 f1b5 a7a6"},
		{"castling and en passant", "e2e4 e7e6 g1f3 d7d5 f1e2 d5e4 e1g1 e4f3 e2f3"},
		{"a promotion", "e2e4 d7d5 e4d5 d8d5 b1c3 d5a5 d2d4 c7c6 g1f3 c8g4"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGame(blitz3plus2, 0)
			for _, tok := range strings.Fields(tc.moves) {
				mv, err := ParseUCI(g.Position, tok)
				if err != nil {
					t.Fatalf("%s: %v", tok, err)
				}
				if g, err = Apply(g, mv, 0); err != nil {
					t.Fatalf("%s: %v", tok, err)
				}
			}
			back, err := Replay(g.Start, UCIList(g), blitz3plus2)
			if err != nil {
				t.Fatalf("Replay: %v", err)
			}
			if !reflect.DeepEqual(back, g) {
				t.Errorf("replayed game differs\n got %s\nwant %s", FEN(back.Position), FEN(g.Position))
			}
		})
	}
}

func TestReplayRejectsABadMoveList(t *testing.T) {
	for _, tc := range []struct{ name, moves string }{
		{"nonsense token", "e2e4 zzzz"},
		{"illegal move", "e2e4 e7e5 e2e4"},
		{"truncated", "e2e4 e7"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := Replay(StartPosition(), tc.moves, untimed); err == nil {
				t.Errorf("Replay(%q) must fail", tc.moves)
			}
		})
	}
}

func TestReplayRestoresTheStoredClock(t *testing.T) {
	g, err := Replay(StartPosition(), "e2e4 e7e5", blitz3plus2)
	if err != nil {
		t.Fatal(err)
	}
	stored := Clock{InitialMs: 180_000, IncrementMs: 2_000, WhiteMs: 91_000, BlackMs: 64_500, TurnStartedAtMs: 1_700_000_000_000}
	restored := g.WithClock(stored)
	if restored.Clock != stored {
		t.Errorf("WithClock = %+v, want %+v", restored.Clock, stored)
	}
	if !reflect.DeepEqual(restored.Moves, g.Moves) || restored.Position != g.Position {
		t.Error("WithClock must change nothing but the clock")
	}
}

func TestPositionsWalksTheGame(t *testing.T) {
	g, err := Replay(StartPosition(), "e2e4 e7e5 g1f3", untimed)
	if err != nil {
		t.Fatal(err)
	}
	got := Positions(g)
	if len(got) != 4 {
		t.Fatalf("Positions returned %d frames, want 4", len(got))
	}
	if got[0] != g.Start || got[3] != g.Position {
		t.Error("Positions must start at the start and end at the current position")
	}
}

func TestUCIListIsTheSerialisedForm(t *testing.T) {
	g, err := Replay(StartPosition(), "e2e4 e7e5 g1f3", untimed)
	if err != nil {
		t.Fatal(err)
	}
	if got := UCIList(g); got != "e2e4 e7e5 g1f3" {
		t.Errorf("UCIList = %q", got)
	}
	if got := UCIList(NewGame(untimed, 0)); got != "" {
		t.Errorf("an empty game serialises to %q, want the empty string", got)
	}
}

// golden is one recorded game: its start, its moves, and everything the engine
// must still derive from them. See testdata/golden/README.md.
type golden struct {
	Name        string   `json:"name"`
	Start       string   `json:"start"`
	TimeControl string   `json:"time_control"`
	Moves       string   `json:"moves"`
	EndFEN      string   `json:"end_fen"`
	Result      string   `json:"result"`
	Termination string   `json:"termination"`
	SAN         []string `json:"san"`
}

func loadGoldens(t *testing.T) []golden {
	t.Helper()
	paths, err := filepath.Glob("testdata/golden/*.json")
	if err != nil {
		t.Fatalf("glob goldens: %v", err)
	}
	out := make([]golden, 0, len(paths))
	for _, path := range paths {
		raw, err := os.ReadFile(path)
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		var g golden
		if err := json.Unmarshal(raw, &g); err != nil {
			t.Fatalf("parse %s: %v", path, err)
		}
		out = append(out, g)
	}
	return out
}

// TestGoldenReplays is the regression corpus: each recorded game must replay
// to exactly the same end position, result, termination and SAN it did when it
// was recorded. A movegen change that alters any of them changes stored games,
// which is a durability bug rather than only a gameplay one.
func TestGoldenReplays(t *testing.T) {
	goldens := loadGoldens(t)
	if len(goldens) < 12 {
		t.Fatalf("%d goldens, want at least 12", len(goldens))
	}
	seenTermination := map[string]bool{}
	for _, want := range goldens {
		t.Run(want.Name, func(t *testing.T) {
			start, err := ParseFEN(want.Start)
			if err != nil {
				t.Fatalf("start FEN: %v", err)
			}
			g, err := Replay(start, want.Moves, TimeControl{ID: want.TimeControl, Untimed: true})
			if err != nil {
				t.Fatalf("Replay: %v", err)
			}
			if got := FEN(g.Position); got != want.EndFEN {
				t.Errorf("end FEN\n got %q\nwant %q", got, want.EndFEN)
			}
			result, term, _ := Status(g)
			if got := result.String(); got != want.Result {
				t.Errorf("result = %q, want %q", got, want.Result)
			}
			if got := term.String(); got != want.Termination {
				t.Errorf("termination = %q, want %q", got, want.Termination)
			}
			if got := SANList(g); !reflect.DeepEqual(got, want.SAN) {
				t.Errorf("SAN\n got %v\nwant %v", got, want.SAN)
			}
			if got := UCIList(g); got != want.Moves {
				t.Errorf("UCI list\n got %q\nwant %q", got, want.Moves)
			}
			seenTermination[want.Termination] = true
		})
	}
	for _, want := range []string{"checkmate", "stalemate", "threefold", "fifty-move", "insufficient"} {
		if !seenTermination[want] {
			t.Errorf("no golden ends in %q", want)
		}
	}
}

// TestScholarsMateAgainstTheDocumentedEndFEN is the one golden whose expected
// end position is transcribed from tests/01 rather than recorded from this
// engine, so at least one entry in the corpus is verified from the outside.
func TestScholarsMateAgainstTheDocumentedEndFEN(t *testing.T) {
	g, err := Replay(StartPosition(), "e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7", untimed)
	if err != nil {
		t.Fatal(err)
	}
	const want = "r1bqkb1r/pppp1Qpp/2n2n2/4p3/2B1P3/8/PPPP1PPP/RNB1K1NR b KQkq - 0 4"
	if got := FEN(g.Position); got != want {
		t.Errorf("end FEN\n got %q\nwant %q", got, want)
	}
	result, term, over := Status(g)
	if !over || result != WhiteWins || term != Checkmate {
		t.Errorf("Status = %v/%v/%v, want white wins by checkmate", result, term, over)
	}
}

func BenchmarkReplay80Ply(b *testing.B) {
	// The resume, reconnect and spectator-join path. If it ever costs
	// milliseconds, something has gone wrong.
	g := NewGame(untimed, 0)
	state := uint64(7)
	for ply := 0; ply < 80; ply++ {
		moves := LegalMoves(g.Position)
		if len(moves) == 0 {
			break
		}
		g, _ = Apply(g, moves[int(splitmix64(&state)%uint64(len(moves)))], 0)
	}
	list := UCIList(g)
	start := g.Start
	b.ReportAllocs()
	for b.Loop() {
		if _, err := Replay(start, list, untimed); err != nil {
			b.Fatal(err)
		}
	}
}

func mustUCI(t *testing.T, p Position, s string) Move {
	t.Helper()
	mv, err := ParseUCI(p, s)
	if err != nil {
		t.Fatalf("ParseUCI(%q): %v", s, err)
	}
	return mv
}
