# 01 — Multiplayer-First Architecture

**Keystone doc. Not a task — a constraint on every task.** Phases 2 and 3 both cite it. If you are
about to write code that a second human player would break, the answer is in here.

## The failure mode this document exists to prevent

The natural way to build single-player chess is: hold the position in the Bubble Tea model, ask
the bot for a reply, apply it, re-render. It works, it is about 300 lines, and it is a dead end.
Adding a second human to that design means simultaneously rewriting:

- **the state owner** — two sessions cannot both own the position;
- **the update model** — a poll loop cannot learn that your opponent just moved;
- **the clock** — a clock that ticks in the UI is a clock that stops when you disconnect;
- **persistence** — a save keyed by one player has no shape for a game between two;
- **the TUI's refresh path** — every screen assumed it only ever re-rendered after *your* input.

That is not a feature addition, it is a rewrite with a working demo in front of it, which is the
worst kind. So Phase 2 builds the multiplayer machine and runs it with a bot in one seat. Phase 3
takes the bot out and puts a person in. **Phase 3 adds no new actor concepts.** If it needs one,
this document is wrong; fix it here first, then the code.

## The shape

```
                        ┌─────────────────────────────────┐
                        │        match.Actor              │
   ssh session ──┐      │                                 │
   (human,       │      │   sim.Position   sim.Clock      │
    white)       ├─sub──┤   []sim.Move     flagTimer      │
                 │      │                                 │
   bot goroutine ├─sub──┤   single-writer goroutine       │
   (black)       │      │   mailbox: chan func()          │
                 │      │                                 │
   ssh session ──┘      │   fan-out: non-blocking push    │
   (spectator)          └─────────────────────────────────┘
                                      │
                                      ▼  autosave tick / final flush
                              store.matches  (UCI move list + clock)
```

Every arrow into the actor is a `*Subscriber`. The actor cannot tell a human from a bot from a
spectator except by the `Role` it assigned, and it only uses that to decide whose intents to
accept.

## Rule 1 — Seats and drivers, never "the player" and "the AI"

There is no `if isBot` anywhere in `internal/match`. A seat is occupied by a *driver*, and a
driver is anything that reads events and submits intents.

```go
// internal/match

type Seat uint8
const (SeatWhite Seat = iota; SeatBlack)
func (s Seat) Color() sim.Color

type Role uint8
const (RoleWhite Role = iota; RoleBlack; RoleSpectator)

type Subscriber struct{ /* unexported */ }

func (s *Subscriber) Events() <-chan Event   // push side; closed when the match ends
func (s *Subscriber) Submit(in Intent) error // pull side; validated on the actor goroutine
func (s *Subscriber) Role() Role
func (s *Subscriber) Close()                 // detach; safe to call twice
```

Intents and events are closed sets, defined in `phase2/02`:

```go
type Intent interface{ isIntent() }
type IntentMove        struct{ Move sim.Move }
type IntentResign      struct{}
type IntentOfferDraw   struct{}
type IntentRespondDraw struct{ Accept bool }
type IntentClaimDraw   struct{ Kind ClaimKind } // threefold / fifty-move
type IntentRematch     struct{}

type Event interface{ isEvent() }
type EventSync     struct{ Snap Snapshot }                              // full authoritative frame
type EventMove     struct{ Move sim.Move; SAN string; Snap Snapshot }
type EventClock    struct{ WhiteMs, BlackMs int64; ToMove sim.Color }
type EventPresence struct{ Seat Seat; Connected bool }
type EventOffer    struct{ Kind OfferKind; From Seat; Active bool }
type EventResult   struct{ Result sim.Result; Termination sim.Termination; Snap Snapshot }
```

**The consequence to internalise:** a bot driver and the Bubble Tea model run *the same loop*.

```go
// internal/bot — the bot's whole integration with the match
func Drive(ctx context.Context, sub *match.Subscriber, b Bot, seat match.Seat) error {
	for {
		select {
		case <-ctx.Done():
			return ctx.Err()
		case ev, ok := <-sub.Events():
			if !ok {
				return nil
			}
			snap, isResult := interpret(ev)
			if isResult {
				return nil
			}
			if snap.ToMove != seat.Color() {
				continue
			}
			mv, err := b.Move(ctx, snap.Position, snap.Clock, seat.Color())
			if err != nil {
				return err
			}
			if err := sub.Submit(match.IntentMove{Move: mv}); err != nil {
				return err
			}
		}
	}
}
```

```go
// internal/tui — the human's whole integration with the match
func (g *Game) waitEvent() tea.Cmd {
	return func() tea.Msg {
		ev, ok := <-g.sub.Events()
		if !ok {
			return matchClosedMsg{}
		}
		return matchEventMsg{ev}
	}
}
```

Same channel, same intents, same validation. Phase 3 replaces `bot.Drive` with a second
`internal/tui` model and changes nothing else.

## Rule 2 — Push, not poll

`../ssh-farm` is pull-based. Its TUI calls `Session.Plant(...)` synchronously from the Bubble Tea
goroutine (`../ssh-farm/internal/tui/game.go`, ~24 call sites) and blocks on the actor's mailbox,
with a 1 Hz tick to re-read state. It has exactly one push channel — `Session.Kicked()` — consumed
by `waitKick()` at `../ssh-farm/internal/tui/game.go:192`, and that command **deliberately does not
re-arm itself**, because a kick happens at most once.

Chess inverts this. Opponent moves, clock flags, draw offers, presence changes and results all
*arrive*, unprompted, at any time. So:

```go
case matchEventMsg:
	g.apply(msg.ev)
	return g, g.waitEvent()   // ← RE-ARM. This one line is the difference from ssh-farm.
```

**This is the single most commonly-made mistake when porting the farm pattern.** Copy `waitKick`
without the re-arm and you get exactly one opponent move, then silence.

Two corollaries:

- The 1 Hz tick still exists, but it is **only a renderer**. It redraws the clock digits from
  `sim.Remaining(...)`. It never mutates state, never advances a clock, and never decides a game
  is over. Removing it must change nothing except that the clock display stops animating.
- `Submit` stays synchronous (a fast rendezvous with the actor goroutine, like ssh-farm's `do`),
  because the submitter always wants to know immediately whether their move was legal.

## Rule 3 — The actor never blocks on a subscriber

ssh-farm's actor can afford to block: it has at most one session. A match actor has two players
plus an unbounded number of spectators, any of which may be on a wedged SSH connection. A blocking
send to one of them would freeze the game for everyone.

Fan-out is therefore non-blocking, and a subscriber that falls behind is **resynchronised rather
than starved**:

```go
const eventBuffer = 32

func (s *Subscriber) push(ev Event, snap func() Snapshot) {
	select {
	case s.events <- ev:
		return
	default:
	}
	// Backlogged. Collapse the queue into one authoritative frame so the subscriber
	// resyncs instead of replaying stale increments against a position it no longer holds.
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
```

`EventSync` carries a complete `Snapshot`, so a client can always recover from one message with no
history. That is why every consumer must handle `EventSync` as "throw away what you had and take
this" — never as an increment.

The invariant to test (`tests/02`): *a subscriber that never reads cannot delay any other
subscriber's event by more than the actor's own move-processing time.*

## Rule 4 — Clocks are derived, never decremented

A clock that is decremented by a ticker is wrong in four ways: it drifts, it stops when the
process is busy, it cannot be persisted honestly, and it disagrees between the two players.

The clock is a pure function of timestamps, living in `internal/sim`:

```go
type Clock struct {
	InitialMs       int64
	IncrementMs     int64
	WhiteMs         int64 // remaining as of TurnStartedAtMs
	BlackMs         int64
	TurnStartedAtMs int64
	Untimed         bool
}

func Remaining(c Clock, toMove Color, nowMs int64) (whiteMs, blackMs int64)
func Flagged(c Clock, toMove Color, nowMs int64) (Color, bool)
func OnMove(c Clock, moved Color, nowMs int64) Clock // deduct elapsed, add increment, restart
func UntilFlag(c Clock, toMove Color, nowMs int64) time.Duration
```

Only the side to move loses time. `OnMove` deducts the elapsed interval from the mover, adds the
increment, and stamps a new `TurnStartedAtMs`.

The actor holds **one `*time.Timer`**, armed for exactly `UntilFlag(...)`, rearmed on every move
and disarmed at game end. When it fires the actor re-derives the clock (it does not trust the
timer) and, if the side to move really has flagged, ends the match — subject to the insufficient-
material rule, where a flag is a draw rather than a loss for the flagged side.

`internal/sim` therefore takes `nowMs int64`, unix **milliseconds**. This is a deliberate
deviation from the rest of the fleet, which uses `now int64` seconds everywhere: a 1+0 bullet game
cannot be adjudicated at second resolution. Timestamps *outside* the clock columns
(`started_at`, `ended_at`, `last_seen`) stay in seconds so the schema still reads like its
siblings'. Any function taking millis is named `…Ms` or takes a parameter named `nowMs`, so the
unit is never ambiguous at a call site.

## The move list is the save

A match persists as space-separated UCI plus clock state:

```
moves = "e2e4 e7e5 g1f3 b8c6 f1b5"
```

The position is *always* rebuilt by replaying that list from the start through `internal/sim`.
There is no stored board, no stored FEN, no serialised position struct.

This single decision collapses five features into one code path:

| Feature | Implementation |
| --- | --- |
| Resume a bot game | replay |
| Reconnect to a live game | replay |
| Spectator joining mid-game | replay |
| Match archive playback | replay |
| PGN export | replay (SAN falls out of the replay) |

It also promotes deterministic replay from a test convention to a **storage guarantee**: if the
engine is not deterministic, saved games decode wrong. That is a far better forcing function than
a test suite, and it is why `internal/sim` must never read the wall clock or an unseeded RNG.

The cost is a replay on load — bounded by ~5.5 KB of text and a few hundred microseconds for even
a long game, which is nothing next to an SSH round trip.

## Downtime is credited back

"The clock keeps running while you are disconnected" is the right rule for a player who walked
away. It is the wrong rule for a player whose game was interrupted because *we* redeployed — and
a router restart drops every bridged session on the fleet at once, by design
(`../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md`, failure modes).

So in-progress matches heartbeat:

- The actor writes `last_seen_at` (unix ms) on every autosave tick, default 10 s.
- On boot, before serving, a reconcile pass walks every match with `ended_at IS NULL` and shifts
  `turn_started_at` forward by `nowMs - last_seen_at`.

The player is credited exactly the wall time the process was not running, and not a millisecond
more. Wall time they spent disconnected while the server was up still counts against them, which
is the intended rule.

If the downtime exceeds `CHESS_MATCH_STALE_AFTER` (default 24 h), the match is not credited but
retired: `ended_at = last_seen_at`, `result = "*"`, `termination = "abandoned"`. `*` is PGN's own
marker for an unfinished game, so the archive and the exporter need no special case.

This mirrors `../ssh-farm/internal/game/reconcile.go` in shape — an idempotent, tolerant, run-once
boot pass that logs and skips rows it cannot handle rather than refusing to start.

## What Phase 3 actually adds

Proof that the design holds — the entire multiplayer delta is additive:

| Phase 3 work | Touches `internal/match`? |
| --- | --- |
| Matchmaking queue (`internal/queue`) | No. Calls `Manager.Create` |
| Challenge codes | No. Calls `Manager.Create` |
| Second human seat | No. Attaches a `*Subscriber` with `RoleBlack` |
| Reconnect | No. `Manager.ActiveFor(fp)` then attach; the actor was never told |
| Spectating | No. Attaches a `*Subscriber` with `RoleSpectator` |
| Presence indicator | `EventPresence` already exists and already fires |

The one genuinely new behaviour is **abandonment between two humans**, and Rule 4 already handles
it: a disconnected player's clock runs, so they flag, so the match ends. No abandonment timer, no
"claim victory" key, no second state machine.

## Compliance checklist

Every Phase 2 and Phase 3 task doc must state, in its Spec, which of these it honours and how.
`tests/02` enforces the testable ones.

- [ ] No `if isBot` / `if isSpectator` branching inside `internal/match`'s move handling.
- [ ] Every consumer of `Events()` re-arms its read after each event.
- [ ] Every consumer treats `EventSync` as a replacement, never an increment.
- [ ] No code path decrements a clock. Clocks are read via `sim.Remaining` / `sim.Flagged`.
- [ ] The 1 Hz tick mutates nothing.
- [ ] No board, FEN or position struct is persisted — only the UCI move list and clock state.
- [ ] `internal/sim` contains no `time.Now()` and no unseeded randomness.
- [ ] Fan-out sends are non-blocking and resync on overflow.
- [ ] Stockfish's output is treated as a *suggestion* and validated by `internal/sim` before it
      reaches the board.
