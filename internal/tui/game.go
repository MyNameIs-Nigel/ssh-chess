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

	"github.com/mynameis-nigel/ssh-chess/internal/bot"
	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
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
	Matches     *match.Manager
	Store       *store.Store
	Content     *content.Content
	Engine      bot.Engine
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
	// Appearance is the composed, already-resolved chrome/board/size a
	// session renders with. Preference is the literal preference it was
	// resolved from — the model needs it to write back an atomic
	// SetAppearance when only one field of it changes in memory.
	Appearance theme.Appearance
	Preference store.AppearancePreference
	Width      int
	Height     int
	// ResumeID is an unfinished match this player is in, or "".
	ResumeID string
	Record   store.Record
}

// Game is the root model. One model, screens as an enum, behaviour by method
// dispatch — the shape both sibling games use.
type Game struct {
	deps Deps
	sess Session

	handle     string
	appearance theme.Appearance
	pref       store.AppearancePreference

	width, height int
	screen        screen
	overlay       overlay
	errText       string

	// Lobby. The resume card is not a field: it is derived from the live
	// snapshot on every render by resumeCardNow, so its clock keeps running.
	lobbySel int
	record   store.Record

	// Setup.
	setupSel setupField
	level    int
	tcIndex  int
	colour   colourChoice

	// The live match.
	matchID   string
	sub       *match.Subscriber
	engineSub *match.Subscriber
	snap      match.Snapshot
	haveSnap  bool
	seat      match.Seat
	flipped   bool
	input     input.State
	opponent  string
	thinking  bool
	tcLabel   string
	botCancel context.CancelFunc

	// Result.
	resultSel int

	// Profile.
	chromeIndex int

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
		screen:     scrTitle,
		level:      3,
		tcIndex:    0,
		colour:     colourWhite,
		record:     sess.Record,
		input:      input.New(28), // e4, the middle of the board
		reg:        hitbox.New(),
		matchID:    "",
		setupSel:   fieldLevel,
	}
	g.chromeIndex = chromeIndexOf(sess.Appearance.Chrome)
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

// handleKey dispatches a key press: overlays first, then the screen.
func (g *Game) handleKey(msg tea.KeyPressMsg) (tea.Model, tea.Cmd) {
	key := msg.String()

	if key == "ctrl+c" {
		g.quitting = true
		return g, tea.Quit
	}
	if g.overlay != ovNone {
		return g.handleOverlayKey(key)
	}

	switch g.screen {
	case scrTitle:
		g.screen = scrLobby
		return g, nil
	case scrLobby:
		return g.handleLobbyKey(key)
	case scrSetup:
		return g.handleSetupKey(key)
	case scrBoard:
		return g.handleBoardKey(msg, key)
	case scrResult:
		return g.handleResultKey(key)
	case scrArchive, scrProfile:
		return g.handleSimpleScreenKey(key)
	}
	return g, nil
}

func (g *Game) handleOverlayKey(key string) (tea.Model, tea.Cmd) {
	switch g.overlay {
	case ovResignConfirm:
		switch key {
		case "y", "Y":
			g.overlay = ovNone
			g.submit(match.IntentResign{})
		case "n", "N", "esc", "q":
			g.overlay = ovNone
		}
		return g, nil
	case ovDrawOffer:
		switch key {
		case "y", "Y":
			g.overlay = ovNone
			g.submit(match.IntentRespondDraw{Accept: true})
		case "n", "N", "esc":
			g.overlay = ovNone
			g.submit(match.IntentRespondDraw{Accept: false})
		}
		return g, nil
	case ovPromotion:
		// phase1/04's state machine owns the promotion choice; this overlay
		// only says what the keys are.
		return g.handleBoardKey(tea.KeyPressMsg{}, key)
	default:
		// Help, locked and error all dismiss on any key.
		g.overlay = ovNone
		return g, nil
	}
}

func (g *Game) handleLobbyKey(key string) (tea.Model, tea.Cmd) {
	items, actions := g.lobbyRows()
	switch key {
	case "up", "k":
		g.lobbySel = wrap(g.lobbySel-1, len(items))
	case "down", "j":
		g.lobbySel = wrap(g.lobbySel+1, len(items))
	case "q":
		g.quitting = true
		return g, tea.Quit
	case "?":
		g.overlay = ovHelp
	case "enter", " ":
		if g.lobbySel < 0 || g.lobbySel >= len(actions) {
			return g, nil
		}
		return g.doLobbyAction(actions[g.lobbySel])
	}
	return g, nil
}

func (g *Game) doLobbyAction(a lobbyAction) (tea.Model, tea.Cmd) {
	switch a {
	case actResume:
		if g.sub != nil && g.haveSnap {
			g.screen = scrBoard
		}
	case actPlayBot:
		g.screen = scrSetup
		g.setupSel = fieldLevel
	case actMultiplayer:
		// Not silently unselectable: a menu item that ignores you reads as a
		// bug. Phase 3 deletes this overlay and the Locked flag together.
		g.overlay = ovLocked
	case actArchive:
		g.screen = scrArchive
	case actProfile:
		g.screen = scrProfile
	case actQuit:
		g.quitting = true
		return g, tea.Quit
	}
	return g, nil
}

func (g *Game) handleSetupKey(key string) (tea.Model, tea.Cmd) {
	rows := g.setupRows()
	switch key {
	case "esc":
		g.screen = scrLobby
	case "q":
		g.quitting = true
		return g, tea.Quit
	case "?":
		g.overlay = ovHelp
	case "up", "k":
		g.setupSel = setupField(wrap(int(g.setupSel)-1, len(rows)))
	case "down", "j":
		g.setupSel = setupField(wrap(int(g.setupSel)+1, len(rows)))
	case "left", "h":
		g.cycleSetup(-1)
	case "right", "l":
		g.cycleSetup(1)
	case "enter", " ":
		if g.setupSel == fieldStart {
			return g, g.startMatchCmd()
		}
		g.cycleSetup(1)
	}
	return g, nil
}

func (g *Game) cycleSetup(d int) {
	switch g.setupSel {
	case fieldLevel:
		g.level = wrap(g.level-1+d, content.BotLevelCount) + 1
	case fieldTimeControl:
		g.tcIndex = wrap(g.tcIndex+d, len(g.deps.Content.TimeControls))
	case fieldColour:
		g.colour = colourChoice(wrap(int(g.colour)+d, 3))
	}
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
			g.overlay = ovHelp
			return g, nil
		case "f":
			g.flipped = !g.flipped
			return g, nil
		case "r":
			if !g.snap.Over() {
				g.overlay = ovResignConfirm
			}
			return g, nil
		case "d":
			if !g.snap.Over() {
				g.submit(match.IntentOfferDraw{})
			}
			return g, nil
		case "esc":
			// Leaving the board does not leave the match: the clock keeps
			// running and the lobby shows the resume card. Landing on RESUME
			// is the point — it is why they are looking at the lobby.
			g.screen = scrLobby
			g.lobbySel = 0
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
	g.overlay = ovNone
	if g.input.Mode == input.ModePromoting {
		g.overlay = ovPromotion
	}
	if submitted {
		g.play(mv)
	}
	return g, nil
}

func (g *Game) handleResultKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "up", "k":
		g.resultSel = wrap(g.resultSel-1, len(resultActions))
	case "down", "j":
		g.resultSel = wrap(g.resultSel+1, len(resultActions))
	case "?":
		g.overlay = ovHelp
	case "q":
		g.quitting = true
		return g, tea.Quit
	case "esc":
		g.leaveMatch()
		g.screen = scrLobby
	case "enter", " ":
		switch g.resultSel {
		case 0: // rematch, colours swapped
			swapped := colourBlack
			if g.seat == match.SeatBlack {
				swapped = colourWhite
			}
			g.colour = swapped
			g.leaveMatch()
			return g, g.startMatchCmd()
		case 1:
			g.leaveMatch()
			g.screen = scrArchive
		default:
			g.leaveMatch()
			g.screen = scrLobby
		}
	}
	return g, nil
}

func (g *Game) handleSimpleScreenKey(key string) (tea.Model, tea.Cmd) {
	if g.screen == scrProfile {
		switch key {
		case "left", "h":
			return g, g.cycleChrome(-1)
		case "right", "l", "enter", " ":
			return g, g.cycleChrome(1)
		}
	}
	switch key {
	case "q":
		g.quitting = true
		return g, tea.Quit
	case "?":
		g.overlay = ovHelp
	case "esc", "enter", " ", "backspace":
		g.screen = scrLobby
	}
	return g, nil
}

// cycleChrome changes the chrome theme now and remembers it for next time.
//
// Both halves come from the same keypress, and they are deliberately not
// coupled: the re-render is immediate because every screen from here on reads
// g.appearance, and the store write is fire-and-forget because blocking a
// keystroke on a database round trip for a cosmetic preference is worse than
// losing the preference.
//
// This is the existing Phase 2 single-control theme picker on the Profile
// screen; it changes only the chrome half of the appearance, which is why
// board and size stay exactly as they were resolved — redesign/02 keeps
// Chrome, Board and Size independently choosable in the store, but the
// full Chrome/Board/Size Profile UI arrives in redesign/04. Writing through
// SetAppearance (not the deprecated SetTheme) is what keeps this a
// production caller of the new atomic API rather than the old one.
func (g *Game) cycleChrome(d int) tea.Cmd {
	all := theme.ChromeAll()
	if len(all) == 0 {
		return nil
	}
	g.chromeIndex = wrap(g.chromeIndex+d, len(all))
	g.appearance.Chrome = all[g.chromeIndex]
	g.pref.Chrome = g.appearance.Chrome.Name

	pref := g.pref
	fp := g.sess.Identity.Fingerprint
	st := g.deps.Store
	log := g.deps.Log
	if st == nil || fp == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
		defer cancel()
		if err := st.SetAppearance(ctx, fp, pref); err != nil {
			log.Error("could not save appearance preference", "chrome", pref.Chrome, "error", err)
		}
		return nil
	}
}

func chromeIndexOf(t theme.ChromeTheme) int {
	for i, candidate := range theme.ChromeAll() {
		if candidate.Name == t.Name {
			return i
		}
	}
	return 0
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
	// people who are thinking.
	if g.screen == scrBoard && g.haveSnap && !g.snap.Over() {
		return false
	}
	return g.now().Sub(g.lastInput) >= g.deps.IdleTimeout
}

func (g *Game) showError(err error) {
	if err == nil {
		return
	}
	g.errText = err.Error()
	g.overlay = ovError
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

// View renders the current screen, with any overlay spliced over it.
func (g *Game) View() tea.View {
	w, h := g.termSize()
	g.reg.Clear()

	var body string
	switch g.screen {
	case scrTitle:
		body = view.RenderTitle(g.titleView(), g.appearance, w, h, g.reg)
	case scrLobby:
		body = view.RenderLobby(g.lobbyView(), g.appearance, w, h, g.reg)
	case scrSetup:
		body = view.RenderLobby(g.setupView(), g.appearance, w, h, g.reg)
	case scrBoard:
		body = view.RenderBoard(g.boardView(), g.appearance, w, h, g.reg)
	case scrResult:
		body = view.RenderLegacyResult(g.resultView(), g.appearance, w, h, g.reg)
	case scrArchive:
		body = view.RenderArchive(g.archiveView(), g.appearance, w, h, g.reg)
	case scrProfile:
		body = view.RenderLegacyProfile(g.profileView(), g.appearance, w, h, g.reg)
	}

	v := tea.NewView(g.compositeView(body))
	v.AltScreen = true
	v.WindowTitle = "GAMBIT"
	v.BackgroundColor = backgroundOf(g.appearance)
	return v
}

func (g *Game) titleView() view.TitleView {
	return view.TitleView{
		Version:  version.Version,
		Channel:  version.Channel,
		Tagline:  "Bots or humans. Real clocks.",
		Handle:   g.handle,
		Menu:     []view.MenuItem{{Label: "PRESS ANY KEY", Hint: "to begin"}},
		Selected: 0,
	}
}

func (g *Game) lobbyView() view.LobbyView {
	items, _ := g.lobbyRows()
	return view.LobbyView{
		Handle:   g.handle,
		Modes:    items,
		Selected: g.lobbySel,
		Resume:   g.resumeCardNow(),
	}
}

func (g *Game) setupView() view.LobbyView {
	return view.LobbyView{
		Handle:   g.handle,
		Modes:    g.setupRows(),
		Selected: int(g.setupSel),
	}
}

func (g *Game) boardView() view.BoardView {
	if !g.haveSnap {
		v := view.NewBoardView()
		v.Status = "CONNECTING…"
		v.Keybar = boardKeybar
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
		Offer:       g.offerText(),
		Keybar:      g.keybar(),
		NowMs:       g.nowMs(),
		Thinking:    g.thinking && g.snap.ToMove != g.seat.Color(),
	})
}

func (g *Game) offerText() string {
	if g.overlay == ovDrawOffer {
		return "DRAW OFFERED — [Y]ES / [N]O"
	}
	if g.snap.Offer != nil && g.snap.Offer.From == g.seat {
		return "DRAW OFFERED — WAITING"
	}
	return ""
}

func (g *Game) keybar() string {
	if g.input.Err != "" {
		return g.input.Err
	}
	if g.input.Mode == input.ModeTyping {
		return "TYPING: " + g.input.Buffer + "_   ENTER SUBMIT · ESC CANCEL"
	}
	return boardKeybar
}

func (g *Game) resultView() view.LegacyResultView {
	board := g.boardView()
	board.Keybar = "↑↓ SELECT · ENTER · ESC LOBBY"
	return view.LegacyResultView{
		Board:    board,
		Headline: resultHeadline(g.snap, g.seat),
		Detail:   resultDetail(g.snap),
		Record:   view.RecordLine{Wins: g.record.Wins, Losses: g.record.Losses, Draws: g.record.Draws},
		Actions:  resultActions,
		Selected: g.resultSel,
	}
}

func (g *Game) archiveView() view.ArchiveView {
	return view.ArchiveView{
		Rows:     nil,
		Selected: 0,
		Page:     1,
		Pages:    1,
		PGN: "The archive arrives in beta.\n\n" +
			"Finished games are already being kept — every match is stored as\n" +
			"its move list, so nothing needs migrating when the screen lands.\n\n" +
			"Press ESC to go back.",
	}
}

func (g *Game) profileView() view.LegacyProfileView {
	return view.LegacyProfileView{
		Handle: g.handle,
		Record: view.RecordLine{Wins: g.record.Wins, Losses: g.record.Losses, Draws: g.record.Draws},
		Stats:  g.profileRows(),
		Since:  "",
	}
}

// backgroundOf gives the terminal the chrome's own ground colour, so the
// frame does not sit on whatever the player's terminal happens to be.
// ASCII-only chrome themes deliberately get nothing: they are meant to
// inherit.
func backgroundOf(a theme.Appearance) color.Color {
	if a.ASCIIOnly() || a.Chrome.Bg == "" {
		return nil
	}
	return lipgloss.Color(string(a.Chrome.Bg))
}
