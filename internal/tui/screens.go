package tui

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
// Multiplayer control and its explanation dialog. Unlocking multiplayer is
// meant to be a one-line diff here plus deleting the dialogLocked path for
// it, and nothing else on the dashboard.
const multiplayerLocked = true

// watchLocked is Games' analogous constant, flipped independently by
// phase3/03 — watching arrives on a different task than seating a second
// human, so the two must not share one flag.
const watchLocked = true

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

func (c colourChoice) id() string {
	switch c {
	case colourBlack:
		return "black"
	case colourRandom:
		return "random"
	}
	return "white"
}

// boardKeybar is the key hint line under the board.
const boardKeybar = "↑↓←→ MOVE · ENTER PICK UP · TYPE NOTATION · F FLIP · D DRAW · R RESIGN · ESC PLAY · ? HELP"
