package sprite

import (
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

var miniLook = MiniLook{Light: "#8c7954", Dark: "#5b4130", White: "#fff9ec", Black: "#231c17"}

// startBoard is the opening position, indexed a1 = 0.
func startBoard() *[64]Piece {
	var b [64]Piece
	back := []Kind{Rook, Knight, Bishop, Queen, King, Bishop, Knight, Rook}
	for f, k := range back {
		b[f] = Of(k, true)
		b[56+f] = Of(k, false)
		b[8+f] = WhitePawn
		b[48+f] = BlackPawn
	}
	return &b
}

func at(cv *canvas.Canvas, x, y int) theme.Color { return cv.At(x, y).Bg }

func TestMiniBoardIsSixteenByEightCells(t *testing.T) {
	cv := square(20, 10)
	MiniBoard(cv, 2, 1, startBoard(), false, miniLook)
	for y := 0; y < 10; y++ {
		for x := 0; x < 20; x++ {
			inside := x >= 2 && x < 2+MiniWidth && y >= 1 && y < 1+MiniHeight
			touched := cv.At(x, y).Bg != "#0d1512"
			if inside != touched {
				t.Fatalf("cell %d,%d: touched=%v, want %v", x, y, touched, inside)
			}
		}
	}
	if MiniWidth != 16 || MiniHeight != 8 {
		t.Errorf("a thumbnail is 16x8 cells, constants say %dx%d", MiniWidth, MiniHeight)
	}
}

func TestMiniBoardShowsMenAndTheCheckerBetweenThem(t *testing.T) {
	cv := square(16, 8)
	MiniBoard(cv, 0, 0, startBoard(), false, miniLook)
	// White at the bottom: row 7 is the first rank. a1 is a white rook, d3 is
	// empty and a dark square... rank 3 is row 5; d is file 3: (3+2)%2==1 light.
	if got := at(cv, 0, 7); got != miniLook.White {
		t.Errorf("a1 = %q, want a white man", got)
	}
	if got := at(cv, 0, 0); got != miniLook.Black {
		t.Errorf("a8 = %q, want a black man", got)
	}
	// Two cells wide, one tall.
	if at(cv, 0, 7) != at(cv, 1, 7) || at(cv, 2, 7) != miniLook.White {
		t.Error("a square is two cells wide")
	}
	// Empty squares alternate: d3 (file 3, rank 2) and e3 differ, d3 is light.
	d3, e3 := at(cv, 6, 5), at(cv, 8, 5)
	if d3 != miniLook.Light || e3 != miniLook.Dark {
		t.Errorf("d3 = %q e3 = %q, want light then dark", d3, e3)
	}
	// Four empty ranks: rows 2-5 hold no man.
	for y := 2; y <= 5; y++ {
		for x := 0; x < 16; x++ {
			if c := at(cv, x, y); c == miniLook.White || c == miniLook.Black {
				t.Fatalf("a man at %d,%d on an empty rank", x, y)
			}
		}
	}
}

func TestMiniBoardFlippedPutsBlackAtTheBottom(t *testing.T) {
	cv := square(16, 8)
	MiniBoard(cv, 0, 0, startBoard(), true, miniLook)
	if got := at(cv, 0, 7); got != miniLook.Black {
		t.Errorf("bottom-left when flipped = %q, want black's h8 rook", got)
	}
	if got := at(cv, 0, 0); got != miniLook.White {
		t.Errorf("top-left when flipped = %q, want white's h1 rook", got)
	}
}

func TestMiniBoardOnAnEmptyBoardIsTheChecker(t *testing.T) {
	cv := square(16, 8)
	MiniBoard(cv, 0, 0, &[64]Piece{}, false, miniLook)
	if at(cv, 0, 7) != miniLook.Dark { // a1 is dark
		t.Errorf("a1 = %q, want dark", at(cv, 0, 7))
	}
	if at(cv, 0, 0) != miniLook.Light { // a8 is light
		t.Errorf("a8 = %q, want light", at(cv, 0, 0))
	}
}

func TestMiniBoardLeavesAPlainCanvasAlone(t *testing.T) {
	cv := canvas.NewPlain(16, 8)
	MiniBoard(cv, 0, 0, startBoard(), false, miniLook)
	if got := rowsOf(cv); got != "                \n                \n                \n                \n                \n                \n                \n                \n" {
		t.Errorf("thumbnail drew on a plain canvas: %q", got)
	}
}
