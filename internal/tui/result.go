package tui

import (
	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Result: the redesigned game-over screen's semantic actions —
// result.rematch, result.archive, result.dashboard — replacing the old
// index-based resultSel/resultActions menu.

// resultState is Result's own focus, restored to result.rematch every time
// a match finishes — "Focus begins on Rematch."
type resultState struct {
	Focus focus.State
}

var resultActionIDs = []focus.ID{"result.rematch", "result.archive", "result.dashboard"}

// resultLayout is a plain vertical list: the side panel a Result screen has
// room for (RECORD plus three action cards) never reaches the width a card
// grid would reflow to two columns at, even at the 120-column frame cap —
// see RenderResult's own comment for the arithmetic — so this never needs
// to mirror a responsive band the way dashboard/setup layouts do.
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

func (g *Game) handleResultKey(key string) (tea.Model, tea.Cmd) {
	g.result.Focus = focus.Reconcile(g.result.Focus, g.resultLayout())
	switch key {
	case "up", "k":
		g.result.Focus = focus.Move(g.result.Focus, g.resultLayout(), focus.Up)
	case "down", "j":
		g.result.Focus = focus.Move(g.result.Focus, g.resultLayout(), focus.Down)
	case "?":
		g.openDialog(dialogGameplayHelp, "GAMEPLAY HELP", g.helpBody(), focus.State{})
	case "q":
		g.quitting = true
		return g, tea.Quit
	case "esc":
		return g.activateResult("result.dashboard")
	case "enter", " ":
		return g.activateResult(g.result.Focus.Item)
	}
	return g, nil
}

// activateResult is the semantic dispatcher every result keyboard and mouse
// path funnels through.
func (g *Game) activateResult(id focus.ID) (tea.Model, tea.Cmd) {
	switch id {
	case "result.rematch":
		return g.rematch()
	case "result.archive":
		g.leaveMatch()
		g.screen = scrDashboard
		g.dash.Tab = tabGames
		g.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.archive"}
		g.rememberTabFocus()
	case "result.dashboard":
		g.leaveMatch()
		g.screen = scrDashboard
		g.dash.Tab = tabPlay
		g.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.playbot"}
		g.rememberTabFocus()
	}
	return g, nil
}

// rematch reuses the opponent level and time control of the game just played
// (not whatever setup holds, which for a resumed game is only its defaults) and
// swaps White/Black against the seat actually played — never another random roll, even if
// the original choice was RANDOM — then creates a fresh match through the
// normal path.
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
	g.leaveMatch()
	g.setup.Starting = true
	return g, g.startMatchCmd()
}

// --- View assembly ---------------------------------------------------------

func (g *Game) resultView() view.ResultView {
	focused := g.result.Focus.Item
	action := func(id focus.ID, title, desc string, variant component.Variant, locked bool) component.Control {
		return component.Control{
			ID: id, Title: title, Description: desc, Variant: variant, Locked: locked,
			Focused: id == focused,
		}
	}
	return view.ResultView{
		Board:    g.boardView(),
		Headline: resultHeadline(g.snap, g.seat),
		Detail:   resultDetail(g.snap),
		Record:   view.RecordLine{Wins: g.record.Wins, Losses: g.record.Losses, Draws: g.record.Draws},
		Actions: []component.Control{
			action("result.rematch", "REMATCH", "Same opponent and time, colours swapped.", component.Primary, false),
			action("result.archive", "ARCHIVE", "Archive browsing arrives in a future release.", component.Ordinary, true),
			action("result.dashboard", "DASHBOARD", "Back to Play.", component.Ordinary, false),
		},
	}
}
