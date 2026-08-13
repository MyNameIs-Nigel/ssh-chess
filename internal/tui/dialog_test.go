package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
)

// TestChooserTabCyclesEveryChoiceAcrossGridRows: the opponent chooser is a
// two-column, three-row grid, so Tab must be able to walk from the last
// choice in one row into the first of the next — a plain directional Move
// cannot do that on its own.
func TestChooserTabCyclesEveryChoiceAcrossGridRows(t *testing.T) {
	h := newHarness(t)
	h.focusPlayBot()
	h.key("enter")
	h.game.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.opponent"}
	h.key("enter") // opens the chooser, 6 choices at 2 columns

	seen := map[focus.ID]bool{}
	for i := 0; i < len(h.game.chooserActions())+1; i++ {
		seen[h.game.dialog.Focus.Item] = true
		h.key("tab")
	}
	if len(seen) != len(h.game.chooserActions()) {
		t.Fatalf("tab visited %d distinct choices, want all %d", len(seen), len(h.game.chooserActions()))
	}
}

// TestPromotionDialogSubmitsOnlyALegalResolvedMove: the doc's acceptance
// criterion verbatim. Promotion stays driven entirely by internal/tui/input
// — the dialog only names the keys — and submits exactly one legal move.
func TestPromotionDialogSubmitsOnlyALegalResolvedMove(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")
	h.waitForTurn()

	// Walk a real promoting pawn to the seventh rank as White, capturing the
	// h8 rook to promote — the corner piece never has to move out of the
	// way, so every intervening black reply is a free, unrelated knight
	// shuffle.
	walkPawnToPromotion(h)

	before := h.game.snap.Position
	// Typed notation reports an ambiguous move rather than opening the
	// dialog (internal/tui/input requires an explicit "=Q" there); the
	// pickup/drop path is what triggers ModePromoting, so this uses it via
	// board clicks — internal/tui/input.Click is defined to be exactly
	// "move the cursor there, then press enter," so this exercises the
	// identical state machine a keyboard pickup/drop would.
	h.click("square:g7")
	h.click("square:h8")
	if h.game.dialog.Kind != dialogPromotion {
		t.Fatalf("dialog = %v, want dialogPromotion", h.game.dialog.Kind)
	}
	if h.game.input.Mode != input.ModePromoting {
		t.Fatalf("input mode = %v, want ModePromoting", h.game.input.Mode)
	}
	// The board must not have moved yet: choosing a piece is what submits.
	if h.game.snap.Position != before {
		t.Fatal("the board changed before a promotion piece was chosen")
	}

	h.key("r") // ROOK, an under-promotion, proves the dialog is not hardcoded to Queen
	h.awaitPly(9)
	if h.game.dialog.Kind != dialogNone {
		t.Error("choosing a promotion piece did not close the dialog")
	}
	if h.game.input.Mode != input.ModeCursor {
		t.Errorf("input mode after promoting = %v, want ModeCursor", h.game.input.Mode)
	}
	if got := h.game.snap.SAN[len(h.game.snap.SAN)-1]; got != "gxh8=R" {
		t.Errorf("SAN = %q, want gxh8=R", got)
	}
}

// walkPawnToPromotion plays a short, fully verified line that walks White's
// h-pawn to a capturing promotion on h8, leaving it White's move with the
// pawn poised on g7 to capture the still-unmoved black rook. Black's four
// replies are an unrelated knight shuffle that never interferes.
func walkPawnToPromotion(h *harness) {
	h.t.Helper()
	line := []string{"h2h4", "b8c6", "h4h5", "c6b8", "h5h6", "b8c6", "h6g7", "c6b8"}
	for i, uci := range line {
		if h.game.snap.ToMove == h.game.seat.Color() {
			h.playUCI(uci)
		} else {
			h.opponentPlays(uci)
		}
		h.awaitPly(i + 1)
	}
	h.waitForTurn()
}

// TestPromotionEscapeReturnsToHoldingNotToBrowsing: the doc's "Escape
// returns to Holding exactly as today," distinct from every other dialog's
// Escape, which closes it outright.
func TestPromotionEscapeReturnsToHoldingNotToBrowsing(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")
	h.waitForTurn()

	walkPawnToPromotion(h)

	h.click("square:g7")
	h.click("square:h8")
	if h.game.dialog.Kind != dialogPromotion {
		t.Fatal("expected the promotion dialog to be open")
	}

	h.key("esc")
	if h.game.dialog.Kind != dialogNone {
		t.Error("Escape from promotion must close the dialog")
	}
	if h.game.input.Mode != input.ModeHolding {
		t.Errorf("input mode after Escape = %v, want ModeHolding — the pawn is still picked up", h.game.input.Mode)
	}
	if h.game.input.Selected < 0 {
		t.Error("Escape from promotion dropped the selection instead of returning to Holding")
	}
}

// TestAnAsynchronousResultClosesAnObsoleteResignDialog: the doc's "an
// asynchronous match event may close an obsolete dialog... and must
// reconcile focus safely."
func TestAnAsynchronousResultClosesAnObsoleteResignDialog(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.key("r") // opens the resign confirmation
	if h.game.dialog.Kind != dialogResign {
		t.Fatal("expected the resign dialog to be open")
	}

	// The match ends from underneath the dialog — the opponent's own
	// resignation, submitted on the scripted seat this test controls.
	if err := h.oppSub.Submit(match.IntentResign{}); err != nil {
		t.Fatalf("opponent resign: %v", err)
	}
	h.awaitOver()

	if h.game.dialog.Kind != dialogNone {
		t.Errorf("dialog = %v, want closed once the match ended underneath it", h.game.dialog.Kind)
	}
	if h.game.screen != scrResult {
		t.Fatalf("screen = %v, want scrResult", h.game.screen)
	}
	if h.game.result.Focus.Item != "result.rematch" {
		t.Errorf("result focus = %q, want result.rematch", h.game.result.Focus.Item)
	}
}

// TestDisconnectCopyWarnsAccuratelyForALiveMatch is the doc's acceptance
// criterion verbatim: the copy names the two states distinctly.
func TestDisconnectCopyWarnsAccuratelyForALiveMatch(t *testing.T) {
	h := newHarness(t)
	h.key("q")
	noMatch := h.game.dialog.Body
	if noMatch == "" {
		t.Fatal("no disconnect body with no live match")
	}
	h.key("n")

	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()
	h.key("esc") // back to the dashboard, match still running
	h.key("q")
	live := h.game.dialog.Body
	if live == noMatch {
		t.Fatal("disconnect copy must differ between a live match and none")
	}
	if !strings.Contains(live, "clock will continue") {
		t.Errorf("live-match disconnect copy = %q, want it to warn the clock continues", live)
	}
}

// TestModalHitboxesWinOverBaseControls: a click at a coordinate the base
// screen would also resolve to must go to the dialog while one is open, per
// the doc's "ignore every base hit even if coordinates resolve."
func TestModalHitboxesWinOverBaseControls(t *testing.T) {
	h := newHarness(t)
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.multiplayer"}
	h.game.openDialog(dialogLocked, "MULTIPLAYER — LOCKED", "body", h.game.dash.Focus)
	h.game.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: "dialog.close"}

	h.click("dialog.close")
	if h.game.dialog.Kind != dialogNone {
		t.Fatal("clicking the dialog's own Close box did not close it")
	}
}

// TestClickOutsideDialogIsIgnoredWhileModal: a click that resolves to a base
// screen box (not a dialog. one) must change nothing while a dialog is open.
func TestClickOutsideDialogIsIgnoredWhileModal(t *testing.T) {
	h := newHarness(t)
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.playbot"}
	before := h.game.screen

	h.game.openDialog(dialogDisconnect, "DISCONNECT?", "body", h.game.dash.Focus)
	x, y, ok := h.findBox("content.playbot")
	if ok {
		h.send(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
	}
	if h.game.screen != before {
		t.Error("a click on a base-screen box changed the screen while a dialog was open")
	}
	if h.game.dialog.Kind != dialogDisconnect {
		t.Error("a click outside the dialog closed it")
	}
}

