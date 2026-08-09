package sim

import "testing"

func gameFrom(t *testing.T, fen, uciList string) Game {
	t.Helper()
	g, err := Replay(MustParseFEN(fen), uciList, untimed)
	if err != nil {
		t.Fatalf("replay %q from %s: %v", uciList, fen, err)
	}
	return g
}

func TestStatusCheckmate(t *testing.T) {
	// Fool's mate: the fastest checkmate there is.
	g := gameFrom(t, StartFEN, "f2f3 e7e5 g2g4 d8h4")
	result, term, over := Status(g)
	if !over || result != BlackWins || term != Checkmate {
		t.Fatalf("Status = %v/%v/%v, want black wins by checkmate", result, term, over)
	}
	if got := SANList(g)[3]; got != "Qh4#" {
		t.Errorf("mating move renders as %q, want Qh4#", got)
	}
}

func TestStatusStalemate(t *testing.T) {
	// Black king h8, white queen f7, white king g6: every square is covered
	// and the king is not in check.
	g := gameFrom(t, "7k/5Q2/6K1/8/8/8/8/8 b - - 0 1", "")
	result, term, over := Status(g)
	if !over || result != Draw || term != Stalemate {
		t.Fatalf("Status = %v/%v/%v, want a draw by stalemate", result, term, over)
	}
}

func TestStatusOngoing(t *testing.T) {
	g := NewGame(untimed, 0)
	if result, term, over := Status(g); over {
		t.Fatalf("the start position is not over, got %v/%v", result, term)
	}
}

func TestStatusInsufficientMaterial(t *testing.T) {
	for _, tc := range []struct {
		name string
		fen  string
		want bool
	}{
		{"bare kings", "4k3/8/8/8/8/8/8/4K3 w - - 0 1", true},
		{"king and bishop", "4k3/8/8/8/8/8/8/2B1K3 w - - 0 1", true},
		{"king and knight", "4k3/8/8/8/8/8/8/2N1K3 w - - 0 1", true},
		// c1 and d8 are both dark; c8 is light.
		{"bishops on the same colour", "3bk3/8/8/8/8/8/8/2B1K3 w - - 0 1", true},
		{"bishops on opposite colours", "2b1k3/8/8/8/8/8/8/2B1K3 w - - 0 1", false},
		{"two knights against a bare king", "4k3/8/8/8/8/8/8/1N2K1N1 w - - 0 1", false},
		{"a pawn is always enough", "4k3/8/8/8/8/8/4P3/4K3 w - - 0 1", false},
		{"a rook is always enough", "4k3/8/8/8/8/8/8/R3K3 w - - 0 1", false},
		{"king and bishop against king and knight", "2b1k3/8/8/8/8/8/8/2N1K3 w - - 0 1", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := MustParseFEN(tc.fen)
			if got := IsInsufficientMaterial(p); got != tc.want {
				t.Errorf("IsInsufficientMaterial = %v, want %v", got, tc.want)
			}
			result, term, over := Status(gameFrom(t, tc.fen, ""))
			if tc.want && (!over || result != Draw || term != InsufficientMaterial) {
				t.Errorf("Status = %v/%v/%v, want an automatic draw", result, term, over)
			}
		})
	}
}

func TestThreefoldIsClaimableAtThreeAndAutomaticAtFive(t *testing.T) {
	// Knights out and back is a four-ply cycle that restores the position
	// exactly — same men, same rights, no en-passant target.
	const cycle = "g1f3 g8f6 f3g1 f6g8 "
	for _, tc := range []struct {
		name      string
		cycles    int
		wantCount int
		claimable bool
		automatic bool
	}{
		{"the position has occurred once", 0, 1, false, false},
		{"twice", 1, 2, false, false},
		{"three times: claimable", 2, 3, true, false},
		{"four times", 3, 4, true, false},
		{"five times: automatic", 4, 5, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			uci := ""
			for i := 0; i < tc.cycles; i++ {
				uci += cycle
			}
			g := gameFrom(t, StartFEN, uci)
			if got := RepetitionCount(g); got != tc.wantCount {
				t.Errorf("RepetitionCount = %d, want %d", got, tc.wantCount)
			}
			if got := CanClaimThreefold(g); got != tc.claimable {
				t.Errorf("CanClaimThreefold = %v, want %v", got, tc.claimable)
			}
			result, term, over := Status(g)
			if over != tc.automatic {
				t.Fatalf("Status over = %v, want %v (%v/%v)", over, tc.automatic, result, term)
			}
			if tc.automatic && (result != Draw || term != ThreefoldRepetition) {
				t.Errorf("Status = %v/%v, want a draw by repetition", result, term)
			}
		})
	}
}

func TestRepetitionDistinguishesCastlingRights(t *testing.T) {
	// Rook out and back looks like the same position but is not: the right to
	// castle has gone. Counting it as a repetition would draw games that are
	// not drawn.
	g := gameFrom(t, "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "a1b1 a8b8 b1a1 b8a8")
	if got := RepetitionCount(g); got != 1 {
		t.Errorf("RepetitionCount = %d, want 1 — the castling rights changed", got)
	}
}

func TestFiftyMoveIsClaimableAtFiftyAndAutomaticAtSeventyFive(t *testing.T) {
	// The counter is set directly: reaching 150 plies of shuffling by playing
	// them would trip the repetition rule first, and the rule under test is
	// the halfmove threshold, not how the position got there.
	for _, tc := range []struct {
		name      string
		halfMove  int
		claimable bool
		automatic bool
	}{
		{"99 plies", 99, false, false},
		{"100 plies: claimable", 100, true, false},
		{"149 plies", 149, true, false},
		{"150 plies: automatic", 150, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			g := NewGame(untimed, 0)
			g.Position.HalfMove = tc.halfMove
			if got := CanClaimFiftyMove(g); got != tc.claimable {
				t.Errorf("CanClaimFiftyMove = %v, want %v", got, tc.claimable)
			}
			result, term, over := Status(g)
			if over != tc.automatic {
				t.Fatalf("Status over = %v, want %v", over, tc.automatic)
			}
			if tc.automatic && (result != Draw || term != FiftyMove) {
				t.Errorf("Status = %v/%v, want a draw by the fifty-move rule", result, term)
			}
		})
	}
}

func TestHalfMoveClockResetsOnlyOnPawnMovesAndCaptures(t *testing.T) {
	p := MustParseFEN("4k3/8/8/3p4/4P3/8/8/4K3 w - - 7 20")
	for _, tc := range []struct {
		uci  string
		want int
	}{
		{"e1e2", 8}, // a quiet king move increments
		{"e4e5", 0}, // a pawn push resets
		{"e4d5", 0}, // a capture resets
	} {
		mv, err := ParseUCI(p, tc.uci)
		if err != nil {
			t.Fatalf("%s: %v", tc.uci, err)
		}
		if got := makeMove(p, mv).HalfMove; got != tc.want {
			t.Errorf("after %s HalfMove = %d, want %d", tc.uci, got, tc.want)
		}
	}
}

func TestTimeoutResult(t *testing.T) {
	for _, tc := range []struct {
		name     string
		fen      string
		flagged  Color
		wantRes  Result
		wantTerm Termination
	}{
		{
			"an opponent with mating material wins",
			"4k3/8/8/8/8/8/8/R3K3 b - - 0 1", Black, WhiteWins, Timeout,
		},
		{
			"the flagged side loses whichever colour it is",
			"4k3/8/8/8/8/8/8/r3K3 w - - 0 1", White, BlackWins, Timeout,
		},
		{
			"a bare king cannot win on time",
			"4k3/8/8/8/8/8/8/4K3 b - - 0 1", Black, Draw, TimeoutVsInsufficientMaterial,
		},
		{
			"nor can a king and one knight",
			"4k3/8/8/8/8/8/8/1N2K3 b - - 0 1", Black, Draw, TimeoutVsInsufficientMaterial,
		},
		{
			"nor can a king and one bishop",
			"4k3/8/8/8/8/8/8/2B1K3 b - - 0 1", Black, Draw, TimeoutVsInsufficientMaterial,
		},
		{
			"two knights can, because a helpmate exists",
			"4k3/8/8/8/8/8/8/1N2K1N1 b - - 0 1", Black, WhiteWins, Timeout,
		},
		{
			"a single pawn can, because it promotes",
			"4k3/8/8/8/8/8/4P3/4K3 b - - 0 1", Black, WhiteWins, Timeout,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, term := TimeoutResult(MustParseFEN(tc.fen), tc.flagged)
			if res != tc.wantRes || term != tc.wantTerm {
				t.Errorf("TimeoutResult = %v/%v, want %v/%v", res, term, tc.wantRes, tc.wantTerm)
			}
		})
	}
}

func TestResignResult(t *testing.T) {
	if res, term := ResignResult(White); res != BlackWins || term != Resignation {
		t.Errorf("white resigning = %v/%v, want black wins by resignation", res, term)
	}
	if res, term := ResignResult(Black); res != WhiteWins || term != Resignation {
		t.Errorf("black resigning = %v/%v, want white wins by resignation", res, term)
	}
}

// TestTerminationStringsRoundTrip pins the persisted spellings: they reach
// SQLite and PGN, so changing one is a data migration.
func TestTerminationStringsRoundTrip(t *testing.T) {
	all := []Termination{
		Checkmate, Stalemate, Timeout, Resignation, Agreement,
		ThreefoldRepetition, FiftyMove, InsufficientMaterial,
		TimeoutVsInsufficientMaterial, Abandoned,
	}
	seen := map[string]bool{}
	for _, term := range all {
		s := term.String()
		if s == "" {
			t.Errorf("Termination(%d) has no name", term)
		}
		if seen[s] {
			t.Errorf("two terminations share the name %q", s)
		}
		seen[s] = true
		got, ok := ParseTermination(s)
		if !ok || got != term {
			t.Errorf("ParseTermination(%q) = %v, %v; want %v", s, got, ok, term)
		}
	}
	if _, ok := ParseTermination("nonsense"); ok {
		t.Error("ParseTermination accepted an unknown name")
	}
}

func TestResultStringsRoundTrip(t *testing.T) {
	for _, tc := range []struct {
		result Result
		want   string
	}{
		{WhiteWins, "1-0"},
		{BlackWins, "0-1"},
		{Draw, "1/2-1/2"},
		{ResultOngoing, "*"},
	} {
		if got := tc.result.String(); got != tc.want {
			t.Errorf("Result(%d) = %q, want %q", tc.result, got, tc.want)
		}
		got, ok := ParseResult(tc.want)
		if !ok || got != tc.result {
			t.Errorf("ParseResult(%q) = %v, %v", tc.want, got, ok)
		}
	}
	if _, ok := ParseResult("2-0"); ok {
		t.Error("ParseResult accepted a nonsense tag")
	}
}
