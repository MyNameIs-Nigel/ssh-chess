package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// fullHelp is the Help page with every key it really lists, which is what the
// 80x24 floor has to hold.
func fullHelp() HelpView {
	v := helpFixture()
	v.Groups[0].Keys = []component.KeyHint{
		{Key: "1 2 3", Label: "Play, Games, Profile"}, {Key: "?", Label: "Help; esc goes back"}, {Key: "tab", Label: "next section"},
		{Key: "shift+tab", Label: "previous section"}, {Key: "arrows", Label: "move; on tabs, change tab"},
		{Key: "enter", Label: "choose the focused card"}, {Key: "mouse", Label: "click any card or tab"},
		{Key: "esc", Label: "close a dialog, go back"}, {Key: "q", Label: "leave GAMBIT"},
	}
	v.Groups[1].Keys = make([]component.KeyHint, 10)
	for i := range v.Groups[1].Keys {
		v.Groups[1].Keys[i] = component.KeyHint{Key: "key", Label: fmt.Sprintf("what key %d does", i)}
	}
	v.Disconnect.Description = "end this session, back to the arcade lobby"
	return v
}

// TestHelpKeysAreBrassInColumnsAndNothingIsClipped at every size and in both
// looks: the longest group fits the page, the Disconnect card is whole and is
// its hitbox, and each group's keys are in bold brass.
func TestHelpKeysAreBrassInColumnsAndNothingIsClipped(t *testing.T) {
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
		for _, sz := range dashboardSizes {
			name := fmt.Sprintf("%s %dx%d", appName(a), sz.w, sz.h)
			v := fullHelp()
			reg := hitbox.New()
			out := RenderHelp(v, a, sz.w, sz.h, reg)
			cv := canvastest.FromANSI(out, sz.w, sz.h)
			page := pageOf(sz.w, sz.h)
			hr := layoutHelp(v, page, a.Plain())
			for i, c := range hr.Cols {
				if !rectInside(c, page) {
					t.Errorf("%s: column %d %+v is outside the page %+v", name, i, c, page)
				}
			}
			if !rectInside(hr.Disconnect, page) || !rectInside(hr.About, page) {
				t.Errorf("%s: card %+v or about %+v is outside the page %+v", name, hr.Disconnect, hr.About, page)
			}
			if hr.Cols[0].Y+hr.Cols[0].H >= hr.Disconnect.Y {
				t.Errorf("%s: the keys run into the card", name)
			}
			got, n := bbox(reg, "footer.disconnect", sz.w, sz.h)
			if got != hr.Disconnect || n != got.W*got.H {
				t.Errorf("%s: disconnect hitbox %+v (%d), want %+v", name, got, n, hr.Disconnect)
			}
			for _, p := range [][2]int{{got.X, got.Y}, {got.X + got.W - 1, got.Y + got.H - 1}} {
				if g := cv.At(p[0], p[1]).Glyph; !strings.ContainsAny(g, "┌┘+") {
					t.Errorf("%s: card corner %v is %q", name, p, g)
				}
			}
			if !a.Plain() {
				c := hr.Cols[0]
				if cell := cv.At(c.X, c.Y+2); cell.Fg != a.Look.Accent || cell.Attr&canvas.Bold == 0 {
					t.Errorf("%s: the first key is %+v, want bold brass", name, cell)
				}
			}
			text := ansi.Strip(out)
			for _, want := range []string{"DASHBOARD", "GAMEPLAY", "shift+tab", "leave GAMBIT", "what key 9 does", "DISCONNECT"} {
				if !strings.Contains(text, want) {
					t.Errorf("%s: Help lacks %q", name, want)
				}
			}
		}
	}
}

// TestHelpAboutStatesTheBuildTheRoundTripAndWhereReleasesLive: version and kind of
// build, the terminal RTT line, and a place for release information, never a
// support address; a too-narrow column falls back to "on GitHub" and never shows
// half an address.
func TestHelpAboutStatesTheBuildTheRoundTripAndWhereReleasesLive(t *testing.T) {
	a := defaultAppearance()
	out := ansi.Strip(RenderHelp(fullHelp(), a, 120, 32))
	for _, want := range []string{"GAMBIT v1.0.0", "RELEASE", "Terminal RTT: 14 ms", "Releases: github.com/MyNameIs-Nigel/ssh-chess/releases"} {
		if !strings.Contains(out, want) {
			t.Errorf("Help lacks %q\n%s", want, out)
		}
	}
	narrow := ansi.Strip(RenderHelp(fullHelp(), a, 80, 24))
	if !strings.Contains(narrow, "Releases: on GitHub") || strings.Contains(narrow, "github.com/MyNameIs") {
		t.Errorf("80x24 release line:\n%s", narrow)
	}
	for _, bad := range []string{"@", "support@", "mailto"} {
		if strings.Contains(out, bad) {
			t.Errorf("Help contains %q: no address is invented", bad)
		}
	}
	dev := fullHelp()
	dev.Version, dev.Build = "dev", "DEV BUILD"
	if got := ansi.Strip(RenderHelp(dev, a, 120, 32)); !strings.Contains(got, "GAMBIT dev") || !strings.Contains(got, "DEV BUILD") {
		t.Errorf("a dev build reads %s", got)
	}
	empty := fullHelp()
	empty.RTT, empty.ReleaseNotes, empty.Build = "", "", ""
	if got := ansi.Strip(RenderHelp(empty, a, 120, 32)); strings.Contains(got, "Releases:") || strings.Contains(got, "RTT") {
		t.Error("a line with nothing to say was drawn")
	}
}
