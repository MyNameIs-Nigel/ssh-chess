# Redesign 06 — Scalable Board & Gameplay Layout

**Phase:** Redesign · **Depends on:** redesign/01, redesign/02, redesign/03 ·
**Blocks:** redesign/07 ·
**Parallel-safe with:** redesign/04 and redesign/05 after redesign/03 fixes the view models

## Goal

Make the chessboard substantially larger when the terminal permits it, honor Compact/Standard/
Large preferences safely, and compose player cards, clocks, moves, status and input around the
effective board. Extend every square's mouse target to its full visible area. Keep square identity,
highlight precedence, typed notation and authoritative clocks unchanged.

The preference is a ceiling, not a demand: a terminal must never clip because a player selected
Large elsewhere.

## References

| File | What to preserve or replace |
| --- | --- |
| [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md) | **Normative.** Target geometries, largest-fit policy and board-first priority |
| `internal/tui/view/board.go` | Current 3×1 cells, highlight precedence, flip mapping and square registration |
| `internal/tui/view/layout.go` | 80×24 floor, content cap and display-width helpers |
| `internal/tui/view/render.go` | Current board/player/move/status composition |
| `internal/tui/view/clock.go` | Derived clock formatting and low-time style |
| `internal/tui/input/` | Cursor, Holding, Typing and Promoting modes |
| `internal/tui/hitbox/registry.go` | Exact integer rectangles and topmost overlap |
| `docs/phase1/04-board-rendering-and-input.md` | Preserve input and state precedence; supersede fixed geometry |
| `docs/phase3/03-spectating.md` | Future read-only spectator layout and black-side perspective |
| `docs/phase3/04-archive-and-pgn-export.md` | Future playback controls and no-running-clock state |

## Deliverables

- `internal/tui/view/board.go` / `boardgrid.go` — one production grid renderer for all geometries.
- `internal/tui/view/gamelayout.go` — deterministic fit planning and board/side-panel composition.
- `internal/tui/view/view.go` — explicit requested/effective size and gameplay-mode view data.
- `internal/tui/game.go` / view assembly — derive fit on every render/resize without changing match
  state.
- Full-square hitbox registration for each effective geometry and perspective.
- Gallery/golden updates replacing any prototype-only grid seam from redesign/03.
- Geometry, fit, mapping, hitbox, accessibility and responsive regression tests.

## Spec

### Geometry is explicit

Production geometry values:

```go
var (
	CompactGeometry  = BoardGeometry{Name: "compact", CellWidth: 3, CellHeight: 1}
	StandardGeometry = BoardGeometry{Name: "standard", CellWidth: 4, CellHeight: 2}
	LargeGeometry    = BoardGeometry{Name: "large", CellWidth: 6, CellHeight: 3}
)
```

Including the existing two-column rank-label gutter and one file-label row, the target grid
dimensions are:

| Geometry | Cell | Board block |
| --- | ---: | ---: |
| Compact | 3×1 | 26×9 |
| Standard | 4×2 | 34×17 |
| Large | 6×3 | 50×25 |

Tests compute dimensions from geometry rather than scattering these constants. Reject zero,
negative or unsupported geometry in internal helpers; public render functions fall back to
Compact and never panic.

### Cell rendering

For every square:

1. Resolve logical square from display row/column and `Flipped`.
2. Resolve state with the existing precedence:
   `cursor > selected > legal target > check > last move > ordinary`.
3. Resolve square/piece styling from `Appearance.Board`, subject to the composed ASCII override.
4. Render exactly `CellWidth × CellHeight` display cells.

Center the one-column piece at:

```go
x := CellWidth / 2
y := CellHeight / 2
```

For even dimensions this deliberately chooses the lower/right center; keep it stable across
themes and tests. Empty legal targets use the board theme's one-column marker at the same point.

Background-square themes apply the square/highlight background across the complete rectangle, not
only behind the piece. Bracketed/ASCII treatment marks both horizontal edges so state remains
legible without colour. Do not repeat the piece glyph to fill a larger square.

Every emitted line has exact ANSI display width. Piece sets remain one column. No border or
styling sequence may leak into the following square.

### Labels and perspective

Ranks and files derive from display position:

- Unflipped: White at bottom, files `a` through `h`, ranks `8` through `1`.
- Flipped: Black at bottom, files `h` through `a`, ranks `1` through `8`.

File labels center under their complete cells. Rank labels vertically align with the piece row of
each square band. Non-piece rows contain `RankGutter` columns of spaces, keeping width exact.

Flip changes presentation only. `BoardView.Cursor`, selected/legal/last/check square ids and
hitbox data remain logical 0–63 square ids with the engine's mapping; the pure view package does
not import `internal/sim`.

### Preferred and effective size

Map preference to candidate order:

```text
Auto      → Large, Standard, Compact
Large     → Large, Standard, Compact
Standard  → Standard, Compact
Compact   → Compact
```

For each candidate, compute the complete gameplay layout—frame, board, both player summaries,
status/input and keybar—before choosing it. Select the first plan whose exact width and height fit
the terminal. Never choose by board dimensions alone.

At supported 80×24, Compact must always have a valid plan and Standard should fit when ordinary
player/status copy is present. Long handles truncate; they do not force a smaller board by
themselves. Large normally requires enough height for its 25-row grid plus required chrome.

If no candidate fits because the terminal is below 80×24, render the normal resize prompt. Do not
invent a board smaller than Compact.

Expose:

```go
type BoardFit struct {
	Requested theme.BoardSize
	Effective theme.BoardSize
	Geometry  BoardGeometry
	Layout    GameplayLayout
	Reason    string
}
```

`Reason` is empty when no downshift occurred and concise/player-safe otherwise
(`"Large needs more terminal height; showing Standard"`). Profile and the gameplay Help/keybar may
display it. A resize upward automatically returns to the requested size.

### Gameplay layout plans

Use two deterministic plans:

**Side-by-side**

- Board on the perspective-leading side.
- Side panel at least 28 columns wide.
- Two player cards with names, colours, bot level/presence and clocks.
- Turn/result/status area.
- Typed-notation input when active.
- Recent move list using remaining height.

**Stacked fallback**

- Compact player strip above the board.
- Board.
- Opponent strip/status and keybar below where height permits.
- Move list omitted before any required information.

Prefer side-by-side when both fit because it gives the board vertical room. Mirror the board to the
right only if a future explicit preference requires it; current perspective flip does not shuffle
the whole layout.

Required information, in order:

1. Board.
2. Both player names/colours and authoritative clock/result values.
3. Whose turn or final outcome.
4. Active input/promotion/draw status.
5. Context keybar.
6. Recent moves.
7. Descriptive prose.

Fit may trim from the bottom of that list only. It may not hide one player's clock to preserve
move history.

### Player cards and clocks

Player summaries use card/panel vocabulary but are informational, not focusable buttons. The side
to move has text/marker plus theme treatment. White/Black labels survive no colour.

Continue deriving clocks in the model/view assembly:

```go
whiteMs, blackMs := sim.Remaining(state, nowMs)
```

Do not store effective clock text in `BoardFit`, decrement from a tick or let layout decide a flag.
Low-time treatment includes a textual marker or reverse-video cue in no-colour mode.

Long generated handles truncate with `ansi.Truncate`; clock digits never truncate. Presence data
and spectator labels appear only when Phase 3 supplies them.

### Moves and status

The move list gets a bounded viewport showing the latest complete pairs that fit. Keep move numbers
and SAN aligned. When omitted at a compact plan, the current last move/status remains visible
elsewhere.

Typing mode reserves a stable one-row field and visible `ESC cancel · ENTER submit` hints.
Repainting clock digits must not move that field or cursor.

Promotion remains a modal from redesign/05. Draw offers are inline and occupy budgeted status
rows, never board cells.

### Full-square hitboxes

Register exactly one rectangle for each visible square:

```go
hitbox.Box{
	X: boardX + labelWidth + displayFile*geometry.CellWidth,
	Y: boardY + displayRank*geometry.CellHeight,
	W: geometry.CellWidth,
	H: geometry.CellHeight,
	Data: logicalSquare,
}
```

Requirements:

- All 64 rectangles have positive dimensions and do not overlap.
- Every interior cell, including a blank corner, maps to the same logical square.
- Rank/file labels and gaps map to no square.
- Flip changes display coordinates but not `Data`.
- Reflow/resize clears old boxes before registering new ones.
- A result/playback board may omit square hitboxes when it is intentionally read-only; a
  spectator board must omit move-submit activation even if hover/future inspect boxes exist.

`input.Click` continues to receive a logical square and follows the same cursor/select/submit rules
as keyboard input. Geometry never enters legality logic.

### Modes beyond live bot play

Design `GameplayView.Mode` as a small presentation enum: live player, spectator, playback, result.
This does not implement Phase 3.

- Live player: board hitboxes, running derived clocks, move/status actions.
- Spectator: read-only board, no move input, both player cards and perspective indicator.
- Playback: read-only historical board, static recorded times, future playback controls.
- Result: final board, no running clocks, result actions from redesign/05.

Gallery fixtures prove all modes can compose. Only current Phase 2 live/result paths are wired in
production during this task.

### Resize and state

Window resize recomputes `BoardFit` and hitboxes on the next render. It does not:

- Change requested preference.
- Change logical cursor/selection.
- Reset typed notation.
- Flip perspective.
- Detach/resubscribe the match.
- Persist an effective downshift as the requested size.

The Profile UI can show `requested Large · showing Standard`; reconnect still requests Large.

### Performance

Rendering a Large board produces more styled cells but remains deterministic string assembly. Use
precomputed style variants and `strings.Builder`/Lip Gloss joins; do not create a ticker or cache a
derived board in match state.

Add a benchmark for all five board themes at Large. It is diagnostic with no brittle nanosecond
threshold. The acceptance property is no allocation/state cache that can become authoritative or
stale.

### Tests

Table-driven tests sweep:

- 3 geometries × 2 perspectives × 5 board themes.
- Every highlight state on empty and occupied light/dark squares.
- Parchment/Ivory composition and Brutalist chrome compatibility.
- Fit terminals: 79×24, 80×24, 95×24, 100×30, 120×40.
- Requested Auto/Compact/Standard/Large.
- Long handles, typing mode, low clock, draw offer and result.

Mapping tests click all four corners and center of every square at every geometry/perspective and
assert one correct logical id. Width tests strip ANSI per row.

## Acceptance criteria

- [ ] Compact, Standard and Large render exact 26×9, 34×17 and 50×25 board blocks.
- [ ] Pieces, labels and empty legal markers are centered consistently at all sizes.
- [ ] Highlight precedence is unchanged and fills/marks the whole selected square.
- [ ] Auto chooses the largest complete gameplay layout that fits.
- [ ] An explicit Large/Standard choice safely downshifts and automatically returns when resized
      up; the stored request never changes.
- [ ] Every current workflow remains usable at 80×24; 79×24 gets a concise resize prompt.
- [ ] Both clocks/names and current status are retained before move history or prose.
- [ ] Clock values remain derived from match state/time and layout/ticks decide no result.
- [ ] Every visible cell inside each square maps to exactly one correct logical square.
- [ ] Labels/gaps do not activate squares; read-only modes cannot submit moves.
- [ ] Flip changes labels/render/hitboxes only, never logical square ids or match state.
- [ ] Cursor, mouse, typed notation and promotion work at all three effective sizes.
- [ ] Parchment chrome + Ivory board and all Brutalist compatibility cases pass.
- [ ] Resize preserves cursor, selection, typed input, perspective and subscription.
- [ ] Live, spectator, playback and result gallery fixtures share the production composition;
      only Phase 2 modes are wired to live behavior.
- [ ] Large-board benchmark exists and no derived board is cached in the actor/store.
- [ ] `go test -race ./internal/tui/...` passes in CI.
- [ ] `go build ./...`, `go vet ./...` and `go test ./...` pass.

## Out of scope / handoffs

- New piece art, wide Unicode pieces or arbitrary cell dimensions.
- Engine analysis/evaluation bars.
- Implementing spectator transport, playback controls or archive data — Phase 3.
- Changing chess legality, square ids, highlights or actor clock authority.
- Sub-80×24 gameplay.
