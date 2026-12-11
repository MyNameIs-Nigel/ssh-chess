package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// TestDirectEntryLandsOnPlay: the live PRESS ANY KEY title gate is gone —
// docs/redesign/04's first acceptance criterion is that the very first
// frame is Play, with no keypress required to reach it.
func TestDirectEntryLandsOnPlay(t *testing.T) {
	h := newHarness(t)
	if h.game.screen != scrDashboard {
		t.Fatalf("screen = %v, want the dashboard", h.game.screen)
	}
	if h.game.dash.Tab != tabPlay {
		t.Fatalf("tab = %v, want Play", h.game.dash.Tab)
	}
	if h.game.dash.Focus.Item != "content.playbot" {
		t.Errorf("initial focus = %q, want content.playbot (no resumable match)", h.game.dash.Focus.Item)
	}
}

// TestTheReArm is the one that matters.
//
// A scripted opponent makes ten consecutive moves and the model must reflect
// all ten. Without the `return g, g.waitEvent()` in Update's matchEventMsg
// case this passes at one move and fails at two: the first event arrives, and
// then nothing ever reads the channel again. Do not "simplify" that line away.
func TestTheReArm(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")
	sub := h.game.sub

	line := []string{"e2e4", "e7e5", "g1f3", "b8c6", "f1c4", "g8f6", "e1g1", "f8e7", "d2d3", "e8g8"}
	for i, uci := range line {
		// No waiting: both sides are played by this test, and what is under
		// examination is whether the model *noticed* each move.
		if h.game.snap.Ply() != i {
			t.Fatalf("before ply %d the model shows %d moves — it stopped reading after %d",
				i+1, h.game.snap.Ply(), h.game.snap.Ply())
		}
		if h.game.snap.ToMove == h.game.seat.Color() {
			h.playUCI(uci)
		} else {
			// The opponent's move, submitted through its own seat.
			h.opponentPlays(uci)
		}
		h.awaitPly(i + 1)
	}

	if got := h.game.snap.Ply(); got != len(line) {
		t.Errorf("the model shows %d moves after %d were played; the read did not re-arm",
			got, len(line))
	}
	if h.game.sub != sub {
		t.Error("the subscriber changed under the test")
	}
}

// TestUpdateReArmsAfterEveryEvent is the rule stated directly, in case the
// end-to-end test above is ever weakened: handling a match event must always
// hand back a command to read the next one.
func TestUpdateReArmsAfterEveryEvent(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")

	snap := h.snapshotOf()
	for _, ev := range []match.Event{
		match.EventSync{Snap: snap},
		match.EventMove{Snap: snap, SAN: "e4"},
		match.EventClock{WhiteMs: 1000, BlackMs: 1000},
		match.EventPresence{Seat: match.SeatBlack, Connected: false},
		match.EventOffer{Kind: match.OfferDraw, From: match.SeatBlack, Active: true},
	} {
		_, cmd := h.game.Update(matchEventMsg{sub: h.game.sub, ev: ev})
		if cmd == nil {
			t.Fatalf("handling %T returned no command; the read did not re-arm", ev)
		}
	}
	// A closed match is the one case that must *not* re-arm: there is nothing
	// left to read.
	if _, cmd := h.game.Update(matchClosedMsg{sub: h.game.sub}); cmd != nil {
		t.Error("a closed match must not re-arm the read")
	}
}

// opponentPlays submits a move from the seat the model does not hold.
func (h *harness) opponentPlays(uci string) {
	h.t.Helper()
	if h.oppSub == nil {
		h.t.Fatal("this test needs startScriptedGame, which keeps the opponent's seat")
	}
	snap, err := h.oppSub.Snapshot()
	if err != nil {
		h.t.Fatalf("opponent snapshot: %v", err)
	}
	mv, err := sim.ParseUCI(snap.Position, uci)
	if err != nil {
		h.t.Fatalf("%s is not legal: %v", uci, err)
	}
	if err := h.oppSub.Submit(match.IntentMove{Move: mv}); err != nil {
		h.t.Fatalf("opponent submit %s: %v", uci, err)
	}
}

// TestEventSyncReplacesRatherThanMerges: a sync frame is the actor saying
// "throw away what you had". A model that merges it keeps whatever was wrong.
func TestEventSyncReplacesRatherThanMerges(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")

	h.waitForTurn()
	h.playUCI("e2e4")
	h.pumpFor(300 * time.Millisecond)
	if h.game.snap.Ply() != 1 {
		t.Fatalf("ply = %d, want 1", h.game.snap.Ply())
	}

	// A sync carrying a completely different position, as a resynchronised
	// subscriber would receive.
	other, err := sim.Replay(sim.StartPosition(), "d2d4 d7d5 c2c4", sim.TimeControl{ID: "untimed", Untimed: true})
	if err != nil {
		t.Fatal(err)
	}
	injected := match.Snapshot{
		ID:       h.game.matchID,
		Position: other.Position,
		Moves:    other.Moves,
		SAN:      sim.SANList(other),
		Clock:    other.Clock,
		ToMove:   other.Position.ToMove,
		AsOfMs:   h.clock.ms,
	}
	h.send(matchEventMsg{sub: h.game.sub, ev: match.EventSync{Snap: injected}})

	if got := sim.FEN(h.game.snap.Position); got != sim.FEN(other.Position) {
		t.Errorf("position\n got %s\nwant the synced %s", got, sim.FEN(other.Position))
	}
	if h.game.snap.Ply() != 3 {
		t.Errorf("ply = %d, want the synced 3 — the frame was merged, not taken", h.game.snap.Ply())
	}
	if len(h.game.snap.SAN) != 3 || h.game.snap.SAN[0] != "d4" {
		t.Errorf("SAN = %v, want the synced list", h.game.snap.SAN)
	}
}

// TestAWholeGameWithTheTickSuppressed: deleting the tick must change nothing
// except that the clock digits stop animating. This plays a full game and
// never sends a single tickMsg.
func TestAWholeGameWithTheTickSuppressed(t *testing.T) {
	h := newHarness(t)
	h.startBotGame(2, "untimed")

	for ply := 0; ply < 300 && !h.game.snap.Over(); ply++ {
		h.waitForTurn()
		if h.game.snap.Over() {
			break
		}
		moves := sim.LegalMoves(h.game.snap.Position)
		if len(moves) == 0 {
			// Mate or stalemate. waitForTurn returned on the move that caused
			// it, which is not the same frame as the actor's verdict — so wait
			// for the verdict rather than declaring the game unfinished.
			h.awaitOver()
			break
		}
		// awaitPly, not pumpFor: the player's own move has to be acknowledged
		// before the next iteration is allowed to believe the snapshot.
		before := h.game.snap.Ply()
		h.playUCI(sim.UCI(moves[0]))
		h.awaitPly(before + 1)
	}

	if !h.game.snap.Over() {
		t.Fatalf("no result after %d plies with no ticks at all", h.game.snap.Ply())
	}
	if h.game.screen != scrResult {
		t.Errorf("screen = %v, want the result screen", h.game.screen)
	}
	t.Logf("finished %s by %s in %d plies, tick never sent",
		h.game.snap.Result, h.game.snap.Termination, h.game.snap.Ply())
}

func TestTickIntervalTightensWhenAClockIsLow(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")

	if got := h.game.tickInterval(); got != time.Second {
		t.Errorf("tick = %v at the start of a 3+2 game, want 1s", got)
	}
	h.game.snap.WhiteMs = 59_000
	if got := h.game.tickInterval(); got != 100*time.Millisecond {
		t.Errorf("tick = %v under a minute, want 100ms", got)
	}
	h.game.snap.WhiteMs = 120_000
	if got := h.game.tickInterval(); got != time.Second {
		t.Errorf("tick = %v back over a minute, want 1s", got)
	}
	// An untimed game never tightens: there is no clock to run out.
	h.game.snap.Clock.Untimed = true
	h.game.snap.WhiteMs = 0
	if got := h.game.tickInterval(); got != time.Second {
		t.Errorf("tick = %v in an untimed game, want 1s", got)
	}
}

// TestTheTickMutatesNothing is the other half of the rule: the heartbeat
// schedules itself and does nothing else.
func TestTheTickMutatesNothing(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	before := h.game.snap
	beforeScreen, beforeInput := h.game.screen, h.game.input
	for i := 0; i < 10; i++ {
		h.clock.advance(time.Second)
		h.send(tickMsg(h.clock.now()))
	}
	if h.game.snap.Ply() != before.Ply() || h.game.snap.Position != before.Position {
		t.Error("the tick changed the position")
	}
	if h.game.snap.Clock != before.Clock || h.game.snap.WhiteMs != before.WhiteMs {
		t.Error("the tick changed the clock state")
	}
	if h.game.snap.Over() {
		t.Error("the tick decided the game was over")
	}
	if h.game.screen != beforeScreen || h.game.input != beforeInput {
		t.Error("the tick changed the screen or the input state")
	}

	// What it *does* change is the rendered digits, because ten seconds have
	// passed and White is on the move.
	got := clockFor(h.game.snap, sim.White, h.clock.ms)
	want := before.WhiteMs - (h.clock.ms - before.AsOfMs)
	if got != want {
		t.Errorf("displayed clock = %d, want %d — the digits must run", got, want)
	}
	if got >= before.WhiteMs {
		t.Errorf("displayed clock = %d, no lower than the %d it started at", got, before.WhiteMs)
	}
}

// TestEscapeFromALiveBoardKeepsTheMatchRunning.
func TestEscapeFromALiveBoardKeepsTheMatchRunning(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.key("esc")
	if h.game.screen != scrDashboard {
		t.Fatalf("screen = %v, want the dashboard", h.game.screen)
	}
	if h.game.dash.Tab != tabPlay {
		t.Fatalf("tab = %v, want Play", h.game.dash.Tab)
	}
	if h.game.sub == nil {
		t.Fatal("leaving the board must not detach from the match")
	}
	card := h.game.resumeCardNow()
	if card == nil {
		t.Fatal("the lobby must show a resume card")
	}
	if card.Move != h.game.snap.Position.FullMove {
		t.Errorf("resume card move = %d, want %d", card.Move, h.game.snap.Position.FullMove)
	}
	if card.TimeControl == "" {
		t.Error("the resume card has no time control")
	}
	if !card.YourMove {
		t.Error("the card must say it is your move, because it is")
	}

	// Walking away does not pause the clock. It is the player's own move, so
	// their own time is what is draining — and because the card is derived on
	// every render rather than cached, the digits keep moving with no event to
	// prompt them.
	h.clock.ms = h.game.snap.AsOfMs // read the card from the frame's own instant
	before := h.game.resumeCardNow().ClockMs
	h.clock.advance(10 * time.Second)
	if got := h.game.resumeCardNow().ClockMs; got != before-10_000 {
		t.Errorf("resume clock = %d, want %d — an abandoned board does not pause the clock",
			got, before-10_000)
	}

	// And Resume is the focused control.
	if h.game.dash.Focus.Item != "content.resume" {
		t.Fatalf("focus = %q, want content.resume", h.game.dash.Focus.Item)
	}
	if !h.game.resumeAvailable() {
		t.Fatal("resumeAvailable() must be true with the match still attached")
	}
	h.key("enter")
	if h.game.screen != scrBoard {
		t.Errorf("RESUME did not go back to the board, got %v", h.game.screen)
	}
}

// TestMultiplayerIsVisibleAndLocked: Multiplayer remains focusable and
// explains itself on activation rather than silently ignoring Enter.
func TestMultiplayerIsVisibleAndLocked(t *testing.T) {
	h := newHarness(t)
	v := h.game.playView()
	if !v.Multi.Locked {
		t.Fatalf("Multi = %+v, want it locked (the page draws its IN BETA badge)", v.Multi)
	}

	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.multiplayer"}
	h.key("enter")
	if h.game.dialog.Kind != dialogLocked {
		t.Fatalf("dialog = %v, want dialogLocked — a control that ignores you reads as a bug", h.game.dialog.Kind)
	}
	h.key("z")
	if h.game.dialog.Kind != dialogNone {
		t.Error("the locked dialog must dismiss on any key")
	}
	if h.game.screen != scrDashboard || h.game.dash.Tab != tabPlay {
		t.Errorf("screen/tab = %v/%v, want to still be on Play", h.game.screen, h.game.dash.Tab)
	}
}

// TestGamesArchiveAndWatchExplainThemselves covers the Games page's honest
// states: Archive is an unlocked placeholder, Watch is locked, and both
// explain on activation rather than doing nothing.
func TestGamesArchiveAndWatchExplainThemselves(t *testing.T) {
	h := newHarness(t)
	_ = h.game.gotoTab(tabGames)

	v := h.game.gamesView()
	if v.Archive.Locked {
		t.Error("Archive must not be marked Locked — it is an honest placeholder, not a gate")
	}
	if !v.Watch.Locked || v.Watch.Description == "" {
		t.Fatalf("Watch = %+v, want it locked and described", v.Watch)
	}

	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.archive"}
	h.key("enter")
	if h.game.dialog.Kind != dialogInfo || h.game.dialog.Badge != "" {
		t.Fatalf("dialog = %v badge %q, want the archive's plain explanation, not a lock", h.game.dialog.Kind, h.game.dialog.Badge)
	}
	h.key("z")

	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.watch"}
	h.key("enter")
	if h.game.dialog.Kind != dialogLocked || h.game.dialog.Badge != "IN BETA" {
		t.Fatalf("dialog = %v badge %q, want dialogLocked with IN BETA (watch)", h.game.dialog.Kind, h.game.dialog.Badge)
	}
}

func TestResignRequiresConfirmation(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.key("r")
	if h.game.dialog.Kind != dialogResign {
		t.Fatalf("dialog = %v, want the resign confirmation", h.game.dialog.Kind)
	}
	if h.game.dialog.Focus.Item != "dialog.cancel" {
		t.Errorf("resign dialog focus = %q, want dialog.cancel focused by default", h.game.dialog.Focus.Item)
	}
	h.key("n")
	h.pumpFor(100 * time.Millisecond)
	if h.game.snap.Over() {
		t.Fatal("declining the confirmation resigned the game anyway")
	}
	if h.game.dialog.Kind != dialogNone {
		t.Errorf("dialog = %v, want closed after Cancel", h.game.dialog.Kind)
	}

	h.key("r")
	h.key("y")
	h.awaitOver()
	if !h.game.snap.Over() {
		t.Fatal("confirming did not resign")
	}
	if h.game.snap.Termination != sim.Resignation {
		t.Errorf("termination = %v, want resignation", h.game.snap.Termination)
	}
	if h.game.screen != scrResult {
		t.Errorf("screen = %v, want the result screen", h.game.screen)
	}
}

// TestResignEscapeNeverConfirms: Escape chooses the safe/cancel action,
// never the destructive one.
func TestResignEscapeNeverConfirms(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.key("r")
	h.key("esc")
	h.pumpFor(100 * time.Millisecond)
	if h.game.snap.Over() {
		t.Fatal("Escape on the resign confirmation resigned the game")
	}
	if h.game.dialog.Kind != dialogNone {
		t.Errorf("dialog = %v, want closed after Escape", h.game.dialog.Kind)
	}
}

// TestDrawOfferIsAnInlineStripNotAModal: redesign/05 replaces the old modal
// draw-response overlay with an inline warning/action strip — the offer
// does not steal board focus (no dialog opens), and y/n on the board answer
// it directly.
func TestDrawOfferIsAnInlineStripNotAModal(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	// The opponent offers, via a synthetic match event exactly as
	// docs/redesign/05's "Implement and test the view/input seam with a
	// synthetic event" calls for.
	h.opponentOffersDraw()
	h.awaitOffer(true)

	if h.game.dialog.Kind != dialogNone {
		t.Fatalf("dialog = %v, want none — a draw offer must not be modal", h.game.dialog.Kind)
	}
	if h.game.input.Mode != input.ModeCursor {
		t.Fatalf("input mode = %v, want unchanged cursor mode — board focus stays on the square state", h.game.input.Mode)
	}
	bv := h.game.boardView()
	if bv.Status != "DRAW OFFERED" || bv.StatusTone != view.ToneWarn {
		t.Fatalf("status = %q tone %v, want a warning chip saying DRAW OFFERED", bv.Status, bv.StatusTone)
	}
	if !strings.Contains(bv.Detail, "y accepts") || !strings.Contains(bv.Detail, "n declines") {
		t.Fatalf("detail = %q, want the answer keys spelled out", bv.Detail)
	}
	if keys := hintKeys(bv.Hints); !strings.HasPrefix(keys, "y n ") {
		t.Fatalf("hints = %q, want y and n first while an offer is on the table", keys)
	}

	// Declining takes it down and does not draw the game.
	h.key("n")
	h.pumpFor(300 * time.Millisecond)
	if h.game.snap.Offer != nil {
		t.Errorf("offer = %+v, want cleared after declining", h.game.snap.Offer)
	}
	if h.game.snap.Over() {
		t.Error("declining a draw ended the game")
	}
}

// TestADrawOfferIsClearedByTheNextMove: an offer is about the position it was
// made in, and a move makes that position history — the implicit-decline
// rule holds even though the offer was never a modal to begin with.
//
// A fresh harness rather than a second offer in the one above, because the
// actor rate-limits a player to one offer per ten plies — which is itself
// worth knowing about, and is why this is two tests.
func TestADrawOfferIsClearedByTheNextMove(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.opponentOffersDraw()
	h.awaitOffer(true)

	// The player ignores it and moves instead.
	before := h.game.snap.Ply()
	h.playUCI("e2e4")
	h.awaitPly(before + 1)

	if h.game.snap.Offer != nil {
		t.Errorf("the offer survived a move: %+v", h.game.snap.Offer)
	}
	if h.game.snap.Over() {
		t.Error("the game ended in a draw somehow")
	}
	// And it cannot be taken after the fact.
	h.send(keyMsg("y"))
	h.pumpFor(200 * time.Millisecond)
	if h.game.snap.Over() {
		t.Error("a stale draw offer was accepted after the position moved")
	}
}

func (h *harness) opponentOffersDraw() {
	h.t.Helper()
	if h.oppSub == nil {
		h.t.Fatal("this test needs startScriptedGame, which keeps the opponent's seat")
	}
	if err := h.oppSub.Submit(match.IntentOfferDraw{}); err != nil {
		h.t.Fatalf("opponent offer: %v", err)
	}
}

// TestIdleKicksOnMenusButNotInAGame.
func TestIdleKicksOnMenusButNotInAGame(t *testing.T) {
	h := newHarness(t)

	if h.game.idleExpired() {
		t.Fatal("a player who just connected is not idle")
	}
	h.clock.advance(31 * time.Minute)
	if !h.game.idleExpired() {
		t.Error("an idle player on the dashboard must be kicked")
	}

	// In a live game they are not: their clock is the pressure, and a second
	// one would only take games away from people who are thinking.
	h.startScriptedGame("rapid-10-0")
	h.clock.advance(31 * time.Minute)
	if h.game.idleExpired() {
		t.Error("a player in a live match must not be idle-kicked")
	}

	// Nor are they merely because they stepped back to the dashboard: the
	// exemption follows the attached match, not the board screen
	// (docs/redesign/04, "Back and idle behavior").
	h.key("esc")
	if h.game.screen != scrDashboard {
		t.Fatalf("screen = %v, want the dashboard", h.game.screen)
	}
	h.clock.advance(31 * time.Minute)
	if h.game.idleExpired() {
		t.Error("a player viewing Resume on the dashboard must not be idle-kicked")
	}
	h.key("enter") // back to the board, RESUME is focused

	// Once the game is over the ordinary rule applies again.
	h.key("r")
	h.key("y")
	h.awaitOver()
	h.clock.advance(31 * time.Minute)
	if !h.game.idleExpired() {
		t.Error("after the game ends, an idle player is idle again")
	}
}

// TestTheModelNeverAppliesAMoveItself: the board only ever changes because the
// actor said so.
func TestTheModelNeverAppliesAMoveItself(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")
	h.waitForTurn()

	before := h.game.snap.Position
	h.playUCI("e2e4")
	// The move was submitted, but no event has been delivered yet, so the
	// model must still be showing the old position.
	if h.game.snap.Position != before {
		t.Error("the model applied the move to its own board before the actor answered")
	}
	h.awaitPly(1)
	if h.game.snap.Position == before {
		t.Error("the model never took the actor's answer")
	}
}

func TestRejectedMoveIsReportedNotApplied(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("untimed")
	h.waitForTurn()

	before := h.game.snap.Position
	// e2e5 parses as coordinates and is not legal.
	h.key("/")
	for _, r := range "e2e5" {
		h.key(string(r))
	}
	h.key("enter")

	if h.game.snap.Position != before {
		t.Error("an illegal move changed the board")
	}
	if h.game.input.Err == "" {
		t.Error("an illegal move must say something")
	}
}

// TestCtrlCQuitsImmediately: ctrl+c remains an immediate transport-level
// escape, unlike dashboard `q` below.
func TestCtrlCQuitsImmediately(t *testing.T) {
	h := newHarness(t)
	_, cmd := h.game.Update(keyMsgFor("ctrl+c"))
	if cmd == nil {
		t.Error("ctrl+c produced no command; expected a quit")
	}
	if !h.game.quitting {
		t.Error("ctrl+c did not set quitting")
	}
}

// TestDashboardQRoutesThroughDisconnectConfirm: docs/redesign/04 — dashboard
// `q` must not quit invisibly out from under a running Resume clock, so it
// opens the same confirmation Help's Disconnect control does, and only
// confirming actually quits.
func TestDashboardQRoutesThroughDisconnectConfirm(t *testing.T) {
	h := newHarness(t)
	h.key("q")
	if h.game.dialog.Kind != dialogDisconnect {
		t.Fatalf("dialog = %v, want dialogDisconnect", h.game.dialog.Kind)
	}
	if h.game.dialog.Focus.Item != "dialog.cancel" {
		t.Errorf("disconnect dialog focus = %q, want dialog.cancel focused by default", h.game.dialog.Focus.Item)
	}
	if h.game.quitting {
		t.Fatal("q must not quit before confirmation")
	}
	h.key("n")
	if h.game.dialog.Kind != dialogNone || h.game.quitting {
		t.Fatal("declining the confirmation must not quit")
	}

	h.key("q")
	h.key("y")
	if !h.game.quitting {
		t.Error("confirming disconnect did not set quitting")
	}
}

// TestHelpDisconnectRoutesThroughTheSameConfirmation: Help's boxed
// Disconnect control and dashboard `q` are the same confirmation, not two.
func TestHelpDisconnectRoutesThroughTheSameConfirmation(t *testing.T) {
	h := newHarness(t)
	h.game.dash.Tab = tabHelp
	h.game.dash.Focus = focus.State{Region: focus.RegionFooter, Item: "footer.disconnect"}
	h.key("enter")
	if h.game.dialog.Kind != dialogDisconnect {
		t.Fatalf("dialog = %v, want dialogDisconnect", h.game.dialog.Kind)
	}
}

func keyMsgFor(k string) tea.KeyPressMsg {
	if k == "ctrl+c" {
		return tea.KeyPressMsg{Code: 'c', Mod: tea.ModCtrl}
	}
	return keyMsg(k)
}

func TestViewRendersEveryScreenWithoutPanicking(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")

	for _, s := range []screen{scrDashboard, scrSetup, scrBoard, scrResult} {
		h.game.screen = s
		if s == scrDashboard {
			for _, tb := range tabOrder {
				h.game.dash.Tab = tb
				if strings.TrimSpace(renderOf(h.game.View())) == "" {
					t.Errorf("dashboard tab %v rendered nothing", tb)
				}
			}
			continue
		}
		if strings.TrimSpace(renderOf(h.game.View())) == "" {
			t.Errorf("screen %v rendered nothing", s)
		}
	}
	for _, k := range []dialogKind{
		dialogGameplayHelp, dialogResign, dialogPromotion, dialogLocked, dialogProblem, dialogDisconnect,
	} {
		h.game.screen = scrBoard
		h.game.openDialog(k, "TITLE", "body copy", focus.State{})
		h.game.errText = "something went wrong"
		if strings.TrimSpace(renderOf(h.game.View())) == "" {
			t.Errorf("dialog %v rendered nothing", k)
		}
	}
}

// renderOf pulls the printable frame out of a tea.View.
func renderOf(v tea.View) string { return v.Content }

// ---- appearance ---------------------------------------------------------

func (h *harness) openProfile() {
	h.t.Helper()
	h.game.screen = scrDashboard
	h.key("3")
	if h.game.dash.Tab != tabProfile {
		h.t.Fatalf("key 3 left the tab on %v", h.game.dash.Tab)
	}
}

// choose clicks a Profile choice and runs the save it starts.
func (h *harness) choose(id string) {
	h.t.Helper()
	x, y, ok := h.findBox(id)
	if !ok {
		h.t.Fatalf("no rendered hitbox for %q", id)
	}
	h.sendRun(tea.MouseClickMsg{X: x, Y: y, Button: tea.MouseLeft})
}

// TestChoosingABoardTakesEffectOnTheSameFrameEverywhere. The model holds one
// appearance and hands it to every renderer, so a choice has to be visible on
// the very next frame of any screen — not on the next connection. The frame
// carries the colours of the board that was chosen, on the Profile page itself
// and on a live board.
func TestChoosingABoardTakesEffectOnTheSameFrameEverywhere(t *testing.T) {
	h := newHarness(t)
	h.openProfile()
	// The Profile page previews every palette, so the page always has some of
	// each; what a choice changes is the preview of the pieces, which are drawn on
	// the board the player has. The Pieces cards are the rows below the BOARD cards.
	const tournamentLight, walnutLight = "48;2;150;178;120", "48;2;201;167;116"
	count := func() (tournament, walnut int) {
		out := renderOf(h.game.View())
		return strings.Count(out, tournamentLight), strings.Count(out, walnutLight)
	}
	t0, w0 := count()

	h.send(keyMsg("enter")) // on the chosen board, Walnut: nothing changes
	if h.game.appearance.Board.Name != "walnut" {
		t.Fatalf("enter on the chosen board changed it to %q", h.game.appearance.Board.Name)
	}

	h.key("right")
	if h.game.appearance.Board.Name != "walnut" {
		t.Fatal("moving focus chose a board: focus is not choice")
	}
	if t1, w1 := count(); t1 != t0 || w1 != w0 {
		t.Error("moving focus changed the frame's colours")
	}
	h.key("enter")
	if h.game.appearance.Board.Name != "tournament" {
		t.Fatalf("board = %q after enter on Tournament", h.game.appearance.Board.Name)
	}
	if t2, w2 := count(); t2 <= t0 || w2 >= w0 {
		t.Errorf("the very next frame did not move to the Tournament colours: tournament %d -> %d, walnut %d -> %d", t0, t2, w0, w2)
	}

	// A live board draws in it too.
	h.key("1")
	h.focusPlayBot()
	h.startScriptedGame("blitz-3-2")
	if h.game.appearance.Board.Name != "tournament" {
		t.Errorf("starting a match reset the board to %q", h.game.appearance.Board.Name)
	}
	if !strings.Contains(renderOf(h.game.View()), tournamentLight) {
		t.Error("the live board is not drawn on the chosen palette")
	}
	if strings.Contains(renderOf(h.game.View()), walnutLight) {
		t.Error("the live board still shows Walnut")
	}
}

// TestPlainAppliesToEveryScreenAtOnce: turning plain mode on strips the colour
// and the Unicode from the band, every tab and a live board on the same frame,
// and turning it off gives back what was chosen.
func TestPlainAppliesToEveryScreenAtOnce(t *testing.T) {
	h := newHarness(t)
	h.openProfile()
	h.choose("profile.board.slate")
	h.choose("profile.pieces.letters")

	h.choose("profile.plain")
	if !h.game.appearance.Plain() {
		t.Fatal("clicking the Plain switch did not turn plain mode on")
	}
	plain := func(what string) {
		t.Helper()
		out := renderOf(h.game.View())
		if strings.Contains(out, "38;2;") || strings.Contains(out, "48;2;") || strings.Contains(out, "38;5;") || strings.Contains(out, "48;5;") {
			t.Errorf("%s: plain mode drew a colour", what)
		}
		for i, r := range out {
			if r > 127 {
				t.Errorf("%s: byte %d is %q, not ASCII", what, i, r)
				break
			}
		}
	}
	for _, tb := range tabOrder {
		h.game.dash.Tab = tb
		plain("tab " + tb.label())
	}
	h.game.dash.Tab = tabProfile
	h.key("1")
	h.focusPlayBot()
	h.startScriptedGame("blitz-3-2")
	plain("the live board")

	h.game.screen = scrDashboard
	h.key("3")
	h.choose("profile.plain")
	if h.game.appearance.Plain() || h.game.appearance.Board.Name != "slate" || h.game.appearance.Pieces != theme.PieceLetters {
		t.Errorf("plain off gave back %s/%s plain=%v, want slate/letters", h.game.appearance.Board.Name, h.game.appearance.Pieces, h.game.appearance.Plain())
	}
}

// TestEveryChoiceAppliesAndPersists is the persistence round trip for each
// control on the page, from a click at its real rendered coordinate to the row in
// the database: the in-session change is worthless if the next connection
// forgets it.
func TestEveryChoiceAppliesAndPersists(t *testing.T) {
	for _, tc := range []struct {
		id    string
		check func(t *testing.T, a theme.Appearance, p store.AppearancePreference)
	}{
		{"profile.board.tournament", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if a.Board.Name != "tournament" || p.Board != "tournament" {
				t.Errorf("board = %q stored %q", a.Board.Name, p.Board)
			}
		}},
		{"profile.board.slate", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if a.Board.Name != "slate" || p.Board != "slate" {
				t.Errorf("board = %q stored %q", a.Board.Name, p.Board)
			}
		}},
		{"profile.pieces.figurine", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if a.Pieces != theme.PieceFigurine || p.Pieces != "figurine" {
				t.Errorf("pieces = %v stored %q", a.Pieces, p.Pieces)
			}
		}},
		{"profile.pieces.letters", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if a.Pieces != theme.PieceLetters || p.Pieces != "letters" {
				t.Errorf("pieces = %v stored %q", a.Pieces, p.Pieces)
			}
		}},
		{"profile.labels", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if a.Labels || p.Labels != store.FlagOff {
				t.Errorf("labels = %v stored %d, want off (they start on)", a.Labels, p.Labels)
			}
		}},
		{"profile.plain", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if !a.Plain() || p.Plain != store.FlagOn {
				t.Errorf("plain = %v stored %d, want on", a.Plain(), p.Plain)
			}
		}},
		{"profile.size.compact", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if a.Size != theme.SizeCompact || p.Size != "compact" {
				t.Errorf("size = %v stored %q", a.Size, p.Size)
			}
		}},
		{"profile.size.large", func(t *testing.T, a theme.Appearance, p store.AppearancePreference) {
			if a.Size != theme.SizeLarge || p.Size != "large" {
				t.Errorf("size = %v stored %q", a.Size, p.Size)
			}
		}},
	} {
		t.Run(tc.id, func(t *testing.T) {
			h := newHarness(t)
			h.openProfile()
			h.choose(tc.id)

			stored, err := h.store.Appearance(h.t.Context(), testFP)
			if err != nil {
				t.Fatalf("read the stored appearance: %v", err)
			}
			tc.check(t, h.game.appearance, stored)
			if h.game.dash.Focus.Item != focus.ID(tc.id) {
				t.Errorf("focus = %q after choosing, want it on the choice %q", h.game.dash.Focus.Item, tc.id)
			}
		})
	}
}

// TestChoicesAreIndependent: choosing in one group must not silently rewrite
// another, in memory or in the stored preference.
func TestChoicesAreIndependent(t *testing.T) {
	h := newHarness(t)
	h.openProfile()
	before := h.game.appearance

	h.choose("profile.pieces.letters")
	after := h.game.appearance
	if after.Board != before.Board || after.Size != before.Size || after.Labels != before.Labels || after.Plain() != before.Plain() {
		t.Errorf("choosing pieces changed something else: %+v -> %+v", before, after)
	}
	stored, _ := h.store.Appearance(h.t.Context(), testFP)
	if stored.Board != "" || stored.Size != "" || stored.Labels != store.FlagUnset || stored.Plain != store.FlagUnset {
		t.Errorf("choosing pieces wrote other fields: %+v; what was never chosen stays unset so the configured default still applies", stored)
	}
}

// TestChoosingWithoutAStoreStillWorks — the write is fire-and-forget on purpose.
// A store that is down costs the player persistence, not the ability to change
// how the game looks.
func TestChoosingWithoutAStoreStillWorks(t *testing.T) {
	h := newHarness(t)
	h.game.deps.Store = nil
	h.openProfile()
	h.choose("profile.board.slate")
	if h.game.appearance.Board.Name != "slate" {
		t.Errorf("the board did not change with no store attached (still %q)", h.game.appearance.Board.Name)
	}
}

// TestRapidChoosingCoalescesAndPersistsTheLatestValue: rapidly choosing 20
// values produces serialized writes (never two concurrent) and leaves the final
// value in the database after reconnect.
//
// It drives the coalescing algorithm deterministically rather than racing a real
// goroutine against the clock: the first change's save command is held (not run)
// while 19 more changes land on top of it — none of those may start a second
// command — and only then is the held command run and its completion fed back,
// which per the algorithm must start exactly one more save carrying the final
// value.
func TestRapidChoosingCoalescesAndPersistsTheLatestValue(t *testing.T) {
	h := newHarness(t)
	h.openProfile()

	cycle := []string{"tournament", "slate", "walnut"}
	choose := func(i int) tea.Cmd {
		_, cmd := h.game.activate(boardFocusID(cycle[i%len(cycle)]))
		return cmd
	}
	firstCmd := choose(0)
	if firstCmd == nil {
		t.Fatal("the first change did not start a save")
	}
	if !h.game.saveInFlight {
		t.Fatal("saveInFlight must be true once a save has started")
	}
	for i := 1; i < 20; i++ {
		if cmd := choose(i); cmd != nil {
			t.Fatalf("change %d started a second concurrent save", i+1)
		}
	}
	final := h.game.appearance.Board.Name
	if final != cycle[19%len(cycle)] {
		t.Fatalf("setup: the 20th choice left %q", final)
	}

	saved, ok := firstCmd().(appearanceSavedMsg)
	if !ok {
		t.Fatal("the save command did not return appearanceSavedMsg")
	}
	_, secondCmd := h.game.Update(saved)
	if secondCmd == nil {
		t.Fatal("completion did not start the follow-up save for the latest value")
	}
	saved2, ok := secondCmd().(appearanceSavedMsg)
	if !ok {
		t.Fatal("the follow-up save did not return appearanceSavedMsg")
	}
	if saved2.pref.Board != final {
		t.Fatalf("follow-up save wrote %q, want the latest %q", saved2.pref.Board, final)
	}
	if _, cmd := h.game.Update(saved2); cmd != nil {
		t.Error("after catching up, completion started an unnecessary third save")
	}

	stored, err := h.store.Appearance(h.t.Context(), testFP)
	if err != nil {
		t.Fatalf("read the stored appearance: %v", err)
	}
	if stored.Board != final {
		t.Errorf("stored board = %q, want the final in-memory choice %q", stored.Board, final)
	}
}

// TestFailedSaveKeepsTheChoiceAndShowsANonBlockingNote: a failed save leaves the
// choice on screen, says so in a note that blocks nothing, and does not revert.
func TestFailedSaveKeepsTheChoiceAndShowsANonBlockingNote(t *testing.T) {
	h := newHarness(t)
	_ = h.store.Close() // every subsequent SetAppearance now fails
	h.openProfile()

	if strings.Contains(ansi.Strip(renderOf(h.game.View())), "Not saved") {
		t.Fatal("setup: the note is showing before anything failed")
	}
	h.choose("profile.board.tournament")

	if !h.game.saveWarn {
		t.Error("a failed save must raise the warning")
	}
	if h.game.appearance.Board.Name != "tournament" {
		t.Error("a failed save must not revert the choice")
	}
	if h.game.dialog.Kind != dialogNone {
		t.Error("the warning is a note, not a dialog")
	}
	if !strings.Contains(ansi.Strip(renderOf(h.game.View())), "Not saved") {
		t.Error("the page does not say the choice was not saved")
	}
	// And the page still works: another choice applies.
	h.choose("profile.pieces.letters")
	if h.game.appearance.Pieces != theme.PieceLetters {
		t.Error("the page stopped taking choices after a failed save")
	}
}

// ---- reconnect --------------------------------------------------------

// reconnect drops this session and opens a fresh one on the same key, the way
// a dropped SSH connection and a new `ssh` would.
//
// The new model is built exactly as internal/server's teaHandler builds one,
// including asking the manager for an unfinished match the way openAccount
// does — so what is under test is the real reconnect path and not a shortcut
// through it. The engine subscriber is stripped from the resume message for
// the same reason startScriptedGame strips it: a thinking opponent cannot
// share a test with an exact expected position.
func (h *harness) reconnect() {
	h.t.Helper()

	// Drop the old session. A real disconnect ends the Bubble Tea program and
	// closes the subscriber; the match actor lives on.
	h.game.stopDriver()
	if h.game.sub != nil {
		h.game.sub.Close()
	}

	resumeID, ok := h.mgr.ActiveFor(h.t.Context(), testFP)
	if !ok {
		h.t.Fatal("the manager offered no unfinished match to reconnect to")
	}

	h.game = NewGame(Session{
		Identity:   identity.SessionIdentity{Fingerprint: testFP, Slot: "default"},
		Handle:     "IRON BISHOP #7fq3",
		Appearance: theme.Default(),
		Width:      testWide,
		Height:     testTall,
		ResumeID:   resumeID,
	}, Deps{
		Matches:     h.mgr,
		Store:       h.store,
		Content:     h.cont,
		Log:         quiet,
		IdleTimeout: 30 * time.Minute,
		Now:         h.clock.now,
		CoinFlip:    func() bool { return false },
	})

	// Init batches the tick and the resume; only the resume is interesting.
	cmd := h.game.resumeCmd(resumeID)
	if cmd == nil {
		h.t.Fatal("resumeCmd produced nothing")
	}
	out := make(chan tea.Msg, 1)
	go func() { out <- cmd() }()
	select {
	case msg := <-out:
		started, ok := msg.(matchStartedMsg)
		if !ok {
			h.t.Fatalf("resuming produced %T", msg)
		}
		if started.err != nil {
			h.t.Fatalf("resuming: %v", started.err)
		}
		h.oppSub = started.engineSub
		started.engineSub = nil
		h.send(started)
	case <-time.After(5 * time.Second):
		h.t.Fatal("resuming never returned")
	}
	h.pump()
}

// TestReconnectingLandsOnTheRightPositionAndClock.
//
// Note what "lands on" means here, because the doc's spec and its acceptance
// list word it differently: a reconnect deliberately arrives at the *lobby*
// with the resume card loudest on the screen (events.go explains why — the
// player may have come back for something else), and RESUME is one keypress
// away. So this checks both halves: the card is right, and the board behind it
// is right.
//
// The clock is the part worth being careful about. The match actor keeps its
// own clock on real wall time, and this test cannot inject one — mgr.now is
// unexported. So the assertion is against measured elapsed time with slack,
// which is still enough to catch the failure that matters: a resumed clock
// that resets to the initial time control.
func TestReconnectingLandsOnTheRightPositionAndClock(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")

	// No waitForTurn: this test plays both sides, so the player's turn is
	// never something to wait *for*.
	for i, uci := range []string{"e2e4", "e7e5", "g1f3", "b8c6"} {
		if h.game.snap.ToMove == h.game.seat.Color() {
			h.playUCI(uci)
		} else {
			h.opponentPlays(uci)
		}
		h.awaitPly(i + 1)
	}
	// Four plies later it is White's — the player's — move, so their clock is
	// the one running while they are away.
	if h.game.snap.ToMove != h.game.seat.Color() {
		t.Fatalf("setup: it is not the player's move after four plies (to move: %v)", h.game.snap.ToMove)
	}

	wantFEN := sim.FEN(h.game.snap.Position)
	wantMove := h.game.snap.Position.FullMove
	beforeMs := h.game.snap.RemainingFor(h.game.seat.Color())
	t0 := time.Now()

	// Away for a moment, then back on a new session.
	time.Sleep(120 * time.Millisecond)
	h.reconnect()
	elapsed := time.Since(t0).Milliseconds()

	// A new session opens directly on Play, exactly like any other — direct
	// entry, no title gate — and lands with Resume already focused because
	// matchStarted's resumed branch claims it once the first snapshot
	// arrives (docs/redesign/04, "Phase 2 reconnect... lands on Play/Resume").
	if h.game.screen != scrDashboard {
		t.Errorf("a reconnected session opened on %v, want the dashboard", h.game.screen)
	}
	if h.game.dash.Tab != tabPlay {
		t.Fatalf("tab after reconnect = %v, want Play", h.game.dash.Tab)
	}

	card := h.game.resumeCardNow()
	if card == nil {
		t.Fatal("no resume card after reconnecting to an unfinished match — there is no way " +
			"back into the player's own game")
	}
	if card.Move != wantMove {
		t.Errorf("resume card move = %d, want %d", card.Move, wantMove)
	}
	if !card.YourMove {
		t.Error("the card says it is not your move, but it is")
	}
	if h.game.dash.Focus.Item != "content.resume" {
		t.Fatalf("focus after reconnect = %q, want content.resume", h.game.dash.Focus.Item)
	}

	// Then the board behind it.
	h.key("enter") // RESUME is the first row and is selected
	if h.game.screen != scrBoard {
		t.Fatalf("RESUME did not reach the board, got %v", h.game.screen)
	}
	if got := sim.FEN(h.game.snap.Position); got != wantFEN {
		t.Errorf("resumed position:\n got %s\nwant %s", got, wantFEN)
	}
	if h.game.seat != match.SeatWhite {
		t.Errorf("resumed into seat %v, want the seat the player had", h.game.seat)
	}

	// Note the clock is *not* compared against the initial time control: this
	// is 3+2, and White has banked two increments, so the honest figure here is
	// above 180 000 ms. What must hold is that the clock carried on running
	// across the absence and was charged roughly the time that actually passed
	// — a reset would show up as a drop far larger than `elapsed`, and a frozen
	// clock as no drop at all.
	afterMs := h.game.snap.RemainingFor(h.game.seat.Color())
	drop := beforeMs - afterMs
	if drop < 50 {
		t.Errorf("the clock moved %d ms across a %d ms absence — it was not running while the "+
			"player was away", drop, elapsed)
	}
	if slack := int64(750); drop > elapsed+slack {
		t.Errorf("the clock lost %d ms across a %d ms absence — more time was charged than passed, "+
			"which is what a reset or a double-charge looks like", drop, elapsed)
	}
}

// TestReconnectingToAFinishedMatchOffersNoResume: the card is driven by
// ActiveFor, and a game that ended while the player was away must not
// advertise itself.
func TestReconnectingToAFinishedMatchOffersNoResume(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.game.submit(match.IntentResign{})
	h.awaitOver()

	if id, ok := h.mgr.ActiveFor(h.t.Context(), testFP); ok {
		t.Errorf("a finished match (%s) is still offered for resume", id)
	}
}

// hintKeys is the footer's keys in order, space-separated.
func hintKeys(hints []component.KeyHint) string {
	keys := make([]string, len(hints))
	for i, h := range hints {
		keys[i] = h.Key
	}
	return strings.Join(keys, " ") + " "
}

// TestTheLiveBoardIsExactlyTheTerminalAtEverySize renders the real model's
// board — the match, the clocks, the move list, the cursor — at the sizes a
// player's terminal can be, and checks the frame is exactly that size, carries
// the sixty-four squares as hitboxes, names both players and keeps under the
// 40 KB frame budget.
func TestTheLiveBoardIsExactlyTheTerminalAtEverySize(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()
	h.playUCI("e2e4")
	h.awaitPly(1)

	for _, sz := range []struct{ w, h int }{{80, 24}, {100, 30}, {120, 32}, {160, 48}} {
		h.send(tea.WindowSizeMsg{Width: sz.w, Height: sz.h})
		out := renderOf(h.game.View())
		rows := strings.Split(out, "\n")
		if len(rows) != sz.h {
			t.Fatalf("%dx%d: frame has %d rows", sz.w, sz.h, len(rows))
		}
		for i, row := range rows {
			if w := lipgloss.Width(row); w != sz.w {
				t.Fatalf("%dx%d: row %d is %d columns wide", sz.w, sz.h, i, w)
			}
		}
		if n := h.game.reg.Len(); n != 64 {
			t.Errorf("%dx%d: %d hitboxes, want the 64 squares", sz.w, sz.h, n)
		}
		plain := ansi.Strip(out)
		for _, want := range []string{"GAMBIT", "you · white", "MOVES", "e4"} {
			if !strings.Contains(plain, want) {
				t.Errorf("%dx%d: frame lacks %q", sz.w, sz.h, want)
			}
		}
		if len(out) > 40<<10 {
			t.Errorf("%dx%d: frame is %d bytes, over the 40 KB budget", sz.w, sz.h, len(out))
		}
	}
}

// TestRematchRepeatsTheGameJustPlayedEvenWhenItWasResumed: a session that
// reconnected into a game never went through setup, so setup holds its defaults
// (Normal, the first time control). Rematch must use the opponent level and time
// control of the game that was played, with the colours swapped.
func TestRematchRepeatsTheGameJustPlayedEvenWhenItWasResumed(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGameAt(2, "blitz-3-2") // level 2, White
	h.waitForTurn()
	h.reconnect()
	if h.game.setup.OpponentID != 0 || h.game.setup.TimeControlID != "" {
		t.Fatalf("test setup: a resumed session's setup should be untouched, got %d/%q", h.game.setup.OpponentID, h.game.setup.TimeControlID)
	}

	h.key("enter") // Resume: the board
	if h.game.screen != scrBoard {
		t.Fatalf("screen = %v, want the board", h.game.screen)
	}
	h.game.submit(match.IntentResign{})
	h.awaitOver()
	if h.game.screen != scrResult {
		t.Fatalf("screen = %v, want the result", h.game.screen)
	}
	seat := h.game.seat

	_, cmd := h.game.activateResult("result.rematch")
	if cmd == nil {
		t.Fatal("rematch started nothing")
	}
	started, ok := cmd().(matchStartedMsg)
	if !ok || started.err != nil {
		t.Fatalf("rematch produced %+v", started)
	}
	if started.level.ID != 2 {
		t.Errorf("rematch is against level %d, want the level 2 that was played", started.level.ID)
	}
	if started.tcID != "blitz-3-2" || started.tcLabel != "3+2 BLITZ" {
		t.Errorf("rematch time control = %q (%q), want blitz-3-2", started.tcID, started.tcLabel)
	}
	if started.seat == seat {
		t.Errorf("rematch kept the colour: seat %v both times", seat)
	}
	h.game.stopDriver()
}
