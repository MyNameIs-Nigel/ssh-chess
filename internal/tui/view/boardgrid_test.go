package view

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// TestBoardGeometriesAreTheThreeRequired pins the exact geometries
// 00-ux-vision names: Compact 3x1, Standard 4x2, Large 6x3.
func TestBoardGeometriesAreTheThreeRequired(t *testing.T) {
	want := map[string][2]int{
		"compact":  {3, 1},
		"standard": {4, 2},
		"large":    {6, 3},
	}
	got := BoardGeometries()
	if len(got) != len(want) {
		t.Fatalf("got %d geometries, want %d", len(got), len(want))
	}
	for _, g := range got {
		wcw, ok := want[g.Name]
		if !ok {
			t.Fatalf("unexpected geometry %q", g.Name)
		}
		if g.CellWidth != wcw[0] || g.CellHeight != wcw[1] {
			t.Errorf("%s = %dx%d, want %dx%d", g.Name, g.CellWidth, g.CellHeight, wcw[0], wcw[1])
		}
	}
}

// TestBoardGridExactDimensions checks every required geometry produces
// exactly RankGutter+8*CellWidth columns by 8*CellHeight+1 rows — the file
// legend row included — and that drawing it touches nothing outside that block.
func TestBoardGridExactDimensions(t *testing.T) {
	for _, a := range testAppearances() {
		for _, g := range BoardGeometries() {
			t.Run(a.Chrome.Name+"/"+g.Name, func(t *testing.T) {
				w, h := boardBlockSize(g)
				if w != RankGutter+8*g.CellWidth || h != 8*g.CellHeight+1 {
					t.Fatalf("block is %dx%d, want %dx%d", w, h, RankGutter+8*g.CellWidth, 8*g.CellHeight+1)
				}
				const margin = 2
				cv := newScreen(a, w+2*margin, h+2*margin)
				ground := cv.At(0, 0)
				drawBoard(cv, margin, margin, midgameBoard(), a, g)
				for y := 0; y < cv.H(); y++ {
					for x := 0; x < cv.W(); x++ {
						inside := x >= margin && x < margin+w && y >= margin && y < margin+h
						if !inside && cv.At(x, y) != ground {
							t.Fatalf("cell %d,%d outside the block was drawn on: %+v", x, y, cv.At(x, y))
						}
					}
				}
			})
		}
	}
}

// pieceMarker is what a piece looks like in the centre of its square at a
// geometry: its stamped SAN letter on the pixel board, its glyph elsewhere.
func pieceMarker(a theme.Appearance, g BoardGeometry, p Piece) string {
	if g.pixelSquares() && a.SquareStyle() == theme.SquareTinted {
		return string("KQRBNP"[p.Type()])
	}
	return a.Piece(int(p.Type()), p.Color() == White)
}

// TestBoardGridPieceIsMarkedOnTheCentreRowOnly checks the piece's marker sits on
// the vertical-centre row of its square at Standard and Large, not on every row
// — a glyph repeated down the whole square height would not read as centred, it
// would read as a smear.
func TestBoardGridPieceIsMarkedOnTheCentreRowOnly(t *testing.T) {
	a := defaultAppearance()
	v := NewBoardView()
	v.Board[SquareIndex(4, 0)].Piece = WhiteKing // e1
	marker := pieceMarker(a, LargeBoardGeometry(), WhiteKing)

	for _, g := range []BoardGeometry{StandardBoardGeometry(), LargeBoardGeometry()} {
		t.Run(g.Name, func(t *testing.T) {
			want := pieceMarker(a, g, WhiteKing)
			rows := squareText(squareCells(boardCanvas(v, a, g), v, g, SquareIndex(4, 0)))
			count := 0
			for i, r := range rows {
				if strings.Contains(r, want) {
					count++
					if i != g.CellHeight/2 {
						t.Errorf("marker appeared on row %d of the square, want the centre row %d", i, g.CellHeight/2)
					}
				}
			}
			if count != 1 {
				t.Fatalf("marker %q appeared on %d rows of the square, want exactly 1 (letter would be %q)", want, count, marker)
			}
		})
	}
}

// TestBoardGridFlippedKeepsSquareIdentity mirrors
// TestFlippedBoardKeepsSquareIdentity for the grid: flipping must move the
// white king's rows from the bottom band to the top band of the output at
// every required geometry, and must never change what marks it.
func TestBoardGridFlippedKeepsSquareIdentity(t *testing.T) {
	a := defaultAppearance()

	for _, g := range BoardGeometries() {
		t.Run(g.Name, func(t *testing.T) {
			marker := pieceMarker(a, g, WhiteKing)
			v := NewBoardView()
			v.Board[SquareIndex(4, 0)].Piece = WhiteKing // e1: rank 0

			normal := boardRows(v, a, g)
			v.Flipped = true
			flipped := boardRows(v, a, g)

			if strings.Join(normal, "\n") == strings.Join(flipped, "\n") {
				t.Fatal("flipping did not change the output")
			}

			half := len(normal) / 2
			if !bandContains(normal[half:], marker) {
				t.Error("normal orientation: white king is not in the bottom half")
			}
			if !bandContains(flipped[:half], marker) {
				t.Error("flipped orientation: white king did not move to the top half")
			}
		})
	}
}

func bandContains(rows []string, glyph string) bool {
	for _, r := range rows {
		if strings.Contains(ansi.Strip(r), glyph) {
			return true
		}
	}
	return false
}

// TestBoardGridZeroValueIsBounded is the totality requirement for a
// zero-value BoardView and a zero-value BoardGeometry — the latter is what
// exercises drawBoard's own max(1, ...) guards.
func TestBoardGridZeroValueIsBounded(t *testing.T) {
	for _, a := range testAppearances() {
		rows := boardRows(BoardView{}, a, BoardGeometry{})
		if len(rows) == 0 {
			t.Fatal("zero-value render produced no rows")
		}
		for i, r := range rows {
			if lipgloss.Width(r) <= 0 {
				t.Fatalf("row %d has zero width", i)
			}
		}
	}
}

// TestBoardGridBrutalistStaysASCII extends the accessibility contract to
// the grid at every geometry.
func TestBoardGridBrutalistStaysASCII(t *testing.T) {
	a := appearanceByName(t, "brutalist")
	for _, g := range BoardGeometries() {
		out := a.Fold(strings.Join(boardRows(midgameBoard(), a, g), "\n"))
		for i, r := range out {
			if r > 127 {
				t.Fatalf("%s: byte %d is %q — brutalist output must be pure ASCII", g.Name, i, r)
			}
		}
		if strings.Contains(out, "\x1b[3") || strings.Contains(out, "\x1b[4") {
			t.Errorf("%s: brutalist board carries colour", g.Name)
		}
	}
}

// BenchmarkDrawBoardLarge is the board's performance diagnostic: a Large board
// — the biggest geometry, the most styled cells — across every board theme,
// onto a canvas, and serialised. It is a diagnostic rather than a brittle
// nanosecond gate.
func BenchmarkDrawBoardLarge(b *testing.B) {
	v := midgameBoard()
	g := LargeBoardGeometry()
	for _, bt := range theme.BoardAll() {
		a := theme.Appearance{Chrome: theme.DefaultChrome(), Board: bt, Size: theme.SizeLarge}
		b.Run(bt.Name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = boardCanvas(v, a, g).String()
			}
		})
	}
}

// BenchmarkRenderGameplayLarge benchmarks the full production composition
// (board, both player plates, move list, status, keybar) at Large geometry
// across every board theme — the shape a live render actually pays for on
// every frame, not just the grid in isolation.
func BenchmarkRenderGameplayLarge(b *testing.B) {
	v := GameplayView{Board: midgameBoard(), Mode: ModeLive}
	for _, bt := range theme.BoardAll() {
		a := theme.Appearance{Chrome: theme.DefaultChrome(), Board: bt, Size: theme.SizeLarge}
		b.Run(bt.Name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = RenderGameplay(v, a, 120, 40)
			}
		})
	}
}
