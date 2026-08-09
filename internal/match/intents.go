package match

import (
	"errors"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// Intent is something a subscriber wants to do. The set is closed, and every
// one of them is validated on the actor goroutine against authoritative state
// — never against whatever the submitter believed was true.
type Intent interface{ isIntent() }

// IntentMove plays a move.
type IntentMove struct{ Move sim.Move }

// IntentResign gives up. It takes effect immediately and needs no
// confirmation here; phase2/05 puts the "are you sure" in the UI, which is
// where it belongs.
type IntentResign struct{}

// IntentOfferDraw offers a draw.
type IntentOfferDraw struct{}

// IntentRespondDraw accepts or declines the outstanding offer.
type IntentRespondDraw struct{ Accept bool }

// ClaimKind is which claimable draw is being claimed.
type ClaimKind uint8

// The two claimable draws. Both also end the game automatically at a higher
// threshold, which internal/sim decides; these are the claims below it.
const (
	ClaimThreefold ClaimKind = iota
	ClaimFiftyMove
)

func (k ClaimKind) String() string {
	if k == ClaimFiftyMove {
		return "fifty-move"
	}
	return "threefold"
}

// IntentClaimDraw claims a draw by repetition or by the fifty-move rule.
type IntentClaimDraw struct{ Kind ClaimKind }

// IntentRematch offers, or accepts, a rematch.
type IntentRematch struct{}

func (IntentMove) isIntent()        {}
func (IntentResign) isIntent()      {}
func (IntentOfferDraw) isIntent()   {}
func (IntentRespondDraw) isIntent() {}
func (IntentClaimDraw) isIntent()   {}
func (IntentRematch) isIntent()     {}

// Errors a Submit can return. They are sentinels so a caller can branch
// without matching on message text, and they are worded for a player because
// phase2/05 shows several of them verbatim.
var (
	// ErrNotAPlayer means a spectator tried to act.
	ErrNotAPlayer = errors.New("match: spectators cannot act")
	// ErrNotYourTurn means it is the other side's move.
	ErrNotYourTurn = errors.New("match: not your turn")
	// ErrIllegalMove wraps internal/sim's reason.
	ErrIllegalMove = errors.New("match: illegal move")
	// ErrMatchOver means the game already has a result.
	ErrMatchOver = errors.New("match: already finished")
	// ErrMatchLive means the opposite: the game is still going, and whatever
	// was asked only makes sense once it is not.
	ErrMatchLive = errors.New("match: still in progress")
	// ErrMatchClosed means the actor is gone: the subscriber is detached, or
	// the match was retired.
	ErrMatchClosed = errors.New("match: no longer running")
	// ErrShuttingDown means the manager is flushing for a restart. Attaches
	// get this while the SSH listener is still up, so a player is told rather
	// than dropped.
	ErrShuttingDown = errors.New("match: the server is restarting")
	// ErrNoOffer means there is nothing to respond to.
	ErrNoOffer = errors.New("match: no offer outstanding")
	// ErrOfferOutstanding means one offer is already on the table. Only one
	// may be.
	ErrOfferOutstanding = errors.New("match: an offer is already outstanding")
	// ErrOfferTooSoon rate-limits draw offers. Repeated offers are a nuisance
	// vector, and the limit is per player per ten plies.
	ErrOfferTooSoon = errors.New("match: you have offered too recently")
	// ErrNotClaimable means the position does not support the claimed draw.
	ErrNotClaimable = errors.New("match: that draw cannot be claimed yet")
	// ErrUnknownIntent guards the closed set. Reaching it means someone added
	// an Intent and did not teach the actor about it.
	ErrUnknownIntent = errors.New("match: unknown intent")
	// ErrNotFound means no such match.
	ErrNotFound = errors.New("match: no such match")
	// ErrNotWatchable means the match is private, or has as many spectators as
	// CHESS_MAX_SPECTATORS allows.
	ErrNotWatchable = errors.New("match: not watchable")
	// ErrSeatTaken means the fingerprint holds neither seat in this match.
	ErrSeatTaken = errors.New("match: you are not a player in this match")
)

// offerCooldownPlies is how long a player must wait between draw offers.
const offerCooldownPlies = 10
