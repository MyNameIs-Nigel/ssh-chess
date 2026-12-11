package view

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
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
			t.Run(appName(a)+"/"+g.Name, func(t *testing.T) {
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
	if pixelPieces(a, g) && a.Labels {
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
	a := plainAppearance()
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
	for _, bt := range theme.Palettes() {
		a := walnutAppearance(theme.SizeLarge)
		a.Board = bt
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
	for _, bt := range theme.Palettes() {
		a := walnutAppearance(theme.SizeLarge)
		a.Board = bt
		b.Run(bt.Name, func(b *testing.B) {
			b.ReportAllocs()
			for i := 0; i < b.N; i++ {
				_ = RenderGameplay(v, a, 120, 40)
			}
		})
	}
}

// --- the plain board ----------------------------------------------------------

// plainRows draws a plain board at a geometry and returns it as text rows.
func plainRows(t *testing.T, v BoardView, g BoardGeometry) []string {
	t.Helper()
	a := plainAppearance()
	cv := boardCanvas(v, a, g.framed(true))
	var rows []string
	for y := 0; y < cv.H(); y++ {
		var b strings.Builder
		for x := 0; x < cv.W(); x++ {
			b.WriteString(cv.At(x, y).Glyph)
		}
		rows = append(rows, strings.TrimRight(b.String(), " "))
	}
	return rows
}

// TestPlainBoardIsAnASCIIGridThatFillsItsSquares: where a square is two rows
// tall the plain board is a grid of rules, closed by a column and a row, with
// the rank labels outside it and the file letters under it; light squares are
// blank and an empty dark square has a centred dot.
func TestPlainBoardIsAnASCIIGridThatFillsItsSquares(t *testing.T) {
	v := NewBoardView()
	v.Board[SquareIndex(1, 0)].Piece = WhiteKnight // b1, a light square
	v.Board[SquareIndex(0, 0)].Piece = WhiteRook   // a1, dark

	std := plainRows(t, v, StandardBoardGeometry())
	rule := "  +---+---+---+---+---+---+---+---+"
	for _, i := range []int{0, 2, 4, 6, 8, 10, 12, 14, 16} {
		if std[i] != rule {
			t.Errorf("standard row %d = %q, want the rule %q", i, std[i], rule)
		}
	}
	for i, want := range map[int]string{
		1:  "8 |   | . |   | . |   | . |   | . |",
		3:  "7 | . |   | . |   | . |   | . |   |",
		15: "1 | R | N | . |   | . |   | . |   |",
		17: "    a   b   c   d   e   f   g   h",
	} {
		if std[i] != want {
			t.Errorf("standard row %d = %q, want %q", i, std[i], want)
		}
	}
	if len(std) != 18 || len(std[0]) != 35 {
		t.Errorf("standard plain block is %d rows of %d, want 18 of 35 (one row and column to close the grid)", len(std), len(std[0]))
	}

	large := plainRows(t, v, LargeBoardGeometry())
	for i, want := range map[int]string{
		0:  "  +-----+-----+-----+-----+-----+-----+-----+-----+",
		1:  "8 |     |  .  |     |  .  |     |  .  |     |  .  |",
		2:  "  |     |     |     |     |     |     |     |     |",
		22: "1 |  R  |  N  |  .  |     |  .  |     |  .  |     |",
		24: "  +-----+-----+-----+-----+-----+-----+-----+-----+",
		25: "     a     b     c     d     e     f     g     h",
	} {
		if large[i] != want {
			t.Errorf("large row %d = %q, want %q", i, large[i], want)
		}
	}
	if len(large) != 26 {
		t.Errorf("large plain block is %d rows, want 26", len(large))
	}

	compact := plainRows(t, v, CompactBoardGeometry())
	if len(compact) != 9 || compact[0] != "8    : :   : :   : :   : :" || compact[7] != "1 :R: N : :   : :   : :" {
		t.Errorf("compact rows = %q", compact)
	}
}

// TestPlainStatesAreMarksBesideTheMan is the no-colour legend, at every size:
// selected (N), check !K!, a capture <p>, the last move =r=, a legal empty
// square a * — and a base square has none.
func TestPlainStatesAreMarksBesideTheMan(t *testing.T) {
	const sq = 28 // e4, a light square
	for _, tc := range []struct {
		name  string
		piece Piece
		set   func(*BoardView)
		want  string
	}{
		{"base", WhiteKnight, func(v *BoardView) {}, " N "},
		{"selected", WhiteKnight, func(v *BoardView) { v.Selected = sq }, "(N)"},
		{"check", WhiteKing, func(v *BoardView) { v.CheckAt = sq }, "!K!"},
		{"capture", BlackPawn, func(v *BoardView) { v.LegalTo = []int{sq} }, "<p>"},
		{"last move", BlackRook, func(v *BoardView) { v.LastTo = sq }, "=r="},
		{"legal", Empty, func(v *BoardView) { v.LegalTo = []int{sq} }, " * "},
		{"last move, empty", Empty, func(v *BoardView) { v.LastFrom = sq }, "= ="},
	} {
		v := NewBoardView()
		v.Board[sq].Piece = tc.piece
		tc.set(&v)
		for _, g := range []BoardGeometry{StandardBoardGeometry(), LargeBoardGeometry()} {
			g = g.framed(true)
			cv := boardCanvas(v, plainAppearance(), g)
			cells := squareCells(cv, v, g, sq)
			mid := glyphs(cells[g.CellHeight/2])
			// the interior of the piece row, without the rule: 3 cells around the man
			at := centreOffset(g.CellWidth, 1)
			if got := mid[at-1 : at+2]; got != tc.want {
				t.Errorf("%s at %s: %q, want %q (row %q)", tc.name, g.Name, got, tc.want, mid)
			}
		}
		// A square with no room for rules carries the same marks across its width.
		c := CompactBoardGeometry()
		got := glyphs(squareCells(boardCanvas(v, plainAppearance(), c), v, c, sq)[0])
		if got != tc.want {
			t.Errorf("%s at compact: %q, want %q", tc.name, got, tc.want)
		}
	}
}

// TestPlainBoardHasNoStrayPunctuation: every glyph on a plain board is a
// letter, a rank digit, or one of the marks the legend names.
func TestPlainBoardHasNoStrayPunctuation(t *testing.T) {
	const allowed = "+-|.*()<>!=:KQRBNPkqrbnp12345678abcdefgh "
	v := selectionBoard()
	v.CheckAt = 60
	for _, g := range BoardGeometries() {
		for _, row := range plainRows(t, v, g) {
			for _, r := range row {
				if !strings.ContainsRune(allowed, r) {
					t.Fatalf("%s: stray %q in %q", g.Name, r, row)
				}
			}
		}
	}
}

// TestPlainCursorIsReverseOverTheInteriorOnly: the grid's own lines are never
// reversed, and the man stays under the cursor.
func TestPlainCursorIsReverseOverTheInteriorOnly(t *testing.T) {
	const sq = 28
	for _, g := range []BoardGeometry{StandardBoardGeometry(), LargeBoardGeometry()} {
		g = g.framed(true)
		v := NewBoardView()
		v.Board[sq].Piece = WhiteKnight
		v.Cursor = sq
		cells := squareCells(boardCanvas(v, plainAppearance(), g), v, g, sq)
		for row, r := range cells {
			for col, c := range r {
				interior := row >= 1 && col >= 1
				if got := c.Attr&canvas.Reverse != 0; got != interior {
					t.Errorf("%s: cell %d,%d reverse = %v, want %v", g.Name, col, row, got, interior)
				}
			}
		}
		if !strings.Contains(glyphs(cells[g.CellHeight/2]), "N") {
			t.Errorf("%s: the man is hidden under the cursor", g.Name)
		}
	}
}

// TestPieceStylesAtEveryGeometry: Pixel is sprites at Large and falls back to
// figurines on a board too small for them; Figurine is figurines and Letters is
// bold letters at every size, Large included; plain is FEN letters at every size.
func TestPieceStylesAtEveryGeometry(t *testing.T) {
	const quadrants = "▘▝▖▗▌▐▀▄▚▞▛▜▙▟█"
	v := startingBoard()
	for _, tc := range []struct {
		style string
		g     BoardGeometry
		// what the board must have, and must not
		sprites, figurines, letters bool
	}{
		{"pixel", LargeBoardGeometry(), true, false, true}, // the SAN letter is stamped on the sprite
		{"pixel", StandardBoardGeometry(), false, true, false},
		{"pixel", CompactBoardGeometry(), false, true, false},
		{"figurine", LargeBoardGeometry(), false, true, false},
		{"figurine", StandardBoardGeometry(), false, true, false},
		{"letters", LargeBoardGeometry(), false, false, true},
		{"letters", StandardBoardGeometry(), false, false, true},
		{"letters", CompactBoardGeometry(), false, false, true},
	} {
		a := testAppearance("walnut", tc.style, true)
		text := strings.Join(boardRows(v, a, tc.g), "\n")
		plain := ansi.Strip(text)
		got := struct{ sprites, figurines, letters bool }{
			strings.ContainsAny(plain, quadrants), strings.ContainsAny(plain, "♚♛♜♝♞♟"), strings.ContainsAny(plain, "KQRBN"),
		}
		if got.sprites != tc.sprites || got.figurines != tc.figurines || got.letters != tc.letters {
			t.Errorf("%s at %s: sprites %v figurines %v letters %v, want %v %v %v",
				tc.style, tc.g.Name, got.sprites, got.figurines, got.letters, tc.sprites, tc.figurines, tc.letters)
		}
	}
	// With the letters off the sprites carry none.
	nolabels := ansi.Strip(strings.Join(boardRows(v, testAppearance("walnut", "pixel", false), LargeBoardGeometry()), "\n"))
	if strings.ContainsAny(nolabels, "KQRBN") {
		t.Error("pixel pieces with labels off still carry a letter")
	}
}
