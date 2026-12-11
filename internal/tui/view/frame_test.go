package view

import (
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// coloured returns every appearance that paints, i.e. all but the ASCII one.
func coloured() []theme.Appearance {
	var out []theme.Appearance
	for _, a := range testAppearances() {
		if !a.Plain() {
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
					cv := canvastest.FromANSI(out, sz.w, sz.h)
					for y := 0; y < sz.h; y++ {
						for x := 0; x < sz.w; x++ {
							if cv.At(x, y).Bg == "" {
								t.Fatalf("%s/%s/%s %dx%d: cell %d,%d has no background\n%s",
									s, name, appName(a), sz.w, sz.h, x, y, ansi.Strip(out))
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
	cv := canvastest.FromANSI(RenderPlay(playFixture(), a, w, h), w, h)
	r := layoutShell(w, h)
	for _, x := range []int{0, r.X0 - 1, r.X0 + r.CW, w - 1} {
		if got := cv.At(x, 10).Bg; got != a.Look.Bg {
			t.Errorf("margin cell %d,10 bg = %s, want the screen ground %s", x, got, a.Look.Bg)
		}
		if got := cv.At(x, 0).Bg; got != a.Look.Band {
			t.Errorf("band cell %d,0 bg = %s, want the band colour %s: the strip is edge to edge", x, got, a.Look.Band)
		}
		for _, y := range []int{shellTopRows - 1, h - shellFootRows} {
			if got := cv.At(x, y).Glyph; got != a.Look.Border.H {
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

// TestDialogOverlayTouchesOnlyItsOwnFootprint: everything outside the dialog's
// rectangle is the base screen, cell for cell.
func TestDialogOverlayTouchesOnlyItsOwnFootprint(t *testing.T) {
	a := defaultAppearance()
	const w, h = 100, 30
	f := PaintPlay(playFixture(), a, w, h)
	base := f.String()
	dv := DialogView{
		Title: "RESIGN?", Variant: component.Danger, Body: "Your opponent will win.",
		Actions: []component.Control{{ID: "r", Title: "RESIGN", Variant: component.Danger}, {ID: "c", Title: "CANCEL", Focused: true}},
	}
	f.ShowDialog(dv, nil)
	out := f.String()
	dw, dh := component.DialogSize(a.Look, dv.component(), w, h)
	x0, y0 := (w-dw)/2, (h-dh)/2

	b, o := canvastest.FromANSI(base, w, h), canvastest.FromANSI(out, w, h)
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
	f := PaintPlay(playFixture(), a, w, h, reg)
	f.ShowDialog(dv, reg)
	cv := canvastest.FromANSI(f.String(), w, h)
	for _, id := range []string{"dialog.ok", "dialog.cancel"} {
		r, n := bbox(reg, id, w, h)
		if n != r.W*r.H || n == 0 {
			t.Fatalf("%s hitbox is %d cells in a %dx%d box", id, n, r.W, r.H)
		}
		if g := cv.At(r.X, r.Y).Glyph; g != a.Look.Border.TL {
			t.Errorf("%s hitbox top-left is %q, want its card's corner %q", id, g, a.Look.Border.TL)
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
			if s == ScreenSetup && a.Plain() {
				continue // see TestPlainStartIsTheOnlyReverseVideoOnSetup
			}
			out, _ := Render(s, fixtureFor(s), a, 100, 30)
			if usesReverseVideo(out) {
				// The board's cursor is the one sanctioned reverse-video overlay,
				// and it lives on the board screen only.
				t.Errorf("%s/%s: a dashboard page uses reverse video", s, appName(a))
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
	a := plainAppearance()
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
		out := RenderSetup(setupFixture(), a, sz.w, sz.h)
		cv := canvastest.FromANSI(out, sz.w, sz.h)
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

func BenchmarkRenderResult120x32(b *testing.B) {
	a := defaultAppearance()
	v := resultFixture()
	reg := hitbox.New()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderResult(v, a, 120, 32, reg)
	}
}
