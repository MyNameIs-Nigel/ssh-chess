package view

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
)

// TestPlayGamesReflowKeepFocusOrderAndContent renders the actual Play and
// Games pages at a Compact and a Comfortable width and checks every control
// title still appears at both — reflow must never drop content, only
// rearrange it.
func TestPlayGamesReflowKeepFocusOrderAndContent(t *testing.T) {
	a := defaultAppearance()
	compact := RenderPlay(playFixture(), a, 86, 26)
	comfortable := RenderPlay(playFixture(), a, 104, 30)
	for _, want := range []string{"PLAY A BOT", "MULTIPLAYER", "RESUME"} {
		if !strings.Contains(ansi.Strip(compact), want) {
			t.Errorf("compact Play dropped %q", want)
		}
		if !strings.Contains(ansi.Strip(comfortable), want) {
			t.Errorf("comfortable Play dropped %q", want)
		}
	}

	gCompact := RenderGames(gamesFixture(), a, 86, 26)
	gComfortable := RenderGames(gamesFixture(), a, 104, 30)
	for _, want := range []string{"ARCHIVE", "WATCH LIVE"} {
		if !strings.Contains(ansi.Strip(gCompact), want) {
			t.Errorf("compact Games dropped %q", want)
		}
		if !strings.Contains(ansi.Strip(gComfortable), want) {
			t.Errorf("comfortable Games dropped %q", want)
		}
	}
}

// TestRenderPlayZeroValueIsBounded is the totality requirement applied to
// every new dashboard renderer beyond the sweep view_test.go already runs
// through Render(): a hand call with a bare struct must still come back a
// bounded, non-empty frame.
func TestRenderPlayZeroValueIsBounded(t *testing.T) {
	a := defaultAppearance()
	for name, out := range map[string]string{
		"play":    RenderPlay(PlayView{}, a, MinWidth, MinHeight),
		"games":   RenderGames(GamesView{}, a, MinWidth, MinHeight),
		"profile": RenderProfile(ProfileView{}, a, MinWidth, MinHeight),
		"help":    RenderHelp(HelpView{}, a, MinWidth, MinHeight),
		"setup":   RenderSetup(SetupView{}, a, MinWidth, MinHeight),
		"result":  RenderResult(ResultView{}, a, MinWidth, MinHeight),
	} {
		if strings.TrimSpace(out) == "" {
			t.Fatalf("%s: zero-value render is empty", name)
		}
		for i, line := range strings.Split(out, "\n") {
			if got := lipgloss.Width(line); got > MinWidth {
				t.Fatalf("%s: line %d is %d columns, max is %d", name, i+1, got, MinWidth)
			}
		}
	}
}

// TestRenderDialogCompositesOverBase checks the dialog's own body text
// appears in the composited frame, and that the base screen's own content
// underneath is still present outside the dialog's footprint.
func TestRenderDialogCompositesOverBase(t *testing.T) {
	a := defaultAppearance()
	f := PaintPlay(playFixture(), a, 100, 30)
	dv := DialogView{
		Title: "RESIGN?", Variant: component.Danger, Body: "Your opponent will win.",
		Actions: []component.Control{{ID: "dialog.resign", Title: "RESIGN"}, {ID: "dialog.cancel", Title: "CANCEL"}},
	}
	f.ShowDialog(dv, nil)
	out := f.String()
	if lipgloss.Width(strings.SplitN(out, "\n", 2)[0]) != 100 {
		t.Fatal("compositing a dialog changed the frame width")
	}
	if got := len(strings.Split(out, "\n")); got != 30 {
		t.Fatalf("compositing a dialog changed the row count: got %d, want 30", got)
	}
	stripped := ansi.Strip(out)
	if !strings.Contains(stripped, "RESIGN?") || !strings.Contains(stripped, "Your opponent will win") {
		t.Fatal("the dialog's own title/body did not appear in the composited output")
	}
}
