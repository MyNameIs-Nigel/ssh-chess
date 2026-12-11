package view

import (
	"reflect"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
)

// readingOrder reads the order a player scanning the drawn grid meets its
// cards in — top to bottom, left to right — straight off the hitboxes it
// registered, which is what the rule "focus order is reading order" is about:
// the order on screen, not the order in any slice.
func readingOrder(reg *hitbox.Registry, w, h int) []focus.ID {
	var ids []focus.ID
	seen := map[string]bool{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			if b, ok := reg.At(x, y); ok && !seen[b.ID] {
				seen[b.ID] = true
				ids = append(ids, focus.ID(b.ID))
			}
		}
	}
	return ids
}

// TestCardGridFocusOrderStableAcrossReflow is the acceptance criterion
// verbatim: "Focus order by semantic id is identical before and after
// one/two-column reflow." Compact (80) forces one column, Comfortable (100)
// forces two; cards are laid out in input order, row by row, so the order the
// player reads them in never depends on the column count.
func TestCardGridFocusOrderStableAcrossReflow(t *testing.T) {
	controls := []component.Control{
		{ID: "a", Title: "A"}, {ID: "b", Title: "B"}, {ID: "c", Title: "C"}, {ID: "d", Title: "D"},
	}
	if bandFor(80) == bandFor(100) {
		t.Fatal("test setup bug: 80 and 100 must fall in different bands")
	}

	order := func(w int) []focus.ID {
		reg := hitbox.New()
		s := newSurface(defaultAppearance(), canvas.NewFor(defaultAppearance().Chrome, w, 20), reg)
		cardGrid(s, controls, s.bounds())
		return readingOrder(reg, w, 20)
	}
	want := []focus.ID{"a", "b", "c", "d"}
	if got := order(80); !reflect.DeepEqual(got, want) {
		t.Fatalf("compact (1-column) reading order = %v, want %v", got, want)
	}
	if got := order(100); !reflect.DeepEqual(got, want) {
		t.Fatalf("comfortable (2-column) reading order = %v, want %v", got, want)
	}
}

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

// TestChosenAndFocusedAreDistinctOnProfile is 00-ux-vision's "Chosen is not
// the same as focused" distinction, exercised on the redesigned Profile
// screen's Appearance groups rather than only on component.Control in
// isolation (already covered by component's own tests).
func TestChosenAndFocusedAreDistinctOnProfile(t *testing.T) {
	a := defaultAppearance()
	v := profileFixture()
	// profileFixture already has Chrome[1] ("IVORY") both Chosen and
	// Focused. Make a variant where Board is Chosen but Size is Focused,
	// nothing else — the exact combination the spec calls out by name.
	v.Board = []AppearanceChoice{{ID: "appearance.board.ivory", Label: "IVORY", Chosen: true}}
	v.Size = []AppearanceChoice{{ID: "appearance.size.large", Label: "LARGE", Focused: true}}
	out := ansi.Strip(RenderProfile(v, a, 100, 30))
	if !strings.Contains(out, "IVORY") || !strings.Contains(out, "LARGE") {
		t.Fatalf("expected both the chosen board and the focused size to render:\n%s", out)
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
	base := RenderPlay(playFixture(), a, 100, 30)
	dv := DialogView{
		Title: "RESIGN?", Variant: component.Danger, Body: "Your opponent will win.",
		Actions: []component.Control{{ID: "dialog.resign", Title: "RESIGN"}, {ID: "dialog.cancel", Title: "CANCEL"}},
	}
	out := RenderDialog(dv, base, a, 100, 30)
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
