# Redesign 04 — Tabbed Shell & Dashboard

**Phase:** Redesign · **Depends on:** redesign/01, redesign/02, redesign/03 ·
**Blocks:** redesign/05, redesign/07 ·
**Parallel-safe with:** redesign/06

## Goal

Replace the live title/lobby/archive/profile row menus with the Tabbed Clubhouse proven in the
gallery. Land directly on Play, route keyboard and mouse through semantic actions, preserve focus
across reflow and events, and wire independent appearance controls on Profile. Establish honest
homes for Phase 3 without implementing Phase 3 behavior.

Keep one Bubble Tea root model and the existing match subscriber driver. This task changes how a
player navigates, not who owns game state.

## References

| File | What to preserve or replace |
| --- | --- |
| [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md) | **Normative.** Tabs, page contents, entry/resume behavior and focus keys |
| `internal/tui/game.go` | One root model, event dispatch, tick semantics and current per-screen handlers |
| `internal/tui/screens.go` | Current parallel menu/action slices and setup fields |
| `internal/tui/mouse.go` | Board-only click routing; menu clicks must join the same semantic path |
| `internal/tui/matchflow.go` | Match creation/resume and live derived Resume card |
| `internal/tui/events.go` | Event read re-arm, snapshot replacement and result transition |
| `internal/tui/flow_test.go` | Direct `Update` tests, reconnect, idle, theme persistence and architecture guards |
| `internal/tui/focus`, `component`, `view`, `theme` | Contracts completed by redesign/01–03 |
| `docs/phase2/05-single-player-flow-and-tui.md` | Preserve driver/tick/match behavior; supersede title/lobby presentation |

## Deliverables

- `internal/tui/game.go` — dashboard/tab state and screen dispatch with no title gate.
- `internal/tui/dashboard.go` — page assembly, semantic actions and key handling.
- `internal/tui/appearance.go` — immediate preview plus serialized/coalesced preference saves.
- `internal/tui/mouse.go` — component hit dispatch in addition to board-square dispatch.
- `internal/tui/screens.go` — remove migrated row-menu state and retain setup/gameplay data still
  owned by redesign/05.
- `internal/tui/view` assembly call sites — fill the pure shell/page structs from live data.
- Flow, focus, mouse, appearance and reconnect tests.

## Spec

### One root model remains

Do not introduce child `tea.Model`s. Keep the current event/tick lifecycle in `Game.Update`.

The screen enum becomes the small set of genuinely distinct interaction contexts:

```go
const (
	scrDashboard screen = iota
	scrSetup
	scrBoard
	scrResult
)
```

Archive and Profile are dashboard tabs, not separate screens. Help is a dashboard tab and also a
contextual gameplay dialog. Phase 3 may add queue/challenge/playback contexts later without
reintroducing a title or generic lobby.

Required dashboard state:

```go
type dashboardState struct {
	Tab       tabID
	Focus     focus.State
	ReturnTab tabID
}
```

Use semantic ids throughout. Remove `lobbySel`, `themeIndex` and any parallel
`[]MenuItem`/`[]lobbyAction` dispatch after their callers migrate. Setup/result selection remains
temporarily until redesign/05.

### Direct entry

`NewGame` starts on `scrDashboard`, `tabPlay`.

Initial focus:

1. `play.resume` when a resumable match is attached and its snapshot is available.
2. `play.bot` otherwise.

If resume loading completes asynchronously after the first frame, add the Resume control and focus
it only when the player has not moved focus since entry. An event must not steal focus after the
player started navigating.

Delete the any-key Title transition and live `TitleView` construction. Gallery title removal was
completed in redesign/03. Version and handle move into Shell/Help.

### Dashboard view assembly

Every frame builds:

- `ShellView` with all four tabs and contextual key hints.
- Exactly one of `PlayView`, `GamesView`, `ProfileView`, `HelpView`.
- A focus layout derived from the same responsive plan used to render controls.
- Hitboxes for every visible tab/control.

The model reconciles semantic focus when page data changes. Render functions do not mutate model
focus.

### Tab behavior

- `Tab` / `Shift+Tab` move between non-empty focus regions.
- Left/right while the tab strip is focused changes and activates the adjacent tab.
- Clicking any tab activates it and focuses that tab.
- `?` from the dashboard activates Help and remembers the previous tab.
- `esc` from Help returns to the remembered tab when Help was opened by `?`; otherwise it keeps the
  current dashboard and moves focus to the tab strip.
- Page content remembers its last focused semantic id per tab for the session.

Tabs clamp rather than wrap. Moving right on Help remains Help; this avoids an accidental jump from
one edge of a spatial control to the other.

Changing tabs never detaches a match, resets setup choices or starts a store query from a render
function.

### Play page

Actions:

`play.resume`
: Conditional, full-width, first and focused after `esc` from a board. Activation returns to the
  attached board only when snapshot/subscriber are ready. A loading state says so and is disabled
  until safe.

`play.bot`
: Opens `scrSetup`, preserving `play.bot` as return focus.

`play.multiplayer`
: Locked until Phase 3. It remains focusable and opens the shared locked explanation. It does not
  create a queue, challenge or second seat here.

The Resume view derives clock/turn text on every frame from current snapshot time. Do not cache it
in dashboard state. When a match ends while the player is on the dashboard, remove Resume,
reconcile focus and surface the result without leaving a dead action.

### Games page

Actions:

- `games.archive` — unavailable/placeholder until Phase 3/04 supplies archive behavior.
- `games.watch` — locked until Phase 3/03.

Activation explains status honestly. Do not show fixture counts in production. The existing
Phase 2 record can label Archive with total finished games, but it does not imply browsing is
implemented.

Phase 3 handoff:

- `phase3/04` replaces `games.archive` activation and page body with archive table/playback.
- `phase3/03` replaces `games.watch` activation with the live list.
- Neither task adds a top-level tab.

### Profile page

Profile renders the generated handle and real `store.Record`. Do not invent ratings or stats not
available yet.

Appearance controls:

- `profile.chrome`
- `profile.board`
- `profile.board-size`

Left/right cycles the focused choice; Enter/Space cycles forward. Each change updates
`g.appearance` immediately. The complete dashboard and any later screen use it on the next frame.

Show both requested and effective board size when they differ. Before redesign/06 implements fit,
the effective preview is Compact and is labelled as transitional only in tests, not player copy.

### Appearance saves

Persist the full `store.AppearancePreference` without blocking input. Commands are serialized:

1. An appearance change updates memory and marks the preference dirty.
2. If no save is active, start one with a snapshot of the current preference.
3. On completion, if the current preference differs from the saved snapshot, start one new save
   with the latest value.
4. Never run two appearance writes concurrently for one model.

This coalesces rapid cycling and guarantees the latest in-memory choice wins. A failed save:

- Leaves the preview in place.
- Shows a non-modal `PREFERENCE NOT SAVED` status on Profile/Help.
- Is logged without exposing fingerprint/database details.
- May be retried by the next change; no infinite retry tick.

A successful later save clears the warning.

### Help page

Help contains:

- Dashboard focus/tab keys.
- Cursor, mouse and typed-notation overview.
- Version and channel from `internal/version`.
- Support destination only when canonical data exists.
- `help.disconnect` boxed danger/warning action.

Dashboard `q` focuses/activates the same disconnect confirmation as `help.disconnect`; it does not
quit invisibly from under a running Resume clock. `ctrl+c` remains immediate, as does transport
disconnect outside the program's control.

Gameplay `?` remains a dialog over the board and does not switch to the dashboard. Detailed dialog
conversion is redesign/05.

### Full keyboard and mouse parity

Dashboard keyboard handling resolves the focused semantic id, then calls one action dispatcher:

```go
func (g *Game) activate(id focus.ID) (tea.Model, tea.Cmd)
```

Mouse handling obtains `focus.ID` from the per-frame registry, sets focus to it, then calls the
same dispatcher on a left click. A click on a locked control opens the same explanation as Enter.
A click outside controls changes nothing.

Board hitboxes continue through `input.Click`; type-switch `Box.Data` safely. No page action is
inferred by parsing a hitbox string.

Mouse motion is not required for hover and must not cause repaint traffic. Click support is.

### Back and idle behavior

- `esc` from setup returns to Play and restores `play.bot`.
- `esc` from a live board returns to Play, keeps the match attached/running, and focuses Resume.
- `esc` from result is finalized in redesign/05 but returns to Play.
- Dashboard idleness remains subject to `CHESS_IDLE_TIMEOUT`.
- A live match remains exempt from idle kick even while the player is viewing its Resume control
  on the dashboard; the game clock is the pressure.

The last point broadens the current `scrBoard` check: determine live-match exemption from attached
match state, not visual screen alone.

### Reconnect

Phase 2 behavior after this task:

- A reconnect with an unfinished bot match lands on Play with Resume focused once ready.
- Resume has the correct replayed position and derived clock.

Phase 3 behavior remains reserved:

- A reconnect to a live human game lands directly on Board, per `phase3/02`.

Leave an explicit session/attach flag or constructor path so Phase 3 can choose direct board
without bypassing the shared dashboard state initialization.

### Architecture protections

Do not alter:

- `waitEvent` re-arm after every event.
- `EventSync` replacement.
- Tick-as-renderer semantics.
- Actor-authoritative move application.
- Non-blocking match event fan-out.

Dashboard events may update badges/Resume data, but a render never submits a match intent.

## Acceptance criteria

- [ ] A new session's first frame is Play; no keypress or Title screen is required.
- [ ] The dashboard exposes exactly `PLAY`, `GAMES`, `PROFILE`, `HELP` in that order.
- [ ] Tab/Shift+Tab, arrows, Enter/Space, Escape and `?` follow the reference focus contract.
- [ ] Each tab restores its prior semantic focus after leaving and returning.
- [ ] Resizing between one/two-column layouts preserves focused semantic id.
- [ ] Every dashboard tab/control activates over its complete mouse box through the same dispatcher
      as keyboard activation.
- [ ] Resume is first/focused after deliberate board Escape and its clock continues to derive.
- [ ] An asynchronously arriving Resume does not steal focus after the user moved elsewhere.
- [ ] Locked Multiplayer and Watch controls explain themselves rather than ignoring activation.
- [ ] Games contains no fake production counts and invokes no Phase 3 service.
- [ ] Chrome, board and size can be changed independently with immediate complete-frame preview.
- [ ] Rapidly cycling 20 appearance values produces serialized writes and leaves the final value in
      the database after reconnect.
- [ ] A failed appearance save keeps the preview and surfaces a non-blocking warning.
- [ ] `q` and the Help Disconnect control route to the same confirmation; `ctrl+c` remains
      immediate.
- [ ] An attached live match is not idle-kicked merely because the dashboard is visible.
- [ ] Phase 2 reconnect lands on Play/Resume with correct position and clock; the Phase 3 direct
      board hook is explicit but does not implement human matching.
- [ ] Existing re-arm, sync replacement, tick purity and no-optimistic-move tests pass unchanged.
- [ ] `go test -race ./internal/tui/...` passes in CI.
- [ ] `go build ./...`, `go vet ./...` and `go test ./...` pass.

## Out of scope / handoffs

- Boxed setup, result and converted dialogs — redesign/05.
- Variable board fit and gameplay-side layout — redesign/06.
- Queue, challenges, archive queries, playback and spectating — Phase 3.
- New player statistics beyond currently available record data.
- Remappable keybindings.
