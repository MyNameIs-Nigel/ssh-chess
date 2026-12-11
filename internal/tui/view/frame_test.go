package view

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// coloured returns every appearance that paints, i.e. all but the ASCII one.
func coloured() []theme.Appearance {
	var out []theme.Appearance
	for _, a := range testAppearances() {
		if !a.ASCIIOnly() {
			out = append(out, a)
		}
	}
	return out
}

// TestEveryScreenIsPaintedEdgeToEdge: every screen, fixture and zero value,
// on every coloured theme, at the minimum size and on an ultrawide terminal
// (whose margins used to be the one place a ground colour was filled by hand),
// leaves no cell without a background.
func TestEveryScreenIsPaintedEdgeToEdge(t *testing.T) {
	for _, a := range coloured() {
		for _, sz := range []struct{ w, h int }{{MinWidth, MinHeight}, {120, 32}, {200, 60}} {
			for _, s := range Screens() {
				for name, v := range map[string]any{"fixture": fixtureFor(s), "zero": zeroFor(s)} {
					out, err := Render(s, v, a, sz.w, sz.h)
					if err != nil {
						t.Fatal(err)
					}
					cv := canvas.FromANSI(out, sz.w, sz.h)
					for y := 0; y < sz.h; y++ {
						for x := 0; x < sz.w; x++ {
							if cv.At(x, y).Bg == "" {
								t.Fatalf("%s/%s/%s %dx%d: cell %d,%d has no background\n%s",
									s, name, a.Chrome.Name, sz.w, sz.h, x, y, ansi.Strip(out))
							}
						}
					}
				}
			}
		}
	}
}

// TestMarginBesideTheColumnIsTheScreenGround: beyond the content column the
// page is the chrome's ground, the band's strip and the two rules still run
// edge to edge, and nothing else is drawn out there.
func TestMarginBesideTheColumnIsTheScreenGround(t *testing.T) {
	a := defaultAppearance()
	const w, h = 200, 40
	cv := canvas.FromANSI(RenderPlay(playFixture(), a, w, h), w, h)
	r := layoutShell(w, h)
	for _, x := range []int{0, r.X0 - 1, r.X0 + r.CW, w - 1} {
		if got := cv.At(x, 10).Bg; got != a.Chrome.Bg {
			t.Errorf("margin cell %d,10 bg = %s, want the screen ground %s", x, got, a.Chrome.Bg)
		}
		if got := cv.At(x, 0).Bg; got != a.Chrome.Band {
			t.Errorf("band cell %d,0 bg = %s, want the band colour %s: the strip is edge to edge", x, got, a.Chrome.Band)
		}
		for _, y := range []int{shellTopRows - 1, h - shellFootRows} {
			if got := cv.At(x, y).Glyph; got != a.Chrome.Border.H {
				t.Errorf("rule cell %d,%d = %q, want a rule: the rules are edge to edge", x, y, got)
			}
		}
	}
	for y := 1; y < h; y++ {
		if y == shellTopRows-1 || y == h-shellFootRows {
			continue
		}
		for _, x := range []int{0, w - 1} {
			if g := cv.At(x, y).Glyph; g != " " {
				t.Errorf("margin cell %d,%d holds %q: only the band and the rules reach the edge", x, y, g)
			}
		}
	}
}

// TestBridgedRowsCannotBreakTheBorder: a string row wider than the interior is
// cut with an ellipsis; it must not run over the frame's right border.
func TestBridgedRowsCannotBreakTheBorder(t *testing.T) {
	a := defaultAppearance()
	out := frame(a, "T", MinWidth, MinHeight, func(inner, rows int) []string {
		return []string{strings.Repeat("x", 500), "short"}
	})
	cv := canvas.FromANSI(out, MinWidth, MinHeight)
	for y := 1; y < MinHeight-1; y++ {
		if got := cv.At(MinWidth-1, y).Glyph; got != a.Chrome.Border.V {
			t.Fatalf("row %d: right border is %q, want %q", y, got, a.Chrome.Border.V)
		}
	}
	if got := cv.At(MinWidth-2, 1).Glyph; got != a.Chrome.Ellipsis() {
		t.Errorf("an overrunning row should end in %q, ends in %q", a.Chrome.Ellipsis(), got)
	}
}

// bbox is the bounding rectangle of the cells a registry maps to id, and how
// many cells that is.
func bbox(reg *hitbox.Registry, id string, w, h int) (r canvas.Rect, n int) {
	x0, y0, x1, y1 := w, h, -1, -1
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if b, ok := reg.At(x, y); ok && b.ID == id {
				x0, y0, x1, y1 = min(x0, x), min(y0, y), max(x1, x), max(y1, y)
				n++
			}
		}
	}
	return canvas.Rect{X: x0, Y: y0, W: x1 - x0 + 1, H: y1 - y0 + 1}, n
}

// TestCardHitboxIsItsFullRectangle: a card's hitbox is exactly the rectangle
// it is drawn in, border included — its four corners are border glyphs, every
// cell of it resolves to the card, and the gutter between cards resolves to
// nothing (so a click in the gap does not activate a neighbour).
func TestCardHitboxIsItsFullRectangle(t *testing.T) {
	a := defaultAppearance()
	controls := []component.Control{
		{ID: "a", Title: "A", Description: "alpha"}, {ID: "b", Title: "B", Description: "beta"},
		{ID: "c", Title: "C", Description: "gamma"}, {ID: "d", Title: "D", Description: "delta"},
	}
	for _, w := range []int{80, 100} {
		reg := hitbox.New()
		s := newSurface(a, canvas.NewFor(a.Chrome, 3+w, 5+20).Window(canvas.Rect{X: 3, Y: 5, W: w, H: 20}), reg)
		cardGrid(s, controls, s.bounds())
		for _, c := range controls {
			r, n := bbox(reg, string(c.ID), 3+w, 5+20)
			if n != r.W*r.H {
				t.Errorf("w=%d card %s: hitbox is %d cells but its bounding box is %dx%d — not a rectangle", w, c.ID, n, r.W, r.H)
			}
			for _, p := range [][2]int{{r.X, r.Y}, {r.X + r.W - 1, r.Y}, {r.X, r.Y + r.H - 1}, {r.X + r.W - 1, r.Y + r.H - 1}} {
				if g := s.At(p[0]-3, p[1]-5).Glyph; !strings.ContainsAny(g, "┌┐└┘") {
					t.Errorf("w=%d card %s: hitbox corner %v is %q, want a border corner", w, c.ID, p, g)
				}
			}
		}
		if w == 100 {
			ra, _ := bbox(reg, "a", 3+w, 25)
			rb, _ := bbox(reg, "b", 3+w, 25)
			if gap := rb.X - (ra.X + ra.W); gap != 2 {
				t.Errorf("two-column gutter is %d cells, want 2", gap)
			}
			if _, ok := reg.At(ra.X+ra.W, ra.Y+1); ok {
				t.Error("the gutter between cards is clickable")
			}
		}
	}
}

// TestHitboxesAreClippedToTheVisibleBody: a card that runs past the bottom of
// the body is clickable only where it is drawn, and one wholly below it is not
// clickable at all. (Hitboxes used to be registered for cards the row budget
// had already cut off.)
func TestHitboxesAreClippedToTheVisibleBody(t *testing.T) {
	a := defaultAppearance()
	reg := hitbox.New()
	s := newSurface(a, canvas.NewFor(a.Chrome, 60, 40).Window(canvas.Rect{Y: 10, W: 60, H: 7}), reg)
	cardGrid(s, []component.Control{
		{ID: "one", Title: "ONE"}, {ID: "two", Title: "TWO"}, {ID: "three", Title: "THREE"},
	}, canvas.Rect{W: 60, H: 30}) // 1 column at width 60; cards are 5 high -> 3rd is cut
	// 3 rows of 5 cannot fit in 7: the second card shows two rows, the third none.
	if r, n := bbox(reg, "two", 60, 40); n == 0 || r.Y+r.H > 10+7 {
		t.Errorf("second card hitbox %+v (%d cells) must stay inside the body (rows 10..16)", r, n)
	}
	if _, n := bbox(reg, "three", 60, 40); n != 0 {
		t.Errorf("a card wholly outside the body still has a %d-cell hitbox", n)
	}
}

// TestDialogOverlayTouchesOnlyItsOwnFootprint: everything outside the dialog's
// rectangle is the base screen, cell for cell.
func TestDialogOverlayTouchesOnlyItsOwnFootprint(t *testing.T) {
	a := defaultAppearance()
	const w, h = 100, 30
	base := RenderPlay(playFixture(), a, w, h)
	dv := DialogView{
		Title: "RESIGN?", Variant: component.Danger, Body: "Your opponent will win.",
		Actions: []component.Control{{ID: "r", Title: "RESIGN", Variant: component.Danger}, {ID: "c", Title: "CANCEL", Focused: true}},
	}
	out := RenderDialog(dv, base, a, w, h)
	dw, dh := dialogSize(dv, w, h)
	x0, y0 := (w-dw)/2, (h-dh)/2

	b, o := canvas.FromANSI(base, w, h), canvas.FromANSI(out, w, h)
	changed := 0
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			inside := x >= x0 && x < x0+dw && y >= y0 && y < y0+dh
			if !inside && b.At(x, y) != o.At(x, y) {
				t.Fatalf("cell %d,%d is outside the dialog but changed: %+v -> %+v", x, y, b.At(x, y), o.At(x, y))
			}
			if inside && b.At(x, y) != o.At(x, y) {
				changed++
			}
		}
	}
	if changed < dw*dh/2 {
		t.Errorf("only %d of the dialog's %d cells differ from the base", changed, dw*dh)
	}
}

func TestDialogRegistersEachActionAtItsDrawnPosition(t *testing.T) {
	a := defaultAppearance()
	const w, h = 100, 30
	reg := hitbox.New()
	dv := DialogView{Title: "T", Body: "b", Actions: []component.Control{
		{ID: "dialog.ok", Title: "OK"}, {ID: "dialog.cancel", Title: "CANCEL", Focused: true},
	}}
	out := RenderDialog(dv, RenderPlay(playFixture(), a, w, h, reg), a, w, h, reg)
	cv := canvas.FromANSI(out, w, h)
	for _, id := range []string{"dialog.ok", "dialog.cancel"} {
		r, n := bbox(reg, id, w, h)
		if n != r.W*r.H || n == 0 {
			t.Fatalf("%s hitbox is %d cells in a %dx%d box", id, n, r.W, r.H)
		}
		if g := cv.At(r.X, r.Y).Glyph; g != a.Chrome.Border.TL {
			t.Errorf("%s hitbox top-left is %q, want its card's corner %q", id, g, a.Chrome.Border.TL)
		}
	}
	// The dialog wins overlap: a base card under an action is not clickable
	// there. (The base page's own boxes are not cleared: the model ignores any
	// click that is not on a dialog box while one is open.)
	for _, id := range []string{"dialog.ok", "dialog.cancel"} {
		r, _ := bbox(reg, id, w, h)
		if b, ok := reg.At(r.X+r.W/2, r.Y+r.H/2); !ok || b.ID != id {
			t.Errorf("the middle of %s resolves to %q", id, b.ID)
		}
	}
}

// TestFocusIsNeverReverseVideoOnADashboardPage is the regression for the black
// bars: focused cards used to reverse their description text.
func TestFocusIsNeverReverseVideoOnADashboardPage(t *testing.T) {
	for _, a := range testAppearances() {
		for _, s := range []Screen{ScreenPlay, ScreenGames, ScreenProfile, ScreenHelp, ScreenSetup, ScreenResult} {
			if s == ScreenSetup && a.ASCIIOnly() {
				continue // see TestPlainStartIsTheOnlyReverseVideoOnSetup
			}
			out, _ := Render(s, fixtureFor(s), a, 100, 30)
			if usesReverseVideo(out) {
				// The board's cursor is the one sanctioned reverse-video overlay,
				// and it lives on the board screen only.
				t.Errorf("%s/%s: a dashboard page uses reverse video", s, a.Chrome.Name)
			}
		}
	}
}

var sgrSeq = regexp.MustCompile("\x1b\\[([0-9;]*)m")

// usesReverseVideo reports whether out ever switches on SGR 7. It reads the
// parameters properly: the 7 in "48;2;13;21;7" is a blue channel, not reverse.
func usesReverseVideo(out string) bool {
	for _, m := range sgrSeq.FindAllStringSubmatch(out, -1) {
		params := strings.Split(m[1], ";")
		for i := 0; i < len(params); i++ {
			switch params[i] {
			case "7":
				return true
			case "38", "48":
				if i+1 < len(params) && params[i+1] == "2" {
					i += 4 // 2;r;g;b
				} else {
					i += 2 // 5;n
				}
			}
		}
	}
	return false
}

// TestPlainStartIsTheOnlyReverseVideoOnSetup: in plain mode the one solid button
// is reverse video, since there is no colour to fill it with, and nothing else on
// the page is.
func TestPlainStartIsTheOnlyReverseVideoOnSetup(t *testing.T) {
	a := appearanceByName(t, "brutalist")
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
		out := RenderSetup(setupFixture(), a, sz.w, sz.h)
		cv := canvas.FromANSI(out, sz.w, sz.h)
		start := 0
		for y := 0; y < sz.h; y++ {
			if strings.Contains(rowOf(cv, y), "START GAME") {
				start = y
			}
		}
		reversed := 0
		for y := 0; y < sz.h; y++ {
			for x := 0; x < sz.w; x++ {
				if cv.At(x, y).Attr&canvas.Reverse != 0 {
					reversed++
					if y < start-1 || y > start+1 {
						t.Fatalf("%dx%d: cell %d,%d is reverse video away from START (row %d)", sz.w, sz.h, x, y, start)
					}
				}
			}
		}
		if reversed == 0 {
			t.Errorf("%dx%d: plain START is not drawn solid", sz.w, sz.h)
		}
	}
}

func rowOf(cv *canvas.Canvas, y int) string {
	var b strings.Builder
	for x := 0; x < cv.W(); x++ {
		b.WriteString(cv.At(x, y).Glyph)
	}
	return b.String()
}

// TestFrameSize records how many bytes a full frame is and holds it to a
// budget, so a change that bloats the serialisation shows up here and not in
// a player's latency. Budgets are ~25% above what the canvas emits today
// (play 19.9 KB with a Resume card and the hero knight, whose half-block
// cells each carry their own colour; board 19 KB — the pixel board is eight
// times the styled cells of the figurine one, and 40 KB is the hard ceiling the
// redesign allows).
func TestFrameSize(t *testing.T) {
	a := defaultAppearance()
	for _, tc := range []struct {
		name   string
		screen Screen
		budget int
	}{
		{"play", ScreenPlay, 26000},
		{"board", ScreenBoard, 24000},
	} {
		out, _ := Render(tc.screen, fixtureFor(tc.screen), a, 120, 32)
		t.Logf("%s 120x32: %d bytes", tc.name, len(out))
		if len(out) > tc.budget {
			t.Errorf("%s frame is %d bytes, budget %d", tc.name, len(out), tc.budget)
		}
	}
}

func BenchmarkRenderPlay120x32(b *testing.B) {
	a := defaultAppearance()
	v := playFixture()
	reg := hitbox.New()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderPlay(v, a, 120, 32, reg)
	}
}

func BenchmarkRenderBoard120x32(b *testing.B) {
	a := defaultAppearance()
	v := fixtureFor(ScreenBoard)
	reg := hitbox.New()
	bv := v.(BoardView)
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderBoard(bv, a, 120, 32, reg)
	}
}
