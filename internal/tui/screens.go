package tui

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// screen is which page the player is on.
type screen int

// The screens. They match the six the gallery renders, plus setup — which is
// drawn with the lobby's renderer rather than one of its own, because a
// three-row chooser is a menu and phase1/02 already draws menus.
const (
	scrTitle screen = iota
	scrLobby
	scrSetup
	scrBoard
	scrResult
	scrArchive
	scrProfile
)

// multiplayerLocked is the one constant phase 3 flips.
//
// Everything about the locked state hangs off it: the menu item's Locked flag,
// its note, and the overlay. Unlocking multiplayer is meant to be a one-line
// diff here plus deleting ovLocked, and nothing else on the lobby screen.
const multiplayerLocked = true

// lobbyAction is what selecting a lobby row does.
type lobbyAction int

const (
	actResume lobbyAction = iota
	actPlayBot
	actMultiplayer
	actArchive
	actProfile
	actQuit
)

// lobbyRows builds the lobby menu and the parallel action list.
//
// The resume card is first when it exists, and it is the loudest thing on the
// screen. A player who wandered off mid-game has a clock running; burying that
// would be a real harm rather than a cosmetic one.
func (g *Game) lobbyRows() ([]view.MenuItem, []lobbyAction) {
	var (
		items   []view.MenuItem
		actions []lobbyAction
	)
	if card := g.resumeCardNow(); card != nil {
		hint := fmt.Sprintf("vs %s · %s · move %d", card.Opponent, card.TimeControl, card.Move)
		if card.YourMove {
			hint += " · your move"
		}
		items = append(items, view.MenuItem{Label: "RESUME", Hint: hint})
		actions = append(actions, actResume)
	}
	items = append(items,
		view.MenuItem{Label: "PLAY A BOT", Hint: "Six strengths, five time controls"},
		view.MenuItem{
			Label:    "MULTIPLAYER",
			Locked:   multiplayerLocked,
			LockNote: "Arrives in beta",
		},
		view.MenuItem{Label: "ARCHIVE", Hint: g.archiveHint()},
		view.MenuItem{Label: "PROFILE"},
		view.MenuItem{Label: "QUIT", Hint: "disconnect"},
	)
	actions = append(actions, actPlayBot, actMultiplayer, actArchive, actProfile, actQuit)
	return items, actions
}

func (g *Game) archiveHint() string {
	total := g.record.Wins + g.record.Losses + g.record.Draws
	if total == 0 {
		return "no finished games yet"
	}
	return fmt.Sprintf("%d games", total)
}

// setupField is which row of the setup screen is selected.
type setupField int

const (
	fieldLevel setupField = iota
	fieldTimeControl
	fieldColour
	fieldStart
)

// colourChoice is which side the player asked for.
type colourChoice int

const (
	colourWhite colourChoice = iota
	colourBlack
	colourRandom
)

func (c colourChoice) String() string {
	switch c {
	case colourBlack:
		return "BLACK"
	case colourRandom:
		return "RANDOM"
	}
	return "WHITE"
}

// setupRows renders the setup screen as a menu: three choosers and a start
// row, each showing its current value.
func (g *Game) setupRows() []view.MenuItem {
	level := g.levelOrDefault()
	tc := g.timeControlOrDefault()
	return []view.MenuItem{
		{Label: "OPPONENT", Hint: fmt.Sprintf("%s   %s", level.Label(), levelBlurb(level.ID))},
		{Label: "TIME", Hint: tc.Label},
		{Label: "COLOUR", Hint: g.colour.String()},
		{Label: "START", Hint: "◂ ▸ change · ENTER start · ESC back"},
	}
}

// levelBlurb is the one-line description of an opponent, from phase2/03's
// table. It is here rather than in the TOML because it is UI copy, and the
// TOML is balance data an operator retunes.
func levelBlurb(id int) string {
	switch id {
	case 1:
		return "hangs pieces"
	case 2:
		return "punishes free material"
	case 3:
		return "has a plan, occasionally a bad one"
	case 4:
		return "solid club player"
	case 5:
		return "you will need to be good"
	case 6:
		return "no"
	}
	return ""
}

func (g *Game) levelOrDefault() content.BotLevel {
	if lv, ok := g.deps.Content.BotLevel(g.level); ok {
		return lv
	}
	if len(g.deps.Content.BotLevels) > 0 {
		return g.deps.Content.BotLevels[0]
	}
	return content.BotLevel{ID: 1, Name: "PAWN", NativeDepth: 1}
}

func (g *Game) timeControlOrDefault() content.TimeControl {
	all := g.deps.Content.TimeControls
	if len(all) == 0 {
		return content.TimeControl{ID: "untimed", Label: "UNTIMED", Untimed: true}
	}
	if g.tcIndex < 0 || g.tcIndex >= len(all) {
		return all[0]
	}
	return all[g.tcIndex]
}

// seatFor resolves the chosen colour into a seat, using the game's own seeded
// picker for RANDOM so a test can pin it.
func (g *Game) seatFor(c colourChoice) sim.Color {
	switch c {
	case colourBlack:
		return sim.Black
	case colourRandom:
		if g.deps.CoinFlip != nil && g.deps.CoinFlip() {
			return sim.Black
		}
		return sim.White
	}
	return sim.White
}

// resultActions are the buttons under a finished game.
var resultActions = []view.MenuItem{
	{Label: "REMATCH", Hint: "same opponent, colours swapped"},
	{Label: "ARCHIVE", Hint: "arrives in beta"},
	{Label: "LOBBY"},
}

// profileRows are the profile screen's stat lines. THEME is the only
// interactive one; the arrows either side are the affordance, since
// view.ProfileView has no selection of its own to highlight.
func (g *Game) profileRows() []view.StatLine {
	total := g.record.Wins + g.record.Losses + g.record.Draws
	return []view.StatLine{
		{Label: "GAMES", Value: fmt.Sprintf("%d", total)},
		{Label: "WINS", Value: fmt.Sprintf("%d", g.record.Wins)},
		{Label: "LOSSES", Value: fmt.Sprintf("%d", g.record.Losses)},
		{Label: "DRAWS", Value: fmt.Sprintf("%d", g.record.Draws)},
		{Label: "THEME", Value: "◂ " + g.appearance.Chrome.Name + " ▸"},
	}
}

// boardKeybar is the key hint line under the board.
const boardKeybar = "↑↓←→ MOVE · ENTER PICK UP · TYPE NOTATION · F FLIP · D DRAW · R RESIGN · ESC LOBBY · ? HELP"
