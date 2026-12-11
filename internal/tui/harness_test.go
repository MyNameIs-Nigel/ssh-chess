package tui

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"testing"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The model is driven by calling Update directly with synthetic messages —
// never by starting a Bubble Tea program. Both sibling games test this way,
// and it is what makes a full game a millisecond instead of a minute.

const (
	testFP   = "SHA256:the-player"
	baseMs   = int64(1_700_000_000_000)
	testWide = 120
	testTall = 40
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// clock is the model's time source under test: frozen, and moved by hand.
type clock struct{ ms int64 }

func (c *clock) now() time.Time { return time.UnixMilli(c.ms) }

func (c *clock) advance(d time.Duration) { c.ms += d.Milliseconds() }

type harness struct {
	t     *testing.T
	game  *Game
	mgr   *match.Manager
	store *store.Store
	clock *clock
	cont  *content.Content
	// oppSub plays the other seat by hand, for tests that want a scripted
	// opponent rather than a thinking one.
	oppSub *match.Subscriber
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "chess.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.TouchAccount(ctx, testFP, "ssh-ed25519 AAAA", "IRON BISHOP #7fq3", baseMs/1000); err != nil {
		t.Fatalf("touch: %v", err)
	}
	c, err := content.Load("")
	if err != nil {
		t.Fatalf("content: %v", err)
	}

	// Seeded from real time, not from a fixed instant. The model's clock is a
	// *display and idle* clock; the match actor keeps its own, and that one is
	// authoritative. Starting them far apart makes every match flag the moment
	// it is created — a confusing way to discover they are different clocks.
	clk := &clock{ms: time.Now().UnixMilli()}
	mgr := match.NewManager(st, c, quiet, time.Hour, 24*time.Hour, 4)
	t.Cleanup(func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Shutdown(shutCtx)
	})

	chrome, _ := theme.ChromeByName("ivory")
	board, _ := theme.BoardByName("ivory")
	g := NewGame(Session{
		Identity:   identity.SessionIdentity{Fingerprint: testFP, Slot: "default"},
		Handle:     "IRON BISHOP #7fq3",
		Appearance: theme.Appearance{Chrome: chrome, Board: board, Size: theme.SizeAuto},
		Width:      testWide,
		Height:     testTall,
	}, Deps{
		Matches: mgr,
		Store:   st,
		Content: c,

		Log:         quiet,
		IdleTimeout: 30 * time.Minute,
		Now:         clk.now,
		CoinFlip:    func() bool { return false },
	})
	return &harness{t: t, game: g, mgr: mgr, store: st, clock: clk, cont: c}
}

// send delivers a message and discards whatever command comes back.
//
// Discarding is deliberate. The command the model returns after almost any
// message is waitEvent, which blocks on the subscriber's channel — running it
// here would either deadlock the test or, worse, steal the event that pump is
// about to read. A test drives the event loop itself; that is the whole reason
// this harness does not start a Bubble Tea program.
func (h *harness) send(msg tea.Msg) {
	h.t.Helper()
	_, _ = h.game.Update(msg)
}

// sendRun delivers a message, runs the one command it returns, and feeds the
// result back in. It is for the handful of commands the model builds that are
// known to return promptly: starting a match, resuming one.
func (h *harness) sendRun(msg tea.Msg) {
	h.t.Helper()
	_, cmd := h.game.Update(msg)
	if cmd == nil {
		return
	}
	out := make(chan tea.Msg, 1)
	go func() { out <- cmd() }()
	select {
	case result := <-out:
		if result != nil {
			h.send(result)
		}
	case <-time.After(5 * time.Second):
		h.t.Fatalf("the command for %T never returned", msg)
	}
}

// key presses one key.
func (h *harness) key(k string) {
	h.t.Helper()
	h.send(keyMsg(k))
}

// keyMsg builds a synthetic key press.
func keyMsg(k string) tea.KeyPressMsg {
	switch k {
	case "enter":
		return tea.KeyPressMsg{Code: tea.KeyEnter}
	case "esc":
		return tea.KeyPressMsg{Code: tea.KeyEscape}
	case "up":
		return tea.KeyPressMsg{Code: tea.KeyUp}
	case "down":
		return tea.KeyPressMsg{Code: tea.KeyDown}
	case "left":
		return tea.KeyPressMsg{Code: tea.KeyLeft}
	case "right":
		return tea.KeyPressMsg{Code: tea.KeyRight}
	case " ":
		return tea.KeyPressMsg{Code: tea.KeySpace, Text: " "}
	case "backspace":
		return tea.KeyPressMsg{Code: tea.KeyBackspace}
	case "tab":
		return tea.KeyPressMsg{Code: tea.KeyTab}
	case "shift+tab":
		return tea.KeyPressMsg{Code: tea.KeyTab, Mod: tea.ModShift}
	}
	r := []rune(k)[0]
	return tea.KeyPressMsg{Code: r, Text: string(r)}
}

// startBotGame walks the flow from direct entry on Play to a live board.
func (h *harness) startBotGame(level int, tcID string) {
	h.t.Helper()
	h.setUpSetup(level, tcID)
	h.sendRun(keyMsg("enter"))

	if h.game.sub == nil {
		h.t.Fatal("no subscriber after starting a game")
	}
	if h.game.screen != scrBoard {
		h.t.Fatalf("screen = %v, want board", h.game.screen)
	}
	h.pump() // the attach EventSync
}

// setUpSetup walks Play a Bot open and sets up state directly by stable
// content id — level and tcID, not a slice index — leaving Start focused
// and ready for an "enter" to begin the match.
func (h *harness) setUpSetup(level int, tcID string) {
	h.t.Helper()
	h.focusPlayBot()
	h.key("enter") // activate(content.playbot) opens setup
	if h.game.screen != scrSetup {
		h.t.Fatalf("screen = %v, want setup", h.game.screen)
	}
	if _, ok := h.cont.BotLevel(level); !ok {
		h.t.Fatalf("no bot level %d", level)
	}
	if _, ok := h.cont.TimeControl(tcID); !ok {
		h.t.Fatalf("no time control %q", tcID)
	}
	h.game.setup.OpponentID = level
	h.game.setup.TimeControlID = tcID
	h.game.setup.Colour = colourWhite
	h.game.setup.Focus = focus.State{Region: secStart, Item: startID}
}

// startScriptedGame walks the same flow but keeps the opponent's seat for the
// test to play by hand.
//
// The engine subscriber is taken out of the start message before the model
// sees it, so no driver goroutine is ever spawned. A test that wants a
// specific line of moves cannot also have something else thinking on the other
// side of the board — and cancelling a driver after the fact is a race, not a
// guarantee: it may already be mid-move.
func (h *harness) startScriptedGame(tcID string) { h.startScriptedGameAt(1, tcID) }

// startScriptedGameAt is startScriptedGame against a chosen bot level.
func (h *harness) startScriptedGameAt(level int, tcID string) {
	h.t.Helper()
	h.setUpSetup(level, tcID)

	_, cmd := h.game.Update(keyMsg("enter"))
	if cmd == nil {
		h.t.Fatal("starting a game produced no command")
	}
	out := make(chan tea.Msg, 1)
	go func() { out <- cmd() }()
	var started matchStartedMsg
	select {
	case msg := <-out:
		var ok bool
		started, ok = msg.(matchStartedMsg)
		if !ok {
			h.t.Fatalf("starting a game produced %T", msg)
		}
	case <-time.After(5 * time.Second):
		h.t.Fatal("starting a game never returned")
	}
	if started.err != nil {
		h.t.Fatalf("starting a game: %v", started.err)
	}

	h.oppSub = started.engineSub
	started.engineSub = nil
	h.send(started)
	h.pump()
}

// focusPlayBot puts dashboard focus on content.playbot, the way a fresh
// session with no resume already lands (NewGame's default). Tests call this
// explicitly rather than relying on that default so they still work from
// any dashboard state a prior step left behind.
func (h *harness) focusPlayBot() {
	h.t.Helper()
	h.game.screen = scrDashboard
	h.game.dash.Tab = tabPlay
	h.game.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.playbot"}
}

// pump delivers one pending event to the model, the way the runtime would when
// waitEvent's command returns. It reports whether there was one.
func (h *harness) pump() bool {
	h.t.Helper()
	sub := h.game.sub
	if sub == nil {
		return false
	}
	select {
	case ev, ok := <-sub.Events():
		if !ok {
			h.send(matchClosedMsg{sub: sub})
			return true
		}
		h.send(matchEventMsg{sub: sub, ev: ev})
		return true
	default:
		return false
	}
}

// pumpFor delivers events until none arrive for a while, so the model catches
// up with the opponent.
func (h *harness) pumpFor(d time.Duration) {
	h.t.Helper()
	deadline := time.Now().Add(d)
	idle := 0
	for time.Now().Before(deadline) {
		if h.pump() {
			idle = 0
			continue
		}
		idle++
		if idle > 20 {
			return
		}
		time.Sleep(2 * time.Millisecond)
	}
}

// awaitPly pumps until the model has seen at least n plies, or the game ends.
//
// This is the only reliable "my move landed" signal a test has, and it exists
// because the obvious alternative is wrong. pumpFor guesses: no events for
// ~40 ms, so we must be up to date. Under -race the actor and the engine are
// several times slower than that guess, pumpFor returns while the player's own
// move is still in flight, and the model is left holding a snapshot that still
// says it is the player's turn. The test then plays again on top of its own
// unacknowledged move, the actor rejects it, and the game sits at the same ply
// until the loop gives up — which is exactly how this suite failed in CI and
// nowhere else.
//
// Always pair a submission with awaitPly before looking at the snapshot again.
func (h *harness) awaitPly(n int) {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if h.game.haveSnap && (h.game.snap.Over() || h.game.snap.Ply() >= n) {
			return
		}
		if !h.pump() {
			time.Sleep(time.Millisecond)
		}
	}
	h.t.Fatalf("the model never saw ply %d (stuck at %d)", n, h.game.snap.Ply())
}

// awaitOver pumps until the match has a result.
func (h *harness) awaitOver() {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if h.game.haveSnap && h.game.snap.Over() {
			return
		}
		if !h.pump() {
			time.Sleep(time.Millisecond)
		}
	}
	h.t.Fatalf("the match never finished (ply %d)", h.game.snap.Ply())
}

// awaitDialog pumps until the given dialog is showing.
func (h *harness) awaitDialog(want dialogKind) {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if h.game.dialog.Kind == want {
			return
		}
		if !h.pump() {
			time.Sleep(time.Millisecond)
		}
	}
	h.t.Fatalf("dialog = %v, want %v", h.game.dialog.Kind, want)
}

// awaitOffer pumps until the model's mirrored offer state matches want.
func (h *harness) awaitOffer(want bool) {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if (h.game.snap.Offer != nil) == want {
			return
		}
		if !h.pump() {
			time.Sleep(time.Millisecond)
		}
	}
	h.t.Fatalf("offer present = %v, want %v", h.game.snap.Offer != nil, want)
}

// waitForTurn pumps until it is the player's move, the game is over, or the
// wait is hopeless.
//
// Note it cannot tell "the opponent has not replied yet" from "my own move has
// not been acknowledged yet" — both look like the player's turn. Call awaitPly
// first if a move was just submitted.
func (h *harness) waitForTurn() {
	h.t.Helper()
	deadline := time.Now().Add(20 * time.Second)
	for time.Now().Before(deadline) {
		if h.game.haveSnap && (h.game.snap.Over() || h.game.snap.ToMove == h.game.seat.Color()) {
			return
		}
		if !h.pump() {
			time.Sleep(time.Millisecond)
		}
	}
	h.t.Fatalf("timed out waiting for the player's turn (ply %d)", h.game.snap.Ply())
}

// playUCI submits a move by typing its coordinates, which is the path a real
// player's keystrokes take.
func (h *harness) playUCI(uci string) {
	h.t.Helper()
	if _, err := sim.ParseUCI(h.game.snap.Position, uci); err != nil {
		h.t.Fatalf("%s is not legal in %s: %v", uci, sim.FEN(h.game.snap.Position), err)
	}
	h.key("/")
	for _, r := range uci {
		h.key(string(r))
	}
	h.key("enter")
}

// snapshotOf reads the actor's own view, to compare against the model's.
func (h *harness) snapshotOf() match.Snapshot {
	h.t.Helper()
	snap, err := h.game.sub.Snapshot()
	if err != nil {
		h.t.Fatalf("snapshot: %v", err)
	}
	return snap
}
