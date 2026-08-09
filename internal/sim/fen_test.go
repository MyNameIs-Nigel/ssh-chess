package sim

import (
	"strings"
	"testing"
)

// TestFENRoundTrip is byte-identical both ways over the whole corpus. FEN is
// how positions reach test fixtures, the gallery and every bug report, so a
// lossy field is a bug that hides other bugs.
func TestFENRoundTrip(t *testing.T) {
	for _, fen := range loadFENCorpus(t) {
		p, err := ParseFEN(fen)
		if err != nil {
			t.Errorf("ParseFEN(%q): %v", fen, err)
			continue
		}
		if got := FEN(p); got != fen {
			t.Errorf("FEN round trip:\n got %q\nwant %q", got, fen)
		}
	}
}

func TestFENParsesTheShortForm(t *testing.T) {
	// Published perft positions omit the two counters; they default to 0 and 1.
	p, err := ParseFEN("8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - -")
	if err != nil {
		t.Fatalf("short-form FEN: %v", err)
	}
	if p.HalfMove != 0 || p.FullMove != 1 {
		t.Errorf("counters = %d/%d, want 0/1", p.HalfMove, p.FullMove)
	}
	if got, want := FEN(p), "8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - - 0 1"; got != want {
		t.Errorf("FEN = %q, want the six-field form %q", got, want)
	}
}

func TestFENFields(t *testing.T) {
	p := MustParseFEN("rnbqkbnr/pp1ppppp/8/2p5/4P3/8/PPPP1PPP/RNBQKBNR w KQkq c6 3 17")
	if p.ToMove != White {
		t.Error("side to move")
	}
	if !p.Castling.Has(WhiteKingside | WhiteQueenside | BlackKingside | BlackQueenside) {
		t.Errorf("castling = %s", p.Castling)
	}
	if got := SquareName(p.EnPassant); got != "c6" {
		t.Errorf("ep target = %s, want c6", got)
	}
	if p.HalfMove != 3 || p.FullMove != 17 {
		t.Errorf("counters = %d/%d, want 3/17", p.HalfMove, p.FullMove)
	}
	if p.At(28).Type != Pawn || p.At(28).Color != White {
		t.Errorf("e4 holds %v, want a white pawn", p.At(28))
	}
	if p.Hash != ComputeHash(p) {
		t.Error("ParseFEN must set the Zobrist hash")
	}
}

func TestFENRejectsGarbage(t *testing.T) {
	for _, tc := range []struct{ name, fen string }{
		{"empty", ""},
		{"too few fields", "8/8/8/8/8/8/8/8 w"},
		{"seven ranks", "8/8/8/8/8/8/8 w - - 0 1"},
		{"short rank", "8/8/8/8/8/8/8/7 w - - 0 1"},
		{"long rank", "8/8/8/8/8/8/8/9 w - - 0 1"},
		{"unknown piece", "8/8/8/8/8/8/8/X7 w - - 0 1"},
		{"bad side", "8/8/8/8/8/8/8/8 x - - 0 1"},
		{"bad castling", "8/8/8/8/8/8/8/8 w KZ - 0 1"},
		{"bad ep", "8/8/8/8/8/8/8/8 w - z9 0 1"},
		{"bad halfmove", "8/8/8/8/8/8/8/8 w - - x 1"},
		{"zero fullmove", "8/8/8/8/8/8/8/8 w - - 0 0"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := ParseFEN(tc.fen); err == nil {
				t.Errorf("ParseFEN(%q) must fail", tc.fen)
			}
		})
	}
}

func TestFENCastlingField(t *testing.T) {
	for _, tc := range []struct {
		rights CastleRights
		want   string
	}{
		{0, "-"},
		{WhiteKingside, "K"},
		{WhiteQueenside, "Q"},
		{BlackKingside, "k"},
		{BlackQueenside, "q"},
		{WhiteKingside | BlackQueenside, "Kq"},
		{WhiteKingside | WhiteQueenside | BlackKingside | BlackQueenside, "KQkq"},
	} {
		if got := tc.rights.String(); got != tc.want {
			t.Errorf("CastleRights(%04b) = %q, want %q", tc.rights, got, tc.want)
		}
	}
}

func TestFENCorpusCoversTheAwkwardCases(t *testing.T) {
	corpus := strings.Join(loadFENCorpus(t), "\n")
	for _, want := range []struct{ name, needle string }{
		{"an en-passant target", " d6 "},
		{"a kingside-only right", " K "},
		{"a queenside-only right", " q "},
		{"a high halfmove counter", " 99 "},
		{"a high fullmove counter", " 999"},
	} {
		if !strings.Contains(corpus, want.needle) {
			t.Errorf("corpus is missing %s (%q)", want.name, want.needle)
		}
	}
}
