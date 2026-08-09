package match

import "github.com/mynameis-nigel/ssh-chess/internal/sim"

// OfferKind is what one player has offered the other.
type OfferKind uint8

// The two offers.
const (
	OfferDraw OfferKind = iota
	OfferRematch
)

func (k OfferKind) String() string {
	if k == OfferRematch {
		return "rematch"
	}
	return "draw"
}

// OfferState is an outstanding offer.
//
// Ply is the ply it was made on, and it is the whole of the staleness rule:
// an offer made before a move cannot be accepted after it, because the
// position the offer was about no longer exists.
type OfferState struct {
	Kind OfferKind
	From Seat
	Ply  int
}

// Snapshot is a complete, self-contained frame of a match: everything a
// consumer needs to draw the screen, with nothing left to derive.
//
// WhiteMs and BlackMs are already derived, as of AsOfMs. A consumer that
// recomputes them from Clock against its own time.Now() will disagree with the
// server by the network delay, which is precisely the class of bug that makes
// a clock feel untrustworthy. Read the numbers; do not recompute them.
//
// The slices are copies. The actor hands snapshots to strangers and cannot
// have them writing into its move list.
type Snapshot struct {
	ID          string
	Position    sim.Position
	Moves       []sim.Move
	SAN         []string
	Clock       sim.Clock
	ToMove      sim.Color
	WhiteMs     int64
	BlackMs     int64
	Result      sim.Result
	Termination sim.Termination
	Presence    [2]bool
	Offer       *OfferState
	Spectators  int
	AsOfMs      int64
}

// Over reports whether the match has finished.
func (s Snapshot) Over() bool {
	return s.Result != sim.ResultOngoing || s.Termination != sim.TerminationNone
}

// Ply is how many moves have been played.
func (s Snapshot) Ply() int { return len(s.Moves) }

// RemainingFor is the derived clock for one colour.
func (s Snapshot) RemainingFor(c sim.Color) int64 {
	if c == sim.Black {
		return s.BlackMs
	}
	return s.WhiteMs
}

// snapshot builds a frame. Runs on the actor goroutine.
func (a *actor) snapshot(nowMs int64) Snapshot {
	whiteMs, blackMs := sim.Remaining(a.game.Clock, a.game.Position.ToMove, nowMs)

	moves := make([]sim.Move, len(a.game.Moves))
	copy(moves, a.game.Moves)

	var offer *OfferState
	if a.offer != nil {
		copied := *a.offer
		offer = &copied
	}

	return Snapshot{
		ID:          a.id,
		Position:    a.game.Position,
		Moves:       moves,
		SAN:         sim.SANList(a.game),
		Clock:       a.game.Clock,
		ToMove:      a.game.Position.ToMove,
		WhiteMs:     whiteMs,
		BlackMs:     blackMs,
		Result:      a.result,
		Termination: a.termination,
		Presence:    [2]bool{a.seats[SeatWhite] != nil, a.seats[SeatBlack] != nil},
		Offer:       offer,
		Spectators:  a.spectatorCount(),
		AsOfMs:      nowMs,
	}
}
