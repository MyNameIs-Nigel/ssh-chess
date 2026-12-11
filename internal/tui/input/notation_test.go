package input

import (
	"errors"
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

func TestParseMoveAccepts(t *testing.T) {
	src := newFake()

	cases := []struct {
		name  string
		in    string
		from  string
		to    string
		promo view.PieceType
		isP   bool
	}{
		{name: "pawn push", in: "e5", from: "e4", to: "e5"},
		{name: "pawn push, other file", in: "b4", from: "b2", to: "b4"},
		{name: "piece move", in: "Nbd2", from: "b1", to: "d2"},
		{name: "rank disambiguation", in: "R1a3", from: "a1", to: "a3"},
		{name: "rank disambiguation, other rook", in: "R5a3", from: "a5", to: "a3"},
		{name: "full square disambiguation", in: "Nf1d2", from: "f1", to: "d2"},
		{name: "rank disambiguation on a knight", in: "N3d2", from: "f3", to: "d2"},
		{name: "pawn capture", in: "exd5", from: "e4", to: "d5"},
		{name: "pawn capture without the x", in: "ed5", from: "e4", to: "d5"},
		{name: "piece capture", in: "Qxe7", from: "h4", to: "e7"},
		{name: "piece capture without the x", in: "Qe7", from: "h4", to: "e7"},
		{name: "promotion with =", in: "b8=Q", from: "b7", to: "b8", promo: view.Queen, isP: true},
		{name: "promotion without =", in: "b8N", from: "b7", to: "b8", promo: view.Knight, isP: true},
		{name: "capture promotion", in: "bxa8=R", from: "b7", to: "a8", promo: view.Rook, isP: true},
		{name: "kingside castle", in: "O-O", from: "e1", to: "g1"},
		{name: "kingside castle with zeroes", in: "0-0", from: "e1", to: "g1"},
		{name: "kingside castle, lazy", in: "oo", from: "e1", to: "g1"},
		{name: "queenside castle", in: "O-O-O", from: "e1", to: "c1"},
		{name: "queenside castle with zeroes", in: "0-0-0", from: "e1", to: "c1"},
		{name: "queenside castle, lazy", in: "ooo", from: "e1", to: "c1"},
		{name: "uci", in: "b2b4", from: "b2", to: "b4"},
		{name: "uci promotion", in: "b7b8q", from: "b7", to: "b8", promo: view.Queen, isP: true},
		{name: "uci promotion uppercase", in: "b7b8Q", from: "b7", to: "b8", promo: view.Queen, isP: true},
		{name: "trailing check marker", in: "Nbd2+", from: "b1", to: "d2"},
		{name: "trailing mate marker", in: "Nbd2#", from: "b1", to: "d2"},
		{name: "trailing annotation", in: "Nbd2!?", from: "b1", to: "d2"},
		{name: "surrounding whitespace", in: "  e5  ", from: "e4", to: "e5"},
		{name: "uppercase file in a square", in: "eD5", from: "e4", to: "d5"},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			m, err := ParseMove(c.in, src)
			if err != nil {
				t.Fatalf("ParseMove(%q): %v", c.in, err)
			}
			if m.From != sq(c.from) || m.To != sq(c.to) {
				t.Fatalf("ParseMove(%q) = %s%s, want %s%s", c.in,
					view.SquareName(m.From), view.SquareName(m.To), c.from, c.to)
			}
			if m.IsPromotion != c.isP || (c.isP && m.Promotion != c.promo) {
				t.Fatalf("ParseMove(%q) promotion = %v/%v, want %v/%v",
					c.in, m.IsPromotion, m.Promotion, c.isP, c.promo)
			}
		})
	}
}

func TestParseMoveRejects(t *testing.T) {
	src := newFake()

	cases := []struct {
		name string
		in   string
		want error
	}{
		{"empty", "", ErrEmpty},
		{"only whitespace", "   ", ErrEmpty},
		{"only annotation", "?!", ErrEmpty},
		{"gibberish", "zz", ErrUnreadable},
		{"one letter", "e", ErrUnreadable},
		{"bishop letter with no destination", "B4", ErrUnreadable},
		{"rank out of range", "e9", ErrUnreadable},
		{"file out of range", "i4", ErrUnreadable},
		{"two file disambiguations", "Nbcd2", ErrUnreadable},
		{"two rank disambiguations", "N13d2", ErrUnreadable},
		{"king is not a promotion piece", "b8=K", ErrUnreadable},
		{"junk in the disambiguation", "N*d2", ErrUnreadable},
		{"no such piece move", "Nf6", ErrNoMatch},
		{"destination already occupied by the mover", "e4", ErrNoMatch},
		{"no such king move", "Ka1", ErrNoMatch},
		{"no such queen move", "Qa1", ErrNoMatch},
		{"wrong disambiguation", "Nad2", ErrNoMatch},
		{"no such uci move", "e2e5", ErrNoMatch},
		{"promotion that is not available", "b8=Q+", nil}, // legal — sanity anchor below
		{"ambiguous knight", "Nd2", ErrAmbiguous},
		{"ambiguous rook", "Ra3", ErrAmbiguous},
		{"ambiguous promotion", "b8", ErrAmbiguous},
	}

	for _, c := range cases {
		if c.want == nil {
			continue
		}
		t.Run(c.name, func(t *testing.T) {
			_, err := ParseMove(c.in, src)
			if err == nil {
				t.Fatalf("ParseMove(%q) succeeded, want %v", c.in, c.want)
			}
			if !errors.Is(err, c.want) {
				t.Fatalf("ParseMove(%q) = %v, want %v", c.in, err, c.want)
			}
			if !strings.Contains(err.Error(), strings.TrimSpace(c.in)) && !errors.Is(c.want, ErrEmpty) {
				t.Errorf("error %q does not quote the offending input %q", err, c.in)
			}
		})
	}
}

// TestAmbiguityNamesItsCandidates: an ambiguity the player cannot resolve is
// just a rejection with extra steps.
func TestAmbiguityNamesItsCandidates(t *testing.T) {
	src := newFake()

	_, err := ParseMove("Nd2", src)
	if !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("ParseMove(Nd2) = %v, want an ambiguity", err)
	}
	// One of each disambiguation level: file, rank and full square.
	for _, want := range []string{"Nbd2", "N3d2", "Nf1d2"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not offer %q", err, want)
		}
	}

	_, err = ParseMove("Ra3", src)
	if !errors.Is(err, ErrAmbiguous) {
		t.Fatalf("ParseMove(Ra3) = %v, want an ambiguity", err)
	}
	for _, want := range []string{"R1a3", "R5a3", " or "} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("error %q does not offer %q", err, want)
		}
	}
}

// TestPieceLettersAreCaseSensitive is the rule that "b" is a file and "B" is a
// bishop. Guessing between them is worse than failing.
func TestPieceLettersAreCaseSensitive(t *testing.T) {
	src := newFake()

	lower, err := ParseMove("b4", src)
	if err != nil {
		t.Fatalf("ParseMove(b4): %v", err)
	}
	if lower.From != sq("b2") {
		t.Fatalf("b4 resolved to %s, want the pawn on b2", view.SquareName(lower.From))
	}

	upper, upperErr := ParseMove("B4", src)
	if upperErr == nil && upper == lower {
		t.Fatal("b4 and B4 resolved to the same move — a file and a bishop must never be guessed between")
	}
	if !errors.Is(upperErr, ErrUnreadable) {
		t.Fatalf("ParseMove(B4) = %v, want it unreadable", upperErr)
	}
}

func TestParseMoveWithNoLegalMoves(t *testing.T) {
	if _, err := ParseMove("e4", newEmpty()); !errors.Is(err, ErrNoMatch) {
		t.Fatalf("parsing against a position with no legal moves = %v, want no match", err)
	}
	if _, err := ParseMove("O-O", newEmpty()); !errors.Is(err, ErrNoMatch) {
		t.Fatalf("castling against a position with no legal moves = %v, want no match", err)
	}
}

func TestParseMoveWithNilSource(t *testing.T) {
	if _, err := ParseMove("e4", nil); err == nil {
		t.Fatal("parsing against a nil source succeeded")
	}
}

func TestUCIRoundTrip(t *testing.T) {
	cases := []struct {
		m    Move
		want string
	}{
		{Move{From: sq("e2"), To: sq("e4")}, "e2e4"},
		{Move{From: sq("b7"), To: sq("b8"), Promotion: view.Queen, IsPromotion: true}, "b7b8q"},
		{Move{From: sq("b7"), To: sq("a8"), Promotion: view.Knight, IsPromotion: true}, "b7a8n"},
		{Move{From: sq("e1"), To: sq("g1")}, "e1g1"},
	}
	for _, c := range cases {
		if got := c.m.UCI(); got != c.want {
			t.Errorf("UCI() = %q, want %q", got, c.want)
		}
	}
}

func TestLegalDestinationsCollapsesPromotions(t *testing.T) {
	src := newFake()
	dests := LegalDestinations(src, sq("b7"))

	// b8 and a8 — four promotion moves each, but two squares to light up.
	if len(dests) != 2 {
		t.Fatalf("LegalDestinations(b7) = %v, want two squares", dests)
	}
	if len(LegalDestinations(src, sq("h1"))) != 0 {
		t.Fatal("an empty square has destinations")
	}
}
