package tui

import (
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
)

// TestResultActionsAreBoxedWithFullMouseTargets is the doc's acceptance
// criterion verbatim: Rematch, Archive and Dashboard are real full-control
// mouse targets, and Focus begins on Rematch.
func TestResultActionsAreBoxedWithFullMouseTargets(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()
	h.game.submit(match.IntentResign{})
	h.awaitOver()

	if h.game.screen != scrResult {
		t.Fatalf("screen = %v, want scrResult", h.game.screen)
	}
	if h.game.result.Focus.Item != "result.rematch" {
		t.Fatalf("focus = %q, want result.rematch", h.game.result.Focus.Item)
	}

	v := h.game.resultView()
	ids := map[string]bool{}
	for _, a := range v.Actions {
		ids[string(a.ID)] = true
	}
	for _, want := range []string{"result.rematch", "result.archive", "result.dashboard"} {
		if !ids[want] {
			t.Errorf("result actions are missing %q", want)
		}
	}

	if _, _, ok := h.findBox("result.dashboard"); !ok {
		t.Error("result.dashboard has no rendered hitbox")
	}
	h.click("result.dashboard")
	if h.game.screen != scrDashboard || h.game.dash.Tab != tabPlay {
		t.Fatalf("clicking Dashboard landed on %v/%v, want dashboard/Play", h.game.screen, h.game.dash.Tab)
	}
}

// TestRematchSwapsActualColoursAndKeepsChoices is the doc's acceptance
// criterion verbatim: the rematch reuses opponent level and time control,
// and swaps White/Black against the seat actually played — never another
// random roll, even when the original choice was RANDOM.
func TestRematchSwapsActualColoursAndKeepsChoices(t *testing.T) {
	h := newHarness(t)
	h.setUpSetup(2, "blitz-3-2")
	h.game.setup.Colour = colourRandom
	h.sendRun(keyMsg("enter"))
	if h.game.sub == nil {
		t.Fatal("no subscriber after starting")
	}
	h.pump()
	firstSeat := h.game.seat

	h.game.submit(match.IntentResign{})
	h.awaitOver()
	if h.game.screen != scrResult {
		t.Fatalf("screen = %v, want scrResult", h.game.screen)
	}

	h.sendRun(keyMsg("enter")) // result.rematch is focused by default
	if h.game.sub == nil {
		t.Fatal("no subscriber after the rematch")
	}
	h.pump()

	if h.game.seat == firstSeat {
		t.Errorf("rematch seat = %v, want the opposite of the first game's %v", h.game.seat, firstSeat)
	}
	if h.game.setup.OpponentID != 2 {
		t.Errorf("rematch OpponentID = %d, want the original 2", h.game.setup.OpponentID)
	}
	if h.game.setup.TimeControlID != "blitz-3-2" {
		t.Errorf("rematch TimeControlID = %q, want the original blitz-3-2", h.game.setup.TimeControlID)
	}
}

// TestResultArchiveGoesToGamesTab.
func TestResultArchiveGoesToGamesTab(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")
	h.waitForTurn()
	h.game.submit(match.IntentResign{})
	h.awaitOver()

	h.game.result.Focus.Item = "result.archive"
	h.key("enter")
	if h.game.screen != scrDashboard || h.game.dash.Tab != tabGames {
		t.Fatalf("screen/tab = %v/%v, want dashboard/Games", h.game.screen, h.game.dash.Tab)
	}
	if h.game.dash.Focus.Item != "content.archive" {
		t.Errorf("focus = %q, want content.archive", h.game.dash.Focus.Item)
	}
}
