package view

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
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

	// And it shows up in the render at every size and in every theme: as
	// reverse video on the boards with no square backgrounds to tint, and as
	// brackets or corner notches (never reverse video, which swaps piece and
	// square and hides the piece) on tinted ones.
	for _, a := range testAppearances() {
		for _, g := range BoardGeometries() {
			with := boardCanvas(v, a, g)
			without := boardCanvas(NewBoardView(), a, g)
			cells := squareCells(with, v, g, 60)
			name := a.Chrome.Name + "/" + g.Name
			if plainSquare(with, v, g, 60) == plainSquare(without, NewBoardView(), g, 60) &&
				strings.Join(boardRows(v, a, g), "") == strings.Join(boardRows(NewBoardView(), a, g), "") {
				t.Errorf("%s: the cursor square is indistinguishable from a plain one", name)
			}
			reversed := false
			for _, row := range cells {
				for _, c := range row {
					reversed = reversed || c.Attr&canvas.Reverse != 0
				}
			}
			if a.SquareStyle() == theme.SquareTinted {
				if reversed {
					t.Errorf("%s: a tinted board's cursor must not be reverse video", name)
				}
			} else if !reversed {
				t.Errorf("%s: the cursor has no reverse video on a board without backgrounds", name)
			}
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
// still be tellable apart by its frame characters alone, at every size.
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

	for _, g := range candidateGeometries(theme.SizeAuto, true) {
		seen := map[string]string{}
		for name, build := range states {
			v := NewBoardView()
			v.Board[sq].Piece = WhiteKnight
			build(&v)
			cv := boardCanvas(v, a, g)
			cell := ansi.Strip(plainSquare(cv, v, g, sq))
			// With no colour the cursor is reverse video, which text alone cannot show.
			for _, row := range squareCells(cv, v, g, sq) {
				for _, c := range row {
					if c.Attr&canvas.Reverse != 0 {
						cell += "/reverse"
						break
					}
				}
			}
			if other, dup := seen[cell]; dup {
				t.Fatalf("%s: %q and %q both render as %q with colour stripped", g.Name, name, other, cell)
			}
			seen[cell] = name
		}

		// The base light and base dark squares must also differ from each other,
		// or the board loses its checker pattern entirely.
		v := NewBoardView()
		// Empty squares: on the grid it is the dot that marks a dark one.
		cv := boardCanvas(v, a, g)
		if plainSquare(cv, v, g, sq) == plainSquare(cv, v, g, dark) {
			t.Fatalf("%s: light and dark base squares render identically", g.Name)
		}
	}
}

// TestEmptyLegalDestinationShowsADot: where you may move should read at a
// glance, not only as a tint — a dot glyph below the pixel size, the two-cell
// centre dot at it.
func TestEmptyLegalDestinationShowsADot(t *testing.T) {
	a := defaultAppearance()
	v := NewBoardView()
	v.LegalTo = []int{28}

	for _, g := range BoardGeometries() {
		want := a.Chrome.Glyph("dot")
		if g.pixelSquares() {
			want = "▐▌"
		}
		got := plainSquare(boardCanvas(v, a, g), v, g, 28)
		if !strings.Contains(got, want) {
			t.Errorf("%s: empty legal destination = %q, want %q", g.Name, got, want)
		}
	}
}

// TestEverySquareIsPaintedEdgeToEdge is the arithmetic the whole board layout
// rests on, swept across every theme, size and highlight state: a square is
// exactly its geometry's cells, each holding one glyph and, on a board with
// backgrounds, an explicit background, so no cell of a square can show the
// terminal's own colour.
func TestEverySquareIsPaintedEdgeToEdge(t *testing.T) {
	for _, a := range testAppearances() {
		for _, g := range BoardGeometries() {
			for name, variant := range boardVariants() {
				cv := boardCanvas(variant, a, g)
				for sq := 0; sq < 64; sq++ {
					cells := squareCells(cv, variant, g, sq)
					if len(cells) != g.CellHeight {
						t.Fatalf("%s/%s square %s has %d rows, want %d", a.Chrome.Name, g.Name, SquareName(sq), len(cells), g.CellHeight)
					}
					for _, row := range cells {
						if len(row) != g.CellWidth {
							t.Fatalf("%s/%s/%s square %s is %d columns, want %d", a.Chrome.Name, g.Name, name, SquareName(sq), len(row), g.CellWidth)
						}
						for _, c := range row {
							if c.Glyph == "" || ansi.StringWidth(c.Glyph) != 1 {
								t.Fatalf("%s/%s square %s has a cell with glyph %q", a.Chrome.Name, g.Name, SquareName(sq), c.Glyph)
							}
							if a.SquareStyle() == theme.SquareTinted && c.Bg == "" {
								t.Fatalf("%s/%s/%s square %s has a cell with no background", a.Chrome.Name, g.Name, name, SquareName(sq))
							}
						}
					}
				}
			}
		}
	}
}

// boardOriginOf is where the board's top-left cell is on a rendered frame.
func boardOriginOf(t *testing.T, a theme.Appearance, v BoardView, w, h int) (x, y int, g BoardGeometry) {
	t.Helper()
	fit := fitFor(a, w, h)
	rc := layoutGameplay(fit.Layout, v, a, w, h)
	return rc.Board.X, rc.Board.Y, rc.Geometry
}

// TestHitboxesMatchWhatWasDrawn is the mouse contract. It does not trust the
// layout's arithmetic alone — it reads the rendered frame back and checks the
// registry agrees with what is on screen: the rank labels sit beside the
// squares they label and every man's letter sits inside the box that resolves
// to his square.
func TestHitboxesMatchWhatWasDrawn(t *testing.T) {
	for _, flipped := range []bool{false, true} {
		for _, size := range []struct{ w, h int }{{80, 24}, {100, 30}, {120, 32}, {200, 60}} {
			a := defaultAppearance()
			v := midgameBoard()
			v.Flipped = flipped

			reg := hitbox.New()
			out := RenderBoard(v, a, size.w, size.h, reg)
			if reg.Len() != 64 {
				t.Fatalf("registered %d boxes, want 64", reg.Len())
			}
			cv := canvas.FromANSI(out, size.w, size.h)
			bx, by, g := boardOriginOf(t, a, v, size.w, size.h)

			// The rank label beside the first row is the top rank.
			if got, want := cv.At(bx, by+g.CellHeight/2).Glyph, string(topRank(flipped)); got != want {
				t.Fatalf("flipped=%v %dx%d: top rank label = %q, want %q", flipped, size.w, size.h, got, want)
			}
			box, ok := reg.At(bx+RankGutter+1, by)
			if !ok {
				t.Fatalf("flipped=%v %dx%d: no hitbox at the first cell of the top rank", flipped, size.w, size.h)
			}
			wantSq := SquareIndex(0, 7)
			if flipped {
				wantSq = SquareIndex(7, 0)
			}
			if box.Data.(int) != wantSq {
				t.Fatalf("flipped=%v: first cell of the top rank resolves to %s, want %s",
					flipped, SquareName(box.Data.(int)), SquareName(wantSq))
			}

			// Every box is exactly its square's block, and what is drawn in it
			// is that square's man.
			for sq := 0; sq < 64; sq++ {
				b, n := bbox(reg, "square:"+SquareName(sq), size.w, size.h)
				if b.W != g.CellWidth || b.H != g.CellHeight || n != g.CellWidth*g.CellHeight {
					t.Fatalf("%s box is %dx%d over %d cells, want exactly %dx%d", SquareName(sq), b.W, b.H, n, g.CellWidth, g.CellHeight)
				}
				p := v.Board[sq].Piece
				if p.IsEmpty() || p.Type() == Pawn {
					continue
				}
				c := cv.At(b.X+g.CellWidth/2, b.Y+g.CellHeight/2)
				if want := pieceMarker(a, g, p); c.Glyph != want {
					t.Errorf("flipped=%v %dx%d: %s's box centre shows %q, want %q", flipped, size.w, size.h, SquareName(sq), c.Glyph, want)
				}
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

// pixelState draws one square of a start-position board at the Large geometry
// on the walnut board and returns it with the board's squares for reference.
func pixelState(t *testing.T, sq int, mut func(*BoardView)) (cells [][]canvas.Cell, base theme.Color, a theme.Appearance) {
	t.Helper()
	a = walnutAppearance(theme.SizeLarge)
	if !a.Board.TintStates {
		t.Fatal("test setup: the default board is expected to tint its states")
	}
	v := startingBoard() // e2 holds a white pawn
	v.Selected, v.LastFrom, v.LastTo, v.CheckAt, v.Cursor = -1, -1, -1, -1, -1
	mut(&v)
	g := LargeBoardGeometry()
	base = a.Board.LightSquare
	if !squareIsLight(sq) {
		base = a.Board.DarkSquare
	}
	return squareCells(boardCanvas(v, a, g), v, g, sq), base, a
}

// TestTintedStatesFillTheWholeSquare is the regression for the bright band:
// on a tinted board every square state is one background across every cell of
// the square (so no row is picked out), no state is drawn as reverse video, the
// tint is the square's own colour mixed toward the state's, and the piece keeps
// at least the legibility it had on the plain square.
func TestTintedStatesFillTheWholeSquare(t *testing.T) {
	for _, tc := range []struct {
		name  string
		mut   func(*BoardView)
		mixTo func(theme.Appearance) theme.Color
		ratio float64
	}{
		{"selected", func(v *BoardView) { v.Selected = 12 }, func(a theme.Appearance) theme.Color { return a.Board.Selected }, 0.55},
		{"last move", func(v *BoardView) { v.LastFrom = 12 }, func(a theme.Appearance) theme.Color { return a.Board.LastMove }, 0.38},
		{"check", func(v *BoardView) { v.CheckAt = 12 }, func(a theme.Appearance) theme.Color { return a.Board.CheckSquare }, 0.75},
	} {
		cells, base, a := pixelState(t, 12, tc.mut)
		want := theme.Mix(base, tc.mixTo(a), tc.ratio)
		for row, r := range cells {
			for col, c := range r {
				if c.Bg != want {
					t.Errorf("%s: row %d col %d bg = %s, want the whole square %s", tc.name, row, col, c.Bg, want)
				}
				if c.Attr&canvas.Reverse != 0 {
					t.Errorf("%s: the board uses reverse video", tc.name)
				}
			}
		}
		// The pawn is solid at the centre; it must read as well as on the
		// unhighlighted square, within a small tolerance.
		body := cells[1][3]
		if body.Fg != a.Board.LightPiece {
			t.Fatalf("%s: body cell is %+v", tc.name, body)
		}
		if got, plain := theme.ContrastRatio(body.Fg, want), theme.ContrastRatio(body.Fg, base); got < plain*0.8 {
			t.Errorf("%s: piece contrast %.2f is much worse than on the plain square (%.2f)", tc.name, got, plain)
		}
	}
}

// TestCursorOnAPixelBoardIsNotchesAndKeepsTheTintAndThePiece: aiming at the
// selected piece must hide neither the piece nor the highlight. The cursor's
// corner notches win the corners over the selection's, and nothing else
// changes.
func TestCursorOnAPixelBoardIsNotchesAndKeepsTheTintAndThePiece(t *testing.T) {
	withCursor, base, a := pixelState(t, 12, func(v *BoardView) { v.Selected, v.Cursor = 12, 12 })
	without, _, _ := pixelState(t, 12, func(v *BoardView) { v.Selected = 12 })
	want := theme.Mix(base, a.Board.Selected, 0.55)

	for r := range withCursor {
		for c, cell := range withCursor[r] {
			if cell.Bg != want {
				t.Errorf("row %d col %d bg = %s, want %s: the cursor changed the tint", r, c, cell.Bg, want)
			}
			corner := (c == 0 || c == 5) && (r == 0 || r == 2)
			switch {
			case corner && cell.Fg != sprite.CursorInk:
				t.Errorf("corner %d,%d = %+v, want the cursor's white notch", c, r, cell)
			case corner && cell.Glyph == " ":
				t.Errorf("corner %d,%d has no notch", c, r)
			case !corner && cell != without[r][c]:
				t.Errorf("cell %d,%d changed under the cursor: %+v -> %+v", c, r, without[r][c], cell)
			}
		}
	}
	// The piece itself is untouched: the body of the pawn is still there.
	if withCursor[1][3].Glyph != "█" || withCursor[1][3].Fg != a.Board.LightPiece {
		t.Errorf("the pawn is hidden under the cursor: %+v", withCursor[1][3])
	}
}

// TestSmallerBoardsKeepTheCursorBrackets: below the pixel size the cursor is
// still a pair of brackets on the middle row over the square's own tint.
func TestSmallerBoardsKeepTheCursorBrackets(t *testing.T) {
	a := walnutAppearance(theme.SizeStandard)
	v := startingBoard()
	v.Selected, v.Cursor, v.LastFrom, v.LastTo, v.CheckAt = 12, 12, -1, -1, -1
	for _, g := range []BoardGeometry{CompactBoardGeometry(), StandardBoardGeometry()} {
		cells := squareCells(boardCanvas(v, a, g), v, g, 12)
		mid := cells[g.CellHeight/2]
		if mid[0].Glyph != "[" || mid[g.CellWidth-1].Glyph != "]" {
			t.Errorf("%s: cursor brackets missing on the middle row: %q", g.Name, glyphs(mid))
		}
		if !strings.Contains(glyphs(mid), "♟") {
			t.Errorf("%s: the piece is hidden under the cursor: %q", g.Name, glyphs(mid))
		}
		want := theme.Mix(a.Board.DarkSquare, a.Board.Selected, 0.55)
		if squareIsLight(12) {
			want = theme.Mix(a.Board.LightSquare, a.Board.Selected, 0.55)
		}
		for r, row := range cells {
			for c, cell := range row {
				if cell.Bg != want {
					t.Errorf("%s: row %d col %d bg = %s, want %s", g.Name, r, c, cell.Bg, want)
				}
			}
		}
	}
}

// TestCapturesAreNotchedAndEmptyLegalSquaresCarryADot: a legal destination is
// the centre dot when empty and dark corner notches when a man stands on it,
// both in the square darkened. The pixel board never washes the square, so
// the man keeps his colours.
func TestCapturesAreNotchedAndEmptyLegalSquaresCarryADot(t *testing.T) {
	a := walnutAppearance(theme.SizeLarge)
	v := startingBoard()
	v.Selected, v.Cursor, v.LastFrom, v.LastTo, v.CheckAt = -1, -1, -1, -1, -1
	v.LegalTo = []int{20, 52} // e3 (empty) and e7 (a black pawn)
	g := LargeBoardGeometry()
	cv := boardCanvas(v, a, g)

	base := func(sq int) theme.Color {
		if squareIsLight(sq) {
			return a.Board.LightSquare
		}
		return a.Board.DarkSquare
	}

	empty := squareCells(cv, v, g, 20)
	for r := range empty {
		for c := range empty[r] {
			if empty[r][c].Bg != base(20) {
				t.Fatalf("an empty legal square must keep its own colour, cell %d,%d is %s want %s", c, r, empty[r][c].Bg, base(20))
			}
		}
	}
	if got := empty[1][2].Glyph + empty[1][3].Glyph; got != "▐▌" {
		t.Errorf("an empty legal square has no dot: %q", squareText(empty))
	}
	if empty[1][2].Fg != sprite.Shade(base(20)) {
		t.Errorf("dot ink = %s, want the square darkened %s", empty[1][2].Fg, sprite.Shade(base(20)))
	}

	capture := squareCells(cv, v, g, 52)
	for r := range capture {
		for c := range capture[r] {
			if capture[r][c].Bg != base(52) {
				t.Fatalf("a capture must not wash the square, cell %d,%d is %s want %s", c, r, capture[r][c].Bg, base(52))
			}
		}
	}
	for _, corner := range [][2]int{{0, 0}, {5, 0}, {0, 2}, {5, 2}} {
		cell := capture[corner[1]][corner[0]]
		if cell.Glyph == " " || cell.Fg != sprite.Shade(base(52)) {
			t.Errorf("capture corner %v = %+v, want a notch in the square darkened", corner, cell)
		}
	}
}

// TestSmallerBoardsStillWashACapture: where there is no room for notches the
// capture keeps its 30% wash and an empty destination its dot.
func TestSmallerBoardsStillWashACapture(t *testing.T) {
	a := walnutAppearance(theme.SizeStandard)
	v := startingBoard()
	v.Selected, v.Cursor, v.LastFrom, v.LastTo, v.CheckAt = -1, -1, -1, -1, -1
	v.LegalTo = []int{20, 52}
	g := StandardBoardGeometry()
	cv := boardCanvas(v, a, g)

	cbase := a.Board.DarkSquare
	if squareIsLight(52) {
		cbase = a.Board.LightSquare
	}
	if got, want := squareCells(cv, v, g, 52)[0][0].Bg, theme.Mix(cbase, a.Board.LegalMove, 0.30); got != want {
		t.Errorf("an occupied legal square should carry the 30%% wash, got %s want %s", got, want)
	}
	if !strings.Contains(plainSquare(cv, v, g, 20), a.Chrome.Glyph("dot")) {
		t.Errorf("an empty legal square has no dot: %q", plainSquare(cv, v, g, 20))
	}
}
