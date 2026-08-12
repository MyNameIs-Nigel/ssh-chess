package tui

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// screen is which page the player is on.
type screen int

// The four genuinely distinct interaction contexts. redesign/04 replaces the
// old six-screen menu matrix (title/lobby/archive/profile were four separate
// screens with their own parallel menu state) with one dashboard screen that
// owns four tabs — PLAY, GAMES, PROFILE, HELP — as content, not navigation
// destinations. See dashboard.go for the tab/focus state that lives beside
// this enum.
const (
	scrDashboard screen = iota
	scrSetup
	scrBoard
	scrResult
)

// multiplayerLocked is the one constant phase 3 flips.
//
// Everything about the locked state hangs off it: the Play page's
// Multiplayer control and its explanation overlay. Unlocking multiplayer is
// meant to be a one-line diff here plus deleting ovLocked, and nothing else
// on the dashboard.
const multiplayerLocked = true

// watchLocked is Games' analogous constant, flipped independently by
// phase3/03 — watching arrives on a different task than seating a second
// human, so the two must not share one flag.
const watchLocked = true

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
//
// This is still the Phase 2 selection-based setup screen — redesign/05 owns
// its boxed-choice conversion. redesign/04 only removes the row-menu state
// setup used to reach *from* (the old lobby); nothing about setup's own
// internals changes here.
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
	{Label: "DASHBOARD"},
}

// boardKeybar is the key hint line under the board.
const boardKeybar = "↑↓←→ MOVE · ENTER PICK UP · TYPE NOTATION · F FLIP · D DRAW · R RESIGN · ESC PLAY · ? HELP"
