# GAMBIT — Tabbed TUI Redesign Build Plan

This folder is the implementation plan for GAMBIT's **Phase 2.5** interface redesign. Phases 1
and 2 proved the game, rules, clocks, persistence and bot flow. This sequence replaces the
one-line menu shell with a tabbed, card-based interface before Phase 3 adds more destinations to
that shell.

This is a docs-first plan. Adding this folder changes no Go code, schema, fixture or golden file.
Each numbered document below is one future implementation task and one reviewable pull request.

Read, in order:

1. [`../README.md`](../README.md) for the repository-wide package and architecture contracts.
2. [`../01-multiplayer-first-architecture.md`](../01-multiplayer-first-architecture.md) for the
   match-driver rules the TUI must continue to obey.
3. [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md)
   for the visual and interaction contract.
4. The numbered task being implemented.

> **Visual vocabulary superseded.** [`../redesign-v2/`](../redesign-v2/README.md) replaces the five
> chrome identities, the reverse-video focus cue and the title-in-border box anatomy described below
> with the single Clubhouse look. The information architecture, focus regions, semantic ids and
> responsive policy in this folder still stand.

## Where this sits

Redesign is a **Phase 2.5 prerequisite**, not part of Phase 3:

- It redesigns the complete interface already present after Phase 2.
- It reserves honest, clearly labelled homes for multiplayer, watching and archive features.
- It does **not** implement queues, challenges, two-human seats, spectating, archive queries,
  playback or PGN.
- Phase 3 implements those behaviors into the surfaces established here.

The gameplay and concurrency architecture is unchanged. The match actor remains authoritative,
the TUI remains a subscriber driver, clocks remain derived, and a local render tick still decides
nothing.

## Decisions already made

The redesign is not an invitation for each task to invent a different navigation system. These
decisions are locked for this sequence:

1. **Tabbed Clubhouse.** The persistent dashboard tabs are `PLAY`, `GAMES`, `PROFILE`, `HELP`.
2. **No entry gate.** A normal connection lands directly on the Play dashboard; the decorative
   "press any key" title screen is removed.
3. **Controls are boxes.** Selectable actions render as padded, bordered controls with a title and
   explanatory copy, not as one text row with a cursor beside it.
4. **Focus is redundant by design.** Border, fill or reverse video, and a non-colour marker all
   identify focus. Colour alone never carries state.
5. **The whole control is interactive.** Keyboard activation and mouse activation route through
   the same semantic action id; the hitbox covers the complete visible box.
6. **The board owns game time.** Tabs disappear during live play, playback and spectating so
   application chrome never shrinks the flagship surface.
7. **Appearance is composable.** Chrome theme, board theme and preferred board size are independent
   settings. An ASCII-only compatibility choice remains a global safety override.
8. **Board size is responsive.** `auto`, `compact`, `standard` and `large` are preferences, never
   permission to clip. Rendering safely steps down to the largest geometry that fits.
9. **The pure view seam stays.** Gallery fixtures and the live Bubble Tea model continue to use
   the same renderers. Styling work must not import game or server code into `internal/tui/view`.

The rationale and exact interaction model are in
[`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md).

## Branch and pull-request workflow

`redesign` is a long-lived integration branch. Every numbered document below is implemented on
its own task branch and merged **into `redesign`**.

Use the document path with a dash separator:

```
redesign-01-component-system-and-focus
redesign-02-appearance-preferences-and-persistence
redesign-03-gallery-and-responsive-prototypes
redesign-04-tabbed-shell-and-dashboard
redesign-05-play-setup-results-and-dialogs
redesign-06-scalable-board-and-gameplay-layout
redesign-07-integration-accessibility-and-regression
```

Do not use `redesign/01-…`: the integration branch named `redesign` occupies that ref path. Do not
open an implementation PR from one of these branches into `main`, `phase2` or a Phase 3 branch.
One task doc means one branch and one PR. A task branch may touch only its declared deliverables
and handoffs.

Merging the completed `redesign` integration branch onward is a separate release decision outside
every task in this folder.

## Build order

```
Phase 2.5 — Tabbed TUI Redesign
  R1:              redesign/01 component system + focus
  R2:              redesign/02 appearance preferences + persistence
  R3:              redesign/03 gallery + responsive prototypes
  R4a (parallel):  redesign/04 tabbed shell      redesign/06 scalable board
  R4b:             redesign/05 setup + results + dialogs
                   (after redesign/04; may overlap redesign/06)
  R5:              redesign/07 integration + accessibility + regression

Phase 3 — Multiplayer (only after R5)
  3a:              phase3/02 two human seats + reconnect
  3b (parallel):   phase3/01 matchmaking         phase3/04 archive + PGN
  3c:              phase3/03 spectating
  3d:              tests/03 e2e + durability
```

`redesign/05` starts after `redesign/04` and is parallel-safe with unfinished `redesign/06` because
`redesign/03` fixes their shared view models and fixture contract. Redesign/05 owns result actions;
redesign/06 owns their final spatial composition around the effective board. `redesign/07` starts
only after both finish. It verifies the composed system rather than postponing all tests until the
end; every earlier task still owns unit and golden coverage for what it introduces.

## Task map

- [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md)
  — **reference, not a task**. The chosen IA, interaction rules, responsive policy and
  supersession boundary.
- [`01-component-system-and-focus.md`](01-component-system-and-focus.md) — pure Lip Gloss tabs,
  controls, cards, badges, keybars and dialogs; semantic ids; focus states; complete hitboxes.
- [`02-appearance-preferences-and-persistence.md`](02-appearance-preferences-and-persistence.md) —
  independent chrome, board and size settings; migration; config and session resolution.
- [`03-gallery-and-responsive-prototypes.md`](03-gallery-and-responsive-prototypes.md) — make the
  gallery the review gate for the dashboard, setup, dialogs, board sizes and responsive states.
- [`04-tabbed-shell-and-dashboard.md`](04-tabbed-shell-and-dashboard.md) — live Bubble Tea
  navigation and the Play, Games, Profile and Help dashboard pages.
- [`05-play-setup-results-and-dialogs.md`](05-play-setup-results-and-dialogs.md) — boxed match
  setup, result actions and consistent modal interactions.
- [`06-scalable-board-and-gameplay-layout.md`](06-scalable-board-and-gameplay-layout.md) —
  variable board geometry and the adaptive gameplay composition around it.
- [`07-integration-accessibility-and-regression.md`](07-integration-accessibility-and-regression.md)
  — complete keyboard/mouse flows, compatibility matrices and final regression gates.

## What these docs supersede

On the `redesign` branch, this folder is authoritative for **visual layout, navigation, focus,
appearance selection, responsive behavior and presentation copy**. The following older documents
remain historical records of completed work:

- `phase1/02` — old monolithic theme and fixed layout.
- `phase1/03` — old six-screen gallery matrix.
- `phase1/04` — old fixed board geometry and its visual layout.
- `phase2/05` — old title/lobby/setup/result navigation and theme picker.
- The screen sketches in `phase3/01` through `phase3/04`.

Those documents remain authoritative for behavior not replaced here: legal move input, actor
events, queue semantics, reconnect policy, presence, spectating permissions, archive pagination,
playback and PGN rules. If a redesign task conflicts with a gameplay rule, the gameplay rule wins
unless its owning reference document is deliberately amended first.

Two resume paths must stay distinct:

- Pressing `esc` from a live board is a deliberate trip to the Play dashboard. The match and clock
  continue, and the Resume control is focused.
- Phase 3 reconnect to a live human match lands directly on the board because the player's clock
  may already be running.

## Shared completion gates

Every implementation task in this folder must:

- Keep `internal/tui/view`, `internal/tui/theme` and `internal/tui/hitbox` independent of Bubble
  Tea, wish, match, sim, store, bot and server packages.
- Render without panic from zero-value or temporarily incomplete view data.
- Remain usable at the supported 80×24 floor and never emit an over-wide row.
- Preserve a usable no-colour and ASCII-only path.
- Preserve cursor, mouse and typed-notation move entry.
- Test keyboard and mouse activation through the same semantic action.
- Update gallery fixtures and reviewable goldens for every visual state it owns.
- Run `go build ./...`, `go vet ./...` and `go test ./...`; CI additionally runs `go test -race
  ./...`.

## Out of scope for the redesign sequence

- Queue, challenge, human-seat, spectating, archive-query or PGN implementation.
- Changes to chess legality, clocks, persistence of matches or bot behavior.
- Ratings, chat, custom handles, engine analysis, variants, puzzles or other exclusions in
  [`../00-concept-and-scope.md`](../00-concept-and-scope.md).
- A generic widget framework for other fleet games. Components should be reusable inside GAMBIT,
  but extracting a cross-repository library is a separate decision.
