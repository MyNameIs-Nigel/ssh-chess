package sprite

import (
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

var heroLook = HeroLook{Brass: "#e8b860", BrassDim: "#8f6f2a", Eye: "#231c17"}

func ground(w, h int) *canvas.Canvas {
	return canvas.New(w, h, canvas.Style{Fg: "#eee6d2", Bg: "#0d1512"})
}

// TestKnightStandsOnAPlinthInsideItsRectangle: the figure fills the top of its
// rectangle, the brass plinth the bottom, and nothing is drawn outside it.
func TestKnightStandsOnAPlinthInsideItsRectangle(t *testing.T) {
	const w, h = 30, 34
	cv := ground(w+8, KnightRows(h)+4)
	DrawKnight(cv, 4, 2, w, h, heroLook)

	for y := 0; y < cv.H(); y++ {
		for x := 0; x < cv.W(); x++ {
			inside := x >= 4 && x < 4+w && y >= 2 && y < 2+KnightRows(h)
			if !inside && (cv.At(x, y).Glyph != " " || cv.At(x, y).Bg != "#0d1512") {
				t.Fatalf("cell %d,%d outside the hero's rectangle was drawn on: %+v", x, y, cv.At(x, y))
			}
		}
	}

	var ivory, brass int
	for y := 0; y < KnightRows(h); y++ {
		for x := 0; x < w; x++ {
			c := cv.At(4+x, 2+y)
			switch {
			case c.Fg == knightIvory || c.Bg == knightIvory || c.Fg == knightRim:
				ivory++
				if y >= KnightRows(h)-3 {
					t.Fatalf("ivory in the plinth's rows at %d,%d", x, y)
				}
			case c.Fg == heroLook.Brass || c.Bg == heroLook.Brass:
				brass++
				if y < KnightRows(h)-4 {
					t.Fatalf("brass above the plinth at %d,%d", x, y)
				}
			}
		}
	}
	if ivory < 60 || brass < 20 {
		t.Errorf("the knight has %d ivory and %d brass cells; it is not drawn", ivory, brass)
	}
}

// TestKnightFacesLeft: the nose is on the left, the mane on the right, so the
// body is heavier to the right of centre.
func TestKnightFacesLeft(t *testing.T) {
	g := rasterise(30, 34)
	var left, right int
	for y := 0; y < 28; y++ {
		for x := 0; x < 30; x++ {
			if g.at(x, y) == roleNone {
				continue
			}
			if x < 15 {
				left++
			} else {
				right++
			}
		}
	}
	if right <= left {
		t.Errorf("%d pixels left of centre, %d right: the head should lean left with the body behind it", left, right)
	}
}

func TestKnightIsRasterisedOncePerSize(t *testing.T) {
	cv := ground(40, 20)
	DrawKnight(cv, 0, 0, 22, 24, heroLook)
	first := knights.m[[2]int{22, 24}]
	if first == nil {
		t.Fatal("the knight was not cached")
	}
	DrawKnight(cv, 0, 0, 22, 24, heroLook)
	if knights.m[[2]int{22, 24}] != first {
		t.Error("a second draw at the same size rasterised again")
	}
	a := testing.AllocsPerRun(20, func() { DrawKnight(cv, 0, 0, 22, 24, heroLook) })
	if a > 4 {
		t.Errorf("a cached knight draw allocates %v times; the raster is meant to be shared", a)
	}
}

func TestKnightOnAPlainCanvasDrawsNothing(t *testing.T) {
	cv := canvas.NewPlain(40, 20)
	DrawKnight(cv, 0, 0, 30, 34, heroLook)
	DrawFloor(cv, 0, 0, 30, 2, FloorLook{Light: "#c9a774", Dark: "#86582c", Ground: "#0d1512"})
	if got := ansi.Strip(cv.String()); len(got) != 20*(40+1)-1 && got != "" {
		for _, r := range got {
			if r != ' ' && r != '\n' {
				t.Fatalf("a plain canvas was drawn on: %q", got)
			}
		}
	}
}

func TestKnightDegenerateSizes(t *testing.T) {
	cv := ground(10, 10)
	for _, s := range [][2]int{{0, 0}, {1, 1}, {2, 5}, {5, 2}, {-3, 4}} {
		DrawKnight(cv, 0, 0, s[0], s[1], heroLook) // must not panic
	}
}

// TestFloorFadesAtBothEndsAndAlternates: full-colour tiles in the middle that
// alternate by column block and by row, ground at the ends.
func TestFloorFadesAtBothEndsAndAlternates(t *testing.T) {
	look := FloorLook{Light: "#c9a774", Dark: "#86582c", Ground: "#0d1512"}
	cv := ground(60, 3)
	DrawFloor(cv, 5, 0, 48, 2, look)

	if cv.At(5, 0).Bg != look.Ground || cv.At(5+47, 1).Bg != look.Ground {
		t.Errorf("the floor's ends are %q and %q, want the ground %q", cv.At(5, 0).Bg, cv.At(52, 1).Bg, look.Ground)
	}
	mid := func(x, y int) theme.Color { return cv.At(5+x, y).Bg }
	if mid(20, 0) == mid(20, 1) {
		t.Error("the two rows of the floor are the same colour: it is not a checkerboard")
	}
	if mid(18, 0) == mid(24, 0) {
		t.Error("neighbouring tiles of a row are the same colour")
	}
	if mid(20, 0) != mid(20+2*floorTile, 0) {
		t.Error("tiles two apart should match")
	}
	if cv.At(4, 0).Bg != "#0d1512" || cv.At(53, 1).Glyph != " " || cv.At(5, 2).Bg != "#0d1512" {
		t.Error("the floor drew outside its rectangle")
	}
}

func TestGradientMixesOncePerRow(t *testing.T) {
	ink := Gradient("#ffe6a8", "#b98234")
	if ink(0) != "#ffe6a8" || ink(6) != "#b98234" {
		t.Errorf("gradient ends = %q, %q", ink(0), ink(6))
	}
	if ink(-5) != ink(0) || ink(99) != ink(6) {
		t.Error("rows outside the font clamp to its ends")
	}
	if a := testing.AllocsPerRun(50, func() { _ = ink(3) }); a != 0 {
		t.Errorf("drawing with a gradient allocates %v per cell; the colours are meant to be mixed once", a)
	}
}
