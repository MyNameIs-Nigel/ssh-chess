package component

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func clubhouse(t *testing.T) theme.ChromeTheme {
	t.Helper()
	th, ok := theme.ChromeByName("clubhouse")
	if !ok {
		t.Fatal("no clubhouse theme")
	}
	return th
}

func brutalist(t *testing.T) theme.ChromeTheme {
	t.Helper()
	th, ok := theme.ChromeByName("brutalist")
	if !ok {
		t.Fatal("no brutalist theme")
	}
	return th
}

func rowText(cv *canvas.Canvas, y int) string {
	var b strings.Builder
	for x := 0; x < cv.W(); x++ {
		b.WriteString(cv.At(x, y).Glyph)
	}
	return b.String()
}

func TestChipIsBoldGroundTextOnTheVariantColour(t *testing.T) {
	th := clubhouse(t)
	for v, want := range map[Variant]theme.Color{
		Primary: th.Accent, Warning: th.Warn, Danger: th.Danger, Success: th.Good, Ordinary: th.Dim,
	} {
		cv := canvas.NewFor(th, 14, 1)
		end := DrawChip(cv, th, 1, 0, "YOUR MOVE", v)
		if end != 1+ChipWidth("YOUR MOVE") || ChipWidth("YOUR MOVE") != 11 {
			t.Errorf("chip ends at %d, want %d", end, 1+11)
		}
		for x := 1; x < end; x++ {
			c := cv.At(x, 0)
			if c.Bg != want || c.Fg != th.Bg || c.Attr&canvas.Bold == 0 {
				t.Errorf("variant %d cell %d = %+v, want bold %q on %q", v, x, c, th.Bg, want)
			}
		}
		if got := strings.TrimSpace(rowText(cv, 0)); got != "YOUR MOVE" {
			t.Errorf("chip text = %q", got)
		}
		if cv.At(0, 0).Bg == want || cv.At(end, 0).Bg == want {
			t.Error("the chip spilled past its padding")
		}
	}
}

func TestChipIsBracketedWhereThereIsNoColour(t *testing.T) {
	th := brutalist(t)
	cv := canvas.NewFor(th, 14, 1)
	end := DrawChip(cv, th, 0, 0, "YOUR MOVE", Primary)
	if got := rowText(cv, 0)[:end]; got != "[YOUR MOVE]" {
		t.Errorf("plain chip = %q, want [YOUR MOVE]", got)
	}
	if end != ChipWidth("YOUR MOVE") {
		t.Errorf("a plain chip is %d wide, want the coloured chip's %d", end, ChipWidth("YOUR MOVE"))
	}
	if strings.Contains(cv.String(), "48;") || strings.Contains(cv.String(), "\x1b[7") {
		t.Errorf("a plain chip carries colour or reverse video: %q", cv.String())
	}
}

func TestChipTruncates(t *testing.T) {
	th := clubhouse(t)
	cv := canvas.NewFor(th, 12, 1)
	end := DrawChipTruncated(cv, th, 0, 0, "WAITING FOR OPPONENT", Ordinary, 10)
	if end != 10 {
		t.Errorf("a truncated chip ends at %d, want 10", end)
	}
	if end := DrawChipTruncated(cv, th, 0, 0, "X", Ordinary, 2); end != 0 {
		t.Errorf("a chip with no room must draw nothing, ended at %d", end)
	}
}

func TestBandFillsTheRowAndKeepsItsMarkWhenTheRightSideIsTooLong(t *testing.T) {
	th := clubhouse(t)
	cv := canvas.NewFor(th, 60, 2)
	DrawBand(cv, th, Band{Version: "1.4.0", Right: "vs BISHOP · 3+2 BLITZ · move 15 · 2 watching"}, canvas.Rect{W: 60, H: 2})
	for x := 0; x < 60; x++ {
		if cv.At(x, 0).Bg != th.Band {
			t.Fatalf("band cell %d has bg %q, want the band colour", x, cv.At(x, 0).Bg)
		}
		if cv.At(x, 1).Bg == th.Band {
			t.Fatalf("the band spilled onto row 1 at %d", x)
		}
	}
	row := rowText(cv, 0)
	if !strings.HasPrefix(row, "  ♞ GAMBIT v1.4.0") {
		t.Errorf("the mark is missing or moved: %q", row)
	}
	if !strings.Contains(row, "vs BISHOP") || !strings.Contains(row, "…") {
		t.Errorf("an over-long right side must be cut with an ellipsis, not dropped or overrun: %q", row)
	}
	if !strings.HasSuffix(row, "…  ") {
		t.Errorf("the cut text must end at the right margin: %q", row)
	}

	narrow := canvas.NewFor(th, 21, 1)
	DrawBand(narrow, th, Band{Version: "1.4.0", Right: "vs BISHOP"}, canvas.Rect{W: 21, H: 1})
	if got := strings.TrimSpace(rowText(narrow, 0)); got != "♞ GAMBIT v1.4.0" {
		t.Errorf("with no room the right side must vanish, not the mark: %q", got)
	}
}

func TestBandRightIsFlushToTheMargin(t *testing.T) {
	th := clubhouse(t)
	cv := canvas.NewFor(th, 80, 1)
	DrawBand(cv, th, Band{Right: "move 15"}, canvas.Rect{W: 80, H: 1})
	if got := rowText(cv, 0); !strings.HasSuffix(got, "move 15  ") {
		t.Errorf("right text is not 2 cells from the edge: %q", got)
	}
}

func TestBandOnAPlainCanvasHasNoMarkGlyph(t *testing.T) {
	th := brutalist(t)
	cv := canvas.NewFor(th, 30, 1)
	DrawBand(cv, th, Band{Version: "1.0.0", Right: "move 3"}, canvas.Rect{W: 30, H: 1})
	got := rowText(cv, 0)
	for _, r := range got {
		if r > 0x7e {
			t.Fatalf("plain band has a non-ASCII rune %q in %q", r, got)
		}
	}
	if !strings.Contains(got, "GAMBIT v1.0.0") || !strings.Contains(got, "move 3") {
		t.Errorf("plain band = %q", got)
	}
}

func TestDrawKeybarIsARuleAndAKeyRow(t *testing.T) {
	th := clubhouse(t)
	cv := canvas.NewFor(th, 60, 2)
	DrawKeybar(cv, th, []KeyHint{{Key: "enter", Label: "select"}, {Key: "esc", Label: "back"}}, canvas.Rect{W: 60, H: 2})
	if got := rowText(cv, 0); got != strings.Repeat("─", 60) {
		t.Errorf("rule = %q", got)
	}
	if got := rowText(cv, 1); !strings.HasPrefix(got, "  enter select   esc back") {
		t.Errorf("keys = %q", got)
	}
	// Key brass and bold; label muted.
	key, label := cv.At(2, 1), cv.At(8, 1)
	if key.Fg != th.Accent || key.Attr&canvas.Bold == 0 {
		t.Errorf("key = %+v, want bold accent", key)
	}
	if label.Fg != th.Dim || label.Attr&canvas.Bold != 0 {
		t.Errorf("label = %+v, want plain muted", label)
	}
}

func TestDrawKeybarDropsWholeHintsFromTheEnd(t *testing.T) {
	th := clubhouse(t)
	hints := []KeyHint{{"enter", "select"}, {"esc", "back"}, {"?", "help"}, {"q", "quit"}}
	prev := ""
	for w := 8; w <= 60; w++ {
		cv := canvas.NewFor(th, w, 2)
		DrawKeybar(cv, th, hints, canvas.Rect{W: w, H: 2})
		row := strings.TrimRight(rowText(cv, 1), " ")
		for _, frag := range []string{"enter select", "esc back", "? help", "q quit"} {
			if i := strings.Index(row, frag[:3]); i >= 0 && !strings.Contains(row, frag) {
				t.Fatalf("width %d drew half a hint: %q", w, row)
			}
		}
		if len(row) < len(prev) {
			t.Fatalf("width %d shows less than width %d", w, w-1)
		}
		prev = row
	}
	cv := canvas.NewFor(th, 60, 2)
	DrawKeybar(cv, th, hints, canvas.Rect{W: 60, H: 2})
	if !strings.Contains(rowText(cv, 1), "q quit") {
		t.Error("a wide footer must keep every hint")
	}
}

func TestDrawKeybarOnAPlainCanvasIsPlainText(t *testing.T) {
	th := brutalist(t)
	cv := canvas.NewFor(th, 40, 2)
	DrawKeybar(cv, th, []KeyHint{{"enter", "select"}}, canvas.Rect{W: 40, H: 2})
	if got := rowText(cv, 0); got != strings.Repeat("-", 40) {
		t.Errorf("plain rule = %q", got)
	}
	if strings.Contains(cv.String(), "38;") {
		t.Errorf("plain keybar carries colour: %q", cv.String())
	}
}

func TestDrawKeybarSurvivesDegenerateRects(t *testing.T) {
	th := clubhouse(t)
	cv := canvas.NewFor(th, 10, 2)
	DrawKeybar(cv, th, []KeyHint{{"a", "b"}}, canvas.Rect{})
	DrawKeybar(cv, th, nil, canvas.Rect{W: 10, H: 1})
	DrawKeybar(cv, th, []KeyHint{{"a", "b"}}, canvas.Rect{X: 8, W: 10, H: 2})
}
