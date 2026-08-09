package match

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

// persistTimeout bounds one autosave write. A slow disk must not wedge a live
// game; the write is retried on the next tick.
const persistTimeout = 10 * time.Second

// actor owns one match. Every field below the mailbox is touched only from the
// run goroutine, which makes the actor the single writer of its own state and
// "who mutated this?" a question nobody has to answer.
//
// The shape is ssh-farm's (internal/game/actor.go): an unbuffered chan func()
// mailbox, a synchronous do() rendezvous, a stop/done pair, an autosave
// ticker. Two things differ, and both follow from there being more than one
// participant:
//
//   - Fan-out is non-blocking. ssh-farm's actor has at most one session and
//     can afford to block on it; a match has two players and any number of
//     spectators, any of which may be on a wedged connection.
//   - The actor does not stop when a seat empties. A vacated seat keeps its
//     clock running — that is the disconnect policy, not an oversight — so the
//     actor outlives its subscribers and stops only when the game is over and
//     nobody is left watching.
type actor struct {
	id   string
	mgr  *Manager
	reqs chan func()
	stop chan struct{}
	done chan struct{}

	stopOnce sync.Once

	// Below here: the actor goroutine only.
	game        sim.Game
	spec        Spec
	subs        map[*Subscriber]struct{}
	seats       [2]*Subscriber
	flag        *time.Timer
	dirty       bool
	ended       bool
	result      sim.Result
	termination sim.Termination
	offer       *OfferState
	lastOffer   [2]int // ply of each seat's last draw offer, -1 for never
	rematch     [2]bool
	startedAt   int64 // unix seconds
}

func newActor(m *Manager, id string, game sim.Game, spec Spec, startedAt int64) *actor {
	a := &actor{
		id:        id,
		mgr:       m,
		reqs:      make(chan func()),
		stop:      make(chan struct{}),
		done:      make(chan struct{}),
		game:      game,
		spec:      spec,
		subs:      make(map[*Subscriber]struct{}),
		lastOffer: [2]int{-1, -1},
		startedAt: startedAt,
	}
	go a.run()
	return a
}

// do runs fn on the actor goroutine and waits for it. It reports false if the
// actor has already stopped, in which case fn did not run.
//
// Never call it from the actor goroutine; that is a deadlock.
func (a *actor) do(fn func()) bool {
	ran := make(chan struct{})
	select {
	case a.reqs <- func() { fn(); close(ran) }:
		<-ran
		return true
	case <-a.done:
		return false
	}
}

func (a *actor) run() {
	defer close(a.done)

	a.armFlag(a.mgr.now())
	ticker := time.NewTicker(a.mgr.autosave)
	defer ticker.Stop()

	for {
		select {
		case fn := <-a.reqs:
			fn()
		case <-a.flagC():
			a.checkFlag()
		case <-ticker.C:
			a.tick()
		case <-a.stop:
			a.persist("final flush")
			a.closeAll()
			return
		}
	}
}

// tick is the autosave beat. It writes even when nothing has changed, which is
// a deliberate difference from ssh-farm's dirty-gated persist: this write is
// also the heartbeat that bounds how much clock time a redeploy can cost a
// player, and a heartbeat that only beats when something happened is not one.
func (a *actor) tick() {
	a.persist("autosave")
	if a.ended {
		return
	}
	nowMs := a.mgr.now()
	whiteMs, blackMs := sim.Remaining(a.game.Clock, a.game.Position.ToMove, nowMs)
	a.broadcast(EventClock{WhiteMs: whiteMs, BlackMs: blackMs, ToMove: a.game.Position.ToMove})
}

// flagC is the flag timer's channel, or nil when no timer is armed. A receive
// from a nil channel blocks forever, which is exactly what an untimed or
// finished game wants from that arm of the select.
func (a *actor) flagC() <-chan time.Time {
	if a.flag == nil {
		return nil
	}
	return a.flag.C
}

// armFlag points the single flag timer at the moment the side to move runs
// out. Rearmed on every move; stopped when the match ends.
func (a *actor) armFlag(nowMs int64) {
	a.stopFlag()
	if a.ended || a.game.Clock.Untimed {
		return
	}
	a.flag = time.NewTimer(sim.UntilFlag(a.game.Clock, a.game.Position.ToMove, nowMs))
}

func (a *actor) stopFlag() {
	if a.flag != nil {
		a.flag.Stop()
		a.flag = nil
	}
}

// checkFlag runs when the timer fires. It re-derives the clock rather than
// trusting the timer, because a timer firing is evidence, not proof: the
// process may have been descheduled, or a move may have landed in the same
// instant and rearmed for the other side.
func (a *actor) checkFlag() {
	a.flag = nil
	if a.ended {
		return
	}
	nowMs := a.mgr.now()
	toMove := a.game.Position.ToMove
	if _, flagged := sim.Flagged(a.game.Clock, toMove, nowMs); !flagged {
		a.armFlag(nowMs)
		return
	}
	a.endOnFlag(toMove, nowMs)
}

// endOnFlag ends a match on time. Which result that is belongs to
// internal/sim: a flag fall against an opponent who could never have mated is
// a draw, not a win.
func (a *actor) endOnFlag(flagged sim.Color, nowMs int64) {
	result, term := sim.TimeoutResult(a.game.Position, flagged)
	a.finish(result, term, nowMs)
}

// handle validates and applies one intent. Runs on the actor goroutine, always
// against authoritative state — never against whatever the submitter believed.
func (a *actor) handle(s *Subscriber, in Intent) error {
	// Attachment is checked first, and it is not a formality. A subscriber
	// whose seat was taken over still holds a valid-looking Role, so without
	// this a reconnecting player's old session could go on moving for them —
	// and would beat the new one to the turn.
	if _, attached := a.subs[s]; !attached {
		return ErrMatchClosed
	}
	nowMs := a.mgr.now()
	switch intent := in.(type) {
	case IntentMove:
		return a.applyMove(s, intent.Move, nowMs)
	case IntentResign:
		return a.applyResign(s, nowMs)
	case IntentOfferDraw:
		return a.applyOfferDraw(s)
	case IntentRespondDraw:
		return a.applyRespondDraw(s, intent.Accept, nowMs)
	case IntentClaimDraw:
		return a.applyClaimDraw(s, intent.Kind, nowMs)
	case IntentRematch:
		return a.applyRematch(s)
	}
	return ErrUnknownIntent
}

// applyMove is the order that matters, and it is the order in the spec:
// authorise, then check the clock, then check legality. A player whose flag has
// already fallen must not be able to sneak a move in under it, and a spectator
// must never reach the legality check at all.
//
// nowMs is taken once, at the top of the handler, and passed down. Two
// timestamps in one logical instant is how clocks drift.
func (a *actor) applyMove(s *Subscriber, mv sim.Move, nowMs int64) error {
	if a.ended {
		return ErrMatchOver
	}
	seat, ok := s.role.Seat()
	if !ok {
		return ErrNotAPlayer
	}
	toMove := a.game.Position.ToMove
	if seat.Color() != toMove {
		return ErrNotYourTurn
	}
	if _, flagged := sim.Flagged(a.game.Clock, toMove, nowMs); flagged {
		a.endOnFlag(toMove, nowMs)
		return ErrMatchOver
	}

	san := sim.SAN(a.game.Position, mv)
	next, err := sim.Apply(a.game, mv, nowMs)
	if err != nil {
		return fmt.Errorf("%w: %s", ErrIllegalMove, sim.UCI(mv))
	}

	a.game = next
	a.dirty = true
	a.clearOffer(false)
	a.armFlag(nowMs)
	a.broadcast(EventMove{Move: mv, SAN: san, Snap: a.snapshot(nowMs)})

	if result, term, over := sim.Status(a.game); over {
		a.finish(result, term, nowMs)
	}
	return nil
}

func (a *actor) applyResign(s *Subscriber, nowMs int64) error {
	if a.ended {
		return ErrMatchOver
	}
	seat, ok := s.role.Seat()
	if !ok {
		return ErrNotAPlayer
	}
	result, term := sim.ResignResult(seat.Color())
	a.finish(result, term, nowMs)
	return nil
}

func (a *actor) applyOfferDraw(s *Subscriber) error {
	if a.ended {
		return ErrMatchOver
	}
	seat, ok := s.role.Seat()
	if !ok {
		return ErrNotAPlayer
	}
	if a.offer != nil {
		return ErrOfferOutstanding
	}
	ply := a.game.Ply()
	if last := a.lastOffer[seat]; last >= 0 && ply-last < offerCooldownPlies {
		return ErrOfferTooSoon
	}
	a.offer = &OfferState{Kind: OfferDraw, From: seat, Ply: ply}
	a.lastOffer[seat] = ply
	a.broadcast(EventOffer{Kind: OfferDraw, From: seat, Active: true})
	return nil
}

func (a *actor) applyRespondDraw(s *Subscriber, accept bool, nowMs int64) error {
	if a.ended {
		return ErrMatchOver
	}
	seat, ok := s.role.Seat()
	if !ok {
		return ErrNotAPlayer
	}
	// Nothing to answer, your own offer to answer, or an offer about a
	// position that no longer exists. The last one cannot normally happen —
	// a move clears the offer — but a stale offer accepted after the board
	// moved would be a genuinely bad bug, so it is checked rather than
	// assumed.
	if a.offer == nil || a.offer.Kind != OfferDraw || a.offer.From == seat {
		return ErrNoOffer
	}
	if a.offer.Ply != a.game.Ply() {
		a.clearOffer(true)
		return ErrNoOffer
	}
	if !accept {
		a.clearOffer(true)
		return nil
	}
	a.finish(sim.Draw, sim.Agreement, nowMs)
	return nil
}

func (a *actor) applyClaimDraw(s *Subscriber, kind ClaimKind, nowMs int64) error {
	if a.ended {
		return ErrMatchOver
	}
	if _, ok := s.role.Seat(); !ok {
		return ErrNotAPlayer
	}
	switch kind {
	case ClaimThreefold:
		if !sim.CanClaimThreefold(a.game) {
			return ErrNotClaimable
		}
		a.finish(sim.Draw, sim.ThreefoldRepetition, nowMs)
	case ClaimFiftyMove:
		if !sim.CanClaimFiftyMove(a.game) {
			return ErrNotClaimable
		}
		a.finish(sim.Draw, sim.FiftyMove, nowMs)
	default:
		return ErrNotClaimable
	}
	return nil
}

// applyRematch records that a seat wants to play again. The actor does not
// create the new match — that is Manager.Create's job, called by whoever is
// driving the result screen — it only carries the agreement, so that a rematch
// between two people in phase 3 needs no new concept here.
func (a *actor) applyRematch(s *Subscriber) error {
	seat, ok := s.role.Seat()
	if !ok {
		return ErrNotAPlayer
	}
	if !a.ended {
		return ErrMatchLive
	}
	if a.rematch[seat] {
		return nil
	}
	a.rematch[seat] = true
	a.broadcast(EventOffer{Kind: OfferRematch, From: seat, Active: true})
	return nil
}

// clearOffer drops any outstanding offer. announce says whether anyone needs
// telling: a move implies it, an explicit decline does not.
func (a *actor) clearOffer(announce bool) {
	if a.offer == nil {
		return
	}
	prev := *a.offer
	a.offer = nil
	if announce {
		a.broadcast(EventOffer{Kind: prev.Kind, From: prev.From, Active: false})
	}
}

// finish records a result once and only once.
func (a *actor) finish(result sim.Result, term sim.Termination, nowMs int64) {
	if a.ended {
		return
	}
	// Write the final move list and clock before the row is closed, so an
	// ended match is never missing its last move.
	a.dirty = true
	a.persist("final")

	a.ended = true
	a.result = result
	a.termination = term
	a.stopFlag()
	a.offer = nil

	ctx, cancel := context.WithTimeout(context.Background(), persistTimeout)
	defer cancel()
	err := a.mgr.store.EndMatch(ctx, a.id, result.String(), term.String(), nowMs/1000)
	if err != nil && !errors.Is(err, store.ErrAlreadyEnded) {
		a.mgr.log.Error("match: could not record result",
			"match", a.id, "result", result, "termination", term, "error", err)
	}

	a.mgr.log.Info("match: finished",
		"match", a.id, "result", result.String(), "termination", term.String(), "ply", a.game.Ply())
	a.broadcast(EventResult{Result: result, Termination: term, Snap: a.snapshot(nowMs)})
	a.maybeRetire()
}

// persist writes the move list, the clock and the heartbeat. A failure leaves
// the actor dirty so the next tick retries.
func (a *actor) persist(reason string) {
	if a.ended {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), persistTimeout)
	defer cancel()
	err := a.mgr.store.SaveMatch(ctx, a.id, sim.UCIList(a.game),
		a.game.Clock.WhiteMs, a.game.Clock.BlackMs, a.game.Clock.TurnStartedAtMs, a.mgr.now())
	if err != nil {
		a.mgr.log.Error("match: could not persist", "reason", reason, "match", a.id, "error", err)
		return
	}
	a.dirty = false
}

// attach adds a subscriber, taking over the seat if one is already held.
//
// A takeover is how reconnect works without a handshake: the incumbent is told
// its seat went away and its channel closes, the newcomer takes the seat, and
// the actor — which never knew the difference — carries on. This is ssh-farm's
// PolicyTakeover at seat granularity rather than account granularity.
func (a *actor) attach(role Role) *Subscriber {
	sub := newSubscriber(a, role)
	nowMs := a.mgr.now()
	snap := func() Snapshot { return a.snapshot(nowMs) }

	seat, holdsSeat := role.Seat()
	if holdsSeat {
		if prev := a.seats[seat]; prev != nil {
			prev.push(EventPresence{Seat: seat, Connected: false}, snap)
			delete(a.subs, prev)
			prev.closeEvents()
			a.seats[seat] = nil
		}
		a.seats[seat] = sub
	}
	a.subs[sub] = struct{}{}

	// One EventSync straight away, so a consumer needs no priming step and
	// its event loop is the only code path it ever has.
	sub.push(EventSync{Snap: a.snapshot(nowMs)}, snap)

	if holdsSeat {
		for other := range a.subs {
			if other != sub {
				other.push(EventPresence{Seat: seat, Connected: true}, snap)
			}
		}
	}
	return sub
}

// detach removes a subscriber. It does not end the match and does not stop the
// clock: a player who walks away is still on the clock, which is the entire
// disconnect policy and the reason phase 3 needs no abandonment timer.
func (a *actor) detach(s *Subscriber) {
	if _, ok := a.subs[s]; !ok {
		s.closeEvents()
		return
	}
	delete(a.subs, s)
	if seat, ok := s.role.Seat(); ok && a.seats[seat] == s {
		a.seats[seat] = nil
		a.broadcast(EventPresence{Seat: seat, Connected: false})
	}
	s.closeEvents()
	a.persist("detach")
	a.maybeRetire()
}

// maybeRetire stops the actor when the game is over and nobody is left. Never
// when a seat merely empties — that is the single most important lifecycle
// difference from ssh-farm, whose actor stops as soon as its last session
// leaves.
//
// The stop runs on another goroutine because stopping waits for this one to
// finish its final flush.
func (a *actor) maybeRetire() {
	if !a.ended || len(a.subs) > 0 {
		return
	}
	go a.mgr.retire(a)
}

// closeAll closes every subscriber's channel. On the actor goroutine, which is
// also the only place events are ever sent, so a send can never race a close.
func (a *actor) closeAll() {
	for sub := range a.subs {
		delete(a.subs, sub)
		sub.closeEvents()
	}
	a.seats = [2]*Subscriber{}
}

// notifyShutdown tells everyone their seat is going away, without inventing a
// result for a game that has not finished.
func (a *actor) notifyShutdown() {
	for seat := range a.seats {
		if a.seats[seat] != nil {
			a.broadcast(EventPresence{Seat: Seat(seat), Connected: false})
		}
	}
}

func (a *actor) spectatorCount() int {
	n := 0
	for sub := range a.subs {
		if sub.role == RoleSpectator {
			n++
		}
	}
	return n
}

// broadcast pushes an event to every subscriber, without blocking on any of
// them.
func (a *actor) broadcast(ev Event) {
	nowMs := a.mgr.now()
	snap := func() Snapshot { return a.snapshot(nowMs) }
	for sub := range a.subs {
		sub.push(ev, snap)
	}
}

func (a *actor) listing() Listing {
	return Listing{
		ID:           a.id,
		WhiteFP:      a.spec.White.Fingerprint,
		BlackFP:      a.spec.Black.Fingerprint,
		WhiteLevel:   a.spec.White.level(),
		BlackLevel:   a.spec.Black.level(),
		TimeControl:  a.spec.TimeControl.ID,
		Ply:          a.game.Ply(),
		ToMove:       a.game.Position.ToMove,
		Spectators:   a.spectatorCount(),
		Private:      a.spec.Private,
		StartedAtSec: a.startedAt,
	}
}
