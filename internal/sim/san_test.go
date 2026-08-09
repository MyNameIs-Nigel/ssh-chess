package sim

import (
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// corpusSource adapts a Position to the interface phase1/04's notation parser
// asks the engine for. It is the same three methods the live game will
// implement in phase2/05, written here first so the round-trip test can prove
// the two halves agree before anything is wired together.
type corpusSource struct{ p Position }

func (s corpusSource) LegalMoves() []input.Move {
	moves := LegalMoves(s.p)
	out := make([]input.Move, len(moves))
	for i, mv := range moves {
		out[i] = toInputMove(mv)
	}
	return out
}

func (s corpusSource) PieceAt(sq int) (view.Piece, bool) {
	if !OnBoard(sq) {
		return view.Empty, false
	}
	pc := s.p.At(sq)
	if pc.IsEmpty() {
		return view.Empty, true
	}
	return view.NewPiece(view.PieceType(pc.Type), view.Color(pc.Color)), true
}

func (s corpusSource) SideToMove() view.Color { return view.Color(s.p.ToMove) }

func toInputMove(mv Move) input.Move {
	im := input.Move{From: mv.From, To: mv.To}
	if mv.IsPromotion() {
		im.Promotion = view.PieceType(mv.Promotion)
		im.IsPromotion = true
	}
	return im
}

func sanFor(t *testing.T, fen, uci string) string {
	t.Helper()
	p := MustParseFEN(fen)
	for _, mv := range LegalMoves(p) {
		if UCI(mv) == uci {
			return SAN(p, mv)
		}
	}
	t.Fatalf("%s is not legal in %s", uci, fen)
	return ""
}

func TestSAN(t *testing.T) {
	for _, tc := range []struct{ name, fen, uci, want string }{
		{"pawn push", StartFEN, "e2e4", "e4"},
		{"knight", StartFEN, "g1f3", "Nf3"},
		{"file disambiguation", "4k3/8/8/8/8/5N2/8/1N2K3 w - - 0 1", "b1d2", "Nbd2"},
		{"file disambiguation, other knight", "4k3/8/8/8/8/5N2/8/1N2K3 w - - 0 1", "f3d2", "Nfd2"},
		{"rank disambiguation", "4k3/8/8/R7/8/8/8/R3K3 w - - 0 1", "a1a3", "R1a3"},
		{"rank disambiguation, other rook", "4k3/8/8/R7/8/8/8/R3K3 w - - 0 1", "a5a3", "R5a3"},
		{"full-square disambiguation", "6k1/8/8/8/4Q2Q/8/8/K6Q w - - 0 1", "h4e1", "Qh4e1"},
		{"pawn capture", "rnbqkbnr/ppp1pppp/8/3p4/4P3/8/PPPP1PPP/RNBQKBNR w KQkq d6 0 2", "e4d5", "exd5"},
		{"piece capture", "4k3/8/8/8/4n3/8/3N4/4K3 w - - 0 1", "d2e4", "Nxe4"},
		{"promotion", "4k3/2P5/8/8/8/8/8/4K3 w - - 0 1", "c7c8q", "c8=Q+"},
		{"underpromotion", "4k3/2P5/8/8/8/8/8/4K3 w - - 0 1", "c7c8n", "c8=N"},
		{"capture promotion", "1n6/2P5/8/8/k7/8/8/4K3 w - - 0 1", "c7b8q", "cxb8=Q"},
		{"kingside castle", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "e1g1", "O-O"},
		{"queenside castle", "r3k2r/8/8/8/8/8/8/R3K2R w KQkq - 0 1", "e1c1", "O-O-O"},
		{"check", "4k3/8/8/8/8/8/8/4KR2 w - - 0 1", "f1f8", "Rf8+"},
		{"back-rank mate", "6k1/5ppp/8/8/8/8/8/R5K1 w - - 0 1", "a1a8", "Ra8#"},
		{"en passant", "4k3/8/8/3pP3/8/8/8/4K3 w - d6 0 1", "e5d6", "exd6"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := sanFor(t, tc.fen, tc.uci); got != tc.want {
				t.Errorf("SAN(%s) = %q, want %q", tc.uci, got, tc.want)
			}
		})
	}
}

// TestSANRoundTrip is the disambiguation test, and it is worth thousands of
// hand-written cases: for every legal move of every corpus position, the SAN
// the engine writes must be read back by phase1/04's parser as the very same
// move. A SAN that is ambiguous, over-qualified or mis-qualified fails here.
func TestSANRoundTrip(t *testing.T) {
	corpus := loadFENCorpus(t)
	moves := 0
	for _, fen := range corpus {
		p := MustParseFEN(fen)
		src := corpusSource{p}
		for _, mv := range LegalMoves(p) {
			moves++
			san := SAN(p, mv)
			got, err := input.ParseMove(san, src)
			if err != nil {
				t.Errorf("%s: ParseMove(%q) for %s: %v", fen, san, UCI(mv), err)
				continue
			}
			if want := toInputMove(mv); got != want {
				t.Errorf("%s: ParseMove(%q) = %v, want %v (%s)", fen, san, got, want, UCI(mv))
			}
		}
	}
	t.Logf("round-tripped %d moves over %d positions", moves, len(corpus))
	if moves < 5000 {
		t.Errorf("only %d moves exercised; the corpus is too thin to catch anything", moves)
	}
}

// TestUCIRoundTrip is the same idea for the persisted format.
func TestUCIRoundTrip(t *testing.T) {
	for _, fen := range loadFENCorpus(t) {
		p := MustParseFEN(fen)
		for _, mv := range LegalMoves(p) {
			got, err := ParseUCI(p, UCI(mv))
			if err != nil {
				t.Errorf("%s: ParseUCI(%q): %v", fen, UCI(mv), err)
				continue
			}
			if got != mv {
				t.Errorf("%s: ParseUCI(%q) = %+v, want %+v", fen, UCI(mv), got, mv)
			}
		}
	}
}

func TestParseUCIRejectsIllegalAndMalformed(t *testing.T) {
	p := StartPosition()
	for _, tc := range []struct{ name, in string }{
		{"empty", ""},
		{"too short", "e2e"},
		{"too long", "e2e4qq"},
		{"not squares", "zz99"},
		{"bad promotion piece", "e2e4k"},
		{"legal shape but illegal here", "e2e5"},
		{"promotion where none is possible", "e2e4q"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseUCI(p, tc.in); err == nil {
				t.Errorf("ParseUCI(%q) must fail", tc.in)
			}
		})
	}
}

func TestSANList(t *testing.T) {
	g, err := Replay(StartPosition(), "e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7", untimed)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	want := []string{"e4", "e5", "Bc4", "Nc6", "Qh5", "Nf6", "Qxf7#"}
	got := SANList(g)
	if len(got) != len(want) {
		t.Fatalf("SANList = %v, want %v", got, want)
	}
	for i := range want {
		if got[i] != want[i] {
			t.Errorf("ply %d = %q, want %q", i+1, got[i], want[i])
		}
	}
}
