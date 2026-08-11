package tui

import (
	"strings"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func TestTitleToLobby(t *testing.T) {
	h := newHarness(t)
	if h.game.screen != scrTitle {
		t.Fatalf("screen = %v, want title", h.game.screen)
	}
	h.key("x")
	if h.game.screen != scrLobby {
		t.Errorf("any key on the title screen must reach the lobby, got %v", h.game.screen)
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
	if h.game.screen != scrLobby {
		t.Fatalf("screen = %v, want lobby", h.game.screen)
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

	// And RESUME is the first row, selected.
	items, actions := h.game.lobbyRows()
	if len(items) == 0 || items[0].Label != "RESUME" {
		t.Fatalf("first lobby row = %+v, want RESUME", items[0])
	}
	if actions[0] != actResume || h.game.lobbySel != 0 {
		t.Errorf("RESUME is not the selected row (sel %d)", h.game.lobbySel)
	}
	h.key("enter")
	if h.game.screen != scrBoard {
		t.Errorf("RESUME did not go back to the board, got %v", h.game.screen)
	}
}

func TestMultiplayerIsVisibleAndLocked(t *testing.T) {
	h := newHarness(t)
	h.key("x")

	items, actions := h.game.lobbyRows()
	idx := -1
	for i, item := range items {
		if item.Label == "MULTIPLAYER" {
			idx = i
		}
	}
	if idx < 0 {
		t.Fatal("MULTIPLAYER is not on the lobby menu; it must be visible")
	}
	if !items[idx].Locked || items[idx].LockNote == "" {
		t.Errorf("MULTIPLAYER = %+v, want it locked with a note", items[idx])
	}
	if actions[idx] != actMultiplayer {
		t.Fatal("the action list is out of step with the menu")
	}

	h.game.lobbySel = idx
	h.key("enter")
	if h.game.overlay != ovLocked {
		t.Fatalf("overlay = %v, want ovLocked — a menu item that ignores you reads as a bug", h.game.overlay)
	}
	h.key("z")
	if h.game.overlay != ovNone {
		t.Error("the locked overlay must dismiss on any key")
	}
	if h.game.screen != scrLobby {
		t.Errorf("screen = %v, want to still be on the lobby", h.game.screen)
	}
}

func TestResignRequiresConfirmation(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.key("r")
	if h.game.overlay != ovResignConfirm {
		t.Fatalf("overlay = %v, want the confirmation", h.game.overlay)
	}
	h.key("n")
	h.pumpFor(100 * time.Millisecond)
	if h.game.snap.Over() {
		t.Fatal("declining the confirmation resigned the game anyway")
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

func TestDrawOfferOverlayAppearsAndIsClearedByAMove(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	// The opponent offers.
	h.opponentOffersDraw()
	h.awaitOverlay(ovDrawOffer)

	// Declining takes it down and does not draw the game.
	h.key("n")
	h.pumpFor(300 * time.Millisecond)
	if h.game.overlay != ovNone {
		t.Errorf("overlay = %v after declining", h.game.overlay)
	}
	if h.game.snap.Over() {
		t.Error("declining a draw ended the game")
	}
}

// TestADrawOfferIsClearedByTheNextMove: an offer is about the position it was
// made in, and a move makes that position history.
//
// A fresh harness rather than a second offer in the one above, because the
// actor rate-limits a player to one offer per ten plies — which is itself
// worth knowing about, and is why this is two tests.
func TestADrawOfferIsClearedByTheNextMove(t *testing.T) {
	h := newHarness(t)
	h.startScriptedGame("blitz-3-2")
	h.waitForTurn()

	h.opponentOffersDraw()
	h.awaitOverlay(ovDrawOffer)

	// The player ignores it and moves instead.
	h.game.overlay = ovNone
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
	h.key("x") // lobby

	if h.game.idleExpired() {
		t.Fatal("a player who just pressed a key is not idle")
	}
	h.clock.advance(31 * time.Minute)
	if !h.game.idleExpired() {
		t.Error("an idle player on the lobby must be kicked")
	}

	// In a live game they are not: their clock is the pressure, and a second
	// one would only take games away from people who are thinking.
	h.startScriptedGame("rapid-10-0")
	h.clock.advance(31 * time.Minute)
	if h.game.idleExpired() {
		t.Error("a player in a live match must not be idle-kicked")
	}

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

func TestQuitKeys(t *testing.T) {
	for _, key := range []string{"q", "ctrl+c"} {
		h := newHarness(t)
		h.key("x")
		_, cmd := h.game.Update(keyMsgFor(key))
		if cmd == nil {
			t.Errorf("%s produced no command; expected a quit", key)
		}
		if !h.game.quitting {
			t.Errorf("%s did not set quitting", key)
		}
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

	for _, s := range []screen{scrTitle, scrLobby, scrSetup, scrBoard, scrResult, scrArchive, scrProfile} {
		h.game.screen = s
		if strings.TrimSpace(renderOf(h.game.View())) == "" {
			t.Errorf("screen %v rendered nothing", s)
		}
	}
	for _, o := range []overlay{ovHelp, ovResignConfirm, ovDrawOffer, ovPromotion, ovLocked, ovError} {
		h.game.screen = scrBoard
		h.game.overlay = o
		h.game.errText = "something went wrong"
		if strings.TrimSpace(renderOf(h.game.View())) == "" {
			t.Errorf("overlay %v rendered nothing", o)
		}
	}
}

// renderOf pulls the printable frame out of a tea.View.
func renderOf(v tea.View) string { return v.Content }

// ---- themes -----------------------------------------------------------

// TestChangingTheThemeTakesEffectImmediatelyEverywhere. The model holds one
// theme and hands it to every renderer, so a change has to be visible on the
// next frame of any screen — not on the next connection. A player cycling
// through five themes is looking at the screen while they do it.
func TestChangingTheThemeTakesEffectImmediatelyEverywhere(t *testing.T) {
	h := newHarness(t)
	h.key("x") // title → lobby
	before := h.game.appearance.Chrome.Name

	h.game.screen = scrProfile
	h.sendRun(keyMsg("right")) // next theme, and persist it
	after := h.game.appearance.Chrome.Name

	if after == before {
		t.Fatalf("cycling the theme left it on %q", after)
	}
	if !strings.Contains(renderOf(h.game.View()), after) {
		t.Errorf("the profile screen still names a theme other than %q", after)
	}

	// Every screen visited afterwards renders in the new theme, with no
	// reconnect: the model carries the theme, the screens do not cache one.
	for _, s := range []screen{scrTitle, scrLobby, scrSetup, scrArchive, scrProfile} {
		h.game.screen = s
		if h.game.appearance.Chrome.Name != after {
			t.Fatalf("screen %v reverted the theme to %q", s, h.game.appearance.Chrome.Name)
		}
		if strings.TrimSpace(renderOf(h.game.View())) == "" {
			t.Errorf("screen %v rendered nothing after the theme changed", s)
		}
	}

	// And a live board too, which is the screen a player is most likely to be
	// looking at when they go hunting for a readable palette.
	h.game.screen = scrProfile
	h.key("esc") // back to the lobby the way a player leaves the profile
	if h.game.screen != scrLobby {
		t.Fatalf("esc from the profile went to %v, want the lobby", h.game.screen)
	}
	h.game.lobbySel = 0
	h.startScriptedGame("blitz-3-2")
	if h.game.appearance.Chrome.Name != after {
		t.Errorf("starting a match reset the theme to %q, want %q", h.game.appearance.Chrome.Name, after)
	}
}

// TestCyclingTheThemeWritesItToTheStore is the other half: the in-session
// change above is worthless if the next connection forgets it. The server's
// own tests cover reading it back (internal/server/account_test.go); this one
// covers the write actually happening from a keystroke.
func TestCyclingTheThemeWritesItToTheStore(t *testing.T) {
	h := newHarness(t)
	h.key("x")
	h.game.screen = scrProfile

	h.sendRun(keyMsg("right"))
	chosen := h.game.appearance.Chrome.Name

	stored, err := h.store.Appearance(h.t.Context(), testFP)
	if err != nil {
		t.Fatalf("read the stored appearance: %v", err)
	}
	if stored.Chrome != chosen {
		t.Errorf("stored chrome = %q, want the chosen %q", stored.Chrome, chosen)
	}
}

// TestCyclingTheThemeWithoutAStoreStillWorks — the write is fire-and-forget on
// purpose. A store that is down costs the player persistence, not the ability
// to change colours.
func TestCyclingTheThemeWithoutAStoreStillWorks(t *testing.T) {
	h := newHarness(t)
	h.game.deps.Store = nil
	h.key("x")
	h.game.screen = scrProfile

	before := h.game.appearance.Chrome.Name
	h.sendRun(keyMsg("right"))
	if h.game.appearance.Chrome.Name == before {
		t.Errorf("the theme did not change with no store attached (still %q)", before)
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

	chrome, _ := theme.ChromeByName("ivory")
	board, _ := theme.BoardByName("ivory")
	h.game = NewGame(Session{
		Identity:   identity.SessionIdentity{Fingerprint: testFP, Slot: "default"},
		Handle:     "IRON BISHOP #7fq3",
		Appearance: theme.Appearance{Chrome: chrome, Board: board, Size: theme.SizeAuto},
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

	// A new session opens on the title screen, exactly like any other; one key
	// gets to the lobby, where the card is waiting.
	if h.game.screen != scrTitle {
		t.Errorf("a reconnected session opened on %v, want the title screen", h.game.screen)
	}
	h.key("x")
	if h.game.screen != scrLobby {
		t.Fatalf("screen after reconnect = %v, want the lobby with a resume card", h.game.screen)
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
	items, actions := h.game.lobbyRows()
	if len(items) == 0 || items[0].Label != "RESUME" || actions[0] != actResume {
		t.Fatalf("RESUME is not the first lobby row after a reconnect (got %+v)", items)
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
