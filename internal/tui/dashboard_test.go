package tui

import (
	"strconv"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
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

// TestNumberKeysSwitchTabs: 1, 2 and 3 go straight to Play, Games and Profile
// from anywhere on the dashboard, and ? opens Help; none of them collides with
// a binding the pages already had.
func TestNumberKeysSwitchTabs(t *testing.T) {
	h := newHarness(t)
	for _, tc := range []struct {
		key string
		tab tabID
	}{{"2", tabGames}, {"3", tabProfile}, {"1", tabPlay}, {"?", tabHelp}} {
		h.key(tc.key)
		if h.game.dash.Tab != tc.tab {
			t.Fatalf("key %q: tab = %v, want %v", tc.key, h.game.dash.Tab, tc.tab)
		}
	}
	// Keys already bound on a page keep their meaning: space still activates.
	h.key("1")
	h.key(" ")
	if h.game.screen != scrSetup {
		t.Errorf("space on Play a Bot = %v, want setup", h.game.screen)
	}
}

// TestShellCarriesKeysHandleAndRecord: the numbered tabs, the record in the band
// and the keys that do something now.
func TestShellCarriesKeysHandleAndRecord(t *testing.T) {
	h := newHarness(t)
	h.game.record.Wins, h.game.record.Losses = 3, 2
	sh := h.game.shellView()
	var keys []string
	for _, tb := range sh.Tabs {
		keys = append(keys, tb.Key+" "+tb.Label)
	}
	if got := strings.Join(keys, ", "); got != "1 PLAY, 2 GAMES, 3 PROFILE, ? HELP" {
		t.Errorf("tabs = %q", got)
	}
	if sh.Record.Wins != 3 || sh.Record.Losses != 2 || sh.Handle == "" {
		t.Errorf("shell = %+v, want the player's handle and record", sh)
	}
	frame := ansi.Strip(renderOf(h.game.View()))
	if !strings.Contains(strings.Split(frame, "\n")[0], "3W 2L 0D") {
		t.Errorf("the band does not show the record:\n%s", strings.Split(frame, "\n")[0])
	}
}

// TestPlayPageIsOneColumnOfRowsWithBotsOnTheCardsRow: down and up walk the
// cards, right and left walk the bots along the Play a Bot card.
func TestPlayPageIsOneColumnOfRowsWithBotsOnTheCardsRow(t *testing.T) {
	h := newHarness(t)
	h.game.height = 24 // too short for the ladder: the bots stand in a row
	if h.game.playHasLadder() {
		t.Fatal("test setup: 120x24 should not list the bots as a ladder")
	}
	focused := func() string { return string(h.game.dash.Focus.Item) }
	if focused() != "content.playbot" {
		t.Fatalf("a fresh player starts on %q", focused())
	}
	h.key("right")
	if focused() != "content.bot.1" {
		t.Fatalf("right from the card = %q, want the first bot", focused())
	}
	h.key("right")
	h.key("right")
	h.key("right")
	h.key("right")
	last := "content.bot." + strconv.Itoa(h.cont.BotLevels[len(h.cont.BotLevels)-1].ID)
	if focused() != last {
		t.Fatalf("right past the end = %q, want %q (clamped)", focused(), last)
	}
	h.key("down")
	if focused() != "content.multiplayer" {
		t.Fatalf("down from a bot = %q, want Multiplayer", focused())
	}
	h.key("down")
	if focused() != "content.multiplayer" {
		t.Errorf("down from the last row = %q, want it clamped", focused())
	}
	h.key("up")
	if focused() != "content.playbot" {
		t.Fatalf("up from Multiplayer = %q, want the Play a Bot card", focused())
	}
	h.key("left")
	if focused() != "content.playbot" {
		t.Errorf("left from the card = %q, want it clamped", focused())
	}
}

// TestPlayViewCopyCountsTheConfiguredBots: the card's sentence and its pieces
// follow the data: three bots in production (Hard is off by default), four with
// it, and never the six it once claimed.
func TestPlayViewCopyCountsTheConfiguredBots(t *testing.T) {
	h := newHarness(t)
	v := h.game.playView()
	if len(v.Bots) != 3 || v.PlayBot.Description != "Three bots, five time controls, a real clock." {
		t.Errorf("default: %d bots, %q", len(v.Bots), v.PlayBot.Description)
	}
	c, err := content.LoadWithHard("", true)
	if err != nil {
		t.Fatal(err)
	}
	h.game.deps.Content = c
	v = h.game.playView()
	if len(v.Bots) != 4 || v.PlayBot.Description != "Four bots, five time controls, a real clock." {
		t.Errorf("with Hard: %d bots, %q", len(v.Bots), v.PlayBot.Description)
	}
	if v.Bots[3].Name != "HARD" || v.Bots[3].Piece != view.Queen || v.Bots[0].Piece != view.Pawn {
		t.Errorf("tokens = %+v, want the pawn for LOW and the queen for HARD", v.Bots)
	}
	for _, b := range v.Bots {
		if strings.Contains(strings.ToLower(v.PlayBot.Description), "six") {
			t.Errorf("stale copy: %q", v.PlayBot.Description)
		}
		if b.ID == "" || b.Name == "" {
			t.Errorf("token %+v is missing its id or name", b)
		}
	}
}

// TestEnterHintNamesWhatEnterDoes: the footer says what enter does on the
// focused control.
func TestEnterHintNamesWhatEnterDoes(t *testing.T) {
	h := newHarness(t)
	enter := func() string {
		for _, k := range h.game.dashboardHints() {
			if k.Key == "enter" {
				return k.Label
			}
		}
		return ""
	}
	if got := enter(); got != "new game" {
		t.Errorf("on Play a Bot enter = %q", got)
	}
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.bot.3"}
	if got := enter(); got != "new game vs bishop" {
		t.Errorf("on the bishop enter = %q", got)
	}
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.multiplayer"}
	if got := enter(); got != "details" {
		t.Errorf("on Multiplayer enter = %q", got)
	}
}

// TestResumeCardNamesThePersonaAndShowsYourSide: a game against level 3 reads
// "vs BISHOP · bot · level 3 · normal", from the player's seat, with the position.
func TestResumeCardNamesThePersonaAndShowsYourSide(t *testing.T) {
	h := newHarness(t)
	h.startBotGame(1, "blitz-3-2")
	h.waitForTurn()
	h.key("esc")
	card := h.game.resumeCardNow()
	if card == nil {
		t.Fatal("no resume card")
	}
	if card.Opponent != "PAWN" || card.Detail != "bot · level 1 · low" {
		t.Errorf("opponent = %q / %q, want the persona and its level", card.Opponent, card.Detail)
	}
	if card.Colour != "white" || card.Flipped || card.TimeControl != "3+2 blitz" {
		t.Errorf("card = %+v, want white, unflipped, 3+2 blitz", card)
	}
	if card.Board[4] != view.WhiteKing || card.Board[60] != view.BlackKing {
		t.Errorf("thumbnail position wrong: e1 %v e8 %v", card.Board[4], card.Board[60])
	}
	if pv := h.game.playView(); pv.Resume == nil || pv.Resume.Opponent != "PAWN" {
		t.Errorf("the Play page's resume card = %+v", pv.Resume)
	}
}

// TestSpaceActivatesLikeEnter: Bubble Tea reports the space bar as "space", which
// the handlers did not recognise, so "enter or space activates" was only half
// true on every dashboard page, setup and dialog.
func TestSpaceActivatesLikeEnter(t *testing.T) {
	h := newHarness(t)
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.multiplayer"}
	h.key(" ")
	if h.game.dialog.Kind != dialogLocked {
		t.Fatalf("space on Multiplayer opened %v, want the locked explanation", h.game.dialog.Kind)
	}
	h.key("esc")
	h.focusPlayBot()
	h.key(" ")
	if h.game.screen != scrSetup {
		t.Fatalf("space on Play a Bot = %v, want setup", h.game.screen)
	}
}

// TestFreshPlayLadderIsWalkedDownAndEachRungOpensSetup: with room, a first-time
// player's Play a Bot card lists the bots as rungs, one focusable row each. Down
// and up walk them, enter or a click opens setup with that opponent, and the
// keyboard geometry follows the drawn one at the size where it falls back.
func TestFreshPlayLadderIsWalkedDownAndEachRungOpensSetup(t *testing.T) {
	h := newHarness(t) // 120x40, no game
	if !h.game.playHasLadder() {
		t.Fatal("120x40 with no game should list the bots as a ladder")
	}
	focused := func() string { return string(h.game.dash.Focus.Item) }
	want := []string{"content.bot.1", "content.bot.2", "content.bot.3", "content.multiplayer"}
	for i, w := range want {
		h.key("down")
		if focused() != w {
			t.Fatalf("down %d = %q, want %q", i+1, focused(), w)
		}
	}
	h.key("up")
	h.key("up")
	if focused() != "content.bot.2" {
		t.Fatalf("up twice from Multiplayer = %q, want the second rung", focused())
	}
	h.key("enter")
	if h.game.screen != scrSetup || h.game.setup.OpponentID != 2 {
		t.Fatalf("enter on a rung: screen %v opponent %d, want setup with Knight", h.game.screen, h.game.setup.OpponentID)
	}
	h.key("esc")
	if focused() != "content.bot.2" {
		t.Errorf("esc from setup = %q, want the rung that opened it", focused())
	}
	h.click("content.bot.3")
	if h.game.screen != scrSetup || h.game.setup.OpponentID != 3 {
		t.Errorf("clicking a rung: screen %v opponent %d", h.game.screen, h.game.setup.OpponentID)
	}

	// A game on the page takes the room: no ladder, the row of pieces.
	h.startBotGame(1, "blitz-3-2")
	h.key("esc")
	h.game.height = 32
	if h.game.playHasLadder() {
		t.Error("with a Resume card at 120x32 the bots must be a row, not a ladder")
	}
}
