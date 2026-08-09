package sim

import (
	"reflect"
	"testing"
)

// TestPositionIsAValueType is the structural half of the purity contract: if
// Position holds no reference types then copying it is a plain assignment, and
// "did that function mutate my position?" stops being a question anyone can
// answer wrongly.
func TestPositionIsAValueType(t *testing.T) {
	var walk func(t *testing.T, typ reflect.Type, path string)
	walk = func(t *testing.T, typ reflect.Type, path string) {
		switch typ.Kind() {
		case reflect.Pointer, reflect.Slice, reflect.Map, reflect.Chan, reflect.Func, reflect.Interface, reflect.UnsafePointer:
			t.Errorf("Position%s is a %s; Position must contain only value types", path, typ.Kind())
		case reflect.Array:
			walk(t, typ.Elem(), path+"[]")
		case reflect.Struct:
			for i := 0; i < typ.NumField(); i++ {
				f := typ.Field(i)
				walk(t, f.Type, path+"."+f.Name)
			}
		}
	}
	walk(t, reflect.TypeOf(Position{}), "")
}

func TestSquareGeometry(t *testing.T) {
	for sq := 0; sq < 64; sq++ {
		name := SquareName(sq)
		got, ok := ParseSquareName(name)
		if !ok || got != sq {
			t.Fatalf("ParseSquareName(SquareName(%d)=%q) = %d, %v", sq, name, got, ok)
		}
		if Square(FileOf(sq), RankOf(sq)) != sq {
			t.Fatalf("Square(FileOf, RankOf) round trip failed for %d", sq)
		}
	}
	for _, tc := range []struct {
		name string
		sq   int
	}{{"a1", 0}, {"h1", 7}, {"a8", 56}, {"h8", 63}, {"e4", 28}} {
		if got, _ := ParseSquareName(tc.name); got != tc.sq {
			t.Errorf("ParseSquareName(%q) = %d, want %d", tc.name, got, tc.sq)
		}
	}
	if Square(8, 0) != -1 || Square(-1, 0) != -1 || Square(0, 8) != -1 {
		t.Error("Square must return -1 off the board")
	}
	if _, ok := ParseSquareName("j9"); ok {
		t.Error("ParseSquareName accepted a non-square")
	}
}

// TestPieceTypeMatchesViewOrder pins the one thing that lets the engine and
// the renderer share an integer. view.PieceType is K Q R B N P; if this ever
// drifts, every piece on the board renders as the wrong glyph.
func TestPieceTypeMatchesViewOrder(t *testing.T) {
	want := []struct {
		t      PieceType
		letter byte
	}{{King, 'K'}, {Queen, 'Q'}, {Rook, 'R'}, {Bishop, 'B'}, {Knight, 'N'}, {Pawn, 'P'}}
	for i, w := range want {
		if int(w.t) != i {
			t.Errorf("%s = %d, want %d", w.t, w.t, i)
		}
		if w.t.Letter() != w.letter {
			t.Errorf("%s.Letter() = %q, want %q", w.t, w.t.Letter(), w.letter)
		}
	}
	if NoPiece != 6 {
		t.Errorf("NoPiece = %d, want 6 so the first six values line up with view.PieceType", NoPiece)
	}
}

func TestEmptyBoardIsEmpty(t *testing.T) {
	p := EmptyBoard()
	for sq := 0; sq < 64; sq++ {
		if !p.At(sq).IsEmpty() {
			t.Fatalf("EmptyBoard has %v on %s", p.At(sq), SquareName(sq))
		}
	}
	if p.EnPassant != -1 || p.FullMove != 1 || p.Castling != 0 {
		t.Errorf("EmptyBoard = %+v, want no ep target, fullmove 1, no rights", p)
	}
	if p.Hash != ComputeHash(p) {
		t.Error("EmptyBoard hash is not its computed hash")
	}
}

func TestStartPosition(t *testing.T) {
	p := StartPosition()
	if got := FEN(p); got != StartFEN {
		t.Errorf("FEN(StartPosition()) = %q, want %q", got, StartFEN)
	}
	if p.KingSquare(White) != 4 || p.KingSquare(Black) != 60 {
		t.Errorf("kings at %d/%d, want 4/60", p.KingSquare(White), p.KingSquare(Black))
	}
	if !p.Castling.Has(WhiteKingside | WhiteQueenside | BlackKingside | BlackQueenside) {
		t.Error("start position must have all four castling rights")
	}
}

func TestColorAndPieceHelpers(t *testing.T) {
	if White.Opposite() != Black || Black.Opposite() != White {
		t.Error("Color.Opposite is wrong")
	}
	if !Empty.IsEmpty() {
		t.Error("Empty must be empty")
	}
	if (Piece{Type: Pawn, Color: Black}).FENChar() != 'p' {
		t.Error("black pawn FEN char must be lowercase")
	}
	if (Piece{Type: Pawn, Color: White}).FENChar() != 'P' {
		t.Error("white pawn FEN char must be uppercase")
	}
	if NullMove.IsPromotion() {
		t.Error("NullMove must not read as a promotion")
	}
	if (Move{}).IsPromotion() {
		t.Error("a zero Move must not read as a promotion despite PieceType(0) being King")
	}
}
