package tui

import (
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
)

// findBox renders the current dashboard and returns terminal coordinates
// inside the hitbox registered under id, so a test can synthesize a real
// tea.MouseClickMsg rather than calling the dispatcher directly — this is
// what actually exercises the render → hitbox → click path, not just the
// semantic dispatcher at the end of it.
func (h *harness) findBox(id string) (x, y int, ok bool) {
	h.t.Helper()
	h.game.View() // populates h.game.reg for this frame
	w, ht := h.game.termSize()
	for y := 0; y < ht; y++ {
		for x := 0; x < w; x++ {
			if b, found := h.game.reg.At(x, y); found && b.ID == id {
				return x, y, true
			}
		}
	}
	return 0, 0, false
}

func (h *harness) click(id string) {
	h.t.Helper()
	x, y, ok := h.findBox(id)
	if !ok {
		h.t.Fatalf("no rendered hitbox for %q", id)
	}
	h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// TestMouseActivatesThroughTheSameDispatcherAsKeyboard: a real click at a
// real rendered coordinate must reach the same place Enter does.
func TestMouseActivatesThroughTheSameDispatcherAsKeyboard(t *testing.T) {
	h := newHarness(t)
	h.click("content.playbot")
	if h.game.screen != scrSetup {
		t.Fatalf("screen = %v, want setup after clicking Play a Bot", h.game.screen)
	}
}

// TestMouseTabClickSwitchesTabs: a first-ever visit to a tab lands on its
// sensible default content focus (Games' first control, here) — "focuses
// that tab" landing in useful content rather than merely highlighting the
// tab button, which is what makes a click a shortcut rather than a detour
// through the tab strip.
func TestMouseTabClickSwitchesTabs(t *testing.T) {
	h := newHarness(t)
	h.click("tabs.games")
	if h.game.dash.Tab != tabGames {
		t.Fatalf("tab = %v, want Games", h.game.dash.Tab)
	}
	if h.game.dash.Focus.Item != "content.archive" {
		t.Fatalf("focus = %q, want content.archive (Games' first control)", h.game.dash.Focus.Item)
	}
}

// TestMouseClickOnLockedControlOpensSameExplanationAsEnter.
func TestMouseClickOnLockedControlOpensSameExplanationAsEnter(t *testing.T) {
	h := newHarness(t)
	h.click("content.multiplayer")
	if h.game.dialog.Kind != dialogLocked {
		t.Fatalf("dialog = %v, want dialogLocked", h.game.dialog.Kind)
	}
}

// TestMouseClickOutsideControlsChangesNothing.
func TestMouseClickOutsideControlsChangesNothing(t *testing.T) {
	h := newHarness(t)
	before := h.game.dash
	h.game.View()
	h.send(tea.MouseClickMsg{X: 0, Y: 0, Button: tea.MouseLeft})
	if h.game.dash != before {
		t.Errorf("clicking outside any control changed dashboard state: %+v -> %+v", before, h.game.dash)
	}
}

// TestMouseAppearancePillClickSelectsThatExactChoice: clicking a pill that
// is not the currently chosen one must jump directly to it, not merely
// cycle one step.
func TestMouseAppearancePillClickSelectsThatExactChoice(t *testing.T) {
	h := newHarness(t)
	_ = h.game.gotoTab(tabProfile)

	all := boardSizeAll()
	if len(all) < 3 {
		t.Fatal("test needs at least 3 board sizes")
	}
	target := all[2] // standard — two steps from the default auto, not adjacent
	h.click("appearance.size." + target.String())
	if h.game.appearance.Size != target {
		t.Fatalf("size = %v, want %v after a direct pill click", h.game.appearance.Size, target)
	}
}

// TestTabsClampRatherThanWrap: moving right on Help stays on Help; moving
// left on Play stays on Play.
func TestTabsClampRatherThanWrap(t *testing.T) {
	h := newHarness(t)
	h.game.dash.Focus = focus.State{Region: focus.RegionTabs, Item: "tabs.play"}
	h.key("left")
	if h.game.dash.Tab != tabPlay {
		t.Errorf("tab = %v, want Play to stay clamped", h.game.dash.Tab)
	}

	_ = h.game.gotoTab(tabHelp)
	h.game.dash.Focus = focus.State{Region: focus.RegionTabs, Item: "tabs.help"}
	h.key("right")
	if h.game.dash.Tab != tabHelp {
		t.Errorf("tab = %v, want Help to stay clamped", h.game.dash.Tab)
	}
}

// TestFocusPreservedAcrossOneAndTwoColumnReflow: the same semantic id stays
// focused whether the Play page's peer cards are laid out in one column
// (compact, <96) or two (comfortable, >=96).
func TestFocusPreservedAcrossOneAndTwoColumnReflow(t *testing.T) {
	h := newHarness(t)
	h.game.width = 100
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.multiplayer"}
	h.game.reconcileDashboardFocus()
	if h.game.dash.Focus.Item != "content.multiplayer" {
		t.Fatalf("focus lost before reflow: %q", h.game.dash.Focus.Item)
	}

	h.game.width = 80
	h.game.reconcileDashboardFocus()
	if h.game.dash.Focus.Item != "content.multiplayer" {
		t.Errorf("focus = %q after reflow to one column, want content.multiplayer preserved", h.game.dash.Focus.Item)
	}
}

// TestEachTabRestoresItsPriorFocusAfterLeavingAndReturning.
func TestEachTabRestoresItsPriorFocusAfterLeavingAndReturning(t *testing.T) {
	h := newHarness(t)
	_ = h.game.gotoTab(tabGames)
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.watch"}
	h.game.rememberTabFocus()

	_ = h.game.gotoTab(tabProfile)
	_ = h.game.gotoTab(tabGames)

	if h.game.dash.Focus.Item != "content.watch" {
		t.Errorf("focus after returning to Games = %q, want the remembered content.watch", h.game.dash.Focus.Item)
	}
}

// TestHelpOpenedByQuestionRemembersTabAndEscReturns.
func TestHelpOpenedByQuestionRemembersTabAndEscReturns(t *testing.T) {
	h := newHarness(t)
	_ = h.game.gotoTab(tabGames)
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.watch"}
	h.game.rememberTabFocus()

	h.key("?")
	if h.game.dash.Tab != tabHelp {
		t.Fatalf("tab = %v, want Help", h.game.dash.Tab)
	}
	if h.game.dash.ReturnTab != tabGames {
		t.Fatalf("ReturnTab = %v, want Games", h.game.dash.ReturnTab)
	}

	h.key("esc")
	if h.game.dash.Tab != tabGames {
		t.Fatalf("tab after esc = %v, want Games (remembered)", h.game.dash.Tab)
	}
	if h.game.dash.Focus.Item != "content.watch" {
		t.Errorf("focus after returning = %q, want the remembered content.watch", h.game.dash.Focus.Item)
	}
}

// TestHelpReachedByTabStripEscMovesFocusToTabStripNotBack: esc from Help
// only restores the remembered tab when `?` opened it — reaching Help by
// any other route (a tab click, Tab/Shift+Tab, the tab strip's own
// left/right) instead keeps the dashboard on Help and moves focus to the
// tab strip.
func TestHelpReachedByTabStripEscMovesFocusToTabStripNotBack(t *testing.T) {
	h := newHarness(t)
	_ = h.game.gotoTab(tabGames)
	_ = h.game.gotoTab(tabHelp) // simulates a direct tab-strip click, not `?`

	h.key("esc")
	if h.game.dash.Tab != tabHelp {
		t.Fatalf("tab after esc = %v, want to stay on Help", h.game.dash.Tab)
	}
	if h.game.dash.Focus != (focus.State{Region: focus.RegionTabs, Item: "tabs.help"}) {
		t.Errorf("focus after esc = %+v, want the tab strip's Help entry", h.game.dash.Focus)
	}
}

// TestAsyncResumeDoesNotStealFocusAfterThePlayerNavigated: the doc's
// acceptance criterion verbatim.
func TestAsyncResumeDoesNotStealFocusAfterThePlayerNavigated(t *testing.T) {
	h := newHarness(t)
	// Simulate a resume that has not finished loading yet, and a player who
	// has already moved on to Games before it arrives.
	h.game.awaitingResumeFocus = true
	_ = h.game.gotoTab(tabGames)
	if !h.game.userMovedFocus {
		t.Fatal("test setup: gotoTab must mark userMovedFocus")
	}

	h.game.replace(match.Snapshot{})
	if h.game.dash.Focus.Item == "content.resume" {
		t.Error("an arriving resume stole focus after the player had already navigated")
	}
	if h.game.dash.Tab != tabGames {
		t.Errorf("tab = %v, an arriving resume must not change the active tab either", h.game.dash.Tab)
	}
}
