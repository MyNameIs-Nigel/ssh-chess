package tui

import (
	"context"
	"errors"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// resignedHarness plays a scripted game at a level and time control and resigns
// it, leaving the model on the result screen.
func resignedHarness(t *testing.T, level int, tc string) *harness {
	t.Helper()
	h := newHarness(t)
	h.startScriptedGameAt(level, tc)
	h.waitForTurn()
	h.game.submit(match.IntentResign{})
	h.awaitOver()
	if h.game.screen != scrResult {
		t.Fatalf("screen = %v, want scrResult", h.game.screen)
	}
	return h
}

// TestResultActionsAreBoxedWithFullMouseTargets: Rematch, New game and Back to
// Play are real full-card mouse targets, and focus begins on Rematch.
func TestResultActionsAreBoxedWithFullMouseTargets(t *testing.T) {
	h := resignedHarness(t, 1, "blitz-3-2")
	if h.game.result.Focus.Item != "result.rematch" {
		t.Fatalf("focus = %q, want result.rematch", h.game.result.Focus.Item)
	}

	v := h.game.resultView()
	ids := map[string]string{}
	for _, a := range v.Actions {
		ids[string(a.ID)] = a.Shortcut
	}
	for id, key := range map[string]string{"result.rematch": "r", "result.new": "n", "result.dashboard": "esc"} {
		if ids[id] != key {
			t.Errorf("action %q has key %q, want %q", id, ids[id], key)
		}
		if _, _, ok := h.findBox(id); !ok {
			t.Errorf("%s has no rendered hitbox", id)
		}
	}
	if _, ok := ids["result.archive"]; ok {
		t.Error("the locked Archive card is gone from the result")
	}

	h.click("result.dashboard")
	if h.game.screen != scrDashboard || h.game.dash.Tab != tabPlay {
		t.Fatalf("clicking Back to Play landed on %v/%v, want dashboard/Play", h.game.screen, h.game.dash.Tab)
	}
}

// TestResultIsTheGameThatWasPlayed: every word on the screen is read off the
// finished game and the match that was played.
func TestResultIsTheGameThatWasPlayed(t *testing.T) {
	h := newHarness(t)
	h.startBotGame(2, "blitz-3-2") // a real bot: its persona is on the screen
	h.game.submit(match.IntentResign{})
	h.awaitOver()
	v := h.game.resultView()
	if v.Headline != "RESIGNED" || v.Detail != "You resigned." {
		t.Errorf("headline/detail = %q / %q", v.Headline, v.Detail)
	}
	if v.Verdict != "You lose with white." {
		t.Errorf("verdict = %q: a game with no moves has no length", v.Verdict)
	}
	if v.Opponent != "Knight · level 2" || v.TimeControl != "3+2 blitz" {
		t.Errorf("opponent/time control = %q / %q", v.Opponent, v.TimeControl)
	}
	if v.Record.Losses != 1 || v.Board.Version == "" {
		t.Errorf("record %+v, board version %q", v.Record, v.Board.Version)
	}
	out := ansiText(h.game.View())
	for _, want := range []string{"You lose with white.", "Knight · level 2", "REMATCH", "NEW GAME", "BACK TO PLAY"} {
		if !strings.Contains(out, want) {
			t.Errorf("the result frame lacks %q\n%s", want, out)
		}
	}
}

// TestResultShortcutKeys: r, n and esc do what their cards say, from anywhere on
// the screen, and the arrows and enter do the same through focus.
func TestResultShortcutKeys(t *testing.T) {
	t.Run("esc is back to play", func(t *testing.T) {
		h := resignedHarness(t, 1, "blitz-3-2")
		h.game.result.Focus.Item = "result.new" // the shortcut ignores focus
		h.key("esc")
		if h.game.screen != scrDashboard || h.game.dash.Tab != tabPlay || h.game.dash.Focus.Item != "content.playbot" {
			t.Fatalf("esc landed on %v/%v focus %q", h.game.screen, h.game.dash.Tab, h.game.dash.Focus.Item)
		}
		if h.game.sub != nil || h.game.haveSnap {
			t.Error("the finished game is still attached after leaving it")
		}
	})
	t.Run("n is a new game on what was played", func(t *testing.T) {
		h := resignedHarness(t, 2, "rapid-10-0")
		h.game.setup.Colour = colourBlack
		h.key("n")
		if h.game.screen != scrSetup {
			t.Fatalf("n landed on %v, want setup", h.game.screen)
		}
		if h.game.setup.OpponentID != 2 || h.game.setup.TimeControlID != "rapid-10-0" {
			t.Errorf("setup holds opponent %d and clock %q, want what was just played", h.game.setup.OpponentID, h.game.setup.TimeControlID)
		}
		if h.game.setup.Colour != colourBlack {
			t.Error("a new game is not a rematch: the side setup held was changed")
		}
		h.key("esc")
		if h.game.screen != scrDashboard || h.game.dash.Focus.Item != "content.playbot" {
			t.Errorf("esc from setup landed on %v focus %q", h.game.screen, h.game.dash.Focus.Item)
		}
	})
	t.Run("r is a rematch", func(t *testing.T) {
		h := resignedHarness(t, 1, "blitz-3-2")
		h.game.result.Focus.Item = "result.dashboard"
		first := h.game.seat
		h.sendRun(keyMsg("r"))
		if h.game.sub == nil || h.game.screen != scrBoard || h.game.seat == first {
			t.Fatalf("r gave screen %v, seat %v (was %v), sub %v", h.game.screen, h.game.seat, first, h.game.sub)
		}
	})
	t.Run("arrows and enter walk the cards", func(t *testing.T) {
		h := resignedHarness(t, 1, "blitz-3-2")
		h.key("down")
		if h.game.result.Focus.Item != "result.new" {
			t.Fatalf("down focused %q", h.game.result.Focus.Item)
		}
		h.key("j")
		h.key("down") // clamps
		if h.game.result.Focus.Item != "result.dashboard" {
			t.Fatalf("focus = %q, want the last card", h.game.result.Focus.Item)
		}
		h.key("k")
		h.key("up")
		h.key("up")
		if h.game.result.Focus.Item != "result.rematch" {
			t.Fatalf("focus = %q, want the first card", h.game.result.Focus.Item)
		}
		h.key("down")
		h.key("enter")
		if h.game.screen != scrSetup {
			t.Fatalf("enter on NEW GAME landed on %v", h.game.screen)
		}
	})
	t.Run("? opens help over the result and q leaves", func(t *testing.T) {
		h := resignedHarness(t, 1, "blitz-3-2")
		h.key("?")
		if h.game.dialog.Kind != dialogGameplayHelp {
			t.Fatalf("? opened %v", h.game.dialog.Kind)
		}
		h.key("esc")
		if h.game.dialog.Kind != dialogNone || h.game.screen != scrResult {
			t.Fatalf("esc left dialog %v on screen %v", h.game.dialog.Kind, h.game.screen)
		}
		h.key("q")
		if !h.game.quitting {
			t.Error("q did not quit")
		}
	})
}

// TestRematchSwapsActualColoursAndKeepsChoices: the rematch reuses opponent
// level and time control, and swaps White/Black against the seat actually played
// — never another random roll, even when the original choice was RANDOM.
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

// TestRematchIsOneMatchHoweverManyTimesItIsAsked is the regression for a double
// press: r (or a double click on the card) before the first rematch has been
// created used to start a second match and leave the first one running with
// nobody at its board.
func TestRematchIsOneMatchHoweverManyTimesItIsAsked(t *testing.T) {
	h := resignedHarness(t, 1, "blitz-3-2")
	_, cmd := h.game.Update(keyMsg("r"))
	for _, k := range []string{"r", "enter", "n", "esc"} {
		if _, again := h.game.Update(keyMsg(k)); again != nil {
			t.Fatalf("%q while the rematch is being created started something else", k)
		}
	}
	if h.game.screen != scrResult {
		t.Fatalf("a key pressed while the rematch is being created left the result for %v", h.game.screen)
	}
	h.send(cmd())
	h.pump()

	live, err := h.store.InProgress(context.Background())
	if err != nil {
		t.Fatal(err)
	}
	if len(live) != 1 {
		t.Fatalf("%d matches are running after one rematch, want 1", len(live))
	}
	if h.game.screen != scrBoard || h.game.sub == nil {
		t.Errorf("after the rematch: screen %v, sub %v", h.game.screen, h.game.sub)
	}
}

// TestAFailedRematchKeepsTheResultOnScreen: the finished game is let go only once
// its replacement exists, so a rematch that cannot be created shows the problem
// over the result it came from and lets the player try again.
func TestAFailedRematchKeepsTheResultOnScreen(t *testing.T) {
	h := resignedHarness(t, 1, "blitz-3-2")
	h.game.Update(keyMsg("r"))
	h.send(matchStartedMsg{err: errors.New("could not start the game")})

	if h.game.screen != scrResult || !h.game.haveSnap || !h.game.snap.Over() {
		t.Fatalf("screen %v, snapshot kept %v: the result is gone", h.game.screen, h.game.haveSnap)
	}
	if h.game.dialog.Kind != dialogProblem {
		t.Errorf("dialog = %v, want the problem dialog", h.game.dialog.Kind)
	}
	if h.game.setup.Starting {
		t.Error("the model still thinks a rematch is starting")
	}
	out := ansiText(h.game.View())
	if !strings.Contains(out, "You resigned.") || !strings.Contains(out, "You lose with white.") {
		t.Errorf("the result behind the problem is empty:\n%s", out)
	}
	h.key("esc") // close the problem
	h.sendRun(keyMsg("r"))
	if h.game.screen != scrBoard {
		t.Errorf("the rematch could not be tried again: screen %v", h.game.screen)
	}
}

// ansiText is a frame with its escape sequences removed.
func ansiText(v tea.View) string { return ansi.Strip(renderOf(v)) }

// botSide is the plate of the side the player is not on.
func botSide(v view.ResultView, seat match.Seat) view.PlayerCard {
	if seat == match.SeatWhite {
		return v.Board.Black
	}
	return v.Board.White
}

// TestResultBandPlateAndFactsNameTheSameOpponent: the band ("vs BISHOP"), the
// opponent's plate and the Opponent fact are built from the one match, whichever
// side the player had, including after a rematch swaps it.
func TestResultBandPlateAndFactsNameTheSameOpponent(t *testing.T) {
	h := newHarness(t)
	h.startBotGame(3, "blitz-3-2")
	for game := 0; game < 2; game++ {
		h.game.submit(match.IntentResign{})
		h.awaitOver()
		v := h.game.resultView()
		bot := botSide(v, h.game.seat)
		if bot.Handle != "BISHOP" || bot.Role != "bot · level 3 · normal" {
			t.Fatalf("game %d: the bot's plate is %q / %q", game, bot.Handle, bot.Role)
		}
		if v.Opponent != "Bishop · level 3" {
			t.Fatalf("game %d: the Opponent fact is %q", game, v.Opponent)
		}
		frame := view.PaintResult(v, h.game.appearance, 120, 40)
		if text := ansi.Strip(frame.String()); !strings.Contains(text, "vs BISHOP") || !strings.Contains(text, "Bishop · level 3") {
			t.Fatalf("game %d: the band and the facts disagree:\n%s", game, text)
		}
		if game == 0 {
			h.sendRun(keyMsg("r")) // the rematch swaps the colours
			h.pump()
		}
	}
}
