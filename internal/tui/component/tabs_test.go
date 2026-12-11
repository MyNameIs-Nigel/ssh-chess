package component

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func fourTabs() []Tab {
	return []Tab{
		{ID: "tabs.play", Label: "PLAY", Key: "1", Active: true},
		{ID: "tabs.games", Label: "GAMES", Key: "2"},
		{ID: "tabs.profile", Label: "PROFILE", Key: "3"},
		{ID: "tabs.help", Label: "HELP", Key: "?"},
	}
}

func drawTabs(t *testing.T, th theme.Look, tabs []Tab, w int) (*canvas.Canvas, []TabRect) {
	t.Helper()
	cv := canvas.NewFor(th, w, 1)
	return cv, DrawTabs(cv, th, tabs, canvas.Rect{W: w, H: 1})
}

// TestTabsAreNumberedChips is the strip's look: the four labels with the key
// that switches to each, the active one a brass chip in the ground's ink.
func TestTabsAreNumberedChips(t *testing.T) {
	th := clubhouse(t)
	cv, rects := drawTabs(t, th, fourTabs(), 80)
	if got := strings.TrimRight(rowText(cv, 0), " "); got != "   1 PLAY     2 GAMES     3 PROFILE     ? HELP" {
		t.Errorf("tab strip = %q", got)
	}
	if len(rects) != 4 {
		t.Fatalf("got %d rects, want 4", len(rects))
	}
	for x := rects[0].Rect.X; x < rects[0].Rect.X+rects[0].Rect.W; x++ {
		if c := cv.At(x, 0); c.Bg != th.Accent || c.Fg != th.Bg || c.Attr&canvas.Bold == 0 {
			t.Fatalf("active chip cell %d = %+v, want bold ground ink on the accent", x, c)
		}
	}
	if c := cv.At(rects[1].Rect.X+1, 0); c.Fg != th.Dim || c.Bg == th.Accent {
		t.Errorf("an inactive tab = %+v, want muted text on the ground", c)
	}
}

// TestTabRectsAreExactlyTheChips: a hitbox is the chip's cells and nothing
// else, so the gap between two tabs is not clickable.
func TestTabRectsAreExactlyTheChips(t *testing.T) {
	th := clubhouse(t)
	cv, rects := drawTabs(t, th, fourTabs(), 100)
	for i, r := range rects {
		if r.Rect.H != 1 || r.Rect.Y != 0 {
			t.Errorf("tab %d rect = %+v, want one row at y 0", i, r.Rect)
		}
		text := tabText(fourTabs()[i], true)
		if r.Rect.W != canvas.Width(text)+2 {
			t.Errorf("tab %d is %d wide, want its text and a cell of padding each side (%d)", i, r.Rect.W, canvas.Width(text)+2)
		}
		if got := strings.TrimSpace(rowText(cv.Window(r.Rect), 0)); got != text {
			t.Errorf("tab %d rect holds %q, want %q", i, got, text)
		}
		if i > 0 {
			prev := rects[i-1].Rect
			if r.Rect.X-(prev.X+prev.W) != tabGap {
				t.Errorf("gap before tab %d = %d, want %d", i, r.Rect.X-(prev.X+prev.W), tabGap)
			}
		}
	}
}

// TestFocusedTabIsMarkedWithoutColour: focus is a ▸ before the chip and bold
// text, so it survives a terminal with no colour, and never moves the chip.
func TestFocusedTabIsMarkedWithoutColour(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		tabs := fourTabs()
		_, plain := drawTabs(t, th, tabs, 80)
		tabs[1].Focused = true
		cv, focused := drawTabs(t, th, tabs, 80)
		g := focused[1].Rect
		if got := cv.At(g.X-1, 0).Glyph; got != th.Glyph("arrow") {
			t.Errorf("%s: marker cell = %q, want %q", lookName(th), got, th.Glyph("arrow"))
		}
		if plain[1].Rect != g {
			t.Errorf("%s: focusing a tab moved its chip: %+v -> %+v", lookName(th), plain[1].Rect, g)
		}
		if cv.At(g.X+1, 0).Attr&canvas.Bold == 0 {
			t.Errorf("%s: a focused tab's label is not bold", lookName(th))
		}
		if strings.Contains(cv.String(), "\x1b[7") {
			t.Errorf("%s: a focused tab is reverse video", lookName(th))
		}
	}
}

// TestActiveAndFocusedTabsDiffer: the active chip with focus and without must
// not render the same.
func TestActiveAndFocusedTabsDiffer(t *testing.T) {
	th := clubhouse(t)
	a, _ := drawTabs(t, th, []Tab{{ID: "a", Label: "PLAY", Key: "1", Active: true}}, 30)
	f, _ := drawTabs(t, th, []Tab{{ID: "a", Label: "PLAY", Key: "1", Active: true, Focused: true}}, 30)
	if rowText(a, 0) == rowText(f, 0) {
		t.Fatal("an active tab with focus reads the same as one without")
	}
}

func TestPlainTabsAreBracketed(t *testing.T) {
	th := brutalist(t)
	cv, _ := drawTabs(t, th, fourTabs(), 80)
	row := rowText(cv, 0)
	if !strings.Contains(row, "[1 PLAY]") || !strings.Contains(row, " 2 GAMES ") {
		t.Errorf("plain tab strip = %q, want [1 PLAY] bracketed and the others bare", row)
	}
	if strings.Contains(cv.String(), "38;") || strings.Contains(cv.String(), "48;") {
		t.Errorf("a plain tab strip carries colour: %q", cv.String())
	}
}

// TestNarrowTabsDropKeysThenWholeChips: a strip too narrow for its keys shows
// the bare labels; too narrow for those, it stops after the last chip that
// fits whole. A label is never cut.
func TestNarrowTabsDropKeysThenWholeChips(t *testing.T) {
	th := clubhouse(t)
	cv, rects := drawTabs(t, th, fourTabs(), 40)
	if len(rects) != 4 || strings.Contains(rowText(cv, 0), "1 PLAY") {
		t.Errorf("at 40 columns want four bare labels, got %d rects: %q", len(rects), rowText(cv, 0))
	}
	for w := 0; w <= 60; w++ {
		cv, rects := drawTabs(t, th, fourTabs(), w)
		for _, r := range rects {
			if r.Rect.X+r.Rect.W > w {
				t.Fatalf("width %d: chip %+v overruns", w, r.Rect)
			}
		}
		row := rowText(cv, 0)
		for _, label := range []string{"PLAY", "GAMES", "PROFILE", "HELP"} {
			if i := strings.Index(row, label[:2]); i >= 0 && !strings.Contains(row, label) {
				t.Fatalf("width %d: label %q is cut in %q", w, label, row)
			}
		}
	}
}

func TestTabsDegenerateInputs(t *testing.T) {
	th := clubhouse(t)
	cv := canvas.NewFor(th, 10, 1)
	if got := DrawTabs(cv, th, nil, canvas.Rect{W: 10, H: 1}); got != nil {
		t.Errorf("no tabs drew %v", got)
	}
	if got := DrawTabs(cv, th, fourTabs(), canvas.Rect{}); got != nil {
		t.Errorf("an empty rect drew %v", got)
	}
	DrawTabs(cv, th, []Tab{{}}, canvas.Rect{W: 10, H: 1}) // a zero Tab must not panic
	_ = focus.ID("")
}

func TestBandDrawsHandleBoldAndRecordMuted(t *testing.T) {
	th := clubhouse(t)
	cv := canvas.NewFor(th, 80, 1)
	DrawBand(cv, th, Band{Version: "1.4.0", Handle: "WINTER GAMBIT #ta6WU", Record: "0W 2L 0D"}, canvas.Rect{W: 80, H: 1})
	row := rowText(cv, 0)
	if !strings.HasSuffix(row, "WINTER GAMBIT #ta6WU  0W 2L 0D  ") {
		t.Fatalf("band = %q, want handle then record ending 2 cells from the edge", row)
	}
	h, r := cv.At(80-2-8-2-1, 0), cv.At(80-3, 0)
	if h.Fg != th.Ink || h.Attr&canvas.Bold == 0 || h.Bg != th.Band {
		t.Errorf("handle = %+v, want bold ink on the band", h)
	}
	if r.Fg != th.Dim || r.Attr&canvas.Bold != 0 || r.Bg != th.Band {
		t.Errorf("record = %+v, want muted on the band", r)
	}
}

// TestBandIdentityGivesWayRecordFirst: the handle is cut with an ellipsis only
// once the record has gone, and the mark and version never move.
func TestBandIdentityGivesWayRecordFirst(t *testing.T) {
	th := clubhouse(t)
	long := "THUNDEROUS OBSIDIAN GRANDMASTER #9fd41a2c"
	for w := 20; w <= 90; w++ {
		cv := canvas.NewFor(th, w, 1)
		DrawBand(cv, th, Band{Version: "1.4.0", Handle: long, Record: "12W 8L 3D"}, canvas.Rect{W: w, H: 1})
		row := rowText(cv, 0)
		if !strings.HasPrefix(row, "  ♞ GAMBIT v1.4.0") {
			t.Fatalf("width %d: the mark moved: %q", w, row)
		}
		if strings.Contains(row, "12W 8L 3D") && !strings.Contains(row, long) {
			t.Fatalf("width %d: the handle was cut while the record was kept: %q", w, row)
		}
	}
	cv := canvas.NewFor(th, 80, 1)
	DrawBand(cv, th, Band{Version: "1.4.0", Handle: long, Record: "12W 8L 3D"}, canvas.Rect{W: 80, H: 1})
	if row := rowText(cv, 0); !strings.Contains(row, long) || !strings.Contains(row, "12W 8L 3D") {
		t.Errorf("at 80 columns the longest handle and a record must both fit: %q", row)
	}
}

func TestBandHandleOnAPlainCanvas(t *testing.T) {
	th := brutalist(t)
	cv := canvas.NewFor(th, 60, 1)
	DrawBand(cv, th, Band{Version: "1.0.0", Handle: "IRON BISHOP", Record: "0W 2L 0D"}, canvas.Rect{W: 60, H: 1})
	if row := rowText(cv, 0); !strings.Contains(row, "IRON BISHOP  0W 2L 0D") {
		t.Errorf("plain band = %q", row)
	}
	if strings.Contains(cv.String(), "38;") {
		t.Error("plain band carries colour")
	}
}
