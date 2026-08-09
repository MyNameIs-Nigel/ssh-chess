package sim

import "time"

// Rule 4 of docs/01-multiplayer-first-architecture.md: clocks are derived,
// never decremented.
//
// A clock that a ticker counts down is wrong four ways — it drifts, it stops
// when the process is busy, it cannot be persisted honestly, and the two
// players disagree about it. So the clock here is a pure function of two
// stored millisecond counts and the timestamp the current turn began at.
// Nothing in the codebase subtracts from WhiteMs or BlackMs except OnMove.

// NoFlagHorizon is what UntilFlag returns for an untimed game: long enough
// that the actor's flag timer will never fire, short enough to arm a
// time.Timer with.
const NoFlagHorizon = 100 * 365 * 24 * time.Hour

// TimeControl is one time-control preset, as chosen on the lobby screen.
//
// ID is the stable key persisted in matches.time_control and defined in
// data/timecontrols.toml; the engine itself only reads the millisecond fields.
type TimeControl struct {
	ID          string
	InitialMs   int64
	IncrementMs int64
	Untimed     bool
}

// Clock is the authoritative time state of a match.
//
// WhiteMs and BlackMs are what each side had left *as of* TurnStartedAtMs.
// The side to move has been spending since then; the other side has not.
type Clock struct {
	InitialMs       int64
	IncrementMs     int64
	WhiteMs         int64
	BlackMs         int64
	TurnStartedAtMs int64
	Untimed         bool
}

// NewClock starts a time control running at startedAtMs.
func NewClock(tc TimeControl, startedAtMs int64) Clock {
	return Clock{
		InitialMs:       tc.InitialMs,
		IncrementMs:     tc.IncrementMs,
		WhiteMs:         tc.InitialMs,
		BlackMs:         tc.InitialMs,
		TurnStartedAtMs: startedAtMs,
		Untimed:         tc.Untimed,
	}
}

// Remaining is what each side has left at nowMs. Only the side to move is
// spending, and neither total ever goes below zero — letting one go negative
// makes the display and the flag check disagree about a game that ended 30 ms
// ago.
func Remaining(c Clock, toMove Color, nowMs int64) (whiteMs, blackMs int64) {
	if c.Untimed {
		return c.InitialMs, c.InitialMs
	}
	elapsed := nowMs - c.TurnStartedAtMs
	if elapsed < 0 {
		elapsed = 0
	}
	whiteMs, blackMs = c.WhiteMs, c.BlackMs
	if toMove == White {
		whiteMs = clampZero(whiteMs - elapsed)
	} else {
		blackMs = clampZero(blackMs - elapsed)
	}
	return whiteMs, blackMs
}

// Flagged reports whether the side to move has run out of time. Only the side
// to move can flag: the other side's clock is not running.
func Flagged(c Clock, toMove Color, nowMs int64) (Color, bool) {
	if c.Untimed {
		return toMove, false
	}
	whiteMs, blackMs := Remaining(c, toMove, nowMs)
	if toMove == White && whiteMs <= 0 {
		return White, true
	}
	if toMove == Black && blackMs <= 0 {
		return Black, true
	}
	return toMove, false
}

// OnMove settles the clock after `moved` has played at nowMs: deduct what they
// spent, add the increment, and restart the turn timer for their opponent.
func OnMove(c Clock, moved Color, nowMs int64) Clock {
	if c.Untimed {
		c.TurnStartedAtMs = nowMs
		return c
	}
	elapsed := nowMs - c.TurnStartedAtMs
	if elapsed < 0 {
		elapsed = 0
	}
	if moved == White {
		c.WhiteMs = clampZero(c.WhiteMs-elapsed) + c.IncrementMs
	} else {
		c.BlackMs = clampZero(c.BlackMs-elapsed) + c.IncrementMs
	}
	c.TurnStartedAtMs = nowMs
	return c
}

// UntilFlag is how long the actor's single flag timer should be armed for.
//
// The actor re-derives the clock when the timer fires rather than trusting it,
// so an early wake-up is harmless and a late one only delays the flag.
func UntilFlag(c Clock, toMove Color, nowMs int64) time.Duration {
	if c.Untimed {
		return NoFlagHorizon
	}
	whiteMs, blackMs := Remaining(c, toMove, nowMs)
	left := whiteMs
	if toMove == Black {
		left = blackMs
	}
	if left <= 0 {
		return 0
	}
	return time.Duration(left) * time.Millisecond
}

// CreditDowntime shifts the turn's start forward by the time the process was
// not running, so a redeploy costs the player on move nothing.
//
// Wall time they spent disconnected while the server was up still counts
// against them, which is the intended rule
// (docs/01-multiplayer-first-architecture.md, "Downtime is credited back").
func CreditDowntime(c Clock, downMs int64) Clock {
	if downMs <= 0 {
		return c
	}
	c.TurnStartedAtMs += downMs
	return c
}

func clampZero(v int64) int64 {
	if v < 0 {
		return 0
	}
	return v
}
