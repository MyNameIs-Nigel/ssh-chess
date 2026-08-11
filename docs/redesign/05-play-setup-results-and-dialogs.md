# Redesign 05 — Play Setup, Results & Dialogs

**Phase:** Redesign · **Depends on:** redesign/03, redesign/04 ·
**Blocks:** redesign/07 ·
**Parallel-safe with:** redesign/06 (shared view models come from redesign/03; this task owns
result actions, redesign/06 owns final board/action positioning)

## Goal

Finish the action flows around a game. Replace setup's four one-line rows with clear boxed fields
and choice dialogs, replace result rows with boxed next actions, and move every modal onto the
shared previewable dialog component. Preserve the existing match creation, move, resign, draw,
promotion and rematch semantics.

The outcome should serve a first-time player without slowing a repeat player: the summary page
explains every choice, while left/right can still cycle a focused field quickly.

## References

| File | What to preserve or replace |
| --- | --- |
| [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md) | **Normative.** Setup, result, dialog and destructive-action principles |
| `internal/tui/screens.go` | Current setup fields, level copy, colour choices and result actions |
| `internal/tui/game.go` | Setup/result key handling, match submission and overlay input ownership |
| `internal/tui/overlay.go` | Existing modal text/compositor; migrate bodies/actions to pure views |
| `internal/tui/matchflow.go` | Match creation, resume and bot driver start |
| `internal/tui/input/` | Promotion and notation modes; do not duplicate their state machine |
| `data/botlevels.toml` | Bot labels/balance values |
| `data/timecontrols.toml` | Time-control ids, labels and clock values |
| `docs/phase2/05-single-player-flow-and-tui.md` | Preserve bot-as-subscriber, actor-authoritative updates and rematch |
| `docs/phase3/02-two-human-seats-and-reconnect.md` | Future draw offers are non-blocking; moving implicitly declines |

## Deliverables

- `internal/tui/setup.go` — setup focus, chooser state, summary and match-start dispatch.
- `internal/tui/result.go` — semantic result actions and focus restoration.
- `internal/tui/dialog.go` / `overlay.go` — one dialog state/dispatcher using pure `view.DialogView`.
- `internal/tui/screens.go` and `game.go` — remove migrated index-based setup/result handlers.
- `internal/tui/view/` — fill/render the gallery-proven Setup and Result views.
- Mouse hitboxes/actions for fields, choices, results and dialog buttons.
- Focus, flow, dialog and end-to-end bot-game tests.

## Spec

### Setup is a nested Play flow

Activating `play.bot` opens `scrSetup` with a breadcrumb/title such as `PLAY / NEW BOT GAME`.
Dashboard tabs are not focusable inside setup; Escape returns to Play and restores `play.bot`.

Setup's summary contains four boxed controls:

1. `setup.opponent`
2. `setup.time`
3. `setup.colour`
4. `setup.start`

Each field box shows:

- Field name.
- Current value.
- Plain-language description.
- `LEFT/RIGHT CHANGE · ENTER CHOOSE` when focused.

Start is a primary control whose body summarizes opponent, time and colour. It is not just a row
label. A player can verify the complete match before creating it.

At 80×24, the four fields fit in one column with condensed descriptions. At wider widths,
Opponent/Time and Colour/Start may form a two-column grid if the gallery-approved geometry keeps
reading order.

### Choice dialogs

Enter/Space on a field opens a modal choice grid:

**Opponent**

- Six boxed choices in PAWN → KING order.
- Label, level number and existing `levelBlurb` copy.
- Current choice marked separately from focus.
- Two columns × three rows when space permits; one scrollable column at compact height.

**Time**

- One box per embedded time control in content order.
- Show the familiar label and a plain clock explanation (`3 minutes + 2 seconds per move`).
- Untimed says explicitly that neither player can flag.
- Values come from loaded content, not a duplicate hardcoded list.

**Colour**

- White, Black, Random.
- Random explains that a seeded coin flip chooses the seat when Start is activated.

Left/right/up/down moves within the chooser; Enter chooses and closes; Escape closes without
changing. A mouse click chooses the same id and closes. Closing restores focus to the field that
opened it.

Left/right directly on a focused summary field remains a fast path: cycle and immediately update
the field without opening its chooser. Enter always opens the chooser except on Start.

### Setup state

Store choices by stable content id, not current slice index:

```go
type setupState struct {
	OpponentID   int
	TimeControl string
	Colour      colourChoice
	Focus       focus.State
	Chooser     chooserKind
	Starting    bool
}
```

On content reload or missing ids, reconcile to the first valid configured value and show the
actual resulting summary. Empty bot/time data produces an error dialog and a disabled Start,
never a panic.

Keep choices when returning to Play and reopening setup during the same session. A successful
match start also keeps them for Rematch. They are not persisted to SQLite in this redesign.

### Starting a match

Activating Start:

1. Validate all three current ids against loaded content.
2. Set `Starting`; disable all setup controls and label Start `STARTING…`.
3. Run the existing `Manager.Create` / `Manager.Join` / `bot.Drive` path.
4. On success, enter Board and clear any stale dialog.
5. On error, clear `Starting`, remain on setup, restore Start focus and show a Problem dialog.

Repeated Enter/click while Starting creates exactly one match and one bot driver. The model still
does not apply a move itself.

Random colour is resolved once per activation through the injected coin flip. Re-rendering the
summary does not reroll.

### Result layout

Result keeps the final board and outcome visible. It uses semantic boxed actions:

- `result.rematch` — same opponent and time, colours swapped.
- `result.archive` — honest Phase 2 placeholder; Phase 3/04 changes activation to Review/Archive.
- `result.dashboard` — leave the finished match and return to Play.

Win/loss/draw headline and termination detail come from the authoritative snapshot. Danger is for
a loss/error, Good for a win, ordinary accent for a draw; text still states the outcome.

This task supplies the result action data and a bounded composition against redesign/03's stable
view model. Focus begins on Rematch, arrows follow visual order, and the full box is clickable.
Redesign/06 may run in parallel and owns the final compact/wide positioning of those unchanged
actions around the effective board.

Rematch:

- Leaves the completed match cleanly.
- Reuses opponent level and time control.
- Swaps White/Black; Random rematch uses the opposite of the seat actually played, not another
  random roll.
- Creates a fresh match id through the normal path.

Archive does not pretend browsing exists. Dashboard leaves the result and focuses Play a Bot
unless another live Resume exists.

### One dialog state

Replace ad hoc overlay enums/text with a semantic dialog state:

```go
type dialogKind uint8

const (
	dialogNone dialogKind = iota
	dialogGameplayHelp
	dialogResign
	dialogDrawResponse
	dialogPromotion
	dialogLocked
	dialogProblem
	dialogDisconnect
)

type dialogState struct {
	Kind    dialogKind
	Focus   focus.State
	Return  focus.State
	Message string
}
```

Exact structure may differ, but every modal body becomes a pure `view.DialogView` and every action
is a shared `component.Control` with a semantic id. The gallery owns all visual fixtures.

Dialog input rules:

- A modal owns arrows, Tab, Enter, Space and Escape until it closes.
- Clicking its controls dispatches the same action ids; clicking the faint base does nothing unless
  the dialog is explicitly dismissible.
- Escape chooses the safe/cancel action, never the destructive one.
- Opening records the underlying focus; closing restores it if the control still exists.
- An asynchronous match event may close an obsolete dialog (for example, result arrives while
  Resign is open) and must reconcile focus safely.

### Gameplay Help

`?` over a board opens contextual help without leaving the board. It includes:

- Cursor and mouse move entry.
- Typed notation and the explicit `/` path.
- Flip, draw, resign, lobby/dashboard and help keys.
- Current spectator/playback differences when those modes arrive in Phase 3.

It has a boxed Close action and Escape. It does not stop the clock.

### Resign

Resign has Cancel focused by default and a danger-styled Confirm Resign action. `y`/`n` may remain
shortcuts, but visible boxed controls are canonical. Confirm submits exactly one
`IntentResign`; Cancel submits nothing.

### Promotion

Promotion choices Queen, Rook, Bishop and Knight are boxed controls with single-key shortcuts.
They route into the existing `input.ModePromoting` state and submit its pending move. Escape
returns to Holding exactly as today. The dialog never creates its own legality logic.

### Locked and Problem

Locked explains the selected future feature and has a Close action. It remains specific:
Multiplayer copy does not appear for Watch or Archive.

Problem renders player-safe error copy and Close/Retry only when retry is a real action. It never
shows raw SQL, filesystem paths, fingerprints or engine stderr.

### Disconnect

Dashboard `q`, `help.disconnect` and any visible Disconnect action open the same confirmation.
Copy distinguishes:

- No live match: `Disconnect from GAMBIT?`
- Live match: `Disconnect? This game and its clock will continue. You can resume with the same SSH
  key.`

Cancel is focused by default. Confirm sets `quitting` and returns `tea.Quit`. `ctrl+c` remains an
immediate escape and cannot be intercepted reliably as a confirmation guarantee.

### Draw offers are not modal gameplay blockers

The current draw-response overlay steals all input. Prepare the Phase 3 target now:

- An opponent draw offer renders as an inline warning/action strip on Board.
- Accept and Decline are boxed/explicit when space permits, with `y`/`n` shortcuts.
- Board focus remains on the square/notation state.
- Making a legal move implicitly declines through existing actor semantics.

Phase 2 bots do not need to originate offers. Implement and test the view/input seam with a
synthetic event; do not add human seats or change actor offer rules.

### Hitboxes and overlays

Register dialog controls after base screen controls. The complete box is clickable. While modal,
ignore every base hit even if coordinates resolve due to a stale test registry; the dialog state
is the input authority.

Inline draw actions register with the board frame but never overlap square hitboxes.

## Acceptance criteria

- [ ] Setup renders four boxed fields with a complete Start summary at 80×24 and wider layouts.
- [ ] Opponent, Time and Colour open first-class boxed chooser dialogs with current vs focused
      states distinguishable without colour.
- [ ] Left/right fast cycling and chooser selection produce the same stored setup values.
- [ ] Every configured bot level and time control is reachable; no duplicate hardcoded balance
      list exists in the TUI.
- [ ] Escape from a chooser changes nothing and restores its invoker focus.
- [ ] Empty/invalid content disables Start and shows a safe error rather than panicking.
- [ ] Repeated activation while Starting creates exactly one match and one bot driver.
- [ ] Result uses boxed Rematch, Archive and Dashboard actions with full mouse targets.
- [ ] Rematch swaps the actual prior colours and preserves opponent/time choices.
- [ ] Help, Resign, Promotion, Locked, Problem and Disconnect all use pure gallery-previewed
      dialogs and one semantic dispatcher.
- [ ] Cancel is the default focus for Resign and Disconnect; Escape never confirms destruction.
- [ ] Disconnect copy warns accurately when a live clock will continue.
- [ ] Promotion remains driven by `internal/tui/input` and submits only a legal resolved move.
- [ ] A synthetic draw offer does not steal board focus; making a move clears it.
- [ ] Modal hitboxes win over base controls and keyboard/mouse actions are equivalent.
- [ ] Dialogs close/reconcile safely when an asynchronous result makes them obsolete.
- [ ] Existing whole-game, no-optimistic-move, resign and promotion tests pass with updated UI
      assertions.
- [ ] `go test -race ./internal/tui/...` passes in CI.
- [ ] `go build ./...`, `go vet ./...` and `go test ./...` pass.

## Out of scope / handoffs

- Variable board fit and result/gameplay composition — redesign/06.
- Real multiplayer draw offers, queue/challenges, archive browsing and spectating — Phase 3.
- Persisting last setup choices across SSH sessions.
- A multi-page wizard; the summary plus optional chooser dialogs is the chosen flow.
- New match creation or bot-driver concepts.
