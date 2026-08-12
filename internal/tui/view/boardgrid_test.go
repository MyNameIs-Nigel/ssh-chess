package view

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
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
// legend row included — matching the width formula RenderBoard's own
// BoardWidth documents.
func TestBoardGridExactDimensions(t *testing.T) {
	a := defaultAppearance()
	for _, g := range BoardGeometries() {
		t.Run(g.Name, func(t *testing.T) {
			rows := RenderBoardGrid(midgameBoard(), a, g)
			wantRows := 8*g.CellHeight + 1
			if len(rows) != wantRows {
				t.Fatalf("got %d rows, want %d", len(rows), wantRows)
			}
			wantW := RankGutter + 8*g.CellWidth
			for i, r := range rows {
				if got := lipgloss.Width(r); got != wantW {
					t.Fatalf("row %d is %d columns, want exactly %d:\n%s", i, got, wantW, ansi.Strip(r))
				}
			}
		})
	}
}

// TestBoardGridCompactMatchesClassicBoardWidth checks Compact's own formula
// against RenderBoard's fixed BoardWidth/BoardHeight constants directly —
// the two are required to describe the same 26x9 block.
func TestBoardGridCompactMatchesClassicBoardWidth(t *testing.T) {
	g := CompactBoardGeometry()
	if got := RankGutter + 8*g.CellWidth; got != BoardWidth {
		t.Errorf("compact geometry width %d does not match BoardWidth %d", got, BoardWidth)
	}
	if got := 8*g.CellHeight + 1; got != BoardHeight {
		t.Errorf("compact geometry height %d does not match BoardHeight %d", got, BoardHeight)
	}
}

// TestBoardGridPieceCentredInSquare checks the piece glyph sits on the
// vertical-centre row of its square at Standard and Large, not on every row
// — a glyph repeated down the whole square height would not read as
// centred, it would read as a smear.
func TestBoardGridPieceCentredInSquare(t *testing.T) {
	a := defaultAppearance()
	v := NewBoardView()
	v.Board[SquareIndex(4, 0)].Piece = WhiteKing // e1
	glyph := a.Piece(int(King), true)

	for _, g := range []BoardGeometry{StandardBoardGeometry(), LargeBoardGeometry()} {
		t.Run(g.Name, func(t *testing.T) {
			rows := RenderBoardGrid(v, a, g)
			// e1's square is the last CellHeight rows (rank 0, drawn last).
			band := rows[len(rows)-1-g.CellHeight : len(rows)-1]
			count := 0
			for i, r := range band {
				stripped := ansi.Strip(r)
				if strings.Contains(stripped, glyph) {
					count++
					if i != g.CellHeight/2 {
						t.Errorf("glyph appeared on row %d of the square, want the centre row %d", i, g.CellHeight/2)
					}
				}
			}
			if count != 1 {
				t.Fatalf("glyph appeared on %d rows of the square, want exactly 1", count)
			}
		})
	}
}

// TestBoardGridFlippedKeepsSquareIdentity mirrors
// TestFlippedBoardKeepsSquareIdentity for the grid prototype: flipping must
// move the white king's rows from the bottom band to the top band of the
// output at every required geometry, and must never change the glyph used.
func TestBoardGridFlippedKeepsSquareIdentity(t *testing.T) {
	a := defaultAppearance()
	glyph := a.Piece(int(King), true)

	for _, g := range BoardGeometries() {
		t.Run(g.Name, func(t *testing.T) {
			v := NewBoardView()
			v.Board[SquareIndex(4, 0)].Piece = WhiteKing // e1: rank 0

			normal := RenderBoardGrid(v, a, g)
			v.Flipped = true
			flipped := RenderBoardGrid(v, a, g)

			if strings.Join(normal, "\n") == strings.Join(flipped, "\n") {
				t.Fatal("flipping did not change the output")
			}

			half := len(normal) / 2
			if !bandContains(normal[half:], glyph) {
				t.Error("normal orientation: white king is not in the bottom half")
			}
			if !bandContains(flipped[:half], glyph) {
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
// exercises RenderBoardGrid's own max(1, ...) guards.
func TestBoardGridZeroValueIsBounded(t *testing.T) {
	a := defaultAppearance()
	rows := RenderBoardGrid(BoardView{}, a, BoardGeometry{})
	if len(rows) == 0 {
		t.Fatal("zero-value render produced no rows")
	}
	for i, r := range rows {
		if lipgloss.Width(r) <= 0 {
			t.Fatalf("row %d has zero width", i)
		}
	}
}

// TestBoardGridBrutalistStaysASCII extends the accessibility contract to
// the grid prototype at every geometry.
func TestBoardGridBrutalistStaysASCII(t *testing.T) {
	a := appearanceByName(t, "brutalist")
	for _, g := range BoardGeometries() {
		out := strings.Join(RenderBoardGrid(midgameBoard(), a, g), "\n")
		for i, r := range out {
			if r > 127 {
				t.Fatalf("%s: byte %d is %q — brutalist output must be pure ASCII", g.Name, i, r)
			}
		}
	}
}
