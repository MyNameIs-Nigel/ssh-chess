package match

import (
	"sync"
	"sync/atomic"
)

// eventBuffer is how far a subscriber may fall behind before it is resynced
// rather than fed. Thirty-two events is several seconds of a bullet game.
const eventBuffer = 32

// Subscriber is one attachment to a match: a push channel of events and a
// pull channel of intents.
//
// Humans, engine drivers and spectators are all Subscribers, and the actor
// cannot tell them apart except by Role — which it uses only to decide whose
// intents to accept. That is Rule 1 of
// docs/01-multiplayer-first-architecture.md, and it is why phase 3 replaces an
// engine driver with a second person and changes nothing else.
type Subscriber struct {
	actor *actor
	role  Role

	// events is written only from the actor goroutine and closed only from
	// the actor goroutine, so a send can never race a close.
	events chan Event

	dropped   atomic.Uint64
	closeOnce sync.Once
}

func newSubscriber(a *actor, role Role) *Subscriber {
	return &Subscriber{
		actor:  a,
		role:   role,
		events: make(chan Event, eventBuffer),
	}
}

// Events is the push side. It is closed when the subscriber detaches or the
// match stops.
//
// Re-arm the read after every event. A consumer that reads once gets exactly
// one opponent move and then silence.
func (s *Subscriber) Events() <-chan Event { return s.events }

// Role is what this subscriber is entitled to do.
func (s *Subscriber) Role() Role { return s.role }

// Dropped is how many times this subscriber fell behind and was resynced.
// Useful in a log line; not otherwise interesting.
func (s *Subscriber) Dropped() uint64 { return s.dropped.Load() }

// Submit sends an intent and waits for the actor's verdict.
//
// It is synchronous — a fast rendezvous with the actor goroutine — because the
// submitter always wants to know immediately whether their move was legal.
// The wait is bounded by the actor's own move-processing time; the actor never
// blocks on anyone.
func (s *Subscriber) Submit(in Intent) error {
	if s == nil || s.actor == nil {
		return ErrMatchClosed
	}
	// A spectator is turned away here rather than on the actor goroutine, so
	// a full gallery cannot add mailbox traffic to a live game.
	if s.role == RoleSpectator {
		return ErrNotAPlayer
	}
	var err error
	if !s.actor.do(func() { err = s.actor.handle(s, in) }) {
		return ErrMatchClosed
	}
	return err
}

// Snapshot pulls a frame, for a consumer that wants one outside its event
// loop. Attaching already delivers an EventSync, so this is rarely needed.
func (s *Subscriber) Snapshot() (Snapshot, error) {
	if s == nil || s.actor == nil {
		return Snapshot{}, ErrMatchClosed
	}
	var (
		snap     Snapshot
		attached bool
	)
	if !s.actor.do(func() {
		if _, attached = s.actor.subs[s]; attached {
			snap = s.actor.snapshot(s.actor.mgr.now())
		}
	}) || !attached {
		return Snapshot{}, ErrMatchClosed
	}
	return snap, nil
}

// Close detaches. It is safe to call twice, and it does not end the match —
// a vacated seat keeps its clock running, which is the whole disconnect
// policy.
func (s *Subscriber) Close() {
	if s == nil || s.actor == nil {
		return
	}
	if !s.actor.do(func() { s.actor.detach(s) }) {
		// The actor already stopped, which means it closed our channel on the
		// way out. The Once makes this a no-op; it is here so a Close after a
		// stop is still safe rather than merely usually safe.
		s.closeEvents()
	}
}

// push delivers one event, or resynchronises a subscriber that has fallen
// behind. Runs on the actor goroutine, and never blocks: a wedged SSH
// connection must not be able to freeze a live game for everyone else
// (docs/01-multiplayer-first-architecture.md, Rule 3).
func (s *Subscriber) push(ev Event, snap func() Snapshot) {
	select {
	case s.events <- ev:
		return
	default:
	}
	// Backlogged. Collapse the queue into one authoritative frame so the
	// subscriber resyncs instead of replaying stale increments against a
	// position it no longer holds.
	s.drain()
	s.dropped.Add(1)
	select {
	case s.events <- EventSync{Snap: snap()}:
	default: // unreachable after a drain; never block the actor regardless
	}
}

func (s *Subscriber) drain() {
	for {
		select {
		case <-s.events:
		default:
			return
		}
	}
}

// closeEvents closes the push channel exactly once.
func (s *Subscriber) closeEvents() {
	s.closeOnce.Do(func() { close(s.events) })
}
