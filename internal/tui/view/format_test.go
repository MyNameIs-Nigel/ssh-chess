package view

import "testing"

// TestFormatClock walks every boundary in the documented table. The values
// were chosen to sit either side of each format change, because an off-by-one
// here shows a player 0:01 when they have already flagged.
func TestFormatClock(t *testing.T) {
	cases := []struct {
		name    string
		ms      int64
		untimed bool
		ascii   bool
		want    string
	}{
		{"one hour exactly", 3600000, false, false, "1:00:00"},
		{"one hour and change", 3898000, false, false, "1:04:58"},
		{"one millisecond under an hour", 3599999, false, false, "59:59"},
		{"just under five minutes", 298000, false, false, "04:58"},
		{"ten seconds exactly", 10000, false, false, "00:10"},
		{"one millisecond under ten seconds", 9999, false, false, "0:09.9"},
		{"nine point four seconds", 9400, false, false, "0:09.4"},
		{"one second", 1000, false, false, "0:01.0"},
		{"one millisecond", 1, false, false, "0:00.0"},
		{"flagged", 0, false, false, "0:00"},
		{"past flagged", -5000, false, false, "0:00"},
		{"untimed", 0, true, false, "—:—"},
		{"untimed ascii", 0, true, true, "--:--"},
		{"untimed ignores the reading", 123456, true, false, "—:—"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := FormatClock(c.ms, c.untimed, c.ascii); got != c.want {
				t.Fatalf("FormatClock(%d, %v, %v) = %q, want %q", c.ms, c.untimed, c.ascii, got, c.want)
			}
		})
	}
}

// TestFormatClockTruncatesNeverRounds: a clock that rounds up has told the
// player they have time they do not have.
func TestFormatClockTruncates(t *testing.T) {
	if got := FormatClock(59999, false, false); got != "00:59" {
		t.Fatalf("FormatClock(59999) = %q, want 00:59 — rounding up would show a minute that is gone", got)
	}
	if got := FormatClock(9990, false, false); got != "0:09.9" {
		t.Fatalf("FormatClock(9990) = %q, want 0:09.9", got)
	}
}

func TestFormatRecord(t *testing.T) {
	got := FormatRecord(RecordLine{Wins: 12, Losses: 8, Draws: 3})
	if got != "12W · 8L · 3D" {
		t.Fatalf("FormatRecord = %q", got)
	}
	if got := FormatRecord(RecordLine{}); got != "0W · 0L · 0D" {
		t.Fatalf("FormatRecord(zero) = %q", got)
	}
}

func TestPieceEncoding(t *testing.T) {
	if !Empty.IsEmpty() {
		t.Fatal("the zero Piece must be Empty — a zero-valued board is an empty board")
	}
	cases := []struct {
		p     Piece
		typ   PieceType
		white bool
	}{
		{WhiteKing, King, true},
		{WhitePawn, Pawn, true},
		{BlackKing, King, false},
		{BlackPawn, Pawn, false},
		{BlackQueen, Queen, false},
	}
	for _, c := range cases {
		if c.p.IsEmpty() {
			t.Errorf("%v reports empty", c.p)
		}
		if got := c.p.Type(); got != c.typ {
			t.Errorf("%v.Type() = %v, want %v", c.p, got, c.typ)
		}
		if got := c.p.Color() == White; got != c.white {
			t.Errorf("%v white = %v, want %v", c.p, got, c.white)
		}
		if got := NewPiece(c.typ, c.p.Color()); got != c.p {
			t.Errorf("NewPiece(%v, %v) = %v, want %v", c.typ, c.p.Color(), got, c.p)
		}
	}
}

func TestNewBoardViewHasNoPhantomHighlights(t *testing.T) {
	v := NewBoardView()
	for _, c := range []struct {
		name string
		got  int
	}{
		{"Cursor", v.Cursor},
		{"Selected", v.Selected},
		{"LastFrom", v.LastFrom},
		{"LastTo", v.LastTo},
		{"CheckAt", v.CheckAt},
	} {
		if c.got != -1 {
			t.Errorf("%s = %d, want -1 — 0 is a1, a real square", c.name, c.got)
		}
	}
}

func TestColorNaming(t *testing.T) {
	if White.String() != "WHITE" || Black.String() != "BLACK" {
		t.Fatal("colour names are wrong")
	}
	if White.Opposite() != Black || Black.Opposite() != White {
		t.Fatal("Opposite is wrong")
	}
}
