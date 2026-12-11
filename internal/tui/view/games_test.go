package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

var dashboardSizes = []struct{ w, h int }{{80, 24}, {100, 30}, {120, 32}, {200, 60}}

func pageOf(w, h int) canvas.Rect {
	r := layoutShell(w, h)
	return canvas.Rect{X: r.X0 + shellMargin, Y: r.Page.Y + 1, W: r.CW - 2*shellMargin, H: max(0, r.Page.H-1)}
}

// TestGamesCardsAreWholeAndTheirHitboxesAreTheirRectangles at every size and in
// both looks, side by side where the page is wide and stacked where it is not.
func TestGamesCardsAreWholeAndTheirHitboxesAreTheirRectangles(t *testing.T) {
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
		for _, sz := range dashboardSizes {
			name := fmt.Sprintf("%s %dx%d", appName(a), sz.w, sz.h)
			reg := hitbox.New()
			v := gamesFixture()
			cv := canvastest.FromANSI(RenderGames(v, a, sz.w, sz.h, reg), sz.w, sz.h)
			gr := layoutGames(pageOf(sz.w, sz.h), a.Plain())
			page := pageOf(sz.w, sz.h)
			for id, want := range map[string]canvas.Rect{"content.archive": gr.Archive, "content.watch": gr.Watch} {
				got, n := bbox(reg, id, sz.w, sz.h)
				if got != want || n != want.W*want.H {
					t.Errorf("%s: %s hitbox %+v (%d cells), want the card %+v", name, id, got, n, want)
				}
				if !rectInside(want, page) {
					t.Errorf("%s: %s %+v is outside the page %+v", name, id, want, page)
				}
				for _, p := range [][2]int{{want.X, want.Y}, {want.X + want.W - 1, want.Y}, {want.X, want.Y + want.H - 1}, {want.X + want.W - 1, want.Y + want.H - 1}} {
					if g := cv.At(p[0], p[1]).Glyph; !strings.ContainsAny(g, "┌┐└┘+") {
						t.Errorf("%s: %s corner %v is %q", name, id, p, g)
					}
				}
			}
			if sz.w >= 100 && gr.Archive.Y != gr.Watch.Y {
				t.Errorf("%s: cards are not side by side: %+v %+v", name, gr.Archive, gr.Watch)
			}
			if sz.w < 96 && gr.Watch.Y < gr.Archive.Y+gr.Archive.H+1 {
				t.Errorf("%s: stacked cards touch: %+v %+v", name, gr.Archive, gr.Watch)
			}
		}
	}
}

// TestGamesIsHonestAboutWhatExistsAndWhatDoesNot: the count of finished games is
// on the Archive, browsing is said not to exist, and Watch Live is locked with an
// IN BETA badge and no lock glyph beside its copy.
func TestGamesIsHonestAboutWhatExistsAndWhatDoesNot(t *testing.T) {
	a := defaultAppearance()
	v := gamesFixture()
	out := ansi.Strip(RenderGames(v, a, 120, 32))
	for _, want := range []string{"ARCHIVE", "finished games", "arrives in a future release", "WATCH LIVE", "IN BETA", "Spectate other players"} {
		if !strings.Contains(out, want) {
			t.Errorf("Games lacks %q\n%s", want, out)
		}
	}
	if strings.Contains(out, "⚿") {
		t.Error("a lock glyph sits beside the copy: the badge is the lock cue")
	}
	if strings.Contains(out, "FIXTURE") {
		t.Error("fixture labels on a real page")
	}

	// 23 is drawn in the big font on a tall card.
	cv := canvastest.FromANSI(RenderGames(v, a, 120, 32), 120, 32)
	gr := layoutGames(pageOf(120, 32), false)
	if !gr.Digits {
		t.Fatal("no big digits at 120x32")
	}
	inked := 0
	for y := gr.Archive.Y; y < gr.Archive.Y+gr.Archive.H; y++ {
		for x := gr.Archive.X; x < gr.Archive.X+gr.Archive.W; x++ {
			if strings.Contains("▀▄█", cv.At(x, y).Glyph) {
				inked++
			}
		}
	}
	if inked < 20 {
		t.Errorf("the count has %d inked cells", inked)
	}

	for finished, want := range map[int]string{0: "No finished games yet.", 1: "1 finished game", 23: "finished games"} {
		v.Finished = finished
		for _, sz := range []struct{ w, h int }{{120, 32}, {80, 24}} {
			want := want
			if sz.w == 120 && finished > 0 {
				want = strings.TrimPrefix(want, "1 ") // the count is in big digits
			}
			if got := ansi.Strip(RenderGames(v, a, sz.w, sz.h)); !strings.Contains(got, want) {
				t.Errorf("%d finished at %dx%d: lacks %q\n%s", finished, sz.w, sz.h, want, got)
			}
		}
	}
	// Plain: brackets for the badge, and no lock glyph (which would fold to #)
	// beside the copy.
	plain := RenderGames(gamesFixture(), plainAppearance(), 100, 30)
	if !strings.Contains(ansi.Strip(plain), "[IN BETA]") || strings.Contains(ansi.Strip(plain), "WATCH LIVE #") {
		t.Errorf("plain Games:\n%s", ansi.Strip(plain))
	}
}

// TestGamesFocusIsTheCardsOwn: the focused card is the lifted, bold-brass one
// with a marker, and Archive and Watch differ in focus alone when both are
// otherwise as they are.
func TestGamesFocusIsTheCardsOwn(t *testing.T) {
	a := defaultAppearance()
	v := gamesFixture()
	gr := layoutGames(pageOf(120, 32), false)
	cv := canvastest.FromANSI(RenderGames(v, a, 120, 32), 120, 32)
	if c := cv.At(gr.Archive.X, gr.Archive.Y); c.Fg != a.Look.Accent || c.Attr&canvas.Bold == 0 {
		t.Errorf("focused Archive border = %+v", c)
	}
	if c := cv.At(gr.Watch.X, gr.Watch.Y); c.Fg != a.Look.Line {
		t.Errorf("idle Watch border = %+v", c)
	}
	v.Archive.Focused, v.Watch.Focused = false, true
	cv = canvastest.FromANSI(RenderGames(v, a, 120, 32), 120, 32)
	if cv.At(gr.Watch.X+2, gr.Watch.Y+1).Glyph != "▸" || cv.At(gr.Archive.X+2, gr.Archive.Y+1).Glyph == "▸" {
		t.Error("the marker did not follow focus")
	}
}
