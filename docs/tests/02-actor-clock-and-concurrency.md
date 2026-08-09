# Tests 02 — Actor, Clock & Concurrency

**Phase:** 2 · **Depends on:** phase2/02, phase2/03 · **Blocks:** nothing ·
**Parallel-safe with:** tests/01, phase2/06

## Goal

Prove the four rules of `01-multiplayer-first-architecture.md` hold, mechanically, so that a later
change that violates one fails a test instead of shipping.

Every rule in that document has a failure mode that is invisible in single-player and obvious the
moment two humans play. This suite is how they become visible in CI instead of in production.

## References

| File | What to take |
| --- | --- |
| `01-multiplayer-first-architecture.md` | **Normative.** The compliance checklist is this task's outline |
| `../ssh-farm/internal/game/game_test.go` | `TestShutdownFlushesAndKicksEveryone`, `TestTakeoverKicksOlderSession`, `TestIntentsValidateAgainstAuthoritativeState` |
| `../ssh-farm/internal/leaderboard/concurrency_test.go` | Concurrent-access test shape |
| `phase2/02`, `phase2/03` | The behaviour under test |

## Deliverables

- `internal/match/compliance_test.go` — one test per checklist item, named after it
- `internal/match/clock_test.go` — clock precision and flag timing
- `internal/match/concurrency_test.go` — race and load tests
- `internal/match/testutil/` — the synthetic clock, a scripted driver, a slow subscriber
- `internal/bot/uci/fakeengine/` — a UCI-speaking test binary

## Spec

### The synthetic clock

**No test in this suite may call `time.Sleep` to advance a game clock.** Sleeping is slow, flaky,
and cannot express "1 500 ms have passed" precisely. Inject the clock:

```go
package testutil

type Clock struct{ mu sync.Mutex; nowMs int64 }
func (c *Clock) NowMs() int64
func (c *Clock) Advance(d time.Duration)
```

`match.Manager` takes a `nowMs func() int64` (defaulting to `time.Now().UnixMilli`). The flag
timer is the one thing that cannot be purely synthetic — it is a real `*time.Timer` — so expose a
test hook that fires it manually, and have the actor re-derive from the injected clock when it
does. That combination gives exact control with no sleeping.

### Rule 1 — no bot knowledge in the actor

- An AST or `go list -deps` test asserting `internal/match` does not import `internal/bot`.
- A grep test over `internal/match` for `isBot`, `IsBot`, `Bot`, `spectator`-conditioned move
  handling.
- **The substitution test:** run one complete game with a bot in the black seat, and an identical
  game with a scripted human driver making the same moves. Assert the resulting `Snapshot`s,
  persisted rows and event sequences are identical apart from the seat occupant. If the actor has
  learned to treat bots differently, this diverges.

### Rule 2 — every consumer re-arms

- **The N-move test:** a scripted opponent plays 15 consecutive moves; assert the consumer saw all
  15. Run it against the TUI model and against `bot.Drive`.
- **The mutation test, documented:** the test file header must record that removing the re-arm in
  `internal/tui` makes this fail at move 2, and that this was verified by hand. Whoever
  "simplifies" the re-arm away needs to find that note.
- Assert `EventSync` is treated as a replacement: inject a sync carrying a position unreachable
  from the consumer's current view and assert the consumer displays it rather than erroring or
  merging.

### Rule 3 — the actor never blocks

The headline test of this suite:

```
Given one subscriber that never reads its channel,
When the two players complete a 60-move game,
Then every other subscriber received all 60 EventMoves,
And no operation took longer than the actor's own processing time,
And the slow subscriber's channel ends with an EventSync matching the final position.
```

Variants: 20 slow subscribers; a subscriber that reads one event then stops; a subscriber whose
channel is full at the exact moment the match ends.

Assert the timing bound with a deadline on the fast path, not by measuring wall time — measure
that the fast subscriber received move N before the test's own barrier, not that it took under
X ms. Wall-clock assertions are how a suite becomes flaky on a loaded CI runner.

### Rule 4 — clocks are derived

- Table-driven `sim.Remaining` / `Flagged` / `OnMove` / `UntilFlag` over: increment applied; only
  the mover loses time; clamped at zero; exact millisecond boundaries (`remaining == 0` versus
  `remaining == 1`); untimed short-circuits.
- **The tick-independence test:** run a complete game with the render tick suppressed entirely and
  assert the result, the clocks and the persisted row are identical to a run with it enabled.
- **Flag precision:** advance the synthetic clock to exactly `remaining - 1` ms and assert not
  flagged; advance 1 more and assert flagged.
- **The late-move test:** submit a legal move after the mover's flag has fallen; assert the match
  ends on time and the move is not applied.
- **Timeout versus insufficient material:** the flagged side loses normally, but draws when the
  opponent has only a lone king.
- Assert no code decrements a clock: a grep for `-=` and `--` against clock fields in
  `internal/match` and `internal/tui`.

### Concurrency

All under `-race`:

- Two drivers plus five spectators on one actor, 200 moves, no data race and no lost event.
- 50 goroutines calling `Manager.Join` / `Watch` / `Close` on the same match id.
- `Shutdown` racing against active moves: assert every match flushed, no panic, no send on a
  closed channel.
- Seat takeover racing against a move from the incumbent: exactly one wins, the loser gets a clean
  error, the position is consistent.
- Goroutine-leak check (`goleak` or a manual count) after each test: actors, drivers, flag timers
  and engine processes all exit.

### The fake UCI engine

A tiny Go binary in `internal/bot/uci/fakeengine/`, built by the test, speaking UCI on stdio and
scriptable via argv or an env var to: reply normally; reply with an **illegal** move; reply
`bestmove (none)`; hang; exit mid-`go`; emit garbage; be slow but valid.

This is what makes `phase2/03`'s "an engine failure must never end a match" testable without
Stockfish installed, which matters because **CI has no Stockfish and must not need one.**

## Acceptance criteria

- [ ] Every box in `01-multiplayer-first-architecture.md` § Compliance checklist has a named test,
      and `compliance_test.go`'s header maps checklist item → test function.
- [ ] No test in `internal/match` calls `time.Sleep` to advance a game clock — assert with a grep
      test over the package's own test files.
- [ ] The substitution test passes: bot and scripted-human games are indistinguishable at the
      actor.
- [ ] The 15-move re-arm test passes for both the TUI model and `bot.Drive`.
- [ ] The slow-subscriber test passes with 1 and with 20 slow subscribers.
- [ ] Flag precision is exact at the millisecond boundary in both directions.
- [ ] The tick-independence test passes.
- [ ] The fake engine covers all seven scripted behaviours, and each falls back to native without
      ending the match.
- [ ] `go test -race ./internal/match/... ./internal/bot/...` passes 20 consecutive runs — flakes
      here are real bugs, so run it in a loop before declaring done.
- [ ] No goroutine leaks after any test.
- [ ] The suite completes in under 60 s, without Stockfish installed.

## Out of scope / handoffs

- Engine correctness — `tests/01`.
- SSH transport, persistence across process restarts, Litestream — `tests/03`.
- Load testing beyond what fits in a unit test. If a capacity question comes up, it belongs in
  `runbooks/stockfish.md`, not here.
