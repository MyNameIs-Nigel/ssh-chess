package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// One dialog state/dispatcher for every modal — help, confirmation,
// promotion, a locked explanation, an error or a setup chooser — replacing
// the Phase 2 ad hoc overlay enum (formerly overlay.go's ovHelp/
// ovResignConfirm/... and its own hand-rendered panel text). Every modal
// body is now a pure view.DialogView, and every action is a shared
// component.Control with a semantic id, dispatched through activateDialog —
// the same convergence dashboard.go's activate(id) already gives the
// dashboard.
//
// A draw offer is deliberately *not* one of these kinds: the doc's "Draw
// offers are not modal gameplay blockers" makes it an inline strip on the
// board (see assembleBoard's status chip and events.go's applyOffer) rather than a
// dialog that would steal input from a running clock.

// dialogKind is which modal, if any, currently owns input.
type dialogKind uint8

const (
	dialogNone dialogKind = iota
	dialogGameplayHelp
	dialogResign
	dialogPromotion
	// dialogLocked covers every honest "not available yet" explanation —
	// Multiplayer, Watch Live and Archive — differentiated by dialogState's
	// own Title/Body rather than by a separate Kind per subject, per the
	// doc's "Locked... remains specific: Multiplayer copy does not appear
	// for Watch or Archive" (the copy varies; the mechanism does not).
	dialogLocked
	dialogProblem
	dialogDisconnect
	// dialogChooser is Setup's Opponent/Time/Colour modal choice grid;
	// dialogState.Subject says which one.
	dialogChooser
)

// dialogState is the one modal state every screen composites over itself.
type dialogState struct {
	Kind    dialogKind
	Subject string // dialogChooser only: "opponent" | "time" | "colour"
	Focus   focus.State
	// Return is the focus to restore in whichever screen was current when
	// this dialog opened — closeDialog reconciles it against that screen's
	// own layout, so a control that disappeared underneath the dialog does
	// not crash the restore.
	Return focus.State
	Title  string
	Body   string
}

// openDialog opens kind with title/body and remembers ret as the focus to
// restore on close. Callers that need per-instance data beyond title/body
// (a chooser's Subject) set it on g.dialog immediately afterward.
func (g *Game) openDialog(kind dialogKind, title, body string, ret focus.State) {
	g.dialog = dialogState{Kind: kind, Title: title, Body: body, Return: ret}
	g.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: g.dialogDefaultFocus(kind)}
}

// dialogDefaultFocus is which action starts focused: Cancel for the two
// destructive confirmations (the doc's "Cancel is the default focus for
// Resign and Disconnect"), the first/primary action everywhere else.
func (g *Game) dialogDefaultFocus(kind dialogKind) focus.ID {
	switch kind {
	case dialogResign:
		return "dialog.cancel"
	case dialogDisconnect:
		return "dialog.cancel"
	case dialogPromotion:
		return "dialog.queen"
	}
	return "dialog.close"
}

// closeDialog clears the modal and restores focus to whichever screen was
// current when it opened.
func (g *Game) closeDialog() {
	ret := g.dialog.Return
	switch g.screen {
	case scrDashboard:
		if ret.Item != "" {
			g.dash.Focus = focus.Reconcile(ret, g.dashboardLayout())
		}
	case scrSetup:
		if ret.Item != "" {
			g.setup.Focus = focus.Reconcile(ret, g.setupLayout())
		}
	}
	g.dialog = dialogState{}
}

// openHelpDialog and openDisconnectDialog are the two dialogs reachable
// from more than one place (board's `?`/dashboard's `?`, and dashboard `q`/
// Help's Disconnect control/the archive-y footer button), so both routes
// converge on one builder rather than duplicating copy.
func (g *Game) openHelpDialog() {
	g.openDialog(dialogGameplayHelp, "GAMEPLAY HELP", g.helpBody(), g.currentFocusState())
}

func (g *Game) openDisconnectDialog() {
	body := "Disconnect from GAMBIT?"
	if g.resumeAvailable() {
		body = "Disconnect? This game and its clock will continue. You can resume with the same SSH key."
	}
	g.openDialog(dialogDisconnect, "DISCONNECT?", body, g.currentFocusState())
}

func (g *Game) currentFocusState() focus.State {
	switch g.screen {
	case scrDashboard:
		return g.dash.Focus
	case scrSetup:
		return g.setup.Focus
	}
	return focus.State{}
}

// helpBody is the Gameplay Help dialog's contents: cursor/mouse move entry,
// typed notation and the explicit "/" path, flip/draw/resign/lobby/help
// keys. It does not stop the clock — opening a dialog composites over the
// board; nothing here pauses it.
func (g *Game) helpBody() string {
	return "Arrows or the mouse move the cursor and pick a square. Enter or a click picks a piece up, " +
		"then puts it down. Type a move in algebraic notation (e4, Nf3, exd5, O-O) and press enter — " +
		"or press / first if the move starts with a letter arrows also use, like d4 or f3. " +
		"F flips the board. D offers a draw. R resigns. Esc leaves the board for the dashboard " +
		"without leaving the match — the clock keeps running."
}

// archiveHint is the archive control's one honest status line: how many
// finished games this session's record already carries, or that there are
// none yet. It never claims browsing is implemented.
func archiveHint(r store.Record) string {
	total := r.Wins + r.Losses + r.Draws
	if total == 0 {
		return "No finished games yet."
	}
	return fmt.Sprintf("%d finished game(s) recorded. Browsing arrives in a future release.", total)
}

// --- Keyboard ---------------------------------------------------------

// handleDialogKey dispatches every key while a dialog owns input. A modal
// owns arrows, Tab, Enter, Space and Escape until it closes; every other
// key either has a documented shortcut (y/n, or promotion's q/r/b/n) or is
// swallowed.
func (g *Game) handleDialogKey(key string) (tea.Model, tea.Cmd) {
	switch key {
	case "left", "h":
		g.dialog.Focus = focus.Move(g.dialog.Focus, g.dialogLayout(), focus.Left)
	case "right", "l":
		g.dialog.Focus = focus.Move(g.dialog.Focus, g.dialogLayout(), focus.Right)
	case "up", "k":
		g.dialog.Focus = focus.Move(g.dialog.Focus, g.dialogLayout(), focus.Up)
	case "down", "j":
		g.dialog.Focus = focus.Move(g.dialog.Focus, g.dialogLayout(), focus.Down)
	case "tab":
		g.dialog.Focus = g.dialogCycle(1)
	case "shift+tab":
		g.dialog.Focus = g.dialogCycle(-1)
	case "enter", " ":
		return g.activateDialog(g.dialog.Focus.Item)
	case "esc":
		return g.escapeDialog()
	default:
		return g.dialogShortcut(key)
	}
	return g, nil
}

// escapeDialog is Escape: the safe/cancel action, never the destructive
// one. Promotion is the one exception to "close the dialog" — it returns to
// Holding exactly as the board's own input state machine already does,
// because the player still has the pawn picked up.
func (g *Game) escapeDialog() (tea.Model, tea.Cmd) {
	if g.dialog.Kind == dialogPromotion {
		return g.handleBoardKey(tea.KeyPressMsg{}, "esc")
	}
	switch g.dialog.Kind {
	case dialogResign:
		return g.activateDialog("dialog.cancel")
	case dialogDisconnect:
		return g.activateDialog("dialog.cancel")
	case dialogChooser:
		g.closeDialog()
	default:
		g.closeDialog()
	}
	return g, nil
}

// dialogShortcut handles the single-key shortcuts each dialog kind
// documents, and — for the informational ones whose only action is Close —
// lets any other key dismiss it, matching Phase 2's ergonomics.
func (g *Game) dialogShortcut(key string) (tea.Model, tea.Cmd) {
	switch g.dialog.Kind {
	case dialogPromotion:
		return g.handleBoardKey(tea.KeyPressMsg{}, key)
	case dialogResign:
		switch key {
		case "y", "Y":
			return g.activateDialog("dialog.resign")
		case "n", "N":
			return g.activateDialog("dialog.cancel")
		}
	case dialogDisconnect:
		switch key {
		case "y", "Y":
			return g.activateDialog("dialog.disconnect")
		case "n", "N":
			return g.activateDialog("dialog.cancel")
		}
	case dialogGameplayHelp, dialogLocked, dialogProblem:
		return g.activateDialog("dialog.close")
	}
	return g, nil
}

// --- Dispatch -----------------------------------------------------------

// activateDialog is the one semantic dispatcher every dialog keyboard and
// mouse path funnels through — the doc's "every action is a shared
// component.Control with a semantic id."
func (g *Game) activateDialog(id focus.ID) (tea.Model, tea.Cmd) {
	if g.dialog.Kind == dialogChooser {
		return g.activateChooser(id)
	}
	switch id {
	case "dialog.close", "dialog.cancel":
		g.closeDialog()
	case "dialog.resign":
		g.closeDialog()
		g.submit(match.IntentResign{})
	case "dialog.disconnect":
		g.quitting = true
		return g, tea.Quit
	case "dialog.queen":
		return g.handleBoardKey(tea.KeyPressMsg{}, "q")
	case "dialog.rook":
		return g.handleBoardKey(tea.KeyPressMsg{}, "r")
	case "dialog.bishop":
		return g.handleBoardKey(tea.KeyPressMsg{}, "b")
	case "dialog.knight":
		return g.handleBoardKey(tea.KeyPressMsg{}, "n")
	}
	return g, nil
}

// dialogLayout is the open dialog's own focus geometry: a single row for
// every fixed dialog (Resign, Disconnect, Promotion, Help/Locked/Problem's
// lone Close), or the chooser's grid — chooserColumns applied to however
// many choices it has, exactly mirroring the Columns RenderDialog draws
// with, so keyboard navigation never disagrees with what is on screen.
func (g *Game) dialogLayout() focus.Layout {
	actions := g.dialogActionList()
	cols := len(actions)
	if g.dialog.Kind == dialogChooser {
		cols = chooserColumns(len(actions))
	}
	if cols < 1 {
		cols = 1
	}
	items := make([]focus.Item, len(actions))
	for i, c := range actions {
		items[i] = focus.Item{ID: c.ID, Region: focus.RegionDialog, Row: i / cols, Col: i % cols}
	}
	return focus.Layout{Items: items}
}

// dialogCycle is Tab/Shift+Tab: the next or previous action in the dialog's
// own action list, wrapping at either end — a plain index cycle rather than
// focus.Move, which never crosses out of the row/column it started in and
// so cannot wrap a multi-row chooser grid on its own.
func (g *Game) dialogCycle(d int) focus.State {
	actions := g.dialogActionList()
	if len(actions) == 0 {
		return g.dialog.Focus
	}
	idx := 0
	for i, a := range actions {
		if a.ID == g.dialog.Focus.Item {
			idx = i
			break
		}
	}
	return focus.State{Region: focus.RegionDialog, Item: actions[wrap(idx+d, len(actions))].ID}
}

// dialogActionList is the single source of truth for one dialog's action
// controls, shared by dialogView (what renders) and dialogLayout (what
// arrow keys navigate) so the two can never drift apart.
func (g *Game) dialogActionList() []component.Control {
	focused := g.dialog.Focus.Item
	action := func(id focus.ID, title string, variant component.Variant) component.Control {
		return component.Control{ID: id, Title: title, Variant: variant, Focused: id == focused}
	}
	switch g.dialog.Kind {
	case dialogChooser:
		return g.chooserActions()
	case dialogGameplayHelp, dialogLocked, dialogProblem:
		return []component.Control{action("dialog.close", "CLOSE", component.Ordinary)}
	case dialogResign:
		return []component.Control{
			action("dialog.cancel", "CANCEL", component.Ordinary),
			action("dialog.resign", "RESIGN", component.Danger),
		}
	case dialogDisconnect:
		return []component.Control{
			action("dialog.cancel", "CANCEL", component.Ordinary),
			action("dialog.disconnect", "DISCONNECT", component.Danger),
		}
	case dialogPromotion:
		return []component.Control{
			withShortcut(action("dialog.queen", "QUEEN", component.Primary), "q"),
			withShortcut(action("dialog.rook", "ROOK", component.Ordinary), "r"),
			withShortcut(action("dialog.bishop", "BISHOP", component.Ordinary), "b"),
			withShortcut(action("dialog.knight", "KNIGHT", component.Ordinary), "n"),
		}
	}
	return nil
}

func (g *Game) dialogVariant() component.Variant {
	switch g.dialog.Kind {
	case dialogResign, dialogDisconnect, dialogProblem:
		return component.Danger
	case dialogLocked:
		return component.Warning
	}
	return component.Ordinary
}

// dialogColumns is the Columns RenderDialog needs — only a chooser lays out
// as a grid.
func (g *Game) dialogColumns() int {
	if g.dialog.Kind != dialogChooser {
		return 0
	}
	return chooserColumns(len(g.dialogActionList()))
}

// dialogView builds the pure view.DialogView for whatever is currently
// open, or reports false when nothing is.
func (g *Game) dialogView() (view.DialogView, bool) {
	if g.dialog.Kind == dialogNone {
		return view.DialogView{}, false
	}
	title := g.dialog.Title
	body := g.dialog.Body
	if g.dialog.Kind == dialogGameplayHelp {
		body = g.rtt.String() + "\n" + body
	}
	if g.dialog.Kind == dialogChooser {
		body = ""
	}
	dv := view.DialogView{
		Title: title, Body: body, Variant: g.dialogVariant(),
		Actions: g.dialogActionList(), Columns: g.dialogColumns(),
	}
	if g.dialog.Kind == dialogPromotion {
		dv.Pieces = view.PromotionPieces(view.Color(g.seat.Color()))
		dv.ActionHeight = view.PromotionActionHeight
	}
	return dv, true
}

// --- Locked / archive dialog builders --------------------------------------

func multiplayerLockedBody() string {
	return "Multiplayer arrives in a future release. It will offer a quick match against the next available " +
		"player, a challenge you can send a specific opponent, and a friend code you can share " +
		"directly. None of that exists yet — this explains what is coming rather than pretending " +
		"the button does nothing."
}

func watchLockedBody() string {
	return "Watch Live arrives in a future release. Spectating another player's live game is a Phase 3 feature — " +
		"this explains what is coming rather than pretending the button does nothing."
}

func archiveInfoBody(r store.Record) string {
	return archiveHint(r) + " Finished games are already being kept — every match is stored as its " +
		"move list, so nothing needs migrating when the archive table, playback and PGN export land."
}

// --- Mouse ---------------------------------------------------------------

// dialogBoxIDs are the well-known static id prefixes a dialog's own action
// hitboxes always use — everything registered while a dialog is open, so a
// click can be told apart from a stale base-screen hitbox without the base
// screen having to know a dialog exists.
func isDialogBoxID(id string) bool {
	return strings.HasPrefix(id, "dialog.")
}

// withShortcut labels a control with the key that chooses it.
func withShortcut(c component.Control, key string) component.Control {
	c.Shortcut = key
	return c
}
