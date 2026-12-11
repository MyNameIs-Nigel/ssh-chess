package view

import (
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// TestHighlightPrecedence walks the documented order, highest first. Each case
// makes two states true of the same square and asserts the higher one wins.
func TestHighlightPrecedence(t *testing.T) {
	base := NewBoardView()
	const sq = 28 // e4

	cases := []struct {
		name  string
		build func(v *BoardView)
		want  squareState
	}{
		{
			name:  "check outranks selection",
			build: func(v *BoardView) { v.CheckAt, v.Selected = sq, sq },
			want:  stateCheck,
		},
		{
			name:  "check outranks the cursor",
			build: func(v *BoardView) { v.CheckAt, v.Cursor = sq, sq },
			want:  stateCheck,
		},
		{
			name:  "selection outranks a legal destination",
			build: func(v *BoardView) { v.Selected, v.LegalTo = sq, []int{sq} },
			want:  stateSelected,
		},
		{
			name:  "a legal destination outranks the last move",
			build: func(v *BoardView) { v.LegalTo, v.LastTo = []int{sq}, sq },
			want:  stateLegal,
		},
		{
			name:  "the last move outranks the cursor",
			build: func(v *BoardView) { v.LastFrom, v.Cursor = sq, sq },
			want:  stateLastMove,
		},
		{
			name:  "the cursor alone outranks the base square",
			build: func(v *BoardView) { v.Cursor = sq },
			want:  stateCursorOnly,
		},
		{
			name:  "nothing set is the base square",
			build: func(v *BoardView) {},
			want:  stateBase,
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			v := base
			c.build(&v)
			got, _ := stateOf(v, sq)
			if got != c.want {
				t.Fatalf("stateOf = %v, want %v", got, c.want)
			}
		})
	}
}

// TestCursorIsAnOverlay: the cursor must never cost you the highlight you were
// aiming at, so it is reported alongside the state rather than replacing it.
func TestCursorIsAnOverlay(t *testing.T) {
	v := NewBoardView()
	v.CheckAt, v.Cursor = 60, 60

	st, cursor := stateOf(v, 60)
	if st != stateCheck {
		t.Fatalf("state = %v, want stateCheck", st)
	}
	if !cursor {
		t.Fatal("the cursor was swallowed by the check highlight")
	}

	// And it shows up in the render: as reverse video on the boards with no
	// square backgrounds to tint, and as a pair of brackets (never reverse
	// video, which swaps piece and square and hides the piece) on tinted ones.
	// The attribute is merged into a combined SGR ("\x1b[7;38;2;...m"), so the
	// check is on the parameter list rather than on a literal "\x1b[7m".
	for _, a := range testAppearances() {
		cell := renderCell(v, a, 60)
		if a.SquareStyle() == theme.SquareTinted {
			if hasSGRParam(cell, "7") {
				t.Errorf("%s: a tinted board's cursor must not be reverse video: %q", a.Chrome.Name, cell)
			}
			if s := ansi.Strip(cell); !strings.HasPrefix(s, "[") || !strings.HasSuffix(s, "]") {
				t.Errorf("%s: cursor cell %q has no brackets", a.Chrome.Name, s)
			}
		} else if !hasSGRParam(cell, "7") {
			t.Errorf("%s: cursor cell has no reverse video: %q", a.Chrome.Name, cell)
		}
		// And the square underneath still shows its own highlight.
		plain := renderCell(NewBoardView(), a, 60)
		if cell == plain {
			t.Errorf("%s: cursor cell is indistinguishable from a plain square", a.Chrome.Name)
		}
	}
}

var sgrPattern = regexp.MustCompile("\x1b\\[([0-9;]*)m")

func hasSGRParam(s, want string) bool {
	for _, m := range sgrPattern.FindAllStringSubmatch(s, -1) {
		for _, p := range strings.Split(m[1], ";") {
			if p == want {
				return true
			}
		}
	}
	return false
}

// TestBrutalistStatesAreDistinguishableWithoutColour is the accessibility
// contract for the highlight system: with ansi.Strip applied, every state must
// still be tellable apart by its frame characters alone.
func TestBrutalistStatesAreDistinguishableWithoutColour(t *testing.T) {
	a := appearanceByName(t, "brutalist")
	const sq = 28 // e4, a light square
	const dark = 27

	states := map[string]func(v *BoardView){
		"check":     func(v *BoardView) { v.CheckAt = sq },
		"selected":  func(v *BoardView) { v.Selected = sq },
		"legal":     func(v *BoardView) { v.LegalTo = []int{sq} },
		"last move": func(v *BoardView) { v.LastFrom = sq },
		"cursor":    func(v *BoardView) { v.Cursor = sq },
		"base":      func(v *BoardView) {},
	}

	seen := map[string]string{}
	for name, build := range states {
		v := NewBoardView()
		v.Board[sq].Piece = WhiteKnight
		build(&v)
		cell := ansi.Strip(renderCell(v, a, sq))
		if other, dup := seen[cell]; dup {
			t.Fatalf("%q and %q both render as %q with colour stripped", name, other, cell)
		}
		seen[cell] = name
		if lipgloss.Width(cell) != CellWidth {
			t.Errorf("%s cell %q is %d columns, want %d", name, cell, lipgloss.Width(cell), CellWidth)
		}
	}

	// The base light and base dark squares must also differ from each other,
	// or the board loses its checker pattern entirely.
	v := NewBoardView()
	light := ansi.Strip(renderCell(v, a, sq))
	darkCell := ansi.Strip(renderCell(v, a, dark))
	if light == darkCell {
		t.Fatalf("light and dark base squares both render as %q", light)
	}
}

// TestEmptyLegalDestinationShowsADot: where you may move should read at a
// glance, not only as a tint.
func TestEmptyLegalDestinationShowsADot(t *testing.T) {
	a := defaultAppearance()
	v := NewBoardView()
	v.LegalTo = []int{28}

	cell := ansi.Strip(renderCell(v, a, 28))
	if !strings.Contains(cell, a.Chrome.Glyph("dot")) {
		t.Fatalf("empty legal destination = %q, want a dot glyph", cell)
	}
}

// TestEveryCellIsThreeColumns is the arithmetic the whole board layout rests
// on, swept across every theme and every highlight state.
func TestEveryCellIsThreeColumns(t *testing.T) {
	for _, a := range testAppearances() {
		for _, variant := range boardVariants() {
			for sq := 0; sq < 64; sq++ {
				cell := renderCell(variant, a, sq)
				if got := lipgloss.Width(cell); got != CellWidth {
					t.Fatalf("%s square %s is %d columns, want %d: %q",
						a.Chrome.Name, SquareName(sq), got, CellWidth, ansi.Strip(cell))
				}
			}
		}
	}
}

// TestHitboxesMatchWhatWasDrawn is the mouse contract. It does not trust
// boardOrigin's arithmetic — it finds the board in the rendered output and
// checks the registry agrees, so the two cannot drift apart.
func TestHitboxesMatchWhatWasDrawn(t *testing.T) {
	for _, flipped := range []bool{false, true} {
		for _, size := range []struct{ w, h int }{{80, 24}, {100, 30}, {200, 60}} {
			v := midgameBoard()
			v.Flipped = flipped

			reg := hitbox.New()
			out := RenderBoard(v, defaultAppearance(), size.w, size.h, reg)

			if reg.Len() != 64 {
				t.Fatalf("registered %d boxes, want 64", reg.Len())
			}

			gotX, gotY := findRankRow(t, ansi.Strip(out), topRank(flipped))
			wantBox, ok := reg.At(gotX+RankGutter+1, gotY)
			if !ok {
				t.Fatalf("flipped=%v %dx%d: no hitbox at the first cell of the top rank",
					flipped, size.w, size.h)
			}
			wantSq := SquareIndex(0, 7)
			if flipped {
				wantSq = SquareIndex(7, 0)
			}
			if wantBox.Data.(int) != wantSq {
				t.Fatalf("flipped=%v: first cell of the top rank resolves to %s, want %s",
					flipped, SquareName(wantBox.Data.(int)), SquareName(wantSq))
			}
		}
	}
}

// TestHitboxesAreRebuiltEachFrame: a region not drawn this frame must not be
// clickable this frame.
func TestHitboxesAreRebuiltEachFrame(t *testing.T) {
	reg := hitbox.New()
	reg.Add(hitbox.Box{X: 0, Y: 0, W: 200, H: 200, ID: "stale"})

	RenderBoard(midgameBoard(), defaultAppearance(), 100, 30, reg)

	if reg.Len() != 64 {
		t.Fatalf("registry holds %d boxes after a render, want exactly the 64 squares", reg.Len())
	}
	for i := 0; i < reg.Len(); i++ {
		if b, ok := reg.At(0, 0); ok && b.ID == "stale" {
			t.Fatal("a box from the previous frame survived the render")
		}
	}
}

func TestRenderWithoutRegistryDoesNotPanic(t *testing.T) {
	// The gallery passes nothing at all; the TUI may pass an explicit nil.
	RenderBoard(midgameBoard(), defaultAppearance(), 100, 30)
	RenderBoard(midgameBoard(), defaultAppearance(), 100, 30, nil)
}

func topRank(flipped bool) byte {
	if flipped {
		return '1'
	}
	return '8'
}

// findRankRow locates the given rank label in a stripped render and returns
// the column of the label and the row it sits on.
func findRankRow(t *testing.T, stripped string, rank byte) (x, y int) {
	t.Helper()
	for row, line := range strings.Split(stripped, "\n") {
		r := []rune(line)
		for col := 0; col+2 < len(r); col++ {
			if byte(r[col]) == rank && r[col+1] == ' ' && isBorderRune(r, col) {
				return col, row
			}
		}
	}
	t.Fatalf("could not find rank %q in the render:\n%s", string(rank), stripped)
	return 0, 0
}

// isBorderRune reports whether the rune before col is a panel border, which is
// what distinguishes a rank label from a digit in the side panel.
func isBorderRune(r []rune, col int) bool {
	if col == 0 {
		return false
	}
	switch r[col-1] {
	case '┃', '│', '║', '|':
		return true
	}
	return false
}

// squareCells reads the cells of one square out of a rendered Large board
// (6x3 cells), given the board drawn at x0,y0 with white at the bottom.
func squareCells(t *testing.T, out string, w, h, x0, y0, sq int) [][]canvas.Cell {
	t.Helper()
	cv := canvas.FromANSI(out, w, h)
	f, r := FileOf(sq), RankOf(sq)
	cells := make([][]canvas.Cell, 3)
	for row := range cells {
		for col := 0; col < 6; col++ {
			cells[row] = append(cells[row], cv.At(x0+RankGutter+f*6+col, y0+(7-r)*3+row))
		}
	}
	return cells
}

// TestTintedStatesFillTheWholeSquare is the regression for the bright band:
// on a tinted board every square state is one background across all three
// rows of the square (so no row is picked out), no state is drawn as reverse
// video, the tint is the square's own colour mixed toward the state's, and the
// piece keeps at least the legibility it had on the plain square.
func TestTintedStatesFillTheWholeSquare(t *testing.T) {
	walnut := theme.Appearance{Chrome: theme.DefaultChrome(), Board: theme.DefaultBoard(), Size: theme.SizeLarge}
	if !walnut.Board.TintStates {
		t.Fatal("test setup: the default board is expected to tint its states")
	}

	const w, h, x0, y0 = 40, 26, 0, 0
	g := LargeBoardGeometry()
	for _, tc := range []struct {
		name  string
		sq    int
		mut   func(*BoardView)
		mixTo theme.Color
		ratio float64
	}{
		{"selected", 12, func(v *BoardView) { v.Selected = 12 }, walnut.Board.Selected, 0.55},
		{"last move", 12, func(v *BoardView) { v.LastFrom = 12 }, walnut.Board.LastMove, 0.38},
		{"check", 12, func(v *BoardView) { v.CheckAt = 12 }, walnut.Board.CheckSquare, 0.75},
	} {
		v := startingBoard() // e2 holds a white pawn
		v.Selected, v.LastFrom, v.LastTo, v.CheckAt, v.Cursor = -1, -1, -1, -1, -1
		tc.mut(&v)
		out := strings.Join(RenderBoardGrid(v, walnut, g), "\n")
		base := walnut.Board.LightSquare
		if !squareIsLight(tc.sq) {
			base = walnut.Board.DarkSquare
		}
		want := theme.Mix(base, tc.mixTo, tc.ratio)
		for row, cells := range squareCells(t, out, w, h, x0, y0, tc.sq) {
			for col, c := range cells {
				if c.Bg != want {
					t.Errorf("%s: row %d col %d bg = %s, want the whole square %s", tc.name, row, col, c.Bg, want)
				}
			}
		}
		if hasSGRParam(out, "7") {
			t.Errorf("%s: the board uses reverse video", tc.name)
		}
		// The white pawn glyph is on the centre row; it must read as well as
		// on the unhighlighted square, within a small tolerance.
		glyph := squareCells(t, out, w, h, x0, y0, tc.sq)[1][3]
		if glyph.Fg != walnut.Board.LightPiece {
			t.Fatalf("%s: glyph cell is %+v", tc.name, glyph)
		}
		if got, plain := theme.ContrastRatio(glyph.Fg, want), theme.ContrastRatio(glyph.Fg, base); got < plain*0.8 {
			t.Errorf("%s: piece contrast %.2f is much worse than on the plain square (%.2f)", tc.name, got, plain)
		}
	}
}

// TestCursorOnATintedBoardIsBracketsAndKeepsTheTint: aiming at the selected
// piece must not hide the piece or the highlight.
func TestCursorOnATintedBoardIsBracketsAndKeepsTheTint(t *testing.T) {
	walnut := theme.Appearance{Chrome: theme.DefaultChrome(), Board: theme.DefaultBoard(), Size: theme.SizeLarge}
	v := startingBoard()
	v.Selected, v.Cursor, v.LastFrom, v.LastTo, v.CheckAt = 12, 12, -1, -1, -1
	out := strings.Join(RenderBoardGrid(v, walnut, LargeBoardGeometry()), "\n")
	if hasSGRParam(out, "7") {
		t.Fatal("the cursor is reverse video")
	}
	cells := squareCells(t, out, 40, 26, 0, 0, 12)
	want := theme.Mix(walnut.Board.DarkSquare, walnut.Board.Selected, 0.55) // e2 is a light square? checked below
	if squareIsLight(12) {
		want = theme.Mix(walnut.Board.LightSquare, walnut.Board.Selected, 0.55)
	}
	for row, r := range cells {
		for col, c := range r {
			if c.Bg != want {
				t.Errorf("row %d col %d bg = %s, want %s: the cursor changed the tint", row, col, c.Bg, want)
			}
		}
	}
	if cells[1][0].Glyph != "[" || cells[1][5].Glyph != "]" {
		t.Errorf("cursor brackets missing on the middle row: %q %q", cells[1][0].Glyph, cells[1][5].Glyph)
	}
	if !strings.Contains(cells[1][3].Glyph, "♟") && !strings.Contains(cells[1][2].Glyph, "♟") {
		t.Errorf("the piece is hidden under the cursor: %q", cells[1])
	}
	for _, row := range []int{0, 2} {
		if cells[row][0].Glyph != " " {
			t.Errorf("brackets drawn on row %d; they belong on the middle row only", row)
		}
	}
}

// TestCapturesAreWashedAndEmptyLegalSquaresCarryADot: a legal destination is
// the existing dot marker when empty, and a light wash when a piece stands on
// it, so a capture is not left unmarked.
func TestCapturesAreWashedAndEmptyLegalSquaresCarryADot(t *testing.T) {
	walnut := theme.Appearance{Chrome: theme.DefaultChrome(), Board: theme.DefaultBoard(), Size: theme.SizeLarge}
	v := startingBoard()
	v.Selected, v.Cursor, v.LastFrom, v.LastTo, v.CheckAt = -1, -1, -1, -1, -1
	v.LegalTo = []int{20, 52} // e3 (empty) and e7 (a black pawn)
	out := strings.Join(RenderBoardGrid(v, walnut, LargeBoardGeometry()), "\n")

	empty := squareCells(t, out, 40, 26, 0, 0, 20)
	base := walnut.Board.DarkSquare
	if squareIsLight(20) {
		base = walnut.Board.LightSquare
	}
	if empty[0][0].Bg != base {
		t.Errorf("an empty legal square must keep its own colour, got %s want %s", empty[0][0].Bg, base)
	}
	if !strings.Contains(empty[1][2].Glyph+empty[1][3].Glyph, "·") {
		t.Errorf("an empty legal square has no dot: %q", empty[1])
	}
	capture := squareCells(t, out, 40, 26, 0, 0, 52)
	cbase := walnut.Board.DarkSquare
	if squareIsLight(52) {
		cbase = walnut.Board.LightSquare
	}
	if capture[0][0].Bg == cbase || capture[0][0].Bg != theme.Mix(cbase, walnut.Board.LegalMove, 0.30) {
		t.Errorf("an occupied legal square should carry the 30%% wash, got %s", capture[0][0].Bg)
	}
}
