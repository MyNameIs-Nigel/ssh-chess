package view

import (
	"regexp"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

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

	// And it shows up in the render as reverse video, in every theme. The
	// attribute is merged into a combined SGR ("\x1b[7;38;2;...m"), so the
	// check is on the parameter list rather than on a literal "\x1b[7m".
	for _, th := range theme.All() {
		cell := renderCell(v, th, 60)
		if !hasSGRParam(cell, "7") {
			t.Errorf("%s: cursor cell has no reverse video: %q", th.Name, cell)
		}
		// And the square underneath still shows its own highlight.
		plain := renderCell(NewBoardView(), th, 60)
		if cell == plain {
			t.Errorf("%s: cursor cell is indistinguishable from a plain square", th.Name)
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
	th, _ := theme.ByName("brutalist")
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
		cell := ansi.Strip(renderCell(v, th, sq))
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
	light := ansi.Strip(renderCell(v, th, sq))
	darkCell := ansi.Strip(renderCell(v, th, dark))
	if light == darkCell {
		t.Fatalf("light and dark base squares both render as %q", light)
	}
}

// TestEmptyLegalDestinationShowsADot: where you may move should read at a
// glance, not only as a tint.
func TestEmptyLegalDestinationShowsADot(t *testing.T) {
	th := theme.Default()
	v := NewBoardView()
	v.LegalTo = []int{28}

	cell := ansi.Strip(renderCell(v, th, 28))
	if !strings.Contains(cell, th.Glyph("dot")) {
		t.Fatalf("empty legal destination = %q, want a dot glyph", cell)
	}
}

// TestEveryCellIsThreeColumns is the arithmetic the whole board layout rests
// on, swept across every theme and every highlight state.
func TestEveryCellIsThreeColumns(t *testing.T) {
	for _, th := range theme.All() {
		for _, variant := range boardVariants() {
			for sq := 0; sq < 64; sq++ {
				cell := renderCell(variant, th, sq)
				if got := lipgloss.Width(cell); got != CellWidth {
					t.Fatalf("%s square %s is %d columns, want %d: %q",
						th.Name, SquareName(sq), got, CellWidth, ansi.Strip(cell))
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
			out := RenderBoard(v, theme.Default(), size.w, size.h, reg)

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

	RenderBoard(midgameBoard(), theme.Default(), 100, 30, reg)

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
	RenderBoard(midgameBoard(), theme.Default(), 100, 30)
	RenderBoard(midgameBoard(), theme.Default(), 100, 30, nil)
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
