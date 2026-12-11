package tui

import (
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// openSetupFromPlay walks the way a player does: Play a Bot focused, enter.
func (h *harness) openSetupFromPlay() {
	h.t.Helper()
	h.focusPlayBot()
	h.key("enter")
	if h.game.screen != scrSetup {
		h.t.Fatalf("screen = %v, want setup", h.game.screen)
	}
}

// TestSetupOpensFromPlayABot: activating Play a Bot enters setup with the
// ladder's chosen opponent focused first, Normal by default.
func TestSetupOpensFromPlayABot(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()
	if got, want := h.game.setup.Focus.Item, focus.ID("setup.opponent.3"); got != want {
		t.Fatalf("focus = %q, want %q", got, want)
	}
	if h.game.setup.OpponentID != 3 {
		t.Errorf("opponent = %d, want the default, 3 (Normal)", h.game.setup.OpponentID)
	}
}

// TestChoosingABotPieceOpensSetupWithThatOpponent: a click (or enter) on one of
// the pieces on the Play a Bot card is a shortcut: setup opens with that
// opponent already chosen, and every other choice at its default.
func TestChoosingABotPieceOpensSetupWithThatOpponent(t *testing.T) {
	for _, via := range []string{"click", "key"} {
		t.Run(via, func(t *testing.T) {
			h := newHarness(t)
			if via == "click" {
				h.click("content.bot.1")
			} else {
				h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.bot.2"}
				h.key("enter")
			}
			want := 1
			if via == "key" {
				want = 2
			}
			if h.game.screen != scrSetup || h.game.setup.OpponentID != want {
				t.Fatalf("screen %v opponent %d, want setup with opponent %d", h.game.screen, h.game.setup.OpponentID, want)
			}
			if h.game.setup.Focus.Item != opponentFocusID(want) {
				t.Errorf("focus = %q, want the chosen opponent %q", h.game.setup.Focus.Item, opponentFocusID(want))
			}
			// Esc goes back to the very piece that opened it.
			h.key("esc")
			if h.game.dash.Focus.Item != botFocusID(want) {
				t.Errorf("focus after esc = %q, want %q", h.game.dash.Focus.Item, botFocusID(want))
			}
		})
	}
}

// TestSetupTabWalksTheSectionsAndLandsOnTheChosenChoice: Tab moves between
// sections, not between choices, and arrives on whatever is chosen there.
func TestSetupTabWalksTheSectionsAndLandsOnTheChosenChoice(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()
	h.game.setup.TimeControlID = "rapid-10-0"
	h.game.setup.Colour = colourBlack

	want := []focus.ID{"setup.time.rapid-10-0", "setup.colour.black", "setup.start", "setup.opponent.3"}
	for i, w := range want {
		h.key("tab")
		if got := h.game.setup.Focus.Item; got != w {
			t.Fatalf("tab %d landed on %q, want %q", i+1, got, w)
		}
	}
	h.key("shift+tab")
	if got := h.game.setup.Focus.Item; got != "setup.start" {
		t.Errorf("shift+tab from the first section = %q, want it to wrap to START", got)
	}
}

// TestSetupArrowsMoveWithinASectionAndClamp: arrows never cross a section and
// never choose; enter and space choose.
func TestSetupArrowsMoveWithinASectionAndClamp(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()
	n := len(h.cont.BotLevels)

	h.key("up")
	h.key("up")
	h.key("up")
	h.key("up")
	if got := h.game.setup.Focus.Item; got != "setup.opponent.1" {
		t.Fatalf("up x4 = %q, want the top of the ladder, clamped", got)
	}
	if h.game.setup.OpponentID != 3 {
		t.Errorf("moving focus chose %d; only enter or space may choose", h.game.setup.OpponentID)
	}
	for i := 0; i < n+2; i++ {
		h.key("down")
	}
	last := h.cont.BotLevels[n-1].ID
	if got := h.game.setup.Focus.Item; got != opponentFocusID(last) {
		t.Fatalf("down past the end = %q, want the last rung, %q", got, opponentFocusID(last))
	}
	h.key(" ")
	if h.game.setup.OpponentID != last {
		t.Errorf("space chose %d, want %d", h.game.setup.OpponentID, last)
	}
	// left and right in a column go nowhere.
	h.key("right")
	if h.game.setup.Focus.Item != opponentFocusID(last) {
		t.Errorf("right inside the ladder left it: %q", h.game.setup.Focus.Item)
	}

	// Time controls are a row: right walks it, and does not cross into colour.
	h.key("tab")
	for i := 0; i < len(h.cont.TimeControls)+2; i++ {
		h.key("right")
	}
	lastTC := h.cont.TimeControls[len(h.cont.TimeControls)-1].ID
	if got := h.game.setup.Focus.Item; got != timeFocusID(lastTC) {
		t.Fatalf("right past the end = %q, want %q", got, timeFocusID(lastTC))
	}
	h.key("enter")
	if h.game.setup.TimeControlID != lastTC {
		t.Errorf("enter chose %q, want %q", h.game.setup.TimeControlID, lastTC)
	}
}

// TestSetupEscapeReturnsToPlayABot: esc from setup lands back on Play with
// the card that opened it focused.
func TestSetupEscapeReturnsToPlayABot(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()
	h.key("esc")
	if h.game.screen != scrDashboard || h.game.dash.Tab != tabPlay {
		t.Fatalf("screen/tab after esc = %v/%v, want dashboard/Play", h.game.screen, h.game.dash.Tab)
	}
	if h.game.dash.Focus.Item != "content.playbot" {
		t.Fatalf("focus after esc = %q, want content.playbot", h.game.dash.Focus.Item)
	}
}

// TestEverySetupChoiceIsAClickThatDoesWhatEnterDoes: each row, chip, card and
// START is a real rendered hitbox, and clicking it focuses and activates it.
func TestEverySetupChoiceIsAClickThatDoesWhatEnterDoes(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()

	for _, lv := range h.cont.BotLevels {
		h.click(string(opponentFocusID(lv.ID)))
		if h.game.setup.OpponentID != lv.ID || h.game.setup.Focus.Item != opponentFocusID(lv.ID) {
			t.Errorf("clicking level %d: opponent %d focus %q", lv.ID, h.game.setup.OpponentID, h.game.setup.Focus.Item)
		}
	}
	for _, tc := range h.cont.TimeControls {
		h.click(string(timeFocusID(tc.ID)))
		if h.game.setup.TimeControlID != tc.ID {
			t.Errorf("clicking %s chose %q", tc.ID, h.game.setup.TimeControlID)
		}
	}
	for _, c := range colourChoices {
		h.click(string(colourFocusID(c)))
		if h.game.setup.Colour != c {
			t.Errorf("clicking %s chose %v", c, h.game.setup.Colour)
		}
	}
	_, cmd := h.game.Update(h.clickMsg("setup.start"))
	if cmd == nil || !h.game.setup.Starting {
		t.Error("clicking START did not start a game")
	}
}

// clickMsg is a left click in the middle of a box.
func (h *harness) clickMsg(id string) tea.MouseClickMsg {
	h.t.Helper()
	x, y, ok := h.findBox(id)
	if !ok {
		h.t.Fatalf("no rendered hitbox for %q", id)
	}
	return tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft}
}

// TestSetupHitboxesAreExactlyTheDrawnRectangles: the registered box for a
// choice covers its whole rectangle and nothing beside it, at every size.
func TestSetupHitboxesAreExactlyTheDrawnRectangles(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 32}, {200, 60}} {
		h := newHarness(t)
		h.game.width, h.game.height = size[0], size[1]
		h.openSetupFromPlay()
		h.game.View()
		ids := []string{"setup.start"}
		for _, lv := range h.cont.BotLevels {
			ids = append(ids, string(opponentFocusID(lv.ID)))
		}
		for _, tc := range h.cont.TimeControls {
			ids = append(ids, string(timeFocusID(tc.ID)))
		}
		for _, c := range colourChoices {
			ids = append(ids, string(colourFocusID(c)))
		}
		for _, id := range ids {
			var minX, minY, maxX, maxY, n = size[0], size[1], -1, -1, 0
			for y := 0; y < size[1]; y++ {
				for x := 0; x < size[0]; x++ {
					if b, ok := h.game.reg.At(x, y); ok && b.ID == id {
						minX, minY, maxX, maxY, n = min(minX, x), min(minY, y), max(maxX, x), max(maxY, y), n+1
					}
				}
			}
			if n == 0 {
				t.Errorf("%dx%d: %s has no hitbox", size[0], size[1], id)
				continue
			}
			if got := (maxX - minX + 1) * (maxY - minY + 1); got != n {
				t.Errorf("%dx%d: %s hitbox is not a full rectangle (%d cells in a %d-cell span)", size[0], size[1], id, n, got)
			}
		}
	}
}

// TestSetupTabsLeaveSetupAndKeepItsChoices: the shell's numbers and tab chips
// work on setup, and the choices survive the trip.
func TestSetupTabsLeaveSetupAndKeepItsChoices(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()
	h.key("down")
	h.key("enter") // Hard
	chosen := h.game.setup.OpponentID

	h.key("2")
	if h.game.screen != scrDashboard || h.game.dash.Tab != tabGames {
		t.Fatalf("2 on setup: screen %v tab %v, want Games", h.game.screen, h.game.dash.Tab)
	}
	h.key("1")
	h.key("enter")
	if h.game.screen != scrSetup || h.game.setup.OpponentID != chosen {
		t.Errorf("coming back: screen %v opponent %d, want setup with %d kept", h.game.screen, h.game.setup.OpponentID, chosen)
	}
	h.click("tabs.profile")
	if h.game.dash.Tab != tabProfile || h.game.screen != scrDashboard {
		t.Errorf("clicking the Profile tab on setup: screen %v tab %v", h.game.screen, h.game.dash.Tab)
	}
}

// TestSetupSummaryIsTheChoices: the sentence under the choices is what they come
// to, and the duration follows the documented formula.
func TestSetupSummaryIsTheChoices(t *testing.T) {
	c, err := content.Load("")
	if err != nil {
		t.Fatal(err)
	}
	normal, _ := c.BotLevel(3)
	blitz, _ := c.TimeControl("blitz-3-2")
	sum := setupSummary(normal, blitz, colourWhite)
	if sum.Line != "Normal bot · 3+2 blitz · you play white" {
		t.Errorf("summary = %q", sum.Line)
	}
	if !strings.HasPrefix(sum.Detail, "About 9 minutes.") {
		t.Errorf("detail = %q, want about 9 minutes for 3+2", sum.Detail)
	}
	untimed, _ := c.TimeControl("untimed")
	u := setupSummary(normal, untimed, colourRandom)
	if u.Line != "Normal bot · untimed · you play a random side" || !strings.Contains(u.Detail, "No clock") {
		t.Errorf("untimed summary = %+v", u)
	}

	// 2 * (initial + 40 * increment), rounded up, then to the next five from 15.
	for _, tc := range []struct {
		id   string
		want int
	}{{"bullet-1-0", 2}, {"blitz-3-2", 9}, {"blitz-5-3", 14}, {"rapid-10-0", 20}, {"untimed", 0}} {
		got, _ := c.TimeControl(tc.id)
		if n := estimatedMinutes(got); n != tc.want {
			t.Errorf("%s: estimated %d minutes, want %d", tc.id, n, tc.want)
		}
	}
}

// TestSetupViewMatchesContent: the page offers exactly the configured levels
// and time controls, from loaded content rather than a copy, with the persona as
// each bot's name and the blurb from the data.
func TestSetupViewMatchesContent(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()
	v := h.game.setupView()
	if len(v.Opponents) != len(h.cont.BotLevels) || len(v.Times) != len(h.cont.TimeControls) || len(v.Colours) != 3 {
		t.Fatalf("setup offers %d/%d/%d choices", len(v.Opponents), len(v.Times), len(v.Colours))
	}
	for i, lv := range h.cont.BotLevels {
		o := v.Opponents[i]
		if o.Name != lv.Display() || o.Blurb != lv.Blurb || o.Level != lv.ID || o.Piece != personaPiece(lv.PersonaPiece()) {
			t.Errorf("rung %d = %+v, want the data's %+v", i, o, lv)
		}
		if o.Chosen != (lv.ID == h.game.setup.OpponentID) {
			t.Errorf("rung %d chosen = %v", i, o.Chosen)
		}
	}
	if v.Opponents[2].Name != "BISHOP" || v.Opponents[2].Piece != view.Bishop {
		t.Errorf("Normal is %q/%v, want the BISHOP", v.Opponents[2].Name, v.Opponents[2].Piece)
	}
	if v.Times[len(v.Times)-1].Value != "" || v.Times[len(v.Times)-1].Kind != "untimed" {
		t.Errorf("untimed chip = %+v", v.Times[len(v.Times)-1])
	}
}

// TestEveryBotLevelAndTimeControlIsReachable: walking the ladder with the arrow
// keys and choosing each rung reaches every configured level; the same for time
// controls — straight from loaded content.
func TestEveryBotLevelAndTimeControlIsReachable(t *testing.T) {
	h := newHarness(t)
	h.openSetupFromPlay()
	for range h.cont.BotLevels {
		h.key("up")
	}
	visited := map[int]bool{}
	for range h.cont.BotLevels {
		h.key("enter")
		visited[h.game.setup.OpponentID] = true
		h.key("down")
	}
	for _, lv := range h.cont.BotLevels {
		if !visited[lv.ID] {
			t.Errorf("level %d (%s) was never reached", lv.ID, lv.Name)
		}
	}

	h.key("tab")
	for range h.cont.TimeControls {
		h.key("left")
	}
	visitedTC := map[string]bool{}
	for range h.cont.TimeControls {
		h.key("enter")
		visitedTC[h.game.setup.TimeControlID] = true
		h.key("right")
	}
	for _, tc := range h.cont.TimeControls {
		if !visitedTC[tc.ID] {
			t.Errorf("time control %q was never reached", tc.ID)
		}
	}
}

// TestEmptyContentDisablesStartWithoutPanicking: no bots and no time controls is
// a disabled START and a Problem dialog, never a panic.
func TestEmptyContentDisablesStartWithoutPanicking(t *testing.T) {
	h := newHarness(t)
	h.game.deps.Content = &content.Content{}
	h.focusPlayBot()
	h.key("enter")

	v := h.game.setupView()
	if !v.Start.Disabled {
		t.Fatal("Start must be disabled with no configured bot levels or time controls")
	}
	if strings.TrimSpace(renderOf(h.game.View())) == "" {
		t.Fatal("setup rendered nothing with empty content")
	}

	h.game.setup.Focus = focus.State{Region: secStart, Item: startID}
	h.key("enter") // must not panic
	if h.game.setup.Starting {
		t.Error("Starting must not be set when content is empty")
	}
	if h.game.dialog.Kind != dialogProblem {
		t.Errorf("dialog = %v, want dialogProblem", h.game.dialog.Kind)
	}
}

// TestRepeatedStartActivationCreatesExactlyOneMatch: repeated Enter/click while
// Starting creates exactly one match and one bot driver.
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
