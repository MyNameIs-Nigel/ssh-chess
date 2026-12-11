package view

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func setupIDs(v SetupView) []string {
	ids := []string{string(v.Start.ID)}
	for _, o := range v.Opponents {
		ids = append(ids, string(o.ID))
	}
	for _, c := range v.Times {
		ids = append(ids, string(c.ID))
	}
	for _, c := range v.Colours {
		ids = append(ids, string(c.ID))
	}
	return ids
}

// TestSetupMatchesTheApprovedCompositionAt120x32.
func TestSetupMatchesTheApprovedCompositionAt120x32(t *testing.T) {
	v := setupFixture()
	l := layoutSetup(layoutShell(120, 32), v, false)
	if !l.Roomy {
		t.Fatal("120x32 must be the two-column page")
	}
	want := map[string]canvas.Rect{
		"title": {X: 2, Y: 5, W: 115, H: 1}, "opp0": {X: 2, Y: 8, W: 58, H: 5}, "opp3": {X: 2, Y: 23, W: 58, H: 5},
		"time0": {X: 63, Y: 8, W: 10, H: 4}, "time4": {X: 107, Y: 8, W: 10, H: 4},
		"col0": {X: 63, Y: 14, W: 17, H: 5}, "col2": {X: 99, Y: 14, W: 17, H: 5},
		"summary": {X: 63, Y: 21, W: 54, H: 2}, "start": {X: 63, Y: 24, W: 54, H: 3},
	}
	got := map[string]canvas.Rect{
		"title": l.Title, "opp0": l.Opp[0], "opp3": l.Opp[3], "time0": l.Time[0], "time4": l.Time[4],
		"col0": l.Colour[0], "col2": l.Colour[2], "summary": l.Summary, "start": l.Start,
	}
	for k, w := range want {
		if got[k] != w {
			t.Errorf("%s = %+v, want %+v", k, got[k], w)
		}
	}
}

// TestSetupFitsEverySizeWithEveryChoiceWholeAndApart: at every size, every choice
// is inside the page, none overlaps another, and each has the one hitbox of its
// full rectangle.
func TestSetupFitsEverySizeWithEveryChoiceWholeAndApart(t *testing.T) {
	a := defaultAppearance()
	for _, sz := range []struct{ w, h int }{{80, 24}, {90, 26}, {100, 28}, {100, 30}, {120, 24}, {120, 32}, {160, 40}, {200, 60}} {
		for _, n := range []int{3, 4} {
			v := setupFixture()
			v.Opponents = v.Opponents[:n]
			sr := layoutShell(sz.w, sz.h)
			l := layoutSetup(sr, v, false)

			var all []canvas.Rect
			all = append(all, l.Opp...)
			all = append(all, l.Time...)
			all = append(all, l.Colour...)
			all = append(all, l.Start)
			for i, r := range all {
				if !inside(sr.Page, r) {
					t.Errorf("%dx%d n=%d: item %d %+v is outside the page %+v", sz.w, sz.h, n, i, r, sr.Page)
				}
				for j := i + 1; j < len(all); j++ {
					if overlap(r, all[j]) {
						t.Errorf("%dx%d n=%d: items %d %+v and %d %+v overlap", sz.w, sz.h, n, i, r, j, all[j])
					}
				}
			}
			if !inside(sr.Page, l.Summary) || overlap(l.Summary, l.Start) {
				t.Errorf("%dx%d n=%d: the summary %+v is clipped or on the button", sz.w, sz.h, n, l.Summary)
			}

			reg := hitbox.New()
			RenderSetup(v, a, sz.w, sz.h, reg)
			for _, id := range setupIDs(v) {
				r, cells := bbox(reg, id, sz.w, sz.h)
				if cells == 0 || cells != r.W*r.H {
					t.Errorf("%dx%d n=%d: %s hitbox is %d cells in %+v", sz.w, sz.h, n, id, cells, r)
				}
			}
			// The cards of a column do not share a target, and the gaps hold none.
			for y := sr.Page.Y; y < sr.Page.Y+sr.Page.H; y++ {
				for x := sr.X0; x < sr.X0+sr.CW; x++ {
					if b, ok := reg.At(x, y); ok {
						hit := false
						for _, r := range all {
							if x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H {
								hit = true
							}
						}
						if !hit {
							t.Fatalf("%dx%d n=%d: %s is a target at %d,%d, outside every choice", sz.w, sz.h, n, b.ID, x, y)
						}
					}
				}
			}
		}
	}
}

// TestSetupHitboxIsTheDrawnCard: a card-shaped choice's four corners are border
// glyphs; START's are its fill.
func TestSetupHitboxIsTheDrawnCard(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := setupFixture()
	reg := hitbox.New()
	out := RenderSetup(v, a, 120, 32, reg)
	cv := canvastest.FromANSI(out, 120, 32)
	for _, id := range []string{"setup.opponent.2", "setup.time.c", "setup.colour.black"} {
		r, _ := bbox(reg, id, 120, 32)
		for _, p := range [][2]int{{r.X, r.Y}, {r.X + r.W - 1, r.Y}, {r.X, r.Y + r.H - 1}, {r.X + r.W - 1, r.Y + r.H - 1}} {
			if g := cv.At(p[0], p[1]).Glyph; !strings.ContainsAny(g, "┌┐└┘") {
				t.Errorf("%s corner %v is %q, want a border glyph", id, p, g)
			}
		}
	}
	r, _ := bbox(reg, "setup.start", 120, 32)
	for y := r.Y; y < r.Y+r.H; y++ {
		for x := r.X; x < r.X+r.W; x++ {
			if cv.At(x, y).Bg != a.Look.Accent {
				t.Fatalf("START cell %d,%d is not brass (%s)", x, y, cv.At(x, y).Bg)
			}
		}
	}
}

// TestStartIsTheOnlySolidBrassButton: apart from the active tab's chip, no cell
// on the page is filled with the accent colour but START's.
func TestStartIsTheOnlySolidBrassButton(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
		v := setupFixture()
		reg := hitbox.New()
		cv := canvastest.FromANSI(RenderSetup(v, a, sz.w, sz.h, reg), sz.w, sz.h)
		start, _ := bbox(reg, "setup.start", sz.w, sz.h)
		for y := 0; y < sz.h; y++ {
			for x := 0; x < sz.w; x++ {
				bg := cv.At(x, y).Bg
				if bg != a.Look.Accent && bg != theme.Mix(a.Look.Accent, "#ffffff", 0.18) {
					continue
				}
				inStart := x >= start.X && x < start.X+start.W && y >= start.Y && y < start.Y+start.H
				if !inStart && y != 2 {
					t.Fatalf("%dx%d: cell %d,%d is filled with brass and is not START or the active tab", sz.w, sz.h, x, y)
				}
			}
		}
	}
	// And the play page has none beyond its tab: a card is a border, never a fill.
	// (The hero's plinth is brass, and is a picture rather than a button.)
	cv := canvastest.FromANSI(RenderPlay(playFixture(), a, 120, 32), 120, 32)
	hero := layoutPlay(layoutShell(120, 32), playSpecFor(true)).Hero.Region
	for y := 3; y < 32; y++ {
		for x := 0; x < 120; x++ {
			if x >= hero.X && x < hero.X+hero.W && y >= hero.Y && y < hero.Y+hero.H {
				continue
			}
			if cv.At(x, y).Bg == a.Look.Accent {
				t.Fatalf("Play has a brass fill at %d,%d; START is the only one", x, y)
			}
		}
	}
}

// TestChosenAndFocusedAreDifferentThings: a chosen choice has a brass-dim border
// and a tick; a focused one a bright border, the lift and a marker; one that is
// both has all of it; and each reads differently with colour stripped.
func TestChosenAndFocusedAreDifferentThings(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	render := func(f focus.ID, chosen bool) (*canvas.Canvas, string, canvas.Rect) {
		v := setupFixture()
		v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: f}
		v.Times[2].Chosen = chosen
		v.Times[1].Chosen = !chosen
		reg := hitbox.New()
		out := RenderSetup(v, a, 120, 32, reg)
		r, _ := bbox(reg, "setup.time.c", 120, 32)
		return canvastest.FromANSI(out, 120, 32), ansi.Strip(out), r
	}
	idle, idleText, r := render("", false)
	chosen, chosenText, _ := render("", true)
	focused, focusedText, _ := render("setup.time.c", false)
	both, bothText, _ := render("setup.time.c", true)

	border := func(cv *canvas.Canvas) theme.Color { return cv.At(r.X, r.Y).Fg }
	if border(idle) != a.Look.Line || border(chosen) != a.Look.AccentDim || border(focused) != a.Look.Accent || border(both) != a.Look.Accent {
		t.Errorf("borders: idle %s chosen %s focused %s both %s", border(idle), border(chosen), border(focused), border(both))
	}
	if idle.At(r.X+2, r.Y+1).Bg == a.Look.Lift || focused.At(r.X+2, r.Y+1).Bg != a.Look.Lift || chosen.At(r.X+2, r.Y+1).Bg == a.Look.Lift {
		t.Error("only a focused choice is lifted")
	}
	tick := func(cv *canvas.Canvas) string { return cv.At(r.X+r.W-3, r.Y+1).Glyph }
	if tick(idle) != " " || tick(chosen) != "✓" || tick(focused) != " " || tick(both) != "✓" {
		t.Errorf("ticks on the chip: idle %q chosen %q focused %q both %q", tick(idle), tick(chosen), tick(focused), tick(both))
	}
	marker := func(cv *canvas.Canvas) string { return cv.At(r.X+1, r.Y+1).Glyph }
	if marker(idle) != " " || marker(chosen) != " " || marker(focused) != "▸" || marker(both) != "▸" {
		t.Errorf("markers on the chip: idle %q chosen %q focused %q both %q", marker(idle), marker(chosen), marker(focused), marker(both))
	}
	_, _ = bothText, focusedText
	if idleText == chosenText || idleText == focusedText || chosenText == focusedText {
		t.Error("two of idle, chosen and focused read the same without colour")
	}
}

// TestSetupStatesAreDistinctOnEveryLayout: the same distinction holds on the
// stacked one-line page, and in plain mode.
func TestSetupStatesAreDistinctOnEveryLayout(t *testing.T) {
	for _, a := range []theme.Appearance{walnutAppearance(theme.SizeAuto), plainAppearance()} {
		for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
			base := setupFixture()
			base.Shell.Focus = focus.State{}
			idle := ansi.Strip(RenderSetup(base, a, sz.w, sz.h))
			for _, id := range setupIDs(base) {
				v := base
				v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: focus.ID(id)}
				got := ansi.Strip(RenderSetup(v, a, sz.w, sz.h))
				if got == idle {
					t.Errorf("%s %dx%d: focusing %s changes nothing without colour", appName(a), sz.w, sz.h, id)
				}
			}
		}
	}
}

// TestRandomIsASplitKing: white on one half and black on the other, not a copy
// of WHITE.
func TestRandomIsASplitKing(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := setupFixture()
	reg := hitbox.New()
	cv := canvastest.FromANSI(RenderSetup(v, a, 120, 32, reg), 120, 32)
	rw, _ := bbox(reg, "setup.colour.white", 120, 32)
	rr, _ := bbox(reg, "setup.colour.random", 120, 32)
	left, right := cv.At(rr.X+2, rr.Y+1), cv.At(rr.X+2+5, rr.Y+1)
	white := cv.At(rw.X+2, rw.Y+1)
	if left.Bg != white.Bg || right.Bg == left.Bg {
		t.Errorf("random's left %s right %s; white %s: want white's square on the left and a different one on the right", left.Bg, right.Bg, white.Bg)
	}
	if right.Bg != a.Board.LightSquare {
		t.Errorf("random's right half is on %s, want the light square %s", right.Bg, a.Board.LightSquare)
	}
}

func TestSetupSummaryAndStartText(t *testing.T) {
	out := ansi.Strip(RenderSetup(setupFixture(), defaultAppearance(), 120, 32))
	for _, want := range []string{"New game", "against a bot", "OPPONENT", "TIME CONTROL", "PLAY AS", "SUMMARY",
		"Normal bot · 3+2 blitz · you play white", "About 9 minutes.", "START GAME", "enter",
		"PAWN", "KNIGHT", "BISHOP", "QUEEN", "level 3 · normal", "■■■□", "1+0", "bullet", "∞", "untimed", "WHITE", "BLACK", "RANDOM"} {
		if !strings.Contains(out, want) {
			t.Errorf("setup lacks %q:\n%s", want, out)
		}
	}
	if strings.Count(out, "■") != 1+2+3+4 {
		t.Errorf("pips: %d filled squares, want 1+2+3+4", strings.Count(out, "■"))
	}
}

// TestSetupFitsThreeBotsAsProductionShipsThem: with Hard off the ladder has
// three rungs, the pips count out of three, and nothing else moves.
func TestSetupFitsThreeBotsAsProductionShipsThem(t *testing.T) {
	v := setupFixture()
	v.Opponents = v.Opponents[:3]
	out := ansi.Strip(RenderSetup(v, defaultAppearance(), 120, 32))
	if strings.Contains(out, "QUEEN") || strings.Count(out, "■") != 1+2+3 || strings.Count(out, "□") != 2+1+0 {
		t.Errorf("three-rung ladder:\n%s", out)
	}
}

// TestSetupPlainIsAsciiLettersAndBrackets.
func TestSetupPlainIsAsciiLettersAndBrackets(t *testing.T) {
	a := plainAppearance()
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
		out := RenderSetup(setupFixture(), a, sz.w, sz.h)
		text := ansi.Strip(out)
		for i, r := range text {
			if r > 0x7e && r != '\n' {
				t.Fatalf("%dx%d: %q (U+%04X) at byte %d in plain setup", sz.w, sz.h, r, r, i)
			}
		}
		for _, want := range []string{"PAWN", "BISHOP", "START GAME", "3+2", "--", "untimed", "WHITE", "RANDOM"} {
			if !strings.Contains(text, want) {
				t.Errorf("%dx%d plain setup lacks %q", sz.w, sz.h, want)
			}
		}
		if strings.Contains(out, "38;") || strings.Contains(out, "48;") {
			t.Errorf("%dx%d: plain setup carries colour", sz.w, sz.h)
		}
	}
}

// TestSetupZeroAndEmptyViewsDoNotPanic: no bots, no clocks, no sides.
func TestSetupZeroAndEmptyViewsDoNotPanic(t *testing.T) {
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}, {200, 60}} {
		for _, v := range []SetupView{{}, {Shell: testShell(ScreenSetup, focus.State{})}, func() SetupView { v := setupFixture(); v.Opponents = nil; return v }()} {
			if out := RenderSetup(v, defaultAppearance(), sz.w, sz.h); strings.TrimSpace(ansi.Strip(out)) == "" {
				t.Errorf("%dx%d: empty render", sz.w, sz.h)
			}
		}
	}
}

// TestStartIsDisabledHonestly: STARTING… is a grey bar with a cross, never brass.
func TestStartIsDisabledHonestly(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := setupFixture()
	v.Start.Disabled, v.Start.Title = true, "STARTING…"
	reg := hitbox.New()
	cv := canvastest.FromANSI(RenderSetup(v, a, 120, 32, reg), 120, 32)
	r, _ := bbox(reg, "setup.start", 120, 32)
	if cv.At(r.X, r.Y).Bg == a.Look.Accent {
		t.Error("a disabled START is still brass")
	}
	if text := ansi.Strip(RenderSetup(v, a, 120, 32)); !strings.Contains(text, "✕ STARTING…") {
		t.Errorf("disabled START has no cross:\n%s", text)
	}
}
