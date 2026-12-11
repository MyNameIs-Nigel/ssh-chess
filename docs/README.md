# GAMBIT — Build Plan Index

This folder is the complete specification for building **ssh-chess**, the arcade's chess game.
Each document under `phase1/`, `phase2/`, `redesign/`, `phase3/` and `tests/` is a
**self-contained task**
written so an agent can pick it up and work on it independently of the others. This README is the
contract that keeps parallel work compatible: read it first, then
[`01-multiplayer-first-architecture.md`](01-multiplayer-first-architecture.md), then your task
file, then the referenced source in the sibling projects.

**Where the build is:** Phases 1 and 2 are complete — the game is playable against bots, with
clocks, persistence and a container image. The Phase 2.5 tabbed shell in
[`redesign/`](redesign/README.md) is built, and its visual vocabulary is being replaced by the
**Clubhouse overhaul** in [`redesign-v2/`](redesign-v2/README.md), delivered as five pull requests
(Canvas, Board, Play, Profile, Finish); the Canvas PR is the first. That sequence finishes before
multiplayer work resumes. Phase 3 is downstream of it and still starts with `phase3/02` (two human
seats), *not* `phase3/01`. Two corrections to the completed specs, both found by building them:
`phase2/06`'s ~120 MB image budget is unreachable (Stockfish embeds a ~64 MB evaluation network,
and it must — an external net file cannot be read from the read-only rootfs the same doc
requires), and `phase2/05`'s acceptance list says a reconnect "lands on the board" while its own
spec puts the resume card on the lobby. The Phase 2 implementation followed the spec; Phase 2.5
moves that resume surface to Play, while Phase 3's live-human reconnect remains direct-to-board.

## The reference projects

| Repo | What to mirror |
| --- | --- |
| `../ssh-farm` | The per-save **actor** pattern (`internal/game/`), SQLite **store** conventions, graceful-shutdown flushing, the boot-time reconcile pass |
| `../ssh-moonminer` | The **server** + middleware stack, `internal/identity/`, `internal/config/`, `internal/version/`, the `theme` package shape, the `cmd/dev-*` split |
| `../ssh-arcadelobby` | The **canonical cross-repo contracts**: bridge/identity protocol, games registry + health, fleet data durability |

**Rule:** when a task doc cites a reference file, mirror its approach. Do not invent a new pattern
a reference repo already solved. Where this game must diverge — and it must, in a few specific
places — the divergence is named and justified in the task doc, not left to taste.

## What the game is

See [`00-concept-and-scope.md`](00-concept-and-scope.md).

One paragraph: GAMBIT is chess over SSH with server-authoritative clocks. You play a bot at one of
four strengths, or you queue for another human on the same arcade, or you hand a friend a challenge
code. Bullet through rapid, plus untimed. Games are **unrated** — no Elo, no ladder, no
leaderboard. Finished games are archived and exportable as PGN; live games can be spectated.

## Stack (locked)

| Dependency | Purpose |
| --- | --- |
| Go 1.26+, `CGO_ENABLED=0` | Single static binary, no cgo |
| `charm.land/wish/v2` | SSH server + middleware |
| `charm.land/bubbletea/v2` | TUI runtime |
| `charm.land/lipgloss/v2` | Styling |
| `github.com/charmbracelet/x/ansi` | Width-correct truncation and cutting |
| `modernc.org/sqlite` | Pure-Go SQLite |
| `github.com/BurntSushi/toml` | Content/balance data |
| `golang.org/x/crypto` | SSH key parsing |
| `golang.org/x/time` | Rate limiting |
| Stockfish (external binary, UCI) | Bot strength only — **never** rules. See `phase2/03` |

Match the versions in `../ssh-moonminer/go.mod` unless newer patch releases exist. Stockfish is
not a Go dependency; it is a process the container ships and talks to over stdin/stdout.

## Package layout (the contract)

Agents working in parallel must respect these boundaries. A task doc owns the packages it lists
under "Deliverables"; touch other packages only in the ways its "Out of scope / handoffs" section
allows.

| Path | Phase | Purpose |
| --- | --- | --- |
| `cmd/ssh-chess/` | 1 | Production entry point. Six lines: call `app.Run()` |
| `cmd/dev-chess/` | 1 | Local dev entry. Presets `CHESS_*` env, then `app.Run()` |
| `cmd/chess-gallery/` | 1, R | Standalone fixture renderer. Redesign adds `component`/`focus`; it never imports game code |
| `internal/app/` | 1 | The shared boot/shutdown sequence |
| `internal/config/` | 1 | `CHESS_*` env parsing and validation |
| `internal/version/` | 1 | `Version` + `Channel` consts → the SSH banner |
| `internal/log/` | 1 | `slog` setup |
| `internal/identity/` | 1 | Direct + proxied identity resolution |
| `internal/server/` | 1 | wish server, middleware, PTY guard, shutdown hooks |
| `internal/tui/theme/` | 1, R, v2 | The Clubhouse look and its plain form, three board palettes, piece styles, colour tokens and mixing |
| `internal/tui/canvas/` | v2 | Pure cell grid every frame is painted on: styled cells, boxes, overlays, pixel blits, run-grouped SGR |
| `internal/tui/focus/` | R | Semantic focus ids, regions, movement and reflow reconciliation |
| `internal/tui/component/` | R | Pure tabs, controls, badges, keybars and dialogs |
| `internal/tui/view/` | 1, R, v2 | View-model structs + **pure** render functions drawn onto a canvas. No bubbletea import |
| `internal/tui/hitbox/` | 1 | Mouse hit registry |
| `internal/tui/` | 1 | The Bubble Tea model: input, event subscription, view-model assembly |
| `internal/sim/` | 2 | The pure chess engine: rules, clocks, FEN/SAN/UCI, replay |
| `internal/match/` | 2 | Match actor, subscribers, event fan-out, manager |
| `internal/bot/` | 2 | `Bot` interface; `native/` and `uci/` implementations |
| `internal/store/` | 2 | SQLite: accounts, matches, migrations |
| `internal/handle/` | 2 | Generated player handles from key fingerprints |
| `internal/queue/` | 3 | Matchmaking queue actor + challenge codes |
| `internal/pgn/` | 3 | PGN rendering from replayed UCI |
| `data/` | 1 | Embedded TOML: time controls, bot levels, handle wordlists |
| `var/` | — | Runtime data. Gitignored, never committed |

**Key inter-area interfaces** (define these first; everything else builds against them):

1. Pure `view` structs and `view.Render*(v, appearance, w, h)` — the seam between "what is true"
   and "what it looks like". The gallery and the live game both go through it. Established in
   `phase1/02`; its redesigned models, components and composed appearance are specified by
   `redesign/01`–`redesign/03`.
2. `sim.Position`, `sim.Move`, `sim.Clock` — the pure engine's types. Defined in `phase2/01`.
3. `match.Subscriber` — `Events() <-chan Event` + `Submit(Intent) error`. Humans, bots and
   spectators are all subscribers. Defined in `phase2/02`.
4. `bot.Bot` — `Move(ctx, pos, clock, seat) (sim.Move, error)`. Defined in `phase2/03`.

## Build order and parallelism

```
Phase 1 — Proof of Concept
  1a (parallel):   phase1/01 repo skeleton   phase1/02 theme + layout
  1b (parallel):   phase1/03 gallery         phase1/04 board render + input
  1c:              phase1/05 ssh server + arcade identity

Phase 2 — Single Player (Alpha)
  2a (parallel):   phase2/01 rules engine    phase2/04 store
  2b:              phase2/02 match actor + clocks
  2c (parallel):   phase2/03 bot drivers     phase2/05 single-player flow + TUI
  2d (parallel):   phase2/06 deployment      tests/01  tests/02

Phase 2.5 — Tabbed TUI Redesign
  R1:              redesign/01 component system + focus
  R2:              redesign/02 appearance preferences + persistence
  R3:              redesign/03 gallery + responsive prototypes
  R4a (parallel):  redesign/04 tabbed shell      redesign/06 scalable board
  R4b:             redesign/05 setup + results + dialogs
                   (after redesign/04; may overlap redesign/06)
  R5:              redesign/07 integration + accessibility + regression

Phase 2.6 — Clubhouse overhaul (redesign-v2, five PRs against main)
  V1: canvas + tokens + focus    V2: sprites + board    V3: header, Play, setup
  V4: profile + appearance       V5: result, games, help, dialogs, 80x24, plain

Phase 3 — Multiplayer (Beta)
  3a:              phase3/02 two human seats + reconnect
  3b (parallel):   phase3/01 matchmaking     phase3/04 archive + PGN
  3c:              phase3/03 spectating
  3d:              tests/03 e2e + durability
```

Dependencies in summary:

- The pure view seam began in `phase1/02`; current visual work bottoms out on `redesign/00` and
  `redesign/01`–`redesign/03`.
- Everything stateful bottoms out on `phase2/01` (the engine) and `phase2/02` (the actor).
- Phase 3 starts only after `redesign/07`. It fills reserved UI surfaces; it does not invent a
  second navigation system.
- Phase 3 adds no new actor concepts. If it needs one, `01-multiplayer-first-architecture.md` got
  something wrong — fix that doc first, then the code.

### Redesign branch workflow

`redesign` is the Phase 2.5 integration branch. Each redesign task uses a dash-named branch such
as `redesign-04-tabbed-shell-and-dashboard` and opens its pull request **into `redesign`**, never
directly into `main`, `phase2` or a Phase 3 branch. The full branch list and task dependency graph
are in [`redesign/README.md`](redesign/README.md).

## Task-doc format

Every task file follows the same shape so agents can execute without extra context:

- **Goal** — one paragraph of intent.
- **References** — exact files to mirror, as a table.
- **Deliverables** — the packages and files to create.
- **Spec** — requirements, including exact signatures, formulas and values.
- **Acceptance criteria** — a checklist the work must pass.
- **Out of scope / handoffs** — what belongs to a different task.

## Project-wide conventions (apply to every task)

1. **Never commit runtime data or keys.** `var/`, `*.db`, host keys are gitignored.
2. **Middleware order matters** in `server.New()` — wish runs middleware bottom-up. Logging and
   rate limiting outermost, session attach adjacent to the Bubble Tea handler.
3. **Sim purity.** `internal/sim` takes timestamps and RNG state as arguments and never reads the
   wall clock. Deterministic replay is a test requirement *and* a storage requirement — see
   convention 5.
4. **`internal/sim` speaks milliseconds.** `nowMs int64` (unix milliseconds), not seconds. This is
   a deliberate, documented deviation from the rest of the fleet: a 1+0 bullet game cannot be
   adjudicated at second resolution. Persistence timestamps outside the clock columns stay in
   seconds so the schema still reads like its siblings'.
5. **The move list is the save.** A match persists as space-separated UCI plus clock state. The
   position is always rebuilt by replaying that list through `internal/sim`. Resume, spectator
   join and PGN export are the same replay. Never persist a derived board.
6. **The engine binary never rules on legality.** Stockfish suggests moves. `internal/sim` decides
   whether a move is legal, whether the game is over, and who won. A malfunctioning, hostile or
   absent engine must degrade bot strength and nothing else.
7. **The actor never blocks on a subscriber.** Event fan-out is non-blocking; a full channel means
   drop, mark desynced, and send a full snapshot next. One stuck client cannot stall a live game.
8. **Raw-session messages use `\r\n`** line endings (no tty cooking before the TUI starts).
9. **Graceful shutdown is load-bearing.** SIGTERM must flush every live match before exit.
10. **Content lives in TOML, not code.** Time controls, bot levels and handle wordlists live in
    `data/*.toml`, embedded at build time, overridable via `CHESS_DATA_DIR`.
11. **Windows host support.** Mirror `../ssh-moonminer/internal/server/teaprogram.go` (color-profile
    forcing + `cursorDownWriter`) verbatim. Sessions render garbage on Windows hosts without it.
12. **Docker runtime is hardened, but not distroless.** `alpine:3`, non-root uid 65532, read-only
    root FS, only the data volume and `/tmp` writable.
13. **This game lives behind the arcade router.** Identity resolves both direct and proxied
    connections; persistence follows Litestream + S3.
14. Run `go build ./...`, `go vet ./...`, `go test ./...` before declaring a task done. CI also
    runs `go test -race ./...`; race conditions have historically surfaced only there.

## Document map

| Doc | Task |
| --- | --- |
| [`00-concept-and-scope.md`](00-concept-and-scope.md) | What GAMBIT is, its delivery sequence, and what it deliberately is not |
| [`01-multiplayer-first-architecture.md`](01-multiplayer-first-architecture.md) | **Keystone.** Seats and drivers, event push, non-blocking fan-out, derived clocks |
| [`phase1/01-repo-skeleton-and-config.md`](phase1/01-repo-skeleton-and-config.md) | `go.mod`, config, version, log, app, the two `cmd/` entry points |
| [`phase1/02-theme-system-and-layout.md`](phase1/02-theme-system-and-layout.md) | Historical visual shell; pure view/width/hitbox foundations retained |
| [`phase1/03-screen-gallery.md`](phase1/03-screen-gallery.md) | Historical six-screen gallery; standalone fixture/golden boundary retained |
| [`phase1/04-board-rendering-and-input.md`](phase1/04-board-rendering-and-input.md) | Input and square-state contract retained; fixed geometry superseded |
| [`phase1/05-ssh-server-and-arcade-identity.md`](phase1/05-ssh-server-and-arcade-identity.md) | wish server, middleware, identity, version banner, dev registry swap |
| [`phase2/01-rules-engine-and-perft.md`](phase2/01-rules-engine-and-perft.md) | Move generation, legality, termination, FEN/SAN/UCI, perft |
| [`phase2/02-match-actor-and-clocks.md`](phase2/02-match-actor-and-clocks.md) | The match actor, subscribers, events, the flag timer, offers |
| [`phase2/03-bot-drivers-native-and-stockfish.md`](phase2/03-bot-drivers-native-and-stockfish.md) | `bot.Bot`, the native negamax fallback, the Stockfish UCI pool |
| [`phase2/04-store-durability-and-resume.md`](phase2/04-store-durability-and-resume.md) | SQLite schema, migrations, resume, downtime credit, shutdown flush |
| [`phase2/05-single-player-flow-and-tui.md`](phase2/05-single-player-flow-and-tui.md) | Single-player driver/actor contract retained; old title/lobby UI superseded |
| [`phase2/06-deployment-and-fleet-onboarding.md`](phase2/06-deployment-and-fleet-onboarding.md) | Dockerfile with Stockfish, Litestream, CI/CD, compose, registry swap |
| [`redesign/README.md`](redesign/README.md) | **Phase 2.5 index.** Build order, branch/PR workflow and precedence |
| [`redesign/00-ux-vision-and-information-architecture.md`](redesign/00-ux-vision-and-information-architecture.md) | **Redesign keystone.** Tabbed Clubhouse UX, responsive and appearance contracts |
| [`redesign/01-component-system-and-focus.md`](redesign/01-component-system-and-focus.md) | Boxed components, tabs, semantic focus and full hitboxes |
| [`redesign/02-appearance-preferences-and-persistence.md`](redesign/02-appearance-preferences-and-persistence.md) | Independent chrome/board/size and backward-compatible persistence (chrome retired in redesign-v2 PR 4) |
| [`redesign/03-gallery-and-responsive-prototypes.md`](redesign/03-gallery-and-responsive-prototypes.md) | Scenario gallery for pages, setup, dialogs, responsive states and board sizes |
| [`redesign/04-tabbed-shell-and-dashboard.md`](redesign/04-tabbed-shell-and-dashboard.md) | Live Play/Games/Profile/Help shell and direct dashboard entry |
| [`redesign/05-play-setup-results-and-dialogs.md`](redesign/05-play-setup-results-and-dialogs.md) | Boxed setup/results and shared dialog behavior |
| [`redesign/06-scalable-board-and-gameplay-layout.md`](redesign/06-scalable-board-and-gameplay-layout.md) | Variable board cells, largest-fit policy and adaptive gameplay layout |
| [`redesign/07-integration-accessibility-and-regression.md`](redesign/07-integration-accessibility-and-regression.md) | End-to-end, accessibility, responsive and architecture regression gate |
| [`redesign-v2/README.md`](redesign-v2/README.md) | **Visual overhaul keystone.** Clubhouse tokens, canvas, pixel sprites, per-screen layouts and the five-PR rollout; amends `redesign/00`'s visual vocabulary |
| [`phase3/01-matchmaking-queue-and-challenges.md`](phase3/01-matchmaking-queue-and-challenges.md) | The queue actor, pairing by wait time, challenge codes |
| [`phase3/02-two-human-seats-and-reconnect.md`](phase3/02-two-human-seats-and-reconnect.md) | Two human subscribers, presence, reconnect, the running clock |
| [`phase3/03-spectating.md`](phase3/03-spectating.md) | Spectator subscribers, the watch list, privacy defaults |
| [`phase3/04-archive-and-pgn-export.md`](phase3/04-archive-and-pgn-export.md) | The archive screen and PGN rendered from replayed UCI |
| [`tests/01-engine-perft-and-determinism.md`](tests/01-engine-perft-and-determinism.md) | Perft tables, golden replays, notation round-trips |
| [`tests/02-actor-clock-and-concurrency.md`](tests/02-actor-clock-and-concurrency.md) | Actor concurrency under `-race`, clock precision, slow-subscriber safety |
| [`tests/03-e2e-durability-and-restore.md`](tests/03-e2e-durability-and-restore.md) | End-to-end over a real listener, restart survival, restore drill |
| [`runbooks/stockfish.md`](runbooks/stockfish.md) | Operating the engine pool in production |

[Capture development SSH screens and test terminal behavior](../scripts/tui-tools/README.md)
