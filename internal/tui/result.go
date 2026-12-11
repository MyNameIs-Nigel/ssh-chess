package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Result: the game-over screen's semantic actions — result.rematch, result.new
// and result.dashboard — each a card with a single-key shortcut: r, n and esc.

// resultState is Result's own focus, restored to result.rematch every time
// a match finishes — "Focus begins on Rematch."
type resultState struct {
	Focus focus.State
}

var resultActionIDs = []focus.ID{"result.rematch", "result.new", "result.dashboard"}

// resultLayout is a plain vertical list: the three action cards stand in one
// column beside the board at every size the screen is drawn at, so up and down
// walk them and there is no responsive band to mirror.
func (g *Game) resultLayout() focus.Layout {
	items := make([]focus.Item, len(resultActionIDs))
	for i, id := range resultActionIDs {
		items[i] = focus.Item{ID: id, Region: focus.RegionContent, Row: i, Col: 0}
	}
	return focus.Layout{Items: items}
}

func (g *Game) initResult() {
	g.result.Focus = focus.State{Region: focus.RegionContent, Item: "result.rematch"}
}

// handleResultKey is a key on the game-over screen: the three shortcuts, the
// arrows and enter, and the keys every screen answers.
func (g *Game) handleResultKey(key string) (tea.Model, tea.Cmd) {
	g.result.Focus = focus.Reconcile(g.result.Focus, g.resultLayout())
	switch key {
	case "up", "k":
		g.result.Focus = focus.Move(g.result.Focus, g.resultLayout(), focus.Up)
	case "down", "j":
		g.result.Focus = focus.Move(g.result.Focus, g.resultLayout(), focus.Down)
	case "r":
		return g.activateResult("result.rematch")
	case "n":
		return g.activateResult("result.new")
	case "esc":
		return g.activateResult("result.dashboard")
	case "?":
		g.openHelpDialog()
	case "q":
		g.quitting = true
		return g, tea.Quit
	case "enter", " ":
		return g.activateResult(g.result.Focus.Item)
	}
	return g, nil
}

// activateResult is the semantic dispatcher every result keyboard and mouse
// path funnels through. While a rematch is being created every action is a
// no-op: it is one match, however many times r is pressed or the card clicked.
func (g *Game) activateResult(id focus.ID) (tea.Model, tea.Cmd) {
	if g.setup.Starting {
		return g, nil
	}
	switch id {
	case "result.rematch":
		return g.rematch()
	case "result.new":
		g.newGameAfterResult()
	case "result.dashboard":
		g.leaveMatch()
		g.screen = scrDashboard
		g.dash.Tab = tabPlay
		g.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.playbot"}
		g.rememberTabFocus()
	}
	return g, nil
}

// newGameAfterResult opens setup with the opponent and time control just played
// chosen, so playing another is one key and changing either is one more. The side
// is whatever setup already held: a new game is not a rematch.
func (g *Game) newGameAfterResult() {
	level, tc := g.matchLevelID, g.matchTCID
	g.leaveMatch()
	if tc != "" && g.hasTimeControl(tc) {
		g.setup.TimeControlID = tc
	}
	g.openSetup("content.playbot", level)
}

// rematch reuses the opponent level and time control of the game just played
// (not whatever setup holds, which for a resumed game is only its defaults) and
// swaps White/Black against the seat actually played — never another random roll, even if
// the original choice was RANDOM — then creates a fresh match through the
// normal path.
//
// The finished game stays on screen until the new one has been created: matchStarted
// detaches it then, so a rematch that fails leaves the result it came from, with
// the problem on top of it, rather than an empty board.
func (g *Game) rematch() (tea.Model, tea.Cmd) {
	swapped := colourBlack
	if g.seat == match.SeatBlack {
		swapped = colourWhite
	}
	g.setup.Colour = swapped
	if g.matchLevelID != 0 {
		g.setup.OpponentID = g.matchLevelID
	}
	if g.matchTCID != "" {
		g.setup.TimeControlID = g.matchTCID
	}
	g.reconcileSetup()
	g.setup.Starting = true
	return g, g.startMatchCmd()
}

// --- View assembly ---------------------------------------------------------

// resultView builds the game-over screen from the finished snapshot.
func (g *Game) resultView() view.ResultView {
	opponent := "Opponent"
	if g.matchLevelID != 0 {
		opponent = fmt.Sprintf("%s · level %d", capitalWord(g.opponent), g.matchLevelID)
	}
	rv := assembleResult(g.snap, resultOpts{
		Seat:         g.seat,
		Board:        g.boardView(),
		Opponent:     opponent,
		OpponentName: capitalWord(g.opponent),
		TimeControl:  strings.ToLower(g.tcLabel),
		NowMs:        g.nowMs(),
		Record:       view.RecordLine{Wins: g.record.Wins, Losses: g.record.Losses, Draws: g.record.Draws},
	})
	focused := g.result.Focus.Item
	rv.Actions = []component.Control{
		{ID: "result.rematch", Title: "REMATCH", Description: "colours swapped, same bot and clock", Shortcut: "r", Variant: component.Primary},
		{ID: "result.new", Title: "NEW GAME", Description: "pick another bot, or another clock", Shortcut: "n"},
		{ID: "result.dashboard", Title: "BACK TO PLAY", Shortcut: "esc"},
	}
	for i := range rv.Actions {
		rv.Actions[i].Focused = rv.Actions[i].ID == focused
	}
	rv.Hints = []component.KeyHint{
		{Key: "↑↓", Label: "choose"}, {Key: "enter", Label: "select"}, {Key: "r", Label: "rematch"},
		{Key: "n", Label: "new game"}, {Key: "esc", Label: "play"}, {Key: "?", Label: "help"},
	}
	return rv
}
