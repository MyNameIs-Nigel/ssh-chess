package match

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

// Manager is the in-memory registry of live matches. It is process-local by
// design: a restart clears it, and the boot reconcile plus a replay from the
// move list puts everything back.
type Manager struct {
	store         *store.Store
	content       *content.Content
	log           *slog.Logger
	autosave      time.Duration
	staleAfter    time.Duration
	maxSpectators int

	// now is the manager's clock, in unix milliseconds. It is a field rather
	// than a call to time.Now so that tests can adjudicate a flag fall with a
	// synthetic clock instead of by sleeping.
	now func() int64

	mu      sync.Mutex
	actors  map[string]*actor
	closing bool
}

// NewManager wires the match registry over a store and the loaded content.
//
// The content parameter is an addition to the signature in
// docs/phase2/02-match-actor-and-clocks.md, and it is not optional: a match row
// persists its time control as an id, so resuming one needs the id resolved
// back to its initial and increment milliseconds. Without that, a resumed game
// has no increment and no flag horizon.
func NewManager(st *store.Store, c *content.Content, log *slog.Logger,
	autosave, staleAfter time.Duration, maxSpectators int) *Manager {
	if log == nil {
		log = slog.Default()
	}
	if autosave <= 0 {
		autosave = 10 * time.Second
	}
	if maxSpectators < 0 {
		maxSpectators = 0
	}
	return &Manager{
		store:         st,
		content:       c,
		log:           log,
		autosave:      autosave,
		staleAfter:    staleAfter,
		maxSpectators: maxSpectators,
		now:           func() int64 { return time.Now().UnixMilli() },
		actors:        make(map[string]*actor),
	}
}

// Create starts a new match and returns its id.
//
// The accounts for any human seats must already exist — the server touches
// them when the session connects — because matches.white_fp and black_fp are
// foreign keys.
func (m *Manager) Create(ctx context.Context, spec Spec, nowMs int64) (string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return "", ErrShuttingDown
	}

	id, err := newMatchID()
	if err != nil {
		return "", err
	}
	game := sim.NewGame(spec.TimeControl, nowMs)
	row := store.MatchRow{
		ID:              id,
		WhiteFP:         spec.White.Fingerprint,
		BlackFP:         spec.Black.Fingerprint,
		WhiteBot:        spec.White.level(),
		BlackBot:        spec.Black.level(),
		TimeControl:     spec.TimeControl.ID,
		Moves:           "",
		WhiteMs:         game.Clock.WhiteMs,
		BlackMs:         game.Clock.BlackMs,
		TurnStartedAtMs: game.Clock.TurnStartedAtMs,
		LastSeenAtMs:    nowMs,
		Private:         spec.Private,
		StartedAt:       nowMs / 1000,
	}
	if err := m.store.CreateMatch(ctx, row); err != nil {
		return "", err
	}

	m.actors[id] = newActor(m, id, game, spec, row.StartedAt)
	m.log.Info("match: created", "match", id, "time_control", spec.TimeControl.ID, "private", spec.Private)
	return id, nil
}

// Join attaches a player to their seat, rehydrating the match from the store
// if it is not resident.
//
// This is the reconnect path too. There is no separate resume API for callers:
// ActiveFor then Join covers both a cold match and a warm one, and the actor is
// never told which it was.
func (m *Manager) Join(ctx context.Context, id, fingerprint string) (*Subscriber, error) {
	if fingerprint == "" {
		return nil, ErrSeatTaken
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return nil, ErrShuttingDown
	}

	a, err := m.residentLocked(ctx, id)
	if err != nil {
		return nil, err
	}

	var role Role
	switch fingerprint {
	case a.spec.White.Fingerprint:
		role = RoleWhite
	case a.spec.Black.Fingerprint:
		role = RoleBlack
	default:
		return nil, ErrSeatTaken
	}

	var sub *Subscriber
	if !a.do(func() { sub = a.attach(role) }) {
		return nil, ErrMatchClosed
	}
	return sub, nil
}

// Seat attaches a driver to a seat directly, without a fingerprint.
//
// It exists for a seat nobody is signed in to — phase2/03 starts a driver on
// one — and it is deliberately the same attach the human path uses. The actor
// cannot tell the two apart, and that is the point.
func (m *Manager) Seat(ctx context.Context, id string, seat Seat) (*Subscriber, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return nil, ErrShuttingDown
	}
	a, err := m.residentLocked(ctx, id)
	if err != nil {
		return nil, err
	}
	var sub *Subscriber
	if !a.do(func() { sub = a.attach(RoleFor(seat)) }) {
		return nil, ErrMatchClosed
	}
	return sub, nil
}

// Watch attaches a spectator. It refuses a private match, and refuses once
// CHESS_MAX_SPECTATORS are already watching.
func (m *Manager) Watch(ctx context.Context, id string) (*Subscriber, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return nil, ErrShuttingDown
	}
	a, err := m.residentLocked(ctx, id)
	if err != nil {
		return nil, err
	}
	if a.spec.Private {
		return nil, ErrNotWatchable
	}

	var sub *Subscriber
	ok := a.do(func() {
		if a.spectatorCount() >= m.maxSpectators {
			return
		}
		sub = a.attach(RoleSpectator)
	})
	if !ok {
		return nil, ErrMatchClosed
	}
	if sub == nil {
		return nil, ErrNotWatchable
	}
	return sub, nil
}

// ActiveFor is the id of a player's unfinished match, if they have one.
//
// The signature swallows a lookup error on purpose, per the spec: its only
// caller is the lobby deciding whether to show a resume card, and a database
// hiccup there should cost a player a card, not a screen. The error is logged.
func (m *Manager) ActiveFor(ctx context.Context, fingerprint string) (string, bool) {
	row, ok, err := m.store.ActiveFor(ctx, fingerprint)
	if err != nil {
		m.log.Error("match: could not look up an active match", "fingerprint", fingerprint, "error", err)
		return "", false
	}
	if !ok {
		return "", false
	}
	return row.ID, true
}

// Resume makes a stored match resident, replaying its move list. Join does
// this itself; Resume is for a caller that wants the actor running before
// anyone attaches — a driver taking a seat, say.
func (m *Manager) Resume(ctx context.Context, id string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.closing {
		return ErrShuttingDown
	}
	_, err := m.residentLocked(ctx, id)
	return err
}

// Live lists the resident matches, for the watch screen in phase 3.
func (m *Manager) Live() []Listing {
	m.mu.Lock()
	actors := make([]*actor, 0, len(m.actors))
	for _, a := range m.actors {
		actors = append(actors, a)
	}
	m.mu.Unlock()

	out := make([]Listing, 0, len(actors))
	for _, a := range actors {
		var l Listing
		if a.do(func() { l = a.listing() }) {
			out = append(out, l)
		}
	}
	return out
}

// Shutdown flushes every live match and stops every actor.
//
// The closing flag goes up under the lock while the SSH listener is still
// running, so an attach that arrives mid-flush is told the server is
// restarting rather than quietly attaching to an actor that is about to stop.
// Blocking on each actor's done channel is what guarantees the final flush
// landed before this returns — which is the whole redeploy-loses-nothing
// promise.
func (m *Manager) Shutdown(ctx context.Context) error {
	m.mu.Lock()
	m.closing = true
	actors := make([]*actor, 0, len(m.actors))
	for _, a := range m.actors {
		actors = append(actors, a)
	}
	m.mu.Unlock()

	m.log.Info("match: flushing live matches", "count", len(actors))

	flushed := make(chan struct{})
	go func() {
		defer close(flushed)
		for _, a := range actors {
			a.do(func() { a.notifyShutdown() })
			m.mu.Lock()
			m.stopActorLocked(a)
			m.mu.Unlock()
		}
	}()

	select {
	case <-flushed:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// retire stops an actor that has finished and lost its last subscriber.
func (m *Manager) retire(a *actor) {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.stopActorLocked(a)
}

// stopActorLocked ends the run loop, waits for its final flush, and drops the
// actor from the registry. The caller holds m.mu.
func (m *Manager) stopActorLocked(a *actor) {
	a.stopOnce.Do(func() { close(a.stop) })
	<-a.done
	if m.actors[a.id] == a {
		delete(m.actors, a.id)
	}
}

// residentLocked returns the actor for id, rehydrating it from the store if
// necessary. The caller holds m.mu.
func (m *Manager) residentLocked(ctx context.Context, id string) (*actor, error) {
	if a, ok := m.actors[id]; ok {
		return a, nil
	}

	row, err := m.store.LoadMatch(ctx, id)
	if errors.Is(err, store.ErrNotFound) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	if row.Ended() {
		return nil, ErrMatchOver
	}

	tc := m.timeControl(row.TimeControl)

	// The move list is the save: this replay is the whole of loading a match.
	game, err := sim.Replay(sim.StartPosition(), row.Moves, tc)
	if err != nil {
		// The row will not decode. Retire it rather than refuse to serve, the
		// same tolerance the boot reconcile shows, and tell the caller.
		m.log.Error("match: stored move list does not replay; retiring match",
			"match", id, "moves", row.Moves, "error", err)
		endErr := m.store.EndMatch(ctx, id, sim.ResultOngoing.String(), TerminationCorrupt, m.now()/1000)
		if endErr != nil && !errors.Is(endErr, store.ErrAlreadyEnded) {
			m.log.Error("match: could not retire corrupt match", "match", id, "error", endErr)
		}
		return nil, fmt.Errorf("%w: %s", ErrNotFound, id)
	}
	game = game.WithClock(sim.Clock{
		InitialMs:       tc.InitialMs,
		IncrementMs:     tc.IncrementMs,
		WhiteMs:         row.WhiteMs,
		BlackMs:         row.BlackMs,
		TurnStartedAtMs: row.TurnStartedAtMs,
		Untimed:         tc.Untimed,
	})

	spec := Spec{
		White:       occupant(row.WhiteFP, row.WhiteBot),
		Black:       occupant(row.BlackFP, row.BlackBot),
		TimeControl: tc,
		Private:     row.Private,
	}
	a := newActor(m, id, game, spec, row.StartedAt)
	m.actors[id] = a
	m.log.Info("match: resumed", "match", id, "ply", game.Ply())
	return a, nil
}

// timeControl resolves a persisted id back to its parameters.
//
// A preset retired since the match began falls back to untimed rather than to
// a zero clock, because a zero clock flags instantly and would end a live game
// the moment it loaded. Losing the increment on a resumed game is a small
// wrong; ending it is a large one.
func (m *Manager) timeControl(id string) sim.TimeControl {
	if m.content != nil {
		if tc, ok := m.content.TimeControl(id); ok {
			return simTimeControl(tc)
		}
	}
	m.log.Warn("match: unknown time control, resuming untimed", "time_control", id)
	return sim.TimeControl{ID: id, Untimed: true}
}

func occupant(fingerprint string, level int) Occupant {
	if level > 0 {
		return Occupant{Engine: &EngineSpec{Level: level}}
	}
	return Occupant{Fingerprint: fingerprint}
}

func newMatchID() (string, error) {
	var raw [8]byte
	if _, err := rand.Read(raw[:]); err != nil {
		return "", fmt.Errorf("match: generate id: %w", err)
	}
	return hex.EncodeToString(raw[:]), nil
}
