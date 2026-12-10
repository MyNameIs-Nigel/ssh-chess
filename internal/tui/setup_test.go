package tui

import (
	"strconv"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
)

// TestSetupOpensFromPlayABot: activating play.bot enters the nested Setup
// flow with Opponent focused first.
func TestSetupOpensFromPlayABot(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")
	if h.game.screen != scrSetup {
		t.Fatalf("screen = %v, want scrSetup", h.game.screen)
	}
	if h.game.setup.Focus.Item != "setup.opponent" {
		t.Fatalf("focus = %q, want setup.opponent", h.game.setup.Focus.Item)
	}
}

// TestSetupTabCyclesAllFourFieldsInOrder: Tab must wrap all the way around
// even though the responsive grid puts fields in different rows/columns —
// a plain directional Move cannot cross out of the row it started in.
func TestSetupTabCyclesAllFourFieldsInOrder(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")

	var got []focus.ID
	for i := 0; i < len(setupFieldIDs); i++ {
		got = append(got, h.game.setup.Focus.Item)
		h.key("tab")
	}
	if h.game.setup.Focus.Item != setupFieldIDs[0] {
		t.Fatalf("after %d tabs, focus = %q, want it wrapped back to %q", len(setupFieldIDs), h.game.setup.Focus.Item, setupFieldIDs[0])
	}
	for i, want := range setupFieldIDs {
		if got[i] != want {
			t.Errorf("tab order[%d] = %q, want %q", i, got[i], want)
		}
	}

	h.key("shift+tab")
	if h.game.setup.Focus.Item != setupFieldIDs[len(setupFieldIDs)-1] {
		t.Errorf("shift+tab from the first field = %q, want it to wrap to the last, %q",
			h.game.setup.Focus.Item, setupFieldIDs[len(setupFieldIDs)-1])
	}
}

// TestSetupEscapeReturnsToPlayABot: esc from Setup always lands back on
// Play with play.bot focused, never a general "wherever we came from."
func TestSetupEscapeReturnsToPlayABot(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")
	h.key("esc")
	if h.game.screen != scrDashboard || h.game.dash.Tab != tabPlay {
		t.Fatalf("screen/tab after esc = %v/%v, want dashboard/Play", h.game.screen, h.game.dash.Tab)
	}
	if h.game.dash.Focus.Item != "content.playbot" {
		t.Fatalf("focus after esc = %q, want content.playbot", h.game.dash.Focus.Item)
	}
}

// TestSetupFastCycleAndChooserProduceTheSameValue: left/right directly on a
// focused field and choosing the same value through its chooser must leave
// setup state identical — the doc's "fast path" and "modal choice grid"
// are two ways to reach one stored value, not two different mechanisms.
func TestSetupFastCycleAndChooserProduceTheSameValue(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")

	h.game.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.opponent"}
	before := h.game.setup.OpponentID
	h.key("right") // fast path
	fastValue := h.game.setup.OpponentID
	if fastValue == before {
		t.Fatal("left/right on the focused Opponent field did not change it")
	}

	// Reset, then reach the same value through the chooser.
	h.game.setup.OpponentID = before
	h.key("enter") // opens the chooser
	if h.game.dialog.Kind != dialogChooser || h.game.dialog.Subject != "opponent" {
		t.Fatalf("dialog = %v/%q, want the opponent chooser", h.game.dialog.Kind, h.game.dialog.Subject)
	}
	// Move to the same neighbouring level fastValue named and choose it.
	h.game.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: focus.ID("dialog.opponent." + strconv.Itoa(fastValue))}
	h.key("enter")
	if h.game.setup.OpponentID != fastValue {
		t.Fatalf("chooser produced OpponentID = %d, want %d (the fast path's value)", h.game.setup.OpponentID, fastValue)
	}
	if h.game.dialog.Kind != dialogNone {
		t.Error("choosing a value did not close the chooser")
	}
	if h.game.setup.Focus.Item != "setup.opponent" {
		t.Errorf("focus after closing the chooser = %q, want restored to setup.opponent", h.game.setup.Focus.Item)
	}
}

// TestEveryBotLevelAndTimeControlIsReachable: the doc's acceptance criterion
// verbatim — cycling the Opponent field all the way around must visit every
// configured level exactly once, straight from loaded content rather than a
// duplicate hardcoded list.
func TestEveryBotLevelAndTimeControlIsReachable(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")
	h.game.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.opponent"}

	visited := map[int]bool{}
	visited[h.game.setup.OpponentID] = true
	for i := 0; i < len(h.cont.BotLevels)+2; i++ {
		h.key("right")
		visited[h.game.setup.OpponentID] = true
	}
	for _, lv := range h.cont.BotLevels {
		if !visited[lv.ID] {
			t.Errorf("level %d (%s) was never reached by cycling Opponent", lv.ID, lv.Name)
		}
	}

	h.game.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.time"}
	visitedTC := map[string]bool{h.game.setup.TimeControlID: true}
	for i := 0; i < len(h.cont.TimeControls)+2; i++ {
		h.key("right")
		visitedTC[h.game.setup.TimeControlID] = true
	}
	for _, tc := range h.cont.TimeControls {
		if !visitedTC[tc.ID] {
			t.Errorf("time control %q was never reached by cycling Time", tc.ID)
		}
	}
}

// TestChooserEscapeChangesNothingAndRestoresFocus.
func TestChooserEscapeChangesNothingAndRestoresFocus(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")
	h.game.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.time"}
	before := h.game.setup.TimeControlID

	h.key("enter") // open the time chooser
	if h.game.dialog.Kind != dialogChooser {
		t.Fatal("enter on setup.time did not open a chooser")
	}
	// Move focus around inside the chooser before escaping.
	h.key("right")
	h.key("esc")

	if h.game.dialog.Kind != dialogNone {
		t.Error("escape did not close the chooser")
	}
	if h.game.setup.TimeControlID != before {
		t.Errorf("TimeControlID = %q after Escape, want unchanged %q", h.game.setup.TimeControlID, before)
	}
	if h.game.setup.Focus.Item != "setup.time" {
		t.Errorf("focus after Escape = %q, want restored to setup.time", h.game.setup.Focus.Item)
	}
}

// TestChooserCurrentVsFocusedAreDistinguishableWithoutColour is
// 00-ux-vision's "Chosen is not the same as focused" applied to a setup
// chooser: moving focus onto a different choice than the current one must
// leave both states visible in the stripped render.
func TestChooserCurrentVsFocusedAreDistinguishableWithoutColour(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")
	h.game.setup.OpponentID = 1
	h.game.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.opponent"}
	h.key("enter")
	h.game.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: "dialog.opponent.2"}

	actions := h.game.chooserActions()
	var chosen, focused bool
	for _, a := range actions {
		if a.Chosen {
			chosen = true
			if a.ID != "dialog.opponent.1" {
				t.Errorf("chosen action = %q, want dialog.opponent.1", a.ID)
			}
		}
		if a.Focused {
			focused = true
			if a.ID != "dialog.opponent.2" {
				t.Errorf("focused action = %q, want dialog.opponent.2", a.ID)
			}
		}
	}
	if !chosen || !focused {
		t.Fatal("chosen and focused must both be present and on different actions")
	}
}

// TestEmptyContentDisablesStartWithoutPanicking is the doc's acceptance
// criterion verbatim.
func TestEmptyContentDisablesStartWithoutPanicking(t *testing.T) {
	h := newHarness(t)
	h.game.deps.Content = &content.Content{}
	h.focusPlayBot()
	h.key("enter")

	v := h.game.setupView()
	if !v.Start.Disabled {
		t.Fatal("Start must be disabled with no configured bot levels or time controls")
	}

	h.game.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.start"}
	h.key("enter") // must not panic
	if h.game.setup.Starting {
		t.Error("Starting must not be set when content is empty")
	}
	if h.game.dialog.Kind != dialogProblem {
		t.Errorf("dialog = %v, want dialogProblem", h.game.dialog.Kind)
	}
}

// TestRepeatedStartActivationCreatesExactlyOneMatch is the doc's acceptance
// criterion verbatim: repeated Enter/click while Starting creates exactly
// one match and one bot driver.
func TestRepeatedStartActivationCreatesExactlyOneMatch(t *testing.T) {
	h := newHarness(t)
	h.setUpSetup(1, "untimed")

	_, cmd1 := h.game.Update(keyMsg("enter"))
	if !h.game.setup.Starting {
		t.Fatal("Starting was not set by the first activation")
	}
	if cmd1 == nil {
		t.Fatal("the first activation produced no command")
	}

	// A second Enter while Starting must be a complete no-op: no second
	// command, and it does not run startMatchCmd again.
	_, cmd2 := h.game.Update(keyMsg("enter"))
	if cmd2 != nil {
		t.Fatal("a repeated activation while Starting produced a second command")
	}

	msg := cmd1()
	started, ok := msg.(matchStartedMsg)
	if !ok {
		t.Fatalf("starting produced %T, want matchStartedMsg", msg)
	}
	if started.err != nil {
		t.Fatalf("starting failed: %v", started.err)
	}
	h.send(started)
	if h.game.screen != scrBoard {
		t.Fatalf("screen = %v, want scrBoard after starting", h.game.screen)
	}
	if h.game.setup.Starting {
		t.Error("Starting must clear once the match is installed")
	}
}
