# Redesign 00 — UX Vision & Information Architecture

**Reference doc, not a task.** This is the visual and interaction keystone for the Phase 2.5
redesign. Every numbered document in this folder cites it. Change this document first if a task
discovers that one of its locked interface decisions is wrong.

## Why redesign

The Phase 2 TUI proves that GAMBIT works, but its menu vocabulary is almost entirely one reusable
row:

```
▸ PLAY A BOT      Six strengths, five time controls
  MULTIPLAYER ⚿   Arrives in beta
  ARCHIVE          4 games
  PROFILE
```

That is efficient to implement, not efficient to understand. The selected treatment applies only
to the label, hints are visually detached from actions, mouse targets do not exist outside the
board, setup is disguised as another lobby list, and the gallery cannot preview setup or dialogs.
Adding Phase 3 destinations to the same list would amplify those weaknesses.

The redesign makes the interface describe itself:

- Primary actions look bounded and actionable.
- A stable tab bar says where the player is.
- Controls explain their result before activation.
- Locked and unavailable features remain focusable and explain why.
- Appearance settings preview immediately and compose independently.
- The board uses the terminal space the player gives it.

This is a drastic presentation change over a stable game architecture. It does not move authority
out of `internal/match`, add optimistic moves, mutate clocks from a render tick, or couple the pure
view layer to Bubble Tea.

## Product principles

### Clarity before density

A terminal can fit a great deal of text. That does not mean it should. Primary dashboard controls
use three to five rows so title, explanation, status and focus read as one object. Dense tables are
reserved for genuinely tabular data such as an archive.

### The board is the product

Dashboard chrome helps a player reach a game; it must not compete with the game once reached.
Live play, playback and spectating use a dedicated gameplay layout without the dashboard tab bar.
Player identity, clocks, move history, status and available actions remain visible according to
the responsive priority rules in `redesign/06`.

### Stable places beat catch-all menus

The four top-level destinations have durable meanings:

- `PLAY` starts or resumes a game.
- `GAMES` contains saved and observable games.
- `PROFILE` contains player information and preferences.
- `HELP` explains the application and how to leave it.

Archive and Help are not grouped under an ambiguous `MORE` tab. A feature should have an
intuitive home before it is added.

### Honest states

A disabled action that silently ignores Enter looks broken. Locked, unavailable, loading and empty
states are visible, focusable where explanation is useful, and explicit about what happens next.
Phase 3 placeholders must not claim that a backend exists.

### Keyboard first, mouse equal

Every workflow is complete using a keyboard. Every visible action also has a full-control mouse
target, and a click resolves to the same semantic action as Enter. There are no mouse-only hover
requirements and no keyboard-only hidden destinations.

### Accessibility is structural

Focus and board state cannot depend on hue. The ASCII-only path remains a tested product mode, not
a best-effort ANSI strip. Descriptions use plain language, key hints name actual keys, and layout
does not rely on glyphs whose terminal width is ambiguous.

### Motion is functional

Clocks, queue wait time and an active operation may animate because the changing value matters.
Decorative animation, hover repaint traffic and gratuitous spinners are out. An SSH TUI should
remain calm and bandwidth-conscious.

## The Tabbed Clubhouse

### Global frame

A normal dashboard frame has four regions:

1. **Identity header** — GAMBIT, the current version/channel when useful, and the generated player
   handle.
2. **Tab strip** — `PLAY`, `GAMES`, `PROFILE`, `HELP`.
3. **Page body** — cards, settings or a table owned by the active tab.
4. **Context bar** — only the keys that work in the current focus context.

The active tab is visually connected to the body using the current chrome theme's border
vocabulary. Tabs are controls, not painted labels: they have semantic ids, focus, full hitboxes
and keyboard activation.

An illustrative wide layout:

```
┌ GAMBIT ───────────────────────────────────── JADE TEMPO #Ugy eo ┐
│ ┌ PLAY ┐  GAMES    PROFILE    HELP                              │
│ └──────┴────────────────────────────────────────────────────────│
│                                                                │
│ ┌ PLAY A BOT ───────────────┐  ┌ MULTIPLAYER ────────────────┐ │
│ │ Six strengths             │  │ Queue or challenge a friend │ │
│ │ Five time controls        │  │ LOCKED · arrives in beta     │ │
│ └───────────────────────────┘  └──────────────────────────────┘ │
│                                                                │
│ TAB region · arrows move · ENTER select · ? help · Q disconnect│
└────────────────────────────────────────────────────────────────┘
```

Exact glyphs, colours and borders belong to the selected chrome theme. The semantic hierarchy does
not.

### Direct entry

The live `PRESS ANY KEY` title gate is removed. It repeats the arcade selection the player just
made and adds a keystroke before useful content.

On a normal connection:

- Open the `PLAY` tab.
- Focus Resume if an unfinished game is available.
- Otherwise focus Play a Bot.

On a deliberate `esc` from a live board:

- Return to `PLAY`.
- Keep the match and clock running.
- Put Resume first and focus it.
- Show whose move it is and the live derived clock in the Resume control.

Phase 3 reconnect is different. Reattaching to a live human match lands directly on its board as
specified by `phase3/02`; a running competitive clock must not be hidden behind a dashboard.
These paths may share match-join code, but they do not share landing behavior.

### `PLAY`

The Play page owns:

1. **Resume** — conditional, full-width and highest priority. It shows opponent, time control,
   move number, whose turn, and the player's derived remaining time. It is visually urgent without
   using danger styling unless the clock is actually low.
2. **Play a Bot** — available. It opens the setup flow from `redesign/05`.
3. **Multiplayer** — focusable but locked until Phase 3. Activation explains quick match,
   challenges and friend codes; it does not ignore input.

When Phase 3 lands, Multiplayer becomes a container for Quick Match, Create Challenge and Accept
Code without changing the top-level tabs.

### `GAMES`

The Games page owns:

- **Archive** — the current Phase 2 placeholder is honest about future availability; Phase 3/04
  replaces it with the archive table, playback and PGN flow.
- **Watch Live** — locked placeholder until Phase 3/03.

Queue depth and live-game counts may appear as badges once their sources exist. The redesign must
not fabricate them in live code. Gallery fixtures may use clearly identified fixture values.

### `PROFILE`

The Profile page owns:

- Generated handle and playing-since data.
- Win/loss/draw record and the modest lifetime statistics Phase 3/04 specifies.
- An **Appearance** section with independently focusable Chrome, Board and Board Size controls.

There is no rating, editable name or filler metric. Appearance changes preview in the current
session immediately. Persistence failure is reported without reverting the preview or blocking
input.

### `HELP`

The Help page is a real destination, not only a modal. It owns:

- Dashboard navigation and gameplay input summaries.
- Version and release channel.
- Support information when a canonical support destination exists.
- A boxed Disconnect action with clear wording.

The `?` key from the dashboard selects Help and remembers the prior tab for return. The `?` key
during gameplay opens contextual help as a dialog because replacing a live board would hide a
running clock. No support address is invented in fixtures or production code; an unavailable
support destination says where release information can be found instead.

## Controls and focus

### Box anatomy

Every primary action uses a shared control renderer with:

- Stable semantic id.
- Short title.
- One or two lines of explanatory copy.
- Optional status, badge or shortcut.
- Variant: ordinary, primary, warning, danger, locked or disabled.
- State: idle, focused, chosen and pressed/active where a persistent choice exists.

Focus has at least three cues:

1. A border treatment that differs from idle.
2. A filled or reverse-video interior treatment.
3. A one-column marker or explicit `SELECTED`/`CURRENT` text that survives no-colour output.

Chosen is not the same as focused. For example, `BOARD: IVORY` may be the saved choice while focus
is currently on `SIZE: LARGE`. Tests must cover that distinction.

Locked controls remain focusable because their explanation is useful. Truly unavailable controls
may be skipped only when no activation or explanation is possible; the page must still state why.

### Focus regions

The dashboard has a small, explicit focus model:

- `Tab` moves to the next focus region.
- `Shift+Tab` moves to the previous region.
- Left/right on the tab strip changes the active tab immediately.
- Arrow keys inside a card grid move spatially; compact one-column layouts use up/down.
- Enter or Space activates the focused control.
- `esc` closes the nearest dialog or returns from a nested page. It does not unexpectedly quit.
- `?` opens the context-appropriate help surface.
- `ctrl+c` remains an immediate transport-level escape.

Focus order follows visual reading order and does not change merely because a wide two-column grid
reflows into one column. Opening a nested flow remembers its invoker; closing it restores focus to
that control. A redraw, resize, theme change or asynchronous event must not reset focus unless the
focused control disappeared. In that case, select the nearest valid control by semantic order.

### Semantic actions

The current parallel `[]MenuItem` and `[]lobbyAction` slices can drift. Redesigned controls carry a
stable action id in their view data. Keyboard and mouse handlers submit that id to one dispatcher.
Rendered row or grid indexes are presentation details and never become the action contract.

Hitboxes are rebuilt every frame, as today. A button's hitbox covers its border and interior.
Overlays render last and therefore win overlap, preserving the existing topmost-hit rule.

## Responsive layout contract

The supported minimum remains **80×24**. Below it, render a concise resize prompt rather than a
sheared control or board. At and above the floor, every required workflow must remain usable.

Dashboard layout bands:

- **Compact, 80–95 columns:** one-column controls, condensed nonessential descriptions, all four
  tabs still named in full.
- **Comfortable, 96–119 columns:** two-column control grids where related actions benefit.
- **Wide, 120+ columns:** content remains capped at a readable width; extra terminal space becomes
  outer margin, not arbitrarily stretched controls.

Height is budgeted independently. At 24 rows, optional prose and secondary metadata shorten before
primary controls disappear. Longer Help or archive content gets an explicit viewport with visible
scroll position; the terminal must never scroll the alternate screen implicitly.

Responsive rendering follows four rules:

1. Compute layout from terminal dimensions and view data before rendering.
2. Render exactly that layout; hitbox geometry derives from the same result.
3. Truncate styled single rows with `x/ansi`, never `lipgloss.Style.Width`, which wraps.
4. Never use a different semantic navigation order solely for a different width.

## Appearance contract

### Three independent preferences

`Chrome Theme`
: Application ground, panels, tab/control borders, typography and semantic colours.

`Board Theme`
: Square treatment, piece glyph/tints and board highlight palette.

`Board Size`
: Preferred maximum square geometry.

This permits combinations such as Parchment chrome with the Ivory board. Changing one does not
silently rewrite either of the others.

Existing theme names remain recognizable starting choices: `phosphor`, `ivory`, `brutalist`,
`neon`, `parchment`. Task `redesign/02` decides the exact registry types and backward-compatible
storage path; it must not discard an existing stored theme.

### Compatibility override

The current `brutalist` promise is stronger than a colour palette: it guarantees ASCII-only,
colour-independent output. The redesign preserves that guarantee. When the resolved chrome choice
requests ASCII-only compatibility, it dominates the composed board choice:

- No Unicode glyph escapes the completed frame.
- Board focus/highlights remain distinguishable by markers and reverse video.
- A separately stored board choice is retained and becomes visible again after leaving
  compatibility mode.

This rule allows independent preferences without turning the existing fallback into a partial
promise.

### Board sizes

The target geometries are:

- `compact`: 3 columns × 1 row per square — current 26×9 board block including labels.
- `standard`: 4 columns × 2 rows per square — approximately square in a typical terminal cell
  aspect, 34×17 including labels.
- `large`: 6 columns × 3 rows per square — 50×25 including labels.
- `auto`: choose the largest geometry that fits all required gameplay regions.

An explicit size is a preference ceiling, not a minimum terminal demand. `large` on an 80×24
terminal downshifts instead of clipping or replacing the whole application with a resize prompt.
The Appearance UI reports the effective size and why it stepped down. Task `redesign/06` owns the
exact fit formula and side-panel priorities.

## Using Lip Gloss fully, not indiscriminately

Lip Gloss v2 supplies useful primitives already present in the dependency:

- `Style.Border`, padding, background and alignment for bounded controls.
- `JoinHorizontal` and `JoinVertical` for card grids and aligned regions.
- `Place` for stable positioning inside known rectangles.
- `table` for archive data once Phase 3 provides it.
- `Layer`, `Compositor` and `Canvas` for dialogs and hit testing where they reduce manual
  compositing risk.

Use those primitives where they make layout intent explicit. They do not replace application
state, focus routing, view models or width-safe truncation. In particular:

- Keep `ansi.Truncate`, `ansi.Cut` and display-width tests.
- Do not use `Style.Width` as a truncator; it wraps.
- Do not migrate the board to a Canvas merely to claim more Lip Gloss usage. Variable cells can
  remain deterministic string rendering unless a measured problem justifies the refactor.
- Do not add decorative border blends or colour effects that weaken the no-colour contract.

The measure of "using Lip Gloss fully" is reusable, expressive composition—not the number of APIs
called.

## Gameplay surfaces

### Setup

Setup is a first-class view and gallery screen, not a `LobbyView` filled with different rows.
Opponent, time control and colour are groups of boxed choices. A distinct Start control summarizes
the complete selection before activation. The flow supports quick repeat play without forcing a
multi-page wizard.

### Board

The board screen has no dashboard tabs. It presents:

- Board at the largest permitted fit.
- Both player cards and authoritative clock displays.
- Move history.
- Current game status or offer.
- A contextual action/help bar.

Optional information degrades before required information. Board size changes geometry, never
square identity or move-input semantics.

### Results

Result state stays on the final position and uses boxed Rematch, Review/Archive and Dashboard
actions. The chosen action is unmistakable. Phase 3 may change the availability of Review without
redesigning the control.

### Dialogs

Help, confirmation, promotion, locked explanations and errors use one dialog component and the
same focus rules as the dashboard. Dialogs are pure previewable view states. A modal owns input
until dismissed; a non-blocking draw offer remains inline and does not steal board focus, matching
`phase3/02`.

## Normative boundaries

This document supersedes old docs only for presentation and navigation. The following remain
non-negotiable:

- `internal/tui/view` is pure and gallery-driven.
- A human TUI is a match subscriber driver.
- Every event read re-arms; `EventSync` replaces local state.
- The model never applies a move optimistically.
- Render ticks animate derived clock digits and decide no game result.
- Resume clocks derive at render time rather than being cached.
- Cursor, mouse and typed notation all remain supported.
- Flip changes presentation only.
- Draw, resign, promotion, presence and spectator permissions follow their owning gameplay docs.
- Raw-session and Windows PTY requirements remain unchanged.

## Supersession map

When instructions differ, use this order:

1. Cross-repository protocol and durability contracts.
2. `00-concept-and-scope.md` and `01-multiplayer-first-architecture.md`.
3. Gameplay semantics in Phase 2 and Phase 3 task docs.
4. This reference for UI information architecture and interaction.
5. Numbered redesign task docs for their owned implementation details.
6. Old visual sketches and acceptance criteria in Phase 1/2/3 docs.

Specifically, this redesign replaces:

- The monolithic appearance and fixed layout in `phase1/02`.
- The fixed six-screen visual matrix in `phase1/03`.
- The 3×1-only board layout in `phase1/04` (not its move-input semantics).
- Title → lobby → row-menu presentation in `phase2/05` (not its match-driver behavior).
- Phase 3's lobby/watch/archive screen sketches (not their underlying behavior).

## Success criteria for the whole redesign

The sequence is complete only when:

- A first-time player can identify Play, Games, Profile and Help without consulting a key legend.
- Every primary menu action is a bounded control and is activatable over its complete mouse area.
- The selected control remains obvious with colour disabled.
- Parchment chrome can be combined with an Ivory board and survives reconnect.
- Board size changes visibly, safely downshifts and never changes move identity.
- Dashboard, setup, dialogs, result and each board size can be reviewed through fixture data.
- The 80×24 floor supports every current Phase 2 workflow.
- Existing match, clock, reconnect, input and store behavior tests continue to pass.

## Out of scope

- Implementing any Phase 3 backend or pretending a placeholder is live.
- Changing game rules, time controls, bot strengths or generated handles.
- A theme editor or arbitrary user-entered colours.
- User-remappable keys in this sequence.
- Sub-80×24 full gameplay support.
- Extracting components into a fleet-wide module.
