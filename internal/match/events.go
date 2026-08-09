package match

import "github.com/mynameis-nigel/ssh-chess/internal/sim"

// Event is something that happened in a match. The set is closed: a consumer
// that handles all six handles everything the actor will ever say.
//
// Every consumer of Events() must do two things, and getting either wrong is
// the difference between a working client and a silently broken one:
//
//  1. Re-arm its read after each event. The Bubble Tea model returns
//     g.waitEvent() from its update; an engine driver loops. This is the one
//     line that differs from ssh-farm's waitKick, which deliberately does not
//     re-arm because a kick happens at most once.
//  2. Treat EventSync as a replacement, never an increment. It arrives on
//     attach, and again whenever a subscriber fell behind and was resynced;
//     applying it as a delta would corrupt a position that is otherwise fine.
type Event interface{ isEvent() }

// EventSync is a full authoritative frame: throw away what you had and take
// this. It is the first event every subscriber receives, so a consumer needs
// no separate priming step and its event loop is the only code path it has.
type EventSync struct{ Snap Snapshot }

// EventMove is a move that was played, with the SAN it renders as in the
// position it was played from, and the frame that resulted.
type EventMove struct {
	Move sim.Move
	SAN  string
	Snap Snapshot
}

// EventClock is a derived clock reading. The actor pushes one on every
// autosave tick so a client's digits stay honest without it ever recomputing
// remaining time against its own idea of now.
type EventClock struct {
	WhiteMs, BlackMs int64
	ToMove           sim.Color
}

// EventPresence says a seat was taken or vacated. A vacated seat does not
// pause the match and does not stop the clock — that is the whole disconnect
// policy (docs/01-multiplayer-first-architecture.md).
type EventPresence struct {
	Seat      Seat
	Connected bool
}

// EventOffer says a draw or rematch offer went up or came down.
type EventOffer struct {
	Kind   OfferKind
	From   Seat
	Active bool
}

// EventResult is the last event a subscriber receives before its channel
// closes.
type EventResult struct {
	Result      sim.Result
	Termination sim.Termination
	Snap        Snapshot
}

func (EventSync) isEvent()     {}
func (EventMove) isEvent()     {}
func (EventClock) isEvent()    {}
func (EventPresence) isEvent() {}
func (EventOffer) isEvent()    {}
func (EventResult) isEvent()   {}
