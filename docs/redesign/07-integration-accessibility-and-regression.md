# Redesign 07 — Integration, Accessibility & Regression

**Phase:** Redesign · **Depends on:** redesign/01 through redesign/06 ·
**Blocks:** Phase 3 ·
**Parallel-safe with:** nothing (this is the composed Phase 2.5 gate)

## Goal

Prove the redesigned shell as one product: dashboard → setup → board → dashboard/resume → result,
through keyboard and mouse, across terminal sizes and appearance combinations. Close transitional
APIs, enforce accessibility and pure-gallery boundaries, and demonstrate that no gameplay,
authority or persistence contract regressed.

This task adds no destination or backend. If an integration test exposes a defect, fix it in the
package that owns it and add the narrow regression there as well as the end-to-end assertion here.

## References

| File | Contract |
| --- | --- |
| [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md) | Whole-product UX and supersession boundary |
| [`README.md`](README.md) | Build order and shared completion gates |
| `docs/01-multiplayer-first-architecture.md` | Actor authority, subscriber behavior, reconnect and clock invariants |
| `docs/tests/02-actor-clock-and-concurrency.md` | Actor/clock race, precision and non-blocking-subscriber gates |
| `internal/tui/flow_test.go` | Direct model driving, event draining and deterministic time |
| `internal/tui/view/view_test.go` | Purity, width, ASCII, zero-value and goldens |
| `internal/store/migrations_test.go` | Forward migration and reopen durability |
| `cmd/chess-gallery/main_test.go` | Gallery dependency and CLI contract |
| `.github/workflows/ci.yml` | Vet, build and race gates |

## Deliverables

- `internal/tui/redesign_flow_test.go` — complete semantic keyboard and mouse flows.
- `internal/tui/accessibility_test.go` — focus, no-colour, ASCII, keybar and size matrices.
- Focused package regressions discovered while composing the redesign.
- Final gallery scenario/golden review and dependency enforcement.
- Removal of transitional title/lobby/menu/theme APIs and stale tests/goldens.
- Updated code comments/help output where the live implementation differs from old terminology.

Do not add a second test-only model or fake renderer. Tests drive the production root model and
inspect production pure views/output.

## Spec

### Close transitional paths

Remove, when no production caller remains:

- Live `scrTitle` and `TitleView`.
- Old lobby/profile/archive row-menu renderers and `menuRows`.
- Parallel visual/action slices and index-based selection fields.
- Deprecated monolithic `theme.Theme`, `Theme`/`SetTheme` store wrappers.
- Gallery `-theme` shorthand.
- Goldens named for title/lobby screens.

Retain a type only if Phase 3 has a documented use and the type matches the redesign contract.
"Maybe useful later" is not enough.

Repository search tests or static dependency checks assert that live TUI dispatch uses semantic
ids and that `cmd/chess-gallery` does not import game code.

### Deterministic integration harness

Reuse the current in-memory store, fixed clock and scripted bot. Add helpers that:

- Construct a model at an explicit terminal size and appearance.
- Send `tea.WindowSizeMsg`, key and mouse messages.
- Resolve a semantic component id to its current hitbox center.
- Drain match events with bounded timeouts and re-arm verification.
- Strip ANSI and inspect exact rows without sleeping.

The semantic mouse helper intentionally uses the rendered registry; it must fail if a control is
visible but has no full hitbox. Do not hardcode current pixel coordinates in flow tests.

### Required product journeys

#### 1. First connection, keyboard only

1. New account enters Play directly with Play a Bot focused.
2. Open setup.
3. Choose Knight, 3+2 and Black through chooser controls.
4. Confirm the Start summary.
5. Start exactly one match and reach Board.
6. Enter one move with cursor keys and one with typed notation.
7. Open/close gameplay Help and verify the clock continues deriving.
8. Press Escape to Play; Resume is first/focused and the match remains live.
9. Resume and finish through the scripted bot.
10. See authoritative result, choose Rematch, then return to Dashboard.

Assert event reads re-arm, no local optimistic move appears and the store's move/clock state is the
authoritative state after each accepted event.

#### 2. Full mouse parity

Using hitbox centers:

1. Click Profile tab.
2. Click/cycle Chrome, Board and Size controls.
3. Click Play and Play a Bot.
4. Choose setup values and Start.
5. Click all four corners of representative board squares at the effective geometry.
6. Click dialog Cancel/Confirm controls.
7. Click result Dashboard.

Each click must resolve the same semantic action or logical square as the equivalent key path.
Border cells are included. Clicking gaps/labels/base behind a modal changes nothing.

#### 3. Appearance persistence and fallback

- Select Parchment chrome, Ivory board and Large size.
- Verify immediate dashboard and board preview.
- Trigger rapid changes while one store command is held; release it and prove the final complete
  preference wins.
- Reconnect and verify requested values.
- Resize down and prove only effective size changes.
- Inject one unknown stored value at a time and prove two valid values survive.
- Reopen a migrated v1 account and prove its old theme yields matching chrome/board.
- Inject save failure and prove preview/warning/recovery.

#### 4. Resume and reconnect

- Deliberate board Escape lands on Play/Resume; clock keeps running.
- Phase 2 SSH reconnect lands on Play/Resume after replay with correct derived clock.
- The production session landing-mode seam can select direct Board in a focused test without
  implementing human seats.
- A finished match cannot leave a dead Resume action.

#### 5. Unavailable and error states

- Multiplayer, Watch and Archive explain their real status and call no Phase 3 dependency.
- Empty content disables Start and provides a recoverable Problem dialog.
- Disconnect warns when a live match continues and focuses Cancel.
- Resign focuses Cancel and submits once only after Confirm.
- Promotion and synthetic draw offer preserve their input semantics.

### Terminal matrix

Run shell/page/gameplay assertions at:

| Size | Purpose |
| --- | --- |
| 79×24 | Below-floor resize prompt |
| 80×24 | Supported minimum, compact dashboard |
| 95×24 | Last compact width |
| 96×24 | First comfortable width/reflow |
| 100×30 | Common terminal, expected Large opportunity |
| 119×30 | Last comfortable width |
| 120×40 | Wide cap and Large board |
| 160×50 | Outer margin/cap; controls must not stretch arbitrarily |

For every supported size:

- No output row exceeds terminal width.
- No required action falls below frame height.
- Focused id survives resize where that id remains present.
- The focus order is semantic reading order.
- Every rendered action has one non-zero hitbox within bounds.
- Board hitboxes do not overlap controls.

Do not golden all sizes. Geometry assertions catch systematic problems; select 80×24, 100×30 and
120×40 for representative full-screen goldens.

### Appearance and accessibility matrix

Unit render sweeps cover all 5 chrome × 5 board × 3 effective geometries. Integration journeys use
representative combinations:

- Ivory/Ivory.
- Parchment/Ivory.
- Ivory/Parchment.
- Neon/Brutalist board.
- Brutalist chrome with every board.

For no-colour/ASCII runs:

- Strip ANSI and prove idle/focused/chosen/locked controls remain textually distinct.
- Verify focus never depends only on foreground/background colour.
- Verify Brutalist chrome contains only ASCII and no colour SGR; only the already approved
  bold/dim/reverse attributes may remain.
- Verify checks, legal targets, last move, selection, low clock and side to move retain a marker.
- Verify key hints name the actual accepted keys.
- Verify decorative glyph loss never removes a word/action.

No automated WCAG ratio claim is made for terminal colours whose displayed RGB depends on the
client. Keep existing documented palette calculations and add semantic no-colour assertions.

### Focus restoration matrix

Test focus after:

- Compact ↔ comfortable resize.
- Theme/board/size change.
- Dialog open/cancel/confirm.
- Setup chooser open/cancel/choose.
- Tab switch and `?` Help round-trip.
- Resume appearing/disappearing.
- Save warning appearing/clearing.
- Match event and result transition.

The same semantic id is retained when present. When absent, the documented reconciliation picks a
valid neighbor. No flow falls back to an arbitrary slice index.

### Game architecture regressions

Keep or strengthen assertions that:

- A TUI move is only rendered after actor event/snapshot acceptance.
- Every match event read re-issues the next read command.
- `EventSync` replaces local snapshot.
- Tick changes only derived presentation.
- Window resize and appearance changes submit no actor intent.
- Match actor never blocks on the TUI subscriber.
- Resume/reconnect replay reconstructs position from moves.
- Flip/size/perspective do not mutate square ids or match state.
- Shutdown/disconnect behavior and save flushing are unchanged.

No redesign test may reach into actor internals to manufacture a UI success path unavailable to a
real driver.

### Gallery enforcement

Keep a `go list -deps` test that fails if gallery or pure view/component/focus packages import:

- Bubble Tea.
- wish/server/app.
- match/sim/bot/queue/pgn/store.
- SQLite or UCI dependencies.

`sim` is intentionally forbidden even though board fixtures contain FEN-like data; fixtures use
view literals and must remain independent.

Every live pure screen/dialog variant has a named gallery scenario. A table test compares the live
screen enum's renderable states with the scenario manifest so a future modal cannot silently
become unpreviewable.

### Manual review

After automated tests pass, review:

```
go run ./cmd/chess-gallery -all -no-color
go run ./cmd/chess-gallery -scenario play-resume-wide
go run ./cmd/chess-gallery -scenario profile-composed-appearance
go run ./cmd/chess-gallery -scenario board-large
go run ./cmd/chess-gallery -scenario board-ascii
```

Then run a local SSH session at 80×24 and a larger terminal to check cursor placement, mouse
coordinate behavior and repaint stability. Manual review supplements tests; it cannot replace
them.

### Completion gates

Local:

```bash
go build ./...
go vet ./...
go test ./...
```

CI:

```bash
go test -race ./...
```

Also run `go test ./cmd/chess-gallery -run TestGalleryDependencyBoundary` explicitly in the PR so a
cached unrelated test cannot hide the architecture result.

## Acceptance criteria

- [ ] All five required journeys pass against the production root model with deterministic time
      and no sleeps.
- [ ] Keyboard-only operation reaches every Phase 2 action and returns focus predictably.
- [ ] Every visible action has complete mouse parity; board corners map correctly at all sizes.
- [ ] All supported terminal sizes stay bounded, retain required actions and preserve semantic
      focus across reflow.
- [ ] Independent appearance persists/reconnects, safely falls back and never persists an
      effective downshift.
- [ ] Brutalist and stripped-colour output retain focus, state, turn, clock and board meaning.
- [ ] Every dialog/chooser defaults to a safe focus and restores its invoker.
- [ ] Resume/Escape/reconnect and finished-match behavior are distinct and correct.
- [ ] Locked Phase 3 cards invoke no queue, archive, spectator or human-seat code.
- [ ] Gallery can render every live visual state and remains dependency-pure.
- [ ] No production caller uses the old title, row menu, monolithic theme or positional action
      dispatch.
- [ ] Actor/event/tick/replay/flip invariants pass their existing and new regressions.
- [ ] Existing store, sim, match, bot, server and full-game tests pass unchanged except for
      intentional UI construction updates.
- [ ] Manual 80×24 and large-terminal SSH smoke checks show stable rendering and mouse alignment.
- [ ] `go build ./...`, `go vet ./...`, `go test ./...` and CI `go test -race ./...` pass.

## Out of scope

- Any Phase 3 backend or live behavior.
- Ratings, chat, custom handles, engine analysis, variants, puzzles or theme editing.
- Supporting terminals below 80×24.
- Release/deploy work or merging the `redesign` integration branch into another branch.
- Performance changes outside measured TUI rendering regressions.
