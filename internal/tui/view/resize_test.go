package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
)

// TestResizePromptSaysWhatSizeIsNeededAndWhatTheTerminalIs: below the floor the
// screen has two things to say, and each is a number the player can act on. The
// wording gets shorter as the terminal does, and the numbers are the last thing
// to go.
func TestResizePromptSaysWhatSizeIsNeededAndWhatTheTerminalIs(t *testing.T) {
	for _, a := range testAppearances() {
		for _, sz := range []struct{ w, h int }{
			{79, 24}, {80, 23}, {60, 20}, {40, 10}, {30, 8}, {24, 6}, {22, 4}, {12, 3}, {12, 2},
		} {
			out := ansi.Strip(resizeFrame(a, sz.w, sz.h).String())
			if !strings.Contains(out, "80x24") || !strings.Contains(out, fmt.Sprintf("%dx%d", sz.w, sz.h)) {
				t.Errorf("%s at %dx%d does not say what is needed and what there is:\n%s", appName(a), sz.w, sz.h, out)
			}
			assertMaxWidth(t, out, sz.w)
			assertRowCount(t, out, sz.h)
		}
	}
}

// TestResizePromptIsPaintedOnTheCanvasWithTheBrand: it is a frame like any other,
// every cell painted, with the mark in brass and the size that is wanted in the
// danger colour, and nothing coloured at all in plain mode.
func TestResizePromptIsPaintedOnTheCanvasWithTheBrand(t *testing.T) {
	a := defaultAppearance()
	const w, h = 60, 20
	cv := canvastest.FromANSI(resizeFrame(a, w, h).String(), w, h)
	var brand, need canvas.Cell
	for y := 0; y < h; y++ {
		row := rowString(cv, 0, y, w)
		if i := strings.Index(row, "GAMBIT"); i >= 0 {
			brand = cv.At(len([]rune(row[:i])), y)
		}
		if i := strings.Index(row, "80x24"); i >= 0 {
			need = cv.At(len([]rune(row[:i])), y)
		}
		for x := 0; x < w; x++ {
			if cv.At(x, y).Bg != a.Look.Bg {
				t.Fatalf("cell %d,%d is %q, want the screen ground", x, y, cv.At(x, y).Bg)
			}
		}
	}
	if brand.Fg != a.Look.Accent || brand.Attr&canvas.Bold == 0 {
		t.Errorf("the mark is %+v, want bold brass", brand)
	}
	if need.Fg != a.Look.Danger {
		t.Errorf("the wanted size is %s, want the danger colour", need.Fg)
	}

	plain := resizeFrame(plainAppearance(), w, h).String()
	if strings.Contains(plain, "\x1b[38") || strings.Contains(plain, "\x1b[48") {
		t.Error("the plain prompt carries colour")
	}
	for _, r := range ansi.Strip(plain) {
		if r > 0x7e {
			t.Fatalf("the plain prompt has the non-ASCII %q", r)
		}
	}
}

// TestResizePromptSurvivesAnySize: a terminal that reports nothing at all, or a
// single cell, still gets a bounded frame and never a panic.
func TestResizePromptSurvivesAnySize(t *testing.T) {
	for _, a := range testAppearances() {
		for _, sz := range []struct{ w, h int }{{0, 0}, {1, 1}, {3, 1}, {5, 40}, {200, 1}} {
			out := resizeFrame(a, sz.w, sz.h).String()
			if sz.w == 0 || sz.h == 0 {
				continue
			}
			assertMaxWidth(t, out, sz.w)
			assertRowCount(t, out, sz.h)
		}
	}
}
