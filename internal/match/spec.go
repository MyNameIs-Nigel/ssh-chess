package match

import (
	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// Seat is one of the two sides of the board.
type Seat uint8

// The two seats.
const (
	SeatWhite Seat = iota
	SeatBlack
)

// Color is the side of the board this seat plays.
func (s Seat) Color() sim.Color {
	if s == SeatBlack {
		return sim.Black
	}
	return sim.White
}

func (s Seat) String() string { return s.Color().String() }

// SeatFor is the seat that plays a colour.
func SeatFor(c sim.Color) Seat {
	if c == sim.Black {
		return SeatBlack
	}
	return SeatWhite
}

// Role is what a subscriber is entitled to do. It is the only thing the actor
// knows about who is attached: whether their intents are accepted, and for
// which side. Everything else about a participant — human, engine, watching
// from a phone — is invisible here, on purpose
// (docs/01-multiplayer-first-architecture.md, Rule 1).
type Role uint8

// The three roles.
const (
	RoleWhite Role = iota
	RoleBlack
	RoleSpectator
)

// Seat is the seat this role occupies, and whether it occupies one at all.
func (r Role) Seat() (Seat, bool) {
	switch r {
	case RoleWhite:
		return SeatWhite, true
	case RoleBlack:
		return SeatBlack, true
	}
	return 0, false
}

// RoleFor is the seat-holding role for a seat.
func RoleFor(s Seat) Role {
	if s == SeatBlack {
		return RoleBlack
	}
	return RoleWhite
}

func (r Role) String() string {
	switch r {
	case RoleWhite:
		return "white"
	case RoleBlack:
		return "black"
	}
	return "spectator"
}

// EngineSpec describes a seat driven by the game's own engine rather than by
// a person: which of the bot strength levels holds it.
//
// The actor never reads this. It exists so Create can record the seat in the
// matches table (white_bot / black_bot) and so phase2/03 knows what to start
// a driver at. Nothing in this package branches on whether a seat has one.
type EngineSpec struct {
	Level int // 1-6
}

// Occupant is who holds a seat. Exactly one of the two fields is set: a
// fingerprint for a person, or an EngineSpec for the game's own engine.
type Occupant struct {
	Fingerprint string
	Engine      *EngineSpec
}

// level is the strength level to record for this seat, 0 for a person. This
// is a persistence detail, not a branch in move handling.
func (o Occupant) level() int {
	if o.Engine == nil {
		return 0
	}
	return o.Engine.Level
}

// Spec describes a match to create.
type Spec struct {
	White, Black Occupant
	TimeControl  sim.TimeControl
	// Private keeps the match off the watchable list. Challenge matches
	// default to true (phase3/01).
	Private bool
}

// Listing is one live match as the watch list sees it. It exists in phase 2,
// unused, so that phase3/03 adds a screen rather than an actor concept.
type Listing struct {
	ID           string
	WhiteFP      string
	BlackFP      string
	WhiteLevel   int
	BlackLevel   int
	TimeControl  string
	Ply          int
	ToMove       sim.Color
	Spectators   int
	Private      bool
	StartedAtSec int64
}

// simTimeControl converts a loaded content preset into the engine's form.
//
// The conversion lives here rather than in internal/content because the
// engine is meant to stay standalone: internal/sim imports six standard-
// library packages and nothing else, and a test enforces it.
func simTimeControl(tc content.TimeControl) sim.TimeControl {
	return sim.TimeControl{
		ID:          tc.ID,
		InitialMs:   tc.InitialMs,
		IncrementMs: tc.IncrementMs,
		Untimed:     tc.Untimed,
	}
}
