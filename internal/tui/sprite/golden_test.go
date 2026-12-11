package sprite

import (
	"flag"
	"os"
	"path/filepath"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
)

var update = flag.Bool("update", false, "rewrite golden files")

// sheet draws the contact sheet the goldens pin: all twelve men on both square
// colours with their letters, then the same twelve without, then each mark on
// an empty square and on a man.
func sheet() *canvas.Canvas {
	cv := canvas.New(6*12, 3*4, canvas.Style{Fg: "#eee6d2", Bg: "#0d1512"})
	for i := 0; i < 12; i++ {
		p := Piece(i + 1)
		bg := light
		if i%2 == 1 {
			bg = dark
		}
		// Each man on the square colour that shows him least well and best.
		Draw(cv, i*Width, 0, Square{Bg: bg, Piece: p, Letters: true}, walnut)
		Draw(cv, i*Width, Height, Square{Bg: bg, Piece: p}, walnut)
		other := dark
		if bg == dark {
			other = light
		}
		Draw(cv, i*Width, 2*Height, Square{Bg: other, Piece: p, Letters: true}, walnut)
	}
	marks := []struct {
		m Marks
		p Piece
	}{
		{Dot, None}, {Capture, BlackPawn}, {Selected, WhiteKnight}, {Cursor, None},
		{Cursor, WhiteKing}, {Selected | Cursor, BlackRook}, {Capture, WhiteQueen}, {Dot, BlackBishop},
	}
	for i, m := range marks {
		bg := light
		if i%2 == 1 {
			bg = dark
		}
		Draw(cv, i*Width, 3*Height, Square{Bg: bg, Piece: m.p, Marks: m.m, Letters: true}, walnut)
	}
	return cv
}

func TestGoldenSheet(t *testing.T) {
	cv := sheet()
	golden(t, "sheet.ans", cv.String())
	golden(t, "sheet.txt", ansi.Strip(cv.String())+"\n")
}

func golden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", name)
	if *update {
		if err := os.MkdirAll("testdata", 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v\nregenerate with: go test ./internal/tui/sprite -update", err)
	}
	if string(want) != got {
		t.Errorf("%s differs from its golden file; regenerate with -update if intended.\n--- got ---\n%s\n--- want ---\n%s",
			name, ansi.Strip(got), ansi.Strip(string(want)))
	}
}
