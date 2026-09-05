# Redesign 03 — Gallery & Responsive Prototypes

**Phase:** Redesign · **Depends on:** redesign/01, redesign/02 ·
**Blocks:** redesign/04, redesign/05, redesign/06, redesign/07 ·
**Parallel-safe with:** nothing (it freezes the target view models and visual states)

## Goal

Make the standalone gallery the review gate for the redesigned interface before the live Bubble
Tea model adopts it. Preview every dashboard page, setup, result, dialog, board preference and
responsive layout from fixture data. Replace the accidental 6 screens × 5 monolithic themes
matrix with a named scenario manifest that covers meaningful combinations without generating an
unreviewable Cartesian product.

The gallery remains non-interactive and imports no game logic. Its output uses the same pure
render path the live model will use.

## References

| File | What to preserve or replace |
| --- | --- |
| [`00-ux-vision-and-information-architecture.md`](00-ux-vision-and-information-architecture.md) | **Normative.** Page contents, responsive bands and gameplay surfaces |
| `cmd/chess-gallery/main.go` | Standalone flags, deterministic output and no server dependency |
| `cmd/chess-gallery/fixtures.go` | Hand-built realistic data; no sim/match/store imports |
| `cmd/chess-gallery/main_test.go` | Dependency guard, discovery and readable no-colour goldens |
| `internal/tui/view/view.go` | Pure view structs; setup currently has no first-class view |
| `internal/tui/view/render.go` | Existing six-screen dispatcher and renderers |
| `internal/tui/view/fixtures_test.go` | Coloured renderer fixtures |
| `internal/tui/component/` (redesign/01) | Controls, tabs, dialogs and semantic ids |
| `internal/tui/theme/` (redesign/02) | Independent chrome/board appearance and requested size |

## Deliverables

- `internal/tui/view/` — redesigned dashboard/page view models and pure renderers.
- `internal/tui/view/boardgrid.go` — pure compact/standard/large grid prototypes; live fit
  resolution and hitboxes remain redesign/06.
- `cmd/chess-gallery/` — scenario manifest, appearance flags, setup/dialog previews and discovery.
- Both existing golden directories — selected no-colour scenarios plus coloured semantic states.
- Tests for scenario completeness, responsive geometry, purity, total zero values and
  deterministic output.

Old renderers may coexist while live callers still use them, but new gallery scenarios must not
route through the old title/lobby one-line menu.

## Spec

### Scenario manifest

Independent chrome, board, size, width, fixture and dialog choices make a full Cartesian product
too large to review. Define a stable manifest:

```go
type scenario struct {
	Name    string
	Desc    string
	Screen  view.Screen
	Fixture string
	Chrome  string
	Board   string
	Size    string
	Width   int
	Height  int
	Dialog  string
}
```

Every name is unique and appears in `-list`. `-all` renders the manifest in declaration order with
labelled separators. Tests assert every reference resolves. Ad hoc flags still allow combinations
outside the manifest.

### CLI

```
Usage: chess-gallery [flags]

  -list
  -all
  -scenario <name>
  -screen <play|games|profile|help|setup|board|result>
  -fixture <name>
  -chrome <name>
  -board-theme <name>
  -board-size <auto|compact|standard|large>
  -dialog <none|gameplay-help|resign|draw|promotion|locked|error|disconnect>
  -width <n>
  -height <n>
  -no-color
```

Keep `-theme` for one deprecation cycle as shorthand for setting both theme flags. It errors when
combined with either explicit flag. A named scenario cannot be combined with overrides.

The default ad hoc render is the Play page in Ivory/Ivory/Auto at 100×30. Unknown values exit
non-zero and list valid choices.

### First-class views

The new dispatcher recognizes:

```go
const (
	ScreenPlay    Screen = "play"
	ScreenGames   Screen = "games"
	ScreenProfile Screen = "profile"
	ScreenHelp    Screen = "help"
	ScreenSetup   Screen = "setup"
	ScreenBoard   Screen = "board"
	ScreenResult  Screen = "result"
)
```

There is no gallery title screen: direct entry is the Play page. Setup no longer masquerades as a
Lobby view. Dialog is an orthogonal scenario property composited over any suitable base.

Required plain view models:

- `ShellView`: handle, version/channel, tabs, active/focused tab, focused region and key hints.
- `PlayView`: optional Resume plus Play Bot and Multiplayer controls.
- `GamesView`: Archive and Watch controls with honest availability.
- `ProfileView`: identity, record/stats and Chrome/Board/Size controls with requested/effective
  values.
- `HelpView`: dashboard/gameplay help, version/support data and Disconnect.
- `SetupView`: opponent, time control, colour choices, summary and Start.
- `ResultView`: final board, outcome/record and boxed actions.
- `DialogView`: title/body/variant/actions.

View data carries semantic component ids. It contains no Bubble Tea messages, callbacks, store
handles, match snapshots or terminal reads.

### Responsive prototypes

Each dashboard renderer takes explicit width and height and produces exactly that many rows at or
above 80×24:

- 80–95 columns: one control per row.
- 96–119: two columns where the page has peer actions.
- 120+: content remains at the 120-column cap and is centered.

At 24 rows, optional descriptions condense before controls disappear. If Help content exceeds its
body, the fixture supplies viewport offset and the renderer shows position. Alternate-screen
output never relies on terminal scrolling.

Layout computation returns semantic rectangles used both for rendering and later hitboxes.
Tests verify reading/focus order remains stable across reflow.

### Board grid prototypes

Add a pure grid function driven by explicit geometry:

```go
type BoardGeometry struct {
	Name       string
	CellWidth  int
	CellHeight int
}

func RenderBoardGrid(v BoardView, a theme.Appearance, g BoardGeometry) []string
```

Required geometries are Compact 3×1, Standard 4×2 and Large 6×3. The piece is centered in the
square, rank/file labels align, highlights fill or mark the whole square, and flipped mapping is
identical at every size.

This task proves appearance and geometry in pure output. It does not choose the effective size,
recompose the complete live side panel or register square hitboxes; redesign/06 owns those.

### Fixtures

Retain board positions `default`, `check`, `promotion`, `endgame`, `mate`. Add shell-state fixtures:

- `fresh`: no active match, zero archive games.
- `resume-your-move`: low running clock and long opponent handle.
- `resume-their-move`: healthy clock.
- `locked`: Phase 3 cards visible and explanatory.
- `populated`: archive/live counts as clearly fixture-only data.
- `long-copy`: longest allowed handle, labels and error text.
- `save-failed`: current appearance retained with a non-blocking warning.

Setup fixtures cover all bot levels, all time controls, three colours and a focused Start summary.
Dialog fixtures cover every dialog kind, zero/one/two actions, long body copy and ASCII rendering.

Fixtures remain hand-written literals and import no sim, match, store, bot, queue, pgn or server
package.

### Reviewed scenario set

At minimum, `-all` includes:

- Play fresh and Play resume at 80×24, 100×30 and 120×30.
- Games, Profile and Help at compact and comfortable widths.
- Setup with focus in each choice group and on Start.
- Every dialog over a realistic base.
- Result win, loss and draw.
- Compact, Standard and Large boards with selection/legal/check/last-move states.
- Parchment chrome + Ivory board and Ivory chrome + Parchment board.
- Brutalist chrome over every board theme.
- Long-copy and empty states.

Do not golden every scenario in every colour. Use no-colour goldens for layout and targeted
coloured view goldens for selection, board highlights and composed appearances.

### Golden ownership

`cmd/chess-gallery/testdata/golden` stores manifest layout output after `-no-color`.
`internal/tui/view/testdata/golden` stores coloured renderer output where colour is semantic.

Regeneration stays explicit:

```
go test ./cmd/chess-gallery -update
go test ./internal/tui/view -run TestGolden -update
```

A manifest addition must deliberately add or explain its golden. A golden refresh cannot be the
only assertion for focus, width, ASCII or state semantics.

### Purity and totality

Extend dependency tests to all new view/component paths. Every new renderer accepts a zero-value
view and returns a non-empty, bounded frame without panic. Empty data renders honest empty states,
not invented records or counts.

No gallery command starts Bubble Tea, opens a database, invokes Stockfish or reads environment
configuration other than ordinary terminal colour downsampling already handled by the CLI.

## Acceptance criteria

- [ ] `-list` documents every screen, fixture, dialog, chrome, board, size and named scenario.
- [ ] `-all` renders the reviewed manifest in stable order without an over-wide row or panic.
- [ ] Play is the first/default screen; Title and Lobby are absent from the redesigned manifest.
- [ ] Setup and every dialog are first-class gallery states rather than live-only strings.
- [ ] Play/Games/Profile/Help render legibly at 80×24 and reflow at the documented breakpoints.
- [ ] Focus order by semantic id is identical before and after one/two-column reflow.
- [ ] Compact, Standard and Large grid output has exact expected dimensions and identical square
      identity when flipped.
- [ ] Parchment/Ivory and Ivory/Parchment visibly affect different regions.
- [ ] Brutalist chrome produces ASCII/no-colour output for all board choices.
- [ ] Long-copy and zero-value fixtures stay bounded and do not lose primary actions.
- [ ] Gallery dependencies contain only standard library, `x/ansi`, Lip Gloss, theme, component,
      focus, hitbox and view.
- [ ] Layout and coloured golden corpora have explicit, non-overlapping ownership.
- [ ] Existing engine, match and input tests pass unchanged.
- [ ] `go build ./...`, `go vet ./...` and `go test ./...` pass.

## Out of scope / handoffs

- Interactive tab/focus handling and live mouse dispatch — redesign/04.
- Async appearance save behavior — redesign/04.
- Starting matches and handling live setup/results/dialog actions — redesign/05.
- Effective board-size selection, side-panel composition and square hitboxes — redesign/06.
- Phase 3 data sources or behavior.
- Browser screenshots or a second visual-preview application.
