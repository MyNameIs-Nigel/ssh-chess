# Phase 2 · 03 — Bot Drivers: Native & Stockfish

**Phase:** 2 · **Depends on:** phase2/01, phase2/02 · **Blocks:** phase2/05 ·
**Parallel-safe with:** phase2/05

## Goal

Give the player six opponents worth playing, from "I have just learned the rules" to "I am not
going to win this."

Strength comes from **Stockfish**, spoken to over UCI as a child process. Everything else — the
fallback when Stockfish is missing, the deterministic opponent the test suite needs, and the
weakest level, which needs to be genuinely weak rather than artificially crippled strong — comes
from a small **native** negamax engine built on `internal/sim`.

Two rules govern this entire task:

1. **Stockfish suggests; `internal/sim` decides.** Every move that comes back over UCI is parsed
   and validated against the legal move list before it can touch a board. A malfunctioning,
   hostile, or maliciously-substituted engine binary must be able to degrade bot strength and
   nothing else.
2. **An engine failure must never end a match.** Timeout, crash, garbage output, exhausted pool —
   every one of them falls back to the native bot *for that move* and logs. The player sees a
   slightly weaker move, not a lost game.

## References

| File | What to take |
| --- | --- |
| `internal/sim/` (phase2/01) | `LegalMoves`, `Apply`, `FEN`, `ParseUCI`, `UCIList` |
| `internal/match/` (phase2/02) | `Subscriber`, `Events()`, `Submit`, `Snapshot` |
| `01-multiplayer-first-architecture.md` | Rule 1 — the driver loop is the same shape the TUI uses |
| `../ssh-moonminer/internal/sim/rng.go` | Seeded splitmix64 for the native bot's tie-breaking and blunder rolls |
| `../ssh-moonminer/internal/content/content.go` | The TOML load + validate pattern for `botlevels.toml` |

UCI protocol reference: the specification shipped with Stockfish (`uci`, `isready`, `ucinewgame`,
`position`, `go`, `bestmove`, `setoption`). Only that subset is needed.

## Deliverables

- `internal/bot/` — `bot.go` (interface + `Drive`), `levels.go`, `errors.go`
- `internal/bot/native/` — `native.go`, `search.go`, `eval.go`, and tests
- `internal/bot/uci/` — `engine.go`, `pool.go`, `protocol.go`, and tests
- `data/botlevels.toml`
- `internal/app/app.go` — construct the pool, register its shutdown hook

## Spec

### The interface and the driver

```go
type Bot interface {
	Move(ctx context.Context, g sim.Game, seat sim.Color) (sim.Move, error)
	Name() string  // "ROOK · LEVEL 4"
}

// Drive is the bot's entire integration with a match. It is deliberately the same
// loop shape internal/tui runs — see 01-multiplayer-first-architecture.md Rule 1.
func Drive(ctx context.Context, sub *match.Subscriber, b Bot, seat match.Seat, log *slog.Logger) error
```

`Drive` reads `sub.Events()`, and whenever a snapshot shows it is the bot's turn and the match is
ongoing, calls `b.Move` and `sub.Submit(match.IntentMove{...})`. It handles `EventSync` as a
replacement (never an increment), re-reads after every event, and returns on `EventResult` or a
closed channel.

`Drive` runs in its own goroutine, spawned when a single-player match is created and cancelled
when it ends. It must survive `sub.Submit` returning `ErrNotYourTurn` — a race with `EventSync`
can produce one legitimately — by logging at debug and continuing.

### Thinking time

A bot that answers instantly feels like a lookup table, and a bot that thinks for 8 seconds in a
1+0 bullet game is a bug. Both are solved by budgeting from the bot's own clock, which it is
spending:

```go
budgetMs = clamp(remainingMs / 30, level.MinThinkMs, level.MaxThinkMs)
```

Plus a small floor so even a forced recapture takes ~250 ms — instant replies read as
disrespectful in a way that is hard to articulate but immediately obvious.

Untimed games use `level.MaxThinkMs` directly.

### The six levels

`data/botlevels.toml`, loaded and validated by `internal/content`:

| Lvl | Name | Engine | Native fallback | Feel |
| --- | --- | --- | --- | --- |
| 1 | **PAWN** | *native only* | depth 1, 35 % blunder | Hangs pieces. Beatable by someone who learned the rules today |
| 2 | **KNIGHT** | `UCI_Elo 1320` | depth 2 | Sees one move ahead. Punishes free material |
| 3 | **BISHOP** | `UCI_Elo 1600` | depth 3 | Has a plan, occasionally a bad one |
| 4 | **ROOK** | `UCI_Elo 1900` | depth 4 | Solid club player |
| 5 | **QUEEN** | `UCI_Elo 2400` | depth 4 | You will need to be good |
| 6 | **KING** | full strength | depth 4 | No |

Level 1 is native-only on purpose: Stockfish's `UCI_LimitStrength` floor is around 1320 Elo, which
is far too strong for a first game, and weakening it further by mangling its search produces
strange, unhuman moves rather than weak ones. A shallow search with an honest blunder rate loses
material the way a beginner does.

```toml
[[level]]
id            = 1
name          = "PAWN"
engine        = "native"           # "native" | "stockfish"
native_depth  = 1
blunder_pct   = 35
min_think_ms  = 250
max_think_ms  = 900

[[level]]
id            = 2
name          = "KNIGHT"
engine        = "stockfish"
uci_elo       = 1320
native_depth  = 2                  # used when Stockfish is unavailable
blunder_pct   = 0
min_think_ms  = 250
max_think_ms  = 1500
# … levels 3–6
```

Validation: ids are exactly 1..6 with no gaps, names unique, `blunder_pct` in 0–100,
`min_think_ms <= max_think_ms`, and any level with `engine = "stockfish"` must also set a usable
`native_depth` so the fallback is never undefined.

### The native bot

Negamax with alpha-beta, iterative deepening to `native_depth`, MVV-LVA capture ordering, and a
quiescence search that resolves captures so it does not hang a queen at the horizon. Evaluation is
material plus piece-square tables plus a small mobility term. That is enough — this bot's jobs are
to be weak on demand, deterministic for tests, and present when Stockfish is not.

**Determinism is a hard requirement.** Given the same position, depth and seed, it must return the
same move every time. Seed from the match id so a given game is reproducible but different games
differ. Equal-scoring moves are broken by the seeded RNG, never by map iteration order — the
classic accidental non-determinism in Go.

`blunder_pct` rolls once per move: on a hit, play a random legal non-losing-to-mate move instead of
the best one. Do not blunder into immediate mate — a bot that hangs mate in one every third move
is not fun, it is broken.

### The Stockfish pool

```go
type Pool struct{ /* sem chan struct{}, free []*engine, mu, cfg, log */ }

func NewPool(cfg config.Config, log *slog.Logger) *Pool
func (p *Pool) Available() bool // false when the path is empty, MaxEngines is 0, or probing failed
func (p *Pool) Best(ctx context.Context, g sim.Game, opt Options) (sim.Move, error)
func (p *Pool) Shutdown(ctx context.Context) error
```

**Acquire an engine per move, not per match.** An engine is only needed while it is thinking; a
process held for the duration of a 10-minute game is 10 minutes of resident memory doing nothing.
Warm processes return to a free list and are reused after `ucinewgame`.

The pool is bounded by `CHESS_MAX_ENGINES` (default 4). When it is exhausted, `Best` waits on the
semaphore bounded by `ctx` — the bot is genuinely thinking, and it is spending its own clock, so
waiting is honest. If `ctx` expires first, that is a fallback, not an error.

Startup probe: at boot, if `CHESS_STOCKFISH_PATH` is non-empty and `MaxEngines > 0`, spawn one
engine, complete the `uci` → `uciok` handshake, and log the reported engine name and version. On
failure log at **warn** — `stockfish unavailable, all bots fall back to the native engine` — and
set `Available() == false`. A missing engine is a degraded deployment, not a failed one; the game
must still boot and still be playable.

Per-move exchange:

```
setoption name Threads value <CHESS_ENGINE_THREADS>
setoption name Hash value <CHESS_ENGINE_HASH_MB>
setoption name UCI_LimitStrength value true      # omitted at level 6
setoption name UCI_Elo value <level.uci_elo>     # omitted at level 6
ucinewgame
isready                     → readyok
position startpos moves e2e4 e7e5 …
go movetime <budgetMs>
                            → bestmove e7e5 [ponder …]
```

Send `position startpos moves …` using `sim.UCIList(g)` — the same string that is persisted. One
serialisation format, used everywhere, is worth more than a marginal optimisation.

Hard rules for the protocol layer:

- Every read is deadline-bounded by `CHESS_ENGINE_TIMEOUT` (default 10 s). A hung engine is killed,
  not waited on.
- `bestmove (none)` or `bestmove 0000` means the engine thinks there are no moves. Trust
  `internal/sim` instead and fall back.
- The returned move is parsed with `sim.ParseUCI` and checked for membership in `LegalMoves`.
  **A move that fails either check is discarded, the engine is killed and not returned to the
  pool, and the native bot answers instead** — with a `warn` log naming the engine's output.
- Kill the process group on shutdown; never leave orphans. `Shutdown` drains the free list and
  waits, bounded by `ctx`.
- stderr is read and logged at debug, never discarded — it is the only diagnostic when an engine
  misbehaves.

### Resource budget

Four engines × 16 MB hash, plus process overhead and the Go runtime, does not fit the fleet's
usual `mem_limit: 256m`. `phase2/06` raises the chess service to **512 m**; note the dependency
here so the two do not drift.

## Acceptance criteria

- [ ] `internal/bot` imports `internal/match` but **`internal/match` does not import
      `internal/bot`** — assert with `go list -deps`. Rule 1, mechanically.
- [ ] Native bot determinism: the same position, depth and seed return the same move across 1 000
      runs, and across two separate processes.
- [ ] Native bot at depth ≥ 2 finds mate in one in a table of 20 positions, and never plays a move
      that hangs mate in one when `blunder_pct = 0`.
- [ ] `blunder_pct = 100` still never plays into mate in one.
- [ ] `content` rejects a `botlevels.toml` with a gap in ids, a duplicate name, `blunder_pct` of
      101, `min_think_ms > max_think_ms`, or a stockfish level with no `native_depth`.
- [ ] With `CHESS_STOCKFISH_PATH=""`, the process boots, logs the warn, `Available()` is false, and
      all six levels play through a full game using the native engine.
- [ ] With `CHESS_STOCKFISH_PATH=/bin/false` (a binary that exits immediately) the probe fails
      cleanly and the game is still fully playable.
- [ ] A fake UCI engine (a Go test binary speaking the protocol on stdio) covers: a normal
      `bestmove`; an **illegal** `bestmove` — asserted to be discarded, the engine killed, and a
      native move submitted; `bestmove (none)`; a hang, asserted to time out and fall back; a
      crash mid-`go`; and garbage output.
- [ ] Pool exhaustion: with `CHESS_MAX_ENGINES=1` and three concurrent bot matches, all three
      complete, none deadlocks, and the test finishes under `-race`.
- [ ] `Shutdown` leaves no child processes — assert by checking the process table, or by having
      the fake engine write a file on exit.
- [ ] An integration test plays a full game at every one of the six levels against a scripted
      opponent and asserts each reaches a terminal result.

## Out of scope / handoffs

- Building or shipping the Stockfish binary — `phase2/06` owns the Dockerfile stage, the pinned
  version, the `ARCH` choice and the GPL obligations.
- Choosing a level in the UI — `phase2/05`.
- Any analysis feature for players (eval bars, best-move hints). Explicitly excluded in
  `00-concept-and-scope.md`; the pool must not grow an API for it.
- Opening books, endgame tablebases, pondering. `go ponder` is never sent.
