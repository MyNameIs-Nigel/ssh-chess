# Phase 1 · 02 — Theme System, View Seam & Layout

**Phase:** 1 · **Depends on:** nothing · **Blocks:** phase1/03, phase1/04, phase2/05 ·
**Parallel-safe with:** phase1/01

> **Phase 2.5 precedence:** This is the completed historical foundation. The pure view seam,
> width-safe truncation, 80×24 guard, hitbox overlap and ASCII fallback remain authoritative.
> [`../redesign/00-ux-vision-and-information-architecture.md`](../redesign/00-ux-vision-and-information-architecture.md)
> and redesign/01–02 supersede its fixed layout, one-line controls and monolithic theme for future
> work.

## Goal

Build the two things everything visual stands on: a **theme** (a bag of colour and glyph tokens,
five of them) and a **view seam** (plain structs describing what a screen shows, plus pure
functions that turn them into strings).

The seam is what makes `phase1/03`'s standalone gallery possible, and it is not scaffolding —
the live game uses the same render functions with the same structs, just filled from a real match
instead of a fixture. Getting this boundary right in Phase 1 is why Phases 2 and 3 never have to
choose between "testable" and "pretty".

## References

| File | What to take |
| --- | --- |
| `../ssh-moonminer/internal/tui/theme/theme.go` | **Copy this shape wholesale** — unexported `<name>C` hex consts, exported style vars, semantic style functions, `Glyph(name, asciiSafe)` with ASCII fallbacks, the hand-drawn `Panel()` box |
| `../ssh-moonminer/internal/tui/layout.go` | `contentWidth`/`contentX`/`positionCockpit` centring, the width cap, the `hit*` helpers |
| `../ssh-moonminer/internal/tui/hitbox/registry.go` | The 33-line registry: `Add`, `At` (backwards = topmost wins), `Clear` |
| `../ssh-moonminer/internal/tui/overlay.go` | `compositeView` — faint the base, splice the overlay with `ansi.Cut` |
| `../ssh-farm/internal/tui/layout.go` | `fullscreen()` and the minimum-size guard |

`github.com/charmbracelet/x/ansi` (`Strip`, `Truncate`, `Cut`) does all width-correct cutting.
**Do not use `lipgloss.Style.Width()` for truncation** — it word-wraps and spills rows; moonminer's
`Panel()` carries the comment explaining exactly this.

## Deliverables

- `internal/tui/theme/` — `theme.go` (tokens + registry), `themes.go` (the five), `panel.go`
  (box drawing), `theme_test.go`
- `internal/tui/view/` — `view.go` (view-model structs), `render.go` (dispatch), `layout.go`,
  `format.go`, `view_test.go`
- `internal/tui/hitbox/` — `registry.go`, `registry_test.go`

## Spec

### The package boundary that matters

```
internal/tui/theme   ← no bubbletea, no game logic. Colours and glyphs.
internal/tui/view    ← no bubbletea, no match, no store, no server. Structs → strings.
internal/tui/hitbox  ← no dependencies at all.
internal/tui         ← the Bubble Tea model. Imports all three. (phase1/04, phase2/05)
cmd/chess-gallery    ← imports theme + view only. (phase1/03)
```

`internal/tui/view` importing `charm.land/bubbletea/v2` is a build-breaking mistake, not a style
one — it is what would make the gallery need a running program. Enforce it with a test
(see acceptance criteria).

### `theme.Theme`

Colour tokens are a package-local `type Color string` (a hex string, an ANSI index, or `""`), not
`lipgloss.Color` — in lipgloss v2 `Color` is a *function* returning `color.Color`, so it cannot
name a field type. The indirection earns its keep anyway: `""` means "emit no colour at all",
which is how `brutalist` stays genuinely colourless rather than merely low-contrast, and it keeps
palettes as plain comparable data.

Every style is built through `Theme.Fg` / `Theme.FgBg`, which short-circuit on `ASCIIOnly`. That
makes "no colour" a structural property of the theme rather than a convention each renderer has to
remember.

```go
type Theme struct {
	Name        string
	Description string // one line, shown by `chess-gallery -list`
	ASCIIOnly   bool   // no box drawing, no figurines, no colour beyond bold/dim/reverse

	// Ground
	Bg, Panel, Ink, Dim, Accent, Warn, Danger, Good Color

	// Board
	LightSquare, DarkSquare Color
	LightPiece, DarkPiece   Color
	Selected, LegalMove     Color
	LastMove, CheckSquare   Color

	Border  BorderSet
	Pieces  PieceSet
	Squares SquareStyle

	SpacedHeadings bool // "G A M B I T" — the neon cabinet look
}

type BorderSet struct {
	TL, TR, BL, BR, H, V   string
	TitleOpen, TitleClose  string // e.g. "◇ " and " "
}

// Solid glyphs are used for BOTH colours, tinted by LightPiece/DarkPiece.
// Order is K Q R B N P, matching sim.PieceType.
type PieceSet struct {
	Solid  [6]string // "♚","♛","♜","♝","♞","♟"
	Letter [6]string // "K","Q","R","B","N","P"  — ASCII themes; black renders lowercase
	Empty  string    // "·" or " "
}

type SquareStyle uint8
const (
	SquareTinted    SquareStyle = iota // background colour per square — the default
	SquareDotted                       // no backgrounds; a dot marks empty dark squares
	SquareBracketed                    // "[♞]" on dark, " ♞ " on light — works with no colour
)
```

**Why solid glyphs for both sides.** The Unicode outline set (`♔♕♖♗♘♙`) and the solid set
(`♚♛♜♝♞♟`) render at wildly different weights across terminal fonts, and on a dark background the
"white" outline pieces routinely read as the darker ones. Using the solid set for both colours and
distinguishing by *colour* is the only approach that survives an arbitrary user's font. ASCII
themes fall back to the FEN convention: uppercase for White, lowercase for Black.

### Registry

```go
func All() []Theme            // registration order, which is display order
func Names() []string
func ByName(name string) (Theme, bool)
func Default() Theme          // ivory
```

`config.Theme` is validated against `ByName` at boot (`phase1/01`), so an unknown
`CHESS_THEME` fails fast with a message listing the valid names rather than silently falling back.

### The five themes

Each is a complete visual identity, not a hue rotation. A player picking between them should feel
like they picked a different program.

| Theme | Ground | Direction |
| --- | --- | --- |
| **`phosphor`** | `#04101f` navy, `#3fe0ff` cyan accent, `#bfe2ff` ink | The fleet house style. Heavy box drawing, glowing rules, `SquareTinted`. Continuous with MOON MINER and IDLE FARMER — a player arriving from the lobby should feel no seam if they pick it. |
| **`ivory`** | `#f4efe6` bone, `#3b2f26` walnut ink, `#7a5a30` accent | Light ground. Thin single-line rules, generous whitespace, notation-forward: the move list is a first-class column rather than a sidebar. Reads like a tournament bulletin. **The default** — chosen over phosphor because it is the theme every player can read regardless of what colour scheme their own terminal already brings with it (see "Canvas background" below). Dim, Accent, Warn, Good and Selected are tuned to ≥ 4.5:1 against the ground (WCAG AA); the original palette measured as low as 2.3:1. |
| **`brutalist`** | terminal default fg/bg only | `ASCIIOnly: true`. No colour beyond bold/dim/reverse, no box drawing (`+ - |`), `SquareBracketed`, `Letter` pieces. The 100 %-compatible fallback that works over a serial console, and the accessibility option. Must be legible with colour entirely disabled. |
| **`neon`** | `#08050f` near-black, `#ff2fd0` magenta + `#2ff0ff` cyan | Arcade cabinet. Letter-spaced headers (`G A M B I T`), double-struck borders, high-saturation accents, `SquareTinted` with a strong light/dark delta. Loud on purpose. |
| **`parchment`** | `#1c1409` brown, `#e8d5a8` sepia ink, `#c8992e` amber | Aged manuscript. Ornamental corners, muted square contrast, warm low-saturation palette, `SquareDotted`. The quiet one. |

Define palettes as unexported `<name>C` string consts grouped per theme, exactly as
`../ssh-moonminer/internal/tui/theme/theme.go` does, so a palette tweak is a one-line diff.

### `theme.Panel`

```go
func Panel(t Theme, title string, w, h int, body string, accent lipgloss.Color) string
```

Hand-draws `┌◇ TITLE ────────┐` using `t.Border`, pads or truncates every body row with
`ansi.Truncate(row, w-2, "…")`. Port moonminer's implementation and keep its comment about why
lipgloss's own `Width()` is unusable here.

### Canvas background

Every screen paints its own background rather than leaving gaps for whatever colour the player's
terminal happens to default to — the point being that GAMBIT looks the same whether someone
connects from a stock black terminal or a red one, not just "readable on either."

`Theme.Fill(n)` returns `n` columns painted with `Panel` (or, for `ASCIIOnly` themes and any theme
with no `Panel` token, `n` plain spaces — the same "leave the terminal alone" contract `Fg` already
keeps). `Theme.CanvasFill(n)` is the same thing for `Bg` instead, used for exactly one place: the
margin outside the outermost panel on a terminal wider than `MaxContentWidth`. Two tokens, two
jobs — `Bg` is the screen's ground outside any box, `Panel` is what every box (the outer screen
panel and any nested one, like the lobby's resume card) is filled with.

Two things route through `Fill` beyond the obvious "blank space between two rendered fragments":

- `PadRow`'s own trailing pad, so a short row's remainder is `Panel`-coloured rather than plain
  spaces — this alone covers most of a screen, since PadRow is the one place nearly every renderer
  pads a line to width.
- `Panel` and `Rule`'s border/rule strokes. It is tempting to think a background-only fix stops at
  "text gets a background" — it does not: `Panel`'s top and bottom border rows, and every `Rule()`
  divider, draw with a bare foreground style, and a bare foreground paints no background behind the
  glyph or the space beside it. A stress-test render (composite the output over a loud, non-theme
  background instead of a plausible one) catches this immediately where a normal review does not,
  because the gap is the *same* colour as a plausible terminal default and reads as "fine" until
  you render over something that is not.

Every semantic text style (`InkStyle`, `DimStyle`, `AccentStyle`, `WarnStyle`, `DangerStyle`,
`GoodStyle`, `HeadingStyle`, `SelectedStyle`) goes through a `chrome` helper that adds `Panel` as
background the same way. **Board squares must not go through `chrome`**: `renderCell` paints its
own background per square (`FgBg`, driven by the six-level highlight precedence), and `parchment`'s
`SquareDotted` board deliberately paints no square background at all — `chrome` exists beside `Fg`
and `FgBg` as its own method for exactly this reason, and `renderCell` keeps calling `Fg`/`FgBg`
directly rather than through it.

### The view seam

One struct per screen, all plain data, no methods that touch anything live:

```go
package view

type BoardView struct {
	Board       [64]Square   // a1 = 0 … h8 = 63
	Flipped     bool         // Black at the bottom
	ToMove      Color
	Cursor      int          // -1 when the cursor is hidden
	Selected    int          // -1 when nothing is picked up
	LegalTo     []int        // destinations for the selected piece
	LastFrom    int
	LastTo      int
	CheckAt     int          // king square in check, else -1
	Moves       []MovePair   // SAN, rendered as a numbered list
	White       PlayerCard
	Black       PlayerCard
	TimeControl string
	Status      string       // "YOUR MOVE", "THINKING…", "OPPONENT DISCONNECTED"
	Offer       string       // "" or "DRAW OFFERED — [Y]ES / [N]O"
	Spectators  int
	Keybar      string
}

type PlayerCard struct {
	Handle    string // "IRON BISHOP #7fq3", or "ROOK  ·  LEVEL 4"
	ClockMs   int64
	Untimed   bool
	Active    bool // their clock is the one running
	Connected bool
	Captured  []Piece
}

type TitleView   struct{ Version, Channel, Tagline string; Menu []MenuItem; Selected int }
type LobbyView   struct{ Handle string; Modes []MenuItem; Selected int; Resume *ResumeCard; Watchable []WatchRow }
type ResultView  struct{ Board BoardView; Headline, Detail string; Record RecordLine; Actions []MenuItem }
type ArchiveView struct{ Rows []ArchiveRow; Selected int; Page, Pages int; PGN string }
type ProfileView struct{ Handle string; Record RecordLine; Stats []StatLine; Since string }

type MenuItem struct{ Label, Hint string; Locked bool; LockNote string }
```

`MenuItem.Locked` exists from Phase 1 because `phase2/05` needs to render
`MULTIPLAYER ⚿ — arrives in beta` and the gallery should show that state immediately.

**Every glyph the theme emits must be one display column.** The board's cell arithmetic and every
padded panel row assume it, so a double-width rune shears the whole frame. That is why the lock is
`⚿` (U+26BF) and not the padlock emoji this doc originally specified: 🔒 measures two columns, and
terminals disagree about it besides. `theme_test.go` asserts the width of every glyph, piece and
border part.

`Theme.Fold` rewrites a finished frame to pure ASCII for ASCII-only themes, applied once in
`frame()` on the composed output. `brutalist`'s promise is that it works on a terminal with no
Unicode and no colour, and a promise that depends on every caller remembering to pass ASCII
strings is not a promise — handles, status text and SAN all arrive from outside this package.
Every replacement is one column wide, so padding computed before the fold survives it.

Render functions are pure and total — every one must produce sane output for a zero-valued struct:

```go
func RenderTitle(v TitleView, t theme.Theme, w, h int) string
func RenderLobby(v LobbyView, t theme.Theme, w, h int) string
func RenderBoard(v BoardView, t theme.Theme, w, h int) string
func RenderResult(v ResultView, t theme.Theme, w, h int) string
func RenderArchive(v ArchiveView, t theme.Theme, w, h int) string
func RenderProfile(v ProfileView, t theme.Theme, w, h int) string

func Render(screen Screen, v any, t theme.Theme, w, h int) (string, error) // gallery dispatch
```

### Layout

- Minimum viable terminal **80×24**. Below it, every render returns the resize prompt
  (`RESIZE TERMINAL — need 80x24, have %dx%d`) rather than a broken frame.
- Content is capped at **120 columns** and centred; the board itself never exceeds the width it
  needs, so ultrawide terminals get more move list, not a stretched board.
- The board is 8 rows of 8 cells, cell width 3 (`" ♞ "`). That is 24 columns plus a 2-column rank
  gutter and a file legend row — 26×9 — which leaves ≥ 50 columns for the side panel at the 80
  floor. Every layout decision follows from that budget; write it down in a comment.
- Hitboxes are rebuilt from scratch on every render pass, so stale boxes are impossible. This task
  builds `internal/tui/hitbox` and tests it standalone; the renderers do not take a registry yet.
  `phase1/04` adds it as a trailing optional parameter at the same time as it wires the mouse, so
  the documented four-argument `Render*` calls — the gallery's, among them — keep working.

## Acceptance criteria

- [ ] `theme.All()` returns exactly five themes and `theme.Default().Name == "ivory"`.
- [ ] A test asserts `internal/tui/view` and `internal/tui/theme` do **not** import
      `charm.land/bubbletea/v2`, by parsing their imports with `go/parser` (or shelling to
      `go list -deps`). This is the seam's only real enforcement.
- [ ] Every `Render*` function, called with a zero-valued view struct at 80×24 in all five themes
      (30 combinations, table-driven), returns non-empty output, panics for none, and has every
      line ≤ 80 display columns wide as measured by `lipgloss.Width`.
- [ ] The same 30 combinations at 200×60 keep content within the 120-column cap.
- [ ] At 79×24 and 80×23 every render returns the resize prompt.
- [ ] `brutalist` output contains no byte above U+007F and no ANSI colour SGR beyond bold, dim and
      reverse — assert on `ansi.Strip` output and on the raw string.
- [ ] `theme.Panel` truncates an over-long body row with `…` and never emits a row wider than `w`.
- [ ] Every colour theme's rendered frame, composited over a background that is not the theme's own
      ground colour, shows none of that foreign colour through — including `Panel`'s border rows and
      every `Rule()` divider, not only the body text.
- [ ] Golden-file tests for `RenderBoard` in all five themes against a fixed mid-game position, so
      a palette edit shows up as a reviewable diff.
- [ ] Hitbox registry tests: overlapping boxes resolve to the last one added; `Clear` then `At`
      finds nothing.

## Out of scope / handoffs

- Board rendering *rules* — which squares highlight, how coordinates flip, how the move list
  paginates — are `phase1/04`. This doc owns the tokens and the struct; that doc owns the drawing.
- The gallery binary — `phase1/03`.
- Filling these structs from live state — `phase2/05`.
- Overlay compositing for help and confirmation dialogs — `phase2/05`; port
  `../ssh-moonminer/internal/tui/overlay.go` then.
