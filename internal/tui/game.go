// Package tui is the Bubble Tea layer: the root model, its screens, and the
// translation from key presses into internal/tui/input's own Key values.
//
// It is the only package that imports bubbletea. internal/tui/view renders,
// internal/tui/input decides what a key press means, and this package wires
// the two to a match — which is why both of those can be tested without a
// running program, and why this one is tested by calling Update directly.
//
// The model is a *driver*, in the sense of
// docs/01-multiplayer-first-architecture.md Rule 1: it waits on a
// match.Subscriber's event channel and submits intents, which is exactly what
// bot.Drive does. That is not an accident of implementation and must not be
// tidied away — phase 3 makes a second copy of this model the opponent, and
// the actor is unable to tell the two apart.
package tui

import (
	"context"
	"image/color"
	"log/slog"
	"time"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

// Model is the Bubble Tea model interface, aliased so internal/server never
// imports bubbletea directly — the same trick both sibling games use.
type Model = tea.Model

// ProgramOption is aliased for the same reason.
type ProgramOption = tea.ProgramOption

// storeTimeout bounds a database call made from the model's goroutine.
const storeTimeout = 5 * time.Second

// Deps is everything the model needs from the rest of the process. Passing it
// as a struct rather than as eight arguments is what lets a test build a model
// with a real store and a fake clock in four lines.
type Deps struct {
	Matches *match.Manager
	Store   *store.Store
	Content *content.Content

	Log         *slog.Logger
	IdleTimeout time.Duration

	// Now is the model's clock. Only the clock *display* and the idle timer
	// use it; nothing about the game's state depends on it, because the actor
	// owns that.
	Now func() time.Time
	// CoinFlip decides RANDOM colour. A field so a test can pin it.
	CoinFlip func() bool
}

// Session is who is connecting, resolved by the server before the model
// starts.
type Session struct {
	Identity identity.SessionIdentity
	Handle   string
	// Appearance is the composed, already-resolved look a session renders with.
	// Preference is the literal preference it was resolved from — the model needs
	// it to write back an atomic SetAppearance when only one field of it changes
	// in memory.
	Appearance theme.Appearance
	Preference store.AppearancePreference
	Width      int
	Height     int
	// ResumeID is an unfinished match this player is in, or "".
	ResumeID string
	Record   store.Record
	// Stats is what the Profile page states beyond the record; the zero value is
	// "nothing known", and the page leaves the facts out.
	Stats store.PlayerStats
}

// Game is the root model. One model, screens as an enum, behaviour by method
// dispatch — the shape both sibling games use.
type Game struct {
	rtt  terminalRTT
	deps Deps
	sess Session

	handle     string
	appearance theme.Appearance
	pref       store.AppearancePreference

	width, height int
	screen        screen
	dialog        dialogState
	errText       string

	// Dashboard. The resume card is not a field: it is derived from the
	// live snapshot on every render by resumeCardNow, so its clock keeps
	// running even when nothing else about the model changes.
	dash                dashboardState
	tabFocus            map[tabID]focus.State
	userMovedFocus      bool
	helpViaQuestion     bool
	awaitingResumeFocus bool
	record              store.Record
	stats               store.PlayerStats

	// Appearance saves: docs/redesign/04's serialized/coalesced write. See
	// appearance.go.
	saveInFlight bool
	saveWarn     bool

	// Setup.
	setup setupState

	// The live match.
	matchID   string
	sub       *match.Subscriber
	engineSub *match.Subscriber
	snap      match.Snapshot
	haveSnap  bool
	seat      match.Seat
	flipped   bool
	input     input.State
	opponent  string // the opponent's name on screen: "BISHOP"
	// opponentDetail is the line that says what kind of opponent that is, "bot ·
	// level 3 · normal", for the Resume card.
	opponentDetail string
	thinking       bool
	tcLabel        string
	// matchLevelID and matchTCID are the opponent level and time control of the
	// match being played, whether this session started it or resumed it: what
	// Rematch repeats. Setup's own choices are not that.
	matchLevelID int
	matchTCID    string
	botCancel    context.CancelFunc

	// Result.
	result resultState

	reg       *hitbox.Registry
	lastInput time.Time
	quitting  bool
}

// NewGame builds the root model for one session.
func NewGame(sess Session, deps Deps) *Game {
	if deps.Log == nil {
		deps.Log = slog.Default()
	}
	if deps.Now == nil {
		deps.Now = time.Now
	}
	if deps.CoinFlip == nil {
		deps.CoinFlip = func() bool { return time.Now().UnixNano()%2 == 0 }
	}
	g := &Game{
		deps:       deps,
		sess:       sess,
		handle:     sess.Handle,
		appearance: sess.Appearance,
		pref:       sess.Preference,
		width:      sess.Width,
		height:     sess.Height,
		screen:     scrDashboard,
		record:     sess.Record,
		stats:      sess.Stats,
		input:      input.New(28), // e4, the middle of the board
		reg:        hitbox.New(),
		matchID:    "",
		tabFocus:   make(map[tabID]focus.State),
	}
	// Direct entry (docs/redesign/00-ux-vision, "The live PRESS ANY KEY title
	// gate is removed"): a new session lands on PLAY with Play a Bot focused.
	// If a resumable match is attached, matchStarted's resumed branch moves
	// focus to Resume once it is actually ready — never before, and never if
	// the player has already moved focus by then.
	g.dash = dashboardState{Tab: tabPlay, Focus: focus.State{Region: focus.RegionContent, Item: "content.playbot"}}
	g.lastInput = deps.Now()
	return g
}

func (g *Game) now() time.Time { return g.deps.Now() }
func (g *Game) nowMs() int64   { return g.deps.Now().UnixMilli() }

func (g *Game) termSize() (int, int) { return max(g.width, 1), max(g.height, 1) }

// Init starts the render heartbeat, and picks up an unfinished match if the
// player has one so the lobby's resume card shows real numbers.
func (g *Game) Init() tea.Cmd {
	cmds := []tea.Cmd{tickCmd(g.tickInterval())}
	if g.sess.ResumeID != "" {
		cmds = append(cmds, g.resumeCmd(g.sess.ResumeID))
	}
	return tea.Batch(cmds...)
}

func (g *Game) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	next, cmd := g.updateScreen(msg)
	probe := g.rtt.observe(g.dialog.Kind == dialogGameplayHelp || (g.screen == scrDashboard && g.dash.Tab == tabHelp), msg, time.Now())
	if probe != nil {
		cmd = tea.Batch(cmd, probe)
	}
	return next, cmd
}

func (g *Game) updateScreen(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		g.width, g.height = m.Width, m.Height
		return g, nil

	case tickMsg:
		// The tick is a renderer. It mutates nothing, advances no clock and
		// decides no game — deleting this case must change nothing except that
		// the digits stop animating. The idle check is the one exception, and
		// it is enforced here rather than at the transport because a 1 Hz
		// render keeps the connection busy and a transport-level idle timer
		// would never fire.
		if g.idleExpired() {
			g.quitting = true
			return g, tea.Quit
		}
		return g, tickCmd(g.tickInterval())

	case matchEventMsg:
		if m.sub != g.sub {
			// A leftover read from a match this session has already left.
			return g, nil
		}
		g.apply(m.ev)
		// RE-ARM. Without this line the model receives exactly one opponent
		// move and then goes silent for the rest of the game. ssh-farm's
		// waitKick deliberately does not re-arm because a kick happens once;
		// this is the difference.
		return g, g.waitEvent()

	case matchClosedMsg:
		if m.sub != g.sub {
			return g, nil
		}
		g.sub = nil
		g.stopDriver()
		return g, nil

	case matchStartedMsg:
		return g, g.matchStarted(m)

	case appearanceSavedMsg:
		return g, g.appearanceSaved(m)

	case statsLoadedMsg:
		// A failed read keeps what the page already had.
		if m.err == nil {
			g.stats, g.record = m.stats, m.record
		}
		return g, nil

	case errMsg:
		g.showError(m.err)
		return g, nil

	case tea.KeyPressMsg:
		g.lastInput = g.now()
		return g.handleKey(m)

	case tea.MouseClickMsg:
		g.lastInput = g.now()
		return g.handleClick(m)
	}
	return g, nil
}

// handleKey dispatches a key press: an open dialog first, then the screen.
func (g *Game) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()
	// Bubble Tea names the space bar "space"; every handler below spells it " ".
	// Without this, space activated nothing on the dashboard, setup or a dialog.
	if key == "space" {
		key = " "
	}

	if key == "ctrl+c" {
		g.quitting = true
		return g, tea.Quit
	}
	if g.dialog.Kind != dialogNone {
		return g.handleDialogKey(key)
	}

	switch g.screen {
	case scrDashboard:
		return g.handleDashboardKey(key)
	case scrSetup:
		g.initSetup()
		return g.handleSetupKey(key)
	case scrBoard:
		return g.handleBoardKey(msg, key)
	case scrResult:
		return g.handleResultKey(key)
	}
	return g, nil
}

func (g *Game) handleBoardKey(msg tea.KeyPressMsg, key string) (tea.Model, tea.Cmd) {
	if !g.haveSnap {
		return g, nil
	}
	src := g.moveSource()

	// While typing notation or choosing a promotion piece, every key belongs
	// to the input state machine — otherwise "d" would offer a draw halfway
	// through typing "d4".
	if g.input.Mode != input.ModeTyping && g.input.Mode != input.ModePromoting {
		switch key {
		case "?":
			g.openHelpDialog()
			return g, nil
		case "f":
			g.flipped = !g.flipped
			return g, nil
		case "r":
			if !g.snap.Over() {
				g.openDialog(dialogResign, "RESIGN?", "Your opponent will win. This cannot be undone.", focus.State{})
			}
			return g, nil
		case "d":
			if !g.snap.Over() {
				g.submit(match.IntentOfferDraw{})
			}
			return g, nil
		case "y", "Y":
			// An incoming offer is an inline strip, not a modal (00-ux-vision,
			// "Draw offers are not modal gameplay blockers") — y/n only mean
			// something while one is actually outstanding against this seat.
			if g.incomingDrawOffer() {
				g.submit(match.IntentRespondDraw{Accept: true})
				return g, nil
			}
		case "n", "N":
			if g.incomingDrawOffer() {
				g.submit(match.IntentRespondDraw{Accept: false})
				return g, nil
			}
		case "esc":
			// Leaving the board does not leave the match: the clock keeps
			// running and Play shows the Resume card. Landing on RESUME is
			// the point — it is why they are looking at the dashboard.
			g.screen = scrDashboard
			g.dash.Tab = tabPlay
			g.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.resume"}
			g.rememberTabFocus()
			return g, nil
		case "q":
			g.quitting = true
			return g, tea.Quit
		}
	}

	k, ok := translateKey(msg, key)
	if !ok {
		return g, nil
	}
	next, mv, submitted := g.input.Handle(k, src, g.flipped)
	g.input = next
	switch {
	case g.input.Mode == input.ModePromoting && g.dialog.Kind != dialogPromotion:
		g.openDialog(dialogPromotion, "PROMOTE PAWN", "Choose a piece.", focus.State{})
	case g.input.Mode != input.ModePromoting && g.dialog.Kind == dialogPromotion:
		g.closeDialog()
	}
	if submitted {
		g.play(mv)
	}
	return g, nil
}

// incomingDrawOffer reports whether the opponent currently has an
// outstanding draw offer on the table — the inline strip's whole condition,
// and the only time board y/n mean anything.
func (g *Game) incomingDrawOffer() bool {
	return !g.snap.Over() && g.snap.Offer != nil && g.snap.Offer.From != g.seat
}

// play submits a move the input state machine produced.
//
// The model never applies a move to its own board. Optimistic local
// application is how a client and a server end up disagreeing about a
// position; the round trip here is a channel send and a few microseconds of
// actor time, and what comes back is authoritative.
func (g *Game) play(m input.Move) {
	mv, ok := g.resolveMove(m)
	if !ok {
		g.input.Err = "that move is not legal here"
		return
	}
	g.submit(match.IntentMove{Move: mv})
}

// submit sends an intent and reports the verdict inline. Synchronous, exactly
// as ssh-farm calls sess.Plant: the submitter wants to know immediately.
func (g *Game) submit(in match.Intent) {
	if g.sub == nil {
		return
	}
	if err := g.sub.Submit(in); err != nil {
		g.input.Err = playerMessage(err)
		g.deps.Log.Debug("intent refused", "match", g.matchID, "error", err)
	}
}

// playerMessage turns an actor error into something worth reading.
func playerMessage(err error) string {
	switch {
	case err == nil:
		return ""
	case is(err, match.ErrNotYourTurn):
		return "not your turn"
	case is(err, match.ErrIllegalMove):
		return "that move is not legal here"
	case is(err, match.ErrMatchOver):
		return "the game is over"
	case is(err, match.ErrOfferTooSoon):
		return "you offered a draw very recently"
	case is(err, match.ErrOfferOutstanding):
		return "there is already an offer on the table"
	case is(err, match.ErrNoOffer):
		return "there is nothing to answer"
	case is(err, match.ErrNotClaimable):
		return "that draw cannot be claimed yet"
	}
	return "that did not work"
}

// resolveMove finds the engine's own move matching what the input produced.
func (g *Game) resolveMove(m input.Move) (sim.Move, bool) {
	for _, mv := range sim.LegalMoves(g.snap.Position) {
		if mv.From != m.From || mv.To != m.To {
			continue
		}
		if mv.IsPromotion() != m.IsPromotion {
			continue
		}
		if mv.IsPromotion() && sim.PieceType(m.Promotion) != mv.Promotion {
			continue
		}
		return mv, true
	}
	return sim.NullMove, false
}

// moveSource adapts the current snapshot to what internal/tui/input needs.
func (g *Game) moveSource() input.LegalMoveSource {
	if !g.haveSnap {
		return nil
	}
	return snapshotSource{p: g.snap.Position}
}

type snapshotSource struct{ p sim.Position }

func (s snapshotSource) LegalMoves() []input.Move {
	moves := sim.LegalMoves(s.p)
	out := make([]input.Move, len(moves))
	for i, mv := range moves {
		out[i] = input.Move{From: mv.From, To: mv.To}
		if mv.IsPromotion() {
			out[i].Promotion = view.PieceType(mv.Promotion)
			out[i].IsPromotion = true
		}
	}
	return out
}

func (s snapshotSource) PieceAt(sq int) (view.Piece, bool) {
	if sq < 0 || sq > 63 {
		return view.Empty, false
	}
	return viewPiece(s.p.At(sq)), true
}

func (s snapshotSource) SideToMove() view.Color { return view.Color(s.p.ToMove) }

func (g *Game) idleExpired() bool {
	if g.deps.IdleTimeout <= 0 {
		return false
	}
	// Never kick a player out of a live game. Their clock is running; that is
	// the pressure, and adding a second one would only take games away from
	// people who are thinking. The exemption follows attached match state,
	// not which screen is on top — a live match stays exempt even while its
	// Resume control is merely visible on the dashboard (docs/redesign/04,
	// "Back and idle behavior").
	if g.resumeAvailable() {
		return false
	}
	return g.now().Sub(g.lastInput) >= g.deps.IdleTimeout
}

func (g *Game) showError(err error) {
	if err == nil {
		return
	}
	// Player-safe copy only: never the raw error, which may carry a
	// filesystem path, a SQL fragment or engine stderr (00-ux-vision,
	// "Problem renders player-safe error copy... never raw SQL, filesystem
	// paths, fingerprints or engine stderr").
	g.errText = err.Error()
	g.openDialog(dialogProblem, "PROBLEM", "Something went wrong. Your game state has not changed.",
		g.currentFocusState())
	g.deps.Log.Error("session error", "error", err)
}

func is(err, target error) bool {
	for e := err; e != nil; {
		if e == target {
			return true
		}
		u, ok := e.(interface{ Unwrap() error })
		if !ok {
			return false
		}
		e = u.Unwrap()
	}
	return false
}

func wrap(i, n int) int {
	if n <= 0 {
		return 0
	}
	return ((i % n) + n) % n
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

// View renders the current screen, with any open dialog composited over it.
func (g *Game) View() tea.View {
	w, h := g.termSize()
	g.reg.Clear()
	f := g.paintScreen(w, h)

	// Register dialog controls after base screen controls so the dialog
	// wins on overlap (00-ux-vision, "Overlays render last and therefore win
	// overlap") — ShowDialog does not clear g.reg, which is what keeps the base
	// screen's own hitboxes intact underneath it.
	if dv, ok := g.dialogView(); ok {
		f.ShowDialog(dv, g.reg)
	}

	v := tea.NewView(f.String())
	v.AltScreen = true
	v.WindowTitle = "GAMBIT"
	v.BackgroundColor = backgroundOf(g.appearance)
	return v
}

// paintScreen paints the current screen, registering its hitboxes in g.reg.
func (g *Game) paintScreen(w, h int) view.Frame {
	switch g.screen {
	case scrSetup:
		g.initSetup()
		return view.PaintSetup(g.setupView(), g.appearance, w, h, g.reg)
	case scrBoard:
		return view.PaintBoard(g.boardView(), g.appearance, w, h, g.reg)
	case scrResult:
		return view.PaintResult(g.resultView(), g.appearance, w, h, g.reg)
	}
	g.reconcileDashboardFocus()
	switch g.dash.Tab {
	case tabGames:
		return view.PaintGames(g.gamesView(), g.appearance, w, h, g.reg)
	case tabProfile:
		return view.PaintProfile(g.profileView(), g.appearance, w, h, g.reg)
	case tabHelp:
		return view.PaintHelp(g.helpView(), g.appearance, w, h, g.reg)
	}
	return view.PaintPlay(g.playView(), g.appearance, w, h, g.reg)
}

func (g *Game) boardView() view.BoardView {
	if !g.haveSnap {
		v := view.NewBoardView()
		v.Status = "CONNECTING…"
		v.Version = version.Version
		v.Hints = g.boardHints()
		return v
	}
	src := g.moveSource()
	return assembleBoard(g.snap, boardOpts{
		Seat:        g.seat,
		Flipped:     g.flipped,
		Cursor:      g.input.Cursor,
		Selected:    g.input.Selected,
		LegalTo:     g.input.LegalTo(src),
		YouLabel:    g.handle,
		ThemLabel:   g.opponent,
		TimeControl: g.tcLabel,
		Version:     version.Version,
		Offer:       g.offerState(),
		NowMs:       g.nowMs(),
		Thinking:    g.thinking && g.snap.ToMove != g.seat.Color(),
		ThemBot:     g.engineSub != nil,
		Typing:      g.input.Mode == input.ModeTyping,
		Buffer:      g.input.Buffer,
		Err:         g.input.Err,
		Hints:       g.boardHints(),
	})
}

// offerState is where the draw offer on the table stands for this seat: the
// inline strip's whole condition (00-ux-vision, "Draw offers are not modal
// gameplay blockers").
func (g *Game) offerState() offerState {
	switch {
	case g.snap.Over() || g.snap.Offer == nil:
		return offerNone
	case g.snap.Offer.From == g.seat:
		return offerOutgoing
	}
	return offerIncoming
}

// boardHints is the footer for what the keys do right now, most important
// first so a narrow terminal drops the least useful from the end.
func (g *Game) boardHints() []component.KeyHint {
	if g.input.Mode == input.ModeTyping {
		return []component.KeyHint{{Key: "enter", Label: "play it"}, {Key: "esc", Label: "cancel"}}
	}
	enter := "pick up"
	if g.input.Selected >= 0 {
		enter = "put down"
	}
	hints := []component.KeyHint{
		{Key: "←↑↓→", Label: "move"}, {Key: "enter", Label: enter}, {Key: "/", Label: "type a move"},
		{Key: "esc", Label: "dashboard"}, {Key: "?", Label: "help"},
		{Key: "f", Label: "flip"}, {Key: "d", Label: "draw"}, {Key: "r", Label: "resign"},
	}
	if g.incomingDrawOffer() {
		hints = append([]component.KeyHint{{Key: "y", Label: "accept"}, {Key: "n", Label: "decline"}}, hints...)
	}
	return hints
}

// backgroundOf gives the terminal the look's own ground colour, so the frame
// does not sit on whatever the player's terminal happens to be. Plain mode
// deliberately gets nothing: it is meant to inherit.
func backgroundOf(a theme.Appearance) color.Color {
	if a.Plain() || a.Look.Bg == "" {
		return nil
	}
	return lipgloss.Color(string(a.Look.Bg))
}
