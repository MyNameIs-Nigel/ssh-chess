# Phase 2 · 02 — The Match Actor & Clocks

**Phase:** 2 · **Depends on:** phase2/01, phase2/04 · **Blocks:** phase2/03, phase2/05, all of
Phase 3 · **Parallel-safe with:** nothing (everything downstream needs its types)

## Goal

Build the thing this game is actually made of: a single-writer actor that owns one match's
position and clocks, accepts intents from whoever is entitled to send them, and pushes events to
everyone attached.

Read `01-multiplayer-first-architecture.md` first and keep it open. This task implements all four
of its rules, and the compliance checklist at the end of that document is part of this task's
acceptance criteria.

The single most important property to preserve: **`internal/match` contains no code that knows
what a bot is.** If you find yourself writing `if isBot`, the design has slipped.

## References

| File | What to take |
| --- | --- |
| `../ssh-farm/internal/game/actor.go` | **Copy this shape wholesale** — `chan func()` mailbox, the synchronous `do(fn) bool` rendezvous, `stop`/`done` pair, autosave ticker, `persist` leaving `dirty` set on failure |
| `../ssh-farm/internal/game/manager.go` | Registry map under one mutex, `closing` flag refusing attaches mid-flush, `stopActorLocked` blocking on `<-a.done` |
| `../ssh-farm/internal/game/session.go` | `Session` as a thin handle; the `intent()` funnel that validates against authoritative state and returns a deep copy |
| `../ssh-farm/internal/game/game_test.go` | `TestShutdownFlushesAndKicksEveryone` — the redeploy-loses-nothing test, reproduced for matches |
| `01-multiplayer-first-architecture.md` | Normative. Rules 1–4 and the compliance checklist |

## Deliverables

- `internal/match/` — `actor.go`, `manager.go`, `subscriber.go`, `events.go`, `intents.go`,
  `snapshot.go`, `spec.go`
- `internal/match/` tests — `actor_test.go`, `manager_test.go`, `subscriber_test.go`,
  `clock_test.go`

## Spec

### Types

```go
type Seat uint8; const (SeatWhite Seat = iota; SeatBlack)
type Role uint8; const (RoleWhite Role = iota; RoleBlack; RoleSpectator)

// Spec describes a match to create. Occupant is a fingerprint for a human seat,
// or a BotSpec for a bot seat. Exactly one of the two is set per seat.
type Spec struct {
	White, Black Occupant
	TimeControl  sim.TimeControl
	Private      bool // not listed as watchable; challenge matches default to true
}

type Occupant struct {
	Fingerprint string   // human
	Bot         *BotSpec // bot
}

type Snapshot struct {
	ID          string
	Position    sim.Position
	Moves       []sim.Move
	SAN         []string
	Clock       sim.Clock
	ToMove      sim.Color
	WhiteMs     int64 // derived at snapshot time — do not recompute from Clock downstream
	BlackMs     int64
	Result      sim.Result
	Termination sim.Termination
	Presence    [2]bool
	Offer       *OfferState
	Spectators  int
	AsOfMs      int64
}
```

`Snapshot` carries **already-derived** clock values. A consumer that recomputes them against its
own `time.Now()` will disagree with the server by the network delay, which is exactly the class of
bug that makes clocks feel untrustworthy.

### The actor

```go
type actor struct {
	id   string
	mgr  *Manager
	reqs chan func()   // UNBUFFERED mailbox — the single-writer rendezvous
	stop chan struct{}
	done chan struct{}

	// below here: touched only on the run goroutine
	game    sim.Game
	spec    Spec
	subs    map[*Subscriber]struct{}
	seats   [2]*Subscriber // nil when vacant (disconnected, or a bot not yet driving)
	flag    *time.Timer
	dirty   bool
	ended   bool
}

func (a *actor) do(fn func()) bool // runs fn on the actor goroutine; false if already stopped
```

The run loop mirrors ssh-farm's, with the flag timer as a third case:

```go
func (a *actor) run() {
	defer close(a.done)
	ticker := time.NewTicker(a.mgr.autosave) // CHESS_AUTOSAVE_INTERVAL, default 10s
	defer ticker.Stop()
	for {
		select {
		case fn := <-a.reqs:
			fn()
		case <-a.flagC():
			a.checkFlag()
		case <-ticker.C:
			a.persist("autosave")   // also writes last_seen_at — the downtime heartbeat
		case <-a.stop:
			a.persist("final flush")
			return
		}
	}
}
```

Autosave defaults to **10 s** rather than the fleet's 30 s because this tick doubles as the
heartbeat that bounds how much clock time a redeploy can cost a player (`phase2/04`).

### Subscribers

```go
type Subscriber struct{ /* unexported */ }

func (s *Subscriber) Events() <-chan Event   // buffered, cap 32; closed when the match ends
func (s *Subscriber) Submit(in Intent) error
func (s *Subscriber) Role() Role
func (s *Subscriber) Snapshot() Snapshot     // pull, for a cold start
func (s *Subscriber) Close()                 // idempotent
```

On attach the subscriber immediately receives one `EventSync`, so a consumer needs no separate
priming step and its event loop is the only code path it ever has.

Fan-out is non-blocking with resync-on-overflow — the `push`/`drain` implementation in
`01-multiplayer-first-architecture.md` § Rule 3 is normative; copy it.

### Intents and authorisation

```go
type Intent interface{ isIntent() }
type IntentMove        struct{ Move sim.Move }
type IntentResign      struct{}
type IntentOfferDraw   struct{}
type IntentRespondDraw struct{ Accept bool }
type IntentClaimDraw   struct{ Kind ClaimKind } // Threefold | FiftyMove
type IntentRematch     struct{}
```

Every intent is validated on the actor goroutine against authoritative state. `Submit` from a
`RoleSpectator` returns `ErrNotAPlayer` without reaching the game. A move from the side not to
move returns `ErrNotYourTurn`. An illegal move returns `ErrIllegalMove` wrapping `internal/sim`'s
reason.

This ordering matters: **authorise, then check the clock, then check legality.** A player whose
flag has already fallen must not be able to sneak in a move, and a spectator must never reach the
legality check at all.

```go
var (
	ErrNotAPlayer   = errors.New("match: spectators cannot act")
	ErrNotYourTurn  = errors.New("match: not your turn")
	ErrIllegalMove  = errors.New("match: illegal move")
	ErrMatchOver    = errors.New("match: already finished")
	ErrMatchClosed  = errors.New("match: no longer running")
	ErrShuttingDown = errors.New("match: the server is restarting")
)
```

### Move handling, in order

1. `a.ended` → `ErrMatchOver`.
2. Role check against `sim.ToMove` → `ErrNotAPlayer` / `ErrNotYourTurn`.
3. `sim.Flagged(a.game.Clock, toMove, nowMs)` — if the mover has already flagged, end the match on
   time instead of applying the move.
4. `sim.Apply(a.game, mv, nowMs)` → `ErrIllegalMove` on failure, with nothing mutated.
5. Commit the new `sim.Game`, set `dirty`, rearm the flag timer for the new side to move.
6. Fan out `EventMove` (carrying SAN and a fresh snapshot).
7. `sim.Status(...)` — if terminal, end the match and fan out `EventResult`.

Note that step 3 uses the *actor's* notion of now, taken once at the top of the handler and passed
down. Never call `time.Now()` twice inside one handler; two timestamps in one logical instant is
how clocks drift.

### The flag timer

One `*time.Timer`, armed for `sim.UntilFlag(...)`, rearmed on every move, stopped when the match
ends or the clock is untimed. When it fires the actor **re-derives** the clock rather than
trusting the timer, because a timer firing is evidence, not proof — the process may have been
descheduled, or a move may have landed in the same instant.

If the side to move really has flagged, end the match: `Termination = Timeout`, unless the
opponent has insufficient mating material, in which case the result is a draw
(`TimeoutVsInsufficientMaterial`). `internal/sim` decides that; the actor just asks.

### Seats, presence and takeover

A seat holds at most one subscriber. Attaching to an occupied seat is a **takeover**: the
incumbent gets `EventPresence{Connected:false}` on its way out and its channel is closed, then the
newcomer takes the seat. This is ssh-farm's `PolicyTakeover` at seat granularity rather than
account granularity, and it is what makes reconnect work without a handshake.

Detaching a seat does **not** end the match and does not stop the clock — that is the whole
disconnect policy (`phase3/02`). It fans out `EventPresence{Connected:false}` and vacates the seat.

An actor stops when: the game reaches a terminal result **and** every subscriber has detached; or
the manager shuts down; or the match is retired as stale. **Never when a seat merely empties** —
that is the single most important lifecycle difference from ssh-farm, where an actor stops as soon
as its last session leaves.

### Offers

Draw offers, resignation and rematch live on the actor because both players must agree on their
state.

- An offer is attached to the ply on which it was made and is **cleared by the next move**, so a
  stale offer can never be accepted after the position has changed.
- Only one offer may be outstanding at a time.
- Rate-limit draw offers to one per player per 10 plies; repeated offers are a nuisance vector.
- Resignation is immediate and needs no confirmation from the actor's side — `phase2/05` puts the
  confirmation in the UI where it belongs.

### The manager

```go
type Manager struct{ /* actors map[string]*actor, mu, closing, store, autosave, log */ }

func NewManager(st *store.Store, log *slog.Logger, autosave time.Duration,
	staleAfter time.Duration, maxSpectators int) *Manager

func (m *Manager) Create(ctx context.Context, spec Spec, nowMs int64) (string, error)
func (m *Manager) Join(ctx context.Context, id, fingerprint string) (*Subscriber, error)
func (m *Manager) Watch(ctx context.Context, id string) (*Subscriber, error)
func (m *Manager) ActiveFor(ctx context.Context, fingerprint string) (string, bool)
func (m *Manager) Resume(ctx context.Context, id string) error // rehydrate from the store
func (m *Manager) Live() []Listing
func (m *Manager) Shutdown(ctx context.Context) error
```

`Join` is the reconnect path too: if the match is not resident it is rehydrated from the store by
**replaying its UCI move list** (`phase2/04`), then the caller takes their seat. There is no
separate "resume" API surface for callers — `ActiveFor` then `Join` covers both cold and warm.

`Watch` refuses when `spec.Private` or when `maxSpectators` is reached.

`Shutdown` mirrors ssh-farm's exactly: set `closing` under the lock so in-flight attaches get
`ErrShuttingDown` while the listener is still up, snapshot the actor list, release the lock, then
for each actor deliver a final `EventResult`-free `EventPresence` notice, `close(a.stop)` and
block on `<-a.done` — which guarantees the final flush landed before the function returns. Bound
the whole thing by `ctx`.

## Acceptance criteria

- [ ] `grep -rn 'isBot\|IsBot\|bot\.' internal/match` returns nothing. Rule 1, mechanically.
- [ ] A spectator's `Submit` returns `ErrNotAPlayer` for every intent type.
- [ ] A move from the wrong side returns `ErrNotYourTurn` and mutates nothing.
- [ ] A move submitted after the mover's flag has fallen ends the match on time and does **not**
      apply — asserted with a synthetic clock, not by sleeping.
- [ ] **Slow-subscriber safety:** with one subscriber that never reads, 100 moves are applied and
      every other subscriber receives all of them; the slow one's channel ends with an `EventSync`
      whose snapshot matches the final position. No test in this file may block on a slow reader.
- [ ] A subscriber attached mid-game receives `EventSync` first, with a snapshot equal to a fresh
      replay of the move list.
- [ ] Seat takeover: a second `Join` for the same fingerprint and match closes the first
      subscriber's channel and the second can move.
- [ ] Detaching both seats leaves the actor **running**; the clock still advances and the flag
      timer still fires.
- [ ] Reaching a terminal result plus all subscribers detaching stops the actor and removes it
      from the manager.
- [ ] A draw offer is cleared by the next move and cannot then be accepted.
- [ ] `Shutdown` flushes every live match, refuses new attaches mid-flush with `ErrShuttingDown`,
      and a fresh `Manager` over the same DB file resumes every match at the same position and
      clock — the redeploy-loses-nothing test, ported from
      `../ssh-farm/internal/game/game_test.go`.
- [ ] The whole package passes `go test -race`, including a test that runs two drivers and three
      spectators concurrently against one actor.
- [ ] Every box in `01-multiplayer-first-architecture.md` § Compliance checklist is ticked, with
      the test or grep that proves it named in a comment at the top of `actor_test.go`.

## Out of scope / handoffs

- Bots — `phase2/03`. The actor must remain unaware they exist.
- SQL — `phase2/04`. This task calls the store's interface; it writes no queries.
- The TUI — `phase2/05`.
- Matchmaking, challenge codes, the watchable list UI — Phase 3. `Manager.Live()` and
  `Spec.Private` exist now so Phase 3 adds no actor concepts.
