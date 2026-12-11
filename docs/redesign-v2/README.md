# Redesign v2 — Clubhouse

**Reference doc and build plan, complete and as built.** All five pull requests have merged (the last,
PR 5, is described under [PR 5](#pr-5--finish--redesign-v2-05-finish)). This is the keystone for GAMBIT's second visual overhaul. It
amends the *visual vocabulary* of [`../redesign/00`](../redesign/00-ux-vision-and-information-architecture.md)
and keeps its product principles: keyboard first with the mouse equal, honest locked states,
focus never carried by colour alone, the ASCII path as a tested product mode, and a usable 80×24
floor. Five pull requests deliver it; each is visibly better on its own and each is judged
against this document.

## Goal

GAMBIT should look like one finished thing instead of five finished-ish themes. The look is
**Clubhouse**: a chess club after dark — billiard-green ground, ivory ink, brass for focus and for
the player's own clock, a walnut board, and pixel-art pieces that fill their squares. Everything is
painted on a cell canvas (the way Moon Miner's star chart is), so an unpainted gutter or a
reverse-video text bar cannot happen by construction.

The game does not change. Only `theme`, `view`, `component` and a new `canvas` package do; `sim`,
`match`, `bot`, `store`, the server and the clocks are untouched.

## References

| Source | Why |
| --- | --- |
| [`../redesign/00`](../redesign/00-ux-vision-and-information-architecture.md) | Product principles and the interaction model this keeps |
| [`../redesign/01`](../redesign/01-component-system-and-focus.md) | Control states and the semantic ids this keeps |
| `../../ssh-moonminer/internal/tui/canvas.go` | The canvas this one mirrors in spirit: cell grid, run-grouped serialisation |
| [`media/`](media) | The approved mockups, real 120×32 terminal frames (below) |

## What was wrong, and the structural cause

| Symptom | Cause | Fixed in |
| --- | --- | --- |
| Gaps between cards show the terminal's own colour (cream stripes, black bars) | Nothing paints the gutter columns; frames were joined strings | PR 1 |
| Focused cards show black bars across their description | `Reverse(true)` on the control's text | PR 1 |
| Titles cut to `IVORY…` | Focus and tick markers spliced into a fixed-width border title | PR 1 |
| Pieces are one font glyph in a 6×3 square; a bishop looks like a pawn | `solidPieces` figurines | PR 2 |
| Half of every dashboard page is empty, with no picture | Boxes of text at the top of the frame | PR 3 |
| Five chrome themes, none finished | Each theme swaps a palette on one layout | PR 4 |
| Appearance options preview nothing | Pills carry only a name | PR 4 |

## Tokens

One chrome theme, `clubhouse`, and a plain mode. The hex values are exact; `theme/themes.go`
carries them as `clubhouse*C` constants and `TestClubhouseIsTheDocumentedPalette` pins them to this
table.

| Token | Hex | `ChromeTheme` field | Used for |
| --- | --- | --- | --- |
| Ground | `#0d1512` | `Bg`, `Panel` | Every cell no one else claims; the page |
| Band | `#111c18` | `Band` | Header band (PR 3) |
| Lift | `#1b2b24` | `Lift` | Fill of the focused card |
| Line | `#323d36` | `Line` | Idle borders, rules, the frame |
| Ink | `#eee6d2` | `Ink` | Titles, handles, the figures that matter |
| Subtle | `#bdb6a2` | `Subtle` | Body copy, descriptions |
| Muted | `#87958c` | `Dim` | Labels, meta, keybar text, locked titles |
| Faint | `#55655c` | `Faint` | Locked and disabled body text (held to 3:1) |
| Brass | `#e8b860` | `Accent`, `Selected` | Focus border and marker, the active tab, the running clock |
| BrassDim | `#8f6f2a` | `AccentDim` | A primary card at rest; the chosen chip |
| Good | `#8fdc96` | `Good` | Win, presence, the tick on a chosen option |
| Warn | `#f4a64a` | `Warn` | "Your move", a low clock |
| Bad | `#ff6b5e` | `Danger` | Loss, check, a destructive action |

These values are tuned for the terminals most players have: over SSH the client forwards
`TERM=xterm-256color` and almost never `COLORTERM`, so Bubble Tea quantises every hex token to the
ANSI256 cube. Walnut dark, BrassDim and Line sit just inside the cells of that palette that keep
their hue family (a brown, a dark gold, a neutral grey) instead of landing on the dusty rose
`#875f5f`; `TestTokensKeepTheirHueFamilyInANSI256` pins it.

Borders are the light single line (`┌ ┐ └ ┘ ─ │`). Text is never inverted. There is one look, so every renderer may
rely on every token being set.

### Board palettes

| Palette | Light | Dark | White piece | Black piece | Notes |
| --- | --- | --- | --- | --- | --- |
| **Walnut** (default) | `#c9a774` | `#86582c` | `#fff9ec` | `#231c17` | Brass tints at their own colour |
| Tournament | `#96b278` | `#5f7d4c` | `#fffbea` | `#17231a` | Green and cream; check red `#e44232` |
| Slate | `#90b0cf` | `#4a739c` | `#f6fbff` | `#131d29` | Blue; brass tints `#ecb924` and `#e8b82e`, check `#ec4232` |

Tournament and Slate began as the mockup's `#a9b98a`/`#5f7d4c` and `#8aa6bc`/`#4a6a84`. In 256
colours (which is what an SSH client without `COLORTERM` gets) those became a khaki `#afaf87`, a teal
`#87afaf` and a violet `#5f5f87`: the cube has no cell between the mockup's blues, and the sage sat a
few units from the khaki. The shipped squares are the nearest colours that land on a green, a
steel blue and a felt green, and keep the mockup's checker contrast. A brass wash mixed into a blue
square goes grey, so Slate's two tints are targets a little more saturated than Walnut's.
`TestEveryBoardKeepsItsHueFamilyInANSI256` holds every palette's squares and every state tint to
their hue family once quantised, and `TestEveryBoardContrastHoldsInANSI256` holds the men, the dot,
the notches and the cursor to their contrast.

### Piece styles

Pieces are a separate preference: **Pixel** (default), Figurine, Letters.

| Style | What it draws |
| --- | --- |
| Pixel | The lettered 12×6 quadrant sprites at Large. Standard (4×2) and Compact (3×1) have no room for them and fall back to figurines. A **Labels** switch (on by default) hides the SAN letters. |
| Figurine | The Unicode glyphs, one cell wide, tinted by side, at every size. |
| Letters | The SAN letter in bold, the same for both sides, told apart by ink colour. |

At 120×32, Auto picks Large. Labels has no effect on the other two styles. The Resume thumbnail, the
persona tokens and the king tokens use the chosen palette but are always pictures, whatever the
style.

### Plain mode

As built: the plain board is an ASCII grid where a square is two rows tall (`+---` over
`| r `, closed by a column and a row), blank on light squares and `.` on empty dark ones; a
one-row square has no room for rules and flanks a dark square with colons. States are marks
beside the man — `(N)` selected, `!K!` check, `<p>` capture, `=r=` last move, `*` a legal empty
square — and the cursor is reverse video over the square's interior.

Plain is an accessibility switch on the Profile page, not a board and not a look someone picks by
accident. It overrides the board, the piece style and Labels without forgetting them, so turning it
off gives back exactly what the player chose (`Appearance.WithPlain`). No colour parameter is ever
emitted, only bold, faint and reverse, and every glyph folds to ASCII. A plain canvas serialises
without colour whatever the drawing code asked for, so the same code paints both. A chosen option's tick folds to `*` (it was a letter `y`, which read as a typo), a lock to `#`, a marker to `>`; `TestTheASCIIFoldTable` pins every stand-in. The Profile page is
its single-column form in plain mode at every size, since there is no colour to preview a palette in.

## The canvas

`internal/tui/canvas` is a pure `w×h` grid of cells: one single-width glyph, a foreground, a
background and bold/faint/reverse each. A wide glyph is replaced by one `?` per column it would
have taken. Operations: `Fill`, `FillBG`, `Text` (clipped), `TextRight`, `TextCentred`, `Box`,
`HRule`, `Overlay` (a sub-canvas, opaque — how dialogs are placed), `Window` (a clipped, zero-copy view of part of a canvas), `Blit` of a
half-block `Pixels` layer, and `Put`/`PutQuad` for pre-measured glyphs. `String()` writes SGR only where
the style changes between neighbours, as a delta where it can, and closes every row. There is no way to
draw a styled string onto a canvas: the parser that reads a frame back out of its serialisation lives in
`canvas/canvastest`, which only tests import.

Two rules make holes impossible. A frame starts as a canvas filled with the ground, so a cell no
one draws is still ground. And colours default sensibly: an empty foreground is the canvas ink and
an empty background is *transparent*, keeping whatever is underneath. The no-holes test reads every
gallery scenario back out of the final string and requires an explicit background on every cell.

Dashboard pages draw natively on a `surface`: a `canvas.Window` onto the frame (shared cells,
local coordinates, writes clipped to the window), so overruns clip, nothing is copied, and
hitboxes translate by the window's origin. The board and gameplay screen draw natively too
(PR 2): `drawBoard` paints onto the screen canvas and `layoutGameplay` measures every part once,
so drawing, hitboxes and tests read the same rectangles. Every screen now paints a `view.Frame` (a canvas
and the appearance it was drawn with); a dialog is laid over a frame with `Frame.ShowDialog`, never over a
string read back in (PR 5).

`PutQuad` draws one cell of 2×2 quadrant pixels (`canvas.Quad`) and `Put` one pre-measured glyph;
the sprites use them, because a cell's two colours stay the same across all its patterns and the
serialiser then writes one colour change per sprite row.

### Focus

Focus is three cues so it survives without colour: a bold brass border, a lifted fill, and a `▸`
marker in a two-cell slot that is reserved even when empty, so focusing a card never moves its
text. A chosen option carries `✓` at the right edge; locked, `⚿`; disabled, `✕`. The title sits on
its own row *inside* the card, with the meta and shortcut right-aligned on that row, and yields to
the title when the card is narrow.

## Piece sprites

Each square is 6×3 cells. A piece is **12×6 quadrant pixels** (2×2 per cell, using
`▘▝▖▗▌▐▀▄▚▞▛▜▙▟█`), which doubles the horizontal detail where chess silhouettes differ: crenellations,
the knight's ears and snout, crown points, the cross. The sprite is shifted half a cell right so the
bold SAN letter (`K Q R B N`; pawns plain, as in notation) lands centred on the body. A cell holds two
colours — piece and square — so pieces are flat. Bitmaps live in `internal/tui/sprite` (PR 2);
the bitmaps below are the contract.

![Piece variants, row D is the default](media/variants.png)

```
K  .....##.....   Q  ..#..##..#..   R  ............
   ....####....      ..########..      ..##.##.##..
   .....##.....      ...######...      ..########..
   ..########..      ....####....      ...######...
   ...######...      ...######...      ...######...
   ..########..      ..########..      ..########..

B  .....##.....   N  ......#.#...   P  ............
   ....#.###...      .....#####..      ............
   ...######...      ...#######..      ....####....
   .....##.....      ..###..####.      ....####....
   ....####....      ......#####.      .....##.....
   ..########..      ...########.      ...######...
```

### Square state overlays

| State | Treatment |
| --- | --- |
| Selected | Square mixed 55% toward brass; brass corner notches (`▘▝▖▗`) in the empty corner cells |
| Legal destination | A two-cell centre dot (`▐▌`) in the square darkened 38% and desaturated to near grey (`sprite.Shade`, so a 256-colour terminal lands on the grey ramp); no dot over a piece |
| Capture | Dark corner notches (in the empty corner cells) on the square darkened 38%, over the piece |
| Cursor | White (`#fffdf5`) corner notches; drawn over every other state, never hides the piece |
| Last move | Square mixed 38% toward brass, both ends |
| Check | Square mixed 75% toward `#d84232` |

Precedence is the existing one (check > selected > legal > last move > cursor-only > base); the
cursor is drawn over whatever wins. Notches only ever paint cells the piece left empty, so nothing
can hide a piece — which also means the knight's foot, which fills its bottom-right corner cell,
never shows that one. Reverse video is never used on a tinted board.

As built (PR 2): the pixel treatment above is the **Large** square (6×3). Standard (4×2) and
Compact (3×1) keep figurines or letters with the same whole-square tints (selected 55%, last move
38%, check 75%), a `·` dot on an empty destination, a 30% wash on an occupied one, and the cursor
as `[` `]` on the middle row. The pixel board never washes a capture; its notches say so. The dot
and the capture notches use the square darkened 38% (`sprite.Shade`) at every size.

## Screens

All frames below are 120×32; layouts are specified in cells. The 80×24 compact pass lands in PR 5.

### Play

![Play](media/play.png)

- **Header band** (row 0): `♞ GAMBIT vX.Y.Z` left, handle and record right. Numbered tabs on row 2
  (`1 PLAY`, `2 GAMES`, `3 PROFILE`, `? HELP`), the active one a brass chip; keys 1–3 switch. Rule
  on row 3. No outer frame and no in-frame version line.
- **Resume** (conditional, 64×11 at 2,5): `▸ RESUME` with a `YOUR MOVE` chip right; opponent and
  persona; time control, move and colour; the player's clock in 7-pixel digits in Warn; "your clock
  is running"; a 16×8 half-block thumbnail of the position at the right.
- **Play a bot** (64×8 at 2,17): the four personas — Pawn, Knight, Bishop, Queen for the four
  levels in `data/botlevels.toml` — each a sprite and its name (LOW, EASY, NORMAL, HARD).
- **Multiplayer** (64×4 at 2,26): locked, Faint text, `IN BETA` chip.
- **Hero** (right half): a 30×34-pixel ivory knight on a brass plinth, a checker floor strip, the
  `GAMBIT` wordmark in the 7-pixel font with a brass gradient, and "chess over ssh, with a real clock".
- **Footer**: rule on row 30, key hints on row 31, key in bold brass and label in Muted.

### Board

![Board](media/board.png)

- No dashboard chrome during play (`redesign/00`); a one-line header band carries the opponent,
  time control, move and spectators.
- **Board** 48×24 cells at 2,2 with rank labels left and file labels below; lettered pixel pieces.
- **Player plates** (64×6) top and bottom, chess-clock style: the side to move has a brass border,
  Lift fill, a `▸` marker and bright 7-pixel digits; the idle clock is Faint. Each shows a king
  sprite, handle, role line, and captured pieces.
- **Move list** (64×13 between the plates): move number in Faint, the last move as a brass chip,
  an earlier-moves count; material and side to move in a quiet right column. (The mockup's
  opening name is not in the product: there is no opening database, and the screen shows no
  datum it cannot read off the match.)
- **Status**: a `YOUR MOVE` chip and one plain sentence ("Knight f3 selected · 4 moves, 1 capture").
- Tenths show only under 10 seconds. A move repaints about six board rows, a clock tick four.

### New game (setup)

![Setup](media/setup.png)

One screen replaces four identical boxes. Left (58 wide): the opponent ladder, four 58×5 cards each
with the persona sprite, name, one-line description and `■□□□` strength pips. Right (from column 63):
**time control** as five 10×4 chips (`1+0 bullet` … `∞ untimed`, tick on the chosen one); **play as**
as three 17×5 cards with real king sprites (white, black, and a half-and-half RANDOM); a plain-language
**summary** ("Normal bot · 3+2 blitz · you play white / About 10 minutes. Unrated; nothing to lose.");
and **START GAME**, the only filled brass button in the game, with `enter` on its right edge.

### Profile

![Profile](media/profile.png)

Left: handle, "playing since", **record** in 7-pixel digits (Good / Bad / Subtle) with three facts drawn
from data the store already keeps — no filler metrics. Right: **board** options (Walnut, Tournament,
Slate) each previewing two real squares with real pieces; **pieces** options (Pixel, Figurine,
Letters) shown side by side so the figurine preview itself argues for Pixel; a **Labels** toggle for the
SAN letters; **board size** chips with "showing LARGE at 120x32"; and an **accessibility** group with the
Plain switch. Changes apply instantly and save in the background.

The mockup's MONO card and "Reduce motion" are not in the product: plain is a switch and not a board,
and the game has no decorative motion for a setting to turn off.

### Result

![Result](media/result.png)

A 7-pixel headline coloured by outcome — green win, red loss, ivory draw — then one sentence and the
closing move; the final position with the king's square in check red and the mating move highlighted;
a two-column facts list (opponent, time control, both clocks, record); three actions with single-key
shortcuts: **REMATCH** `r` (same bot and clock, colours swapped), **NEW GAME** `n`, **BACK TO PLAY**
`esc`. The locked Archive card is gone; one line saying the game was saved does its job.

### Games, Help and dialogs

Built in PR 5 and described under it below. The Games and Help pages and every dialog use the card
language of the pages above; there are no mockups of them, so the screens in the repository's gallery
(`go run ./cmd/chess-gallery -screen games`, `-screen help`, `-dialog resign`…) are the reference.

## Rollout

Five pull requests against `main`, in this order. Each leaves the game shippable, keeps `go build`,
`go vet`, `go test -race ./...` and the gallery goldens green, and ships its own gallery
scenarios.

### PR 1 — Canvas  (`redesign-v2-01-canvas`)

The foundation, plus the dashboard losing its worst bugs *without* layout change.

- `internal/tui/canvas`: cell grid, `Fill`/`Text`/`Box`/`HRule`/`Overlay`/`Window`/`Blit`,
  run-grouped serialisation, plain mode.
- `clubhouse` chrome and `walnut` board registered and made the defaults for new players; the token
  ladder added to every coloured theme; stored `ivory`/`phosphor`/… players keep their look.
- Every frame starts as a ground-filled canvas. Shell, card grids, gutters and dialogs draw natively;
  the board and legacy menus pass through the `frame` bridge.
- Focus rebuilt as border + lift + `▸`; no reverse-video text anywhere on a dashboard page.

*Acceptance:* the no-holes test passes for every gallery scenario × every coloured chrome × every
board; no control ever emits SGR 7; all sixteen Focused/Chosen/Locked/Disabled combinations read
differently with colour stripped; a title that fits is never truncated by a marker; a card's hitbox
is exactly its rectangle and the gutter is not clickable; a frame is not larger than the string
assembly it replaced; 80×24 still renders every screen.

### PR 2 — Board  (`redesign-v2-02-board`)

- `internal/tui/sprite`: the six 12×6 bitmaps, SAN letter stamps, square-state overlays (above),
  the mini board, the 7-pixel font; pure data plus draw functions, golden-tested.
- Quadrant blit on `canvas`; per-square tints replace the flat Walnut state colours.
- Lettered pixel board at Large; clock plates; the new gameplay layout (plates, move list with the
  last-move chip, status chip); the board screen drawn natively, retiring the string bridge for it.
- A byte-count benchmark in the gallery tests: a Large frame stays under 40 KB.

*As built.* The gameplay frame has no outer border: a one-row band, the board, a side column, a
status row, a rule and the keys, each part placed by `layoutGameplay`. Vertically, after the board
and the band, status and key rows, spare rows are spent in order: a row of air under the band and one
above the status (never given up, so Large needs 30 rows), the rule above the keys (31), a row
between status and rule (32), then a taller column. The side column's plates step down with
the room — big (6 rows, pixel clock), medium (5, token and a text clock), small (4), and in the
stacked plan a two-row strip — and a clock is never cut, only a name. Plain mode keeps a row between
the plates and the list so two ASCII boxes never touch. Two deliberate departures from the mockup:
the running-clock marker is `▸` (`▶` is East-Asian-ambiguous width and has an emoji form), and an
untimed game says "untimed" where the font could only draw a row of dashes.

*Acceptance:* all six pieces distinguishable at a glance in a gallery sheet; every overlay visible on
both square colours; between consecutive frames a clock tick changes only clock cells, and a move
changes only the from/to squares, the previous last-move squares, the move list and the clocks
(asserted on a cell diff of two rendered canvases, which is what Bubble Tea v2's cell-diff renderer
turns into bytes); Standard and Compact keep figurines; the cursor never hides a piece.

### PR 3 — Play  (`redesign-v2-03-play`)

- Header band, numbered tabs (keys 1–3), the footer rule + keybar; the outer frame dropped.
- The Play page: Resume with the clock in big digits and the thumbnail, persona rows, hero knight and
  wordmark. Persona names Pawn/Knight/Bishop/Queen; the docs' "six strengths" copy corrected to four.
- Setup rewritten as the single screen above.

*As built.* The shell has no frame: the band and both rules run edge to edge, and everything else
sits in one column of at most 132 cells, centred (`view/shell.go`). Tab chips are one row, drawn by
`component.DrawTabs`; a chip's hitbox is exactly its cells, and the focus marker `▸` lives in the gap
before it. `1`, `2`, `3` switch tabs from any dashboard page and from setup; `?` opens Help.

*Play.* `layoutPlay` measures the page once and everything reads it. The cards take the richest
heights that fit — Resume 11 or 8 rows, Play a Bot 8, 7 or 4, Multiplayer 4 or 3 — so detail goes in a
fixed order (the thumbnail, then the air, then the piece sprites for one-row tokens) rather than a card
being clipped. The hero is chosen from four fixed sizes of knight (a 40, 30, 22 or 18 pixel wide figure;
the 30 is the mockup's), centred on its own axis, and is absent below 100 columns; a rasterised knight is
cached per size and a frame only reads it back. Cards and hero are centred vertically in the page, which
is what keeps a fresh player's page (no Resume) from being a short stack at the top. The bots on the
Play a Bot card are targets of their own (`content.bot.N`): enter or a click opens setup with that
opponent chosen. With room (no game, about 20 rows) the card is a mini ladder instead, one three-row
rung a bot (piece, persona, blurb, level), each rung the same shortcut; `view.PlayHasLadder` tells the
model which it is so the arrow keys walk what is drawn. A Resume card is as tall as what it draws: big
digits and a thumbnail need 11 rows (or 8), a text clock in plain mode or an untimed game 8 or 5. Resume's clock is the same derived reading as before (nothing new ticks): warm while it
is your move, the danger colour under ten seconds, muted while it waits.

*Bots.* A level's persona (Pawn, Knight, Bishop, Queen), its blurb and each time control's kind live in
`data/botlevels.toml` and `data/timecontrols.toml`; the persona is the opponent's name on screen
("vs BISHOP"), with "bot · level 3 · normal" under it. Nothing stores a bot by name (the matches table
holds the level number), so no record needed mapping. Hard is off unless `CHESS_ENABLE_HARD` is set, so
production shows three bots and the copy counts what is configured.

*Setup.* One page of four sections, each its own focus region: arrows move within a section and clamp,
Tab and Shift+Tab move between sections (landing on the chosen choice), enter or space chooses, enter on
START starts, esc returns to the control that opened setup. At 100 columns and 24 rows or more it is the
two-column page of the mockup; below that, or on a short terminal, every choice is a single line in one
column, which is what fits 80×24. The estimated length in the summary is
`ceil(2 × (initial + 40 × increment) / 60)` minutes, rounded up to the next five from 15. The four
chooser dialogs and the dialog grid layout are gone.

*Acceptance:* Play fills its frame at 120×32 and degrades at 100×30 and 80×24 without clipping a
control; setup is keyboard-complete and every card, chip and button has an exact hitbox; START is the
only filled button.

### PR 4 — Profile  (`redesign-v2-04-profile`)

- Appearance previews: Board (Walnut, Tournament, Slate), Pieces (Pixel, Figurine, Letters), a Labels
  toggle, board size, and the plain-mode toggle.
- Retire `phosphor`, `ivory`, `neon`, `parchment` as chrome; `brutalist` becomes the Plain flag.
- One append-only store migration: board `ivory`/`parchment` → `walnut`, `phosphor`/`neon` → `slate`,
  `brutalist` → plain; chrome values are no longer read; unknown values fall back to the defaults.

*Acceptance:* a player who stored any retired value opens a recognisable look; the migration is
idempotent; Profile is complete at 80×24; selecting a preview applies it on the same frame.

*As built.* `theme` is one `Look` (Clubhouse, or `PlainLook`), three `BoardPalette`s, a `PieceStyle`, a
`Labels` flag and a `BoardSize`, composed into an `Appearance`; `WithPlain` swaps the look and keeps the
rest. The two five-theme registries, `SpacedHeadings`, `TintStates`, the dotted board and the flat state
colours are gone.

*Persistence.* Schema v3 adds `piece_style`, `piece_labels` and `plain`, all nullable: NULL is "never
chose", so a deployment's configured default still applies to a player who has not touched a setting.
`accounts.theme` is kept (a column is never dropped) but nothing reads or writes it. The migration folds
what players stored into the new columns, and `theme.ParseBoardChoice` is the same table in Go (a test
holds the two together):

| Stored | Becomes |
| --- | --- |
| board `ivory`, `parchment` | `walnut` |
| board `phosphor`, `neon` | `slate` |
| board `brutalist` | `walnut` and `plain = 1` |
| no board, chrome `clubhouse`, `ivory`, `parchment` | board `walnut` |
| no board, chrome `phosphor`, `neon` | board `slate` |
| no board, chrome `brutalist` | board `walnut` and `plain = 1` |
| chrome `brutalist` with a board chosen | that board, mapped, and `plain = 1` |
| a board already `walnut`, `tournament`, `slate` | unchanged |
| anything else | unchanged, and resolution falls back to the default for it |

A board the player chose wins over their chrome; a chrome decides only when no board was chosen, which
is how the old resolver picked a board named after the chrome. The updates only fill `plain` where it is
NULL and match no current board name, so running them again, or over a database the new code has
written to, changes nothing.

*Resolution* is a stored value this release recognises, then the configured default, then the built-in
one, per field: Board, Pieces, Labels, Plain and Size each fall through on their own. `CHESS_THEME` and
`CHESS_BOARD_THEME` still take every name they ever took: `brutalist` means plain, every other retired
chrome means Clubhouse (and, under `CHESS_BOARD_THEME=match`, the board that name came with), a retired
board maps as above. There are no new environment variables.

*Profile.* Four sections, each its own focus region: BOARD, PIECES (with the Labels switch beneath the
cards), BOARD SIZE and ACCESSIBILITY. Arrows walk a section and clamp, Tab and Shift+Tab move between
them (landing on the chosen choice), Enter or Space chooses, and a click is an Enter. Focus is the lifted
fill, the marker `▸` and the accent colour; chosen is the tick and, on a chip, the dim brass fill; a
choice can be both. At 100 columns and 23 page rows or more it is the two-column page of the mockup,
with live previews drawn by the board's own square painter, so a preview is the real thing in that
palette and that piece style. Below that, and in plain mode, it is one column of one-row choices (a
palette is a two-square swatch, a style a name), which is what fits 80×24. The facts are games, favourite
time control and longest game, read off finished games (an abandoned match counts for nothing) when the
tab is opened, and left out when there is nothing behind them. The record is the shell's: the band and the page both draw the one `Shell.Record`, and a visit to the tab re-reads it with the stats. A failed save shows a note that blocks
nothing and does not undo the choice. Two deliberate departures from the mockup: the size note says
`120x32` with an ASCII x, since `×` is East-Asian-ambiguous in width, and the Labels switch sits on the
PIECES label row rather than beside the cards, so it costs no width at 100 columns.

### PR 5 — Finish  (`redesign-v2-05-finish`)

- Result, Games, Help and dialogs in the new language; the 80×24 compact pass for every screen; the
  ASCII/plain pass; goldens and README media regenerated through `tui.mjs`.

*Acceptance:* every screen in the gallery manifest at 80×24 and 120×32 in Clubhouse and Plain;
the media in `docs/media` and the README images regenerated and committed; no production code calls
`PasteANSI` or `FromANSI` (the string bridge — `frame`, the dialog's re-read of its base frame, tabs,
keybar, help and the legacy rows — exists only for tests, or is deleted); plain mode has no doubled
borders where a card touches the frame (the brutalist setup and profile pages show `||` today).

*As built.* All of it holds, and `TestEveryScreenFitsCompactAndComfortableInBothLooks` (in
`cmd/chess-gallery`) is the proof: every distinct screen of the manifest at 80×24 and 120×32, in both
looks, is exactly the terminal's size, has every hitbox inside the screen, has no bordered control
clipped (all four corners of a card's hitbox are borders or none are), and in plain mode has no two ASCII
borders touching.

*The bridge is gone.* `PasteANSI`, `FromANSI`, `frame`, `paintFrame`, the title, lobby and archive
renderers (nothing reached them), `theme.Panel`, `PadRow`, `Rule`, `Fill` and the lipgloss style
constructors, and `component.RenderBadge` are deleted. The parser that reads a frame back out of its
string moved to `canvas/canvastest`, which only tests import. Every screen paints a `view.Frame`
(`PaintPlay`, `PaintGames`, `PaintProfile`, `PaintHelp`, `PaintSetup`, `PaintBoard`, `PaintGameplay`,
`PaintResult`, and `Paint` for the gallery), and `Frame.ShowDialog` lays a modal over one; the string
forms (`RenderPlay`…) are test helpers.

*Result.* Layout is `layoutResult`: the board is the largest the preference allows whose block fits beside
a column at least 30 wide and between the band and the keys (the same `candidateGeometries` the board
uses), and the column takes the richest of nine plans that fits its rows, giving up detail in a fixed
order: the big headline, then the separate clock rows (the two clocks merge into one line first), then the
record, then the air between cards. The cards are `component.Control`s three rows tall with the
description on the title row and the key as a badge; a plain screen never uses a plan whose cards touch.
Words by termination: CHECKMATE, STALEMATE, RESIGNED, TIME, REPETITION, ABANDONED, and DRAW for an agreed
draw, the fifty-move rule and insufficient material (the quiet line says which). The verdict and the quiet
line are built from the finished game only (the mating move, who resigned, whose flag fell). The headline
is the 7-pixel font in a gradient (`TestResultHeadlinesKeepTheirHueInANSI256` holds every row to a green, a
red or an ivory once quantised) and falls back to bold coloured text when the word is wider than the
column or the look is plain. There is no replay: the result has no playback to drive, so the keybar does
not offer left and right. `result.archive` is gone; the ids are `result.rematch`, `result.new` and
`result.dashboard`, with `r`, `n` and `esc` as their keys. A rematch is one match however often `r` is
pressed, and the finished game is let go only when its replacement exists, so a failed rematch keeps the
result on screen. Departures from the mockup: pieces are the real sprites; the quiet line is read off the
game ("Qxf7# was checkmate.") rather than being copy; the fact list says "Clocks" with both times in one
line at 80×24; and "Saved to your games." is added to the quiet line when the column has room for the
whole of it.

*Games.* Two cards, side by side from 96 columns and stacked below it, centred in the page: Archive
states the real count of finished games in 7-pixel digits (a sentence at 80×24 and in plain) and says that
browsing arrives in a future release; Watch Live is locked with an `IN BETA` badge and its copy in the
faint ink. No lock glyph sits beside copy any more: a locked card says so with a badge, and a locked
control with none keeps its glyph.

*Help.* Two columns of keys in brass (DASHBOARD and GAMEPLAY), written once in `tui/help.go` and shared with
the gameplay-help dialog, every label short enough for the 36-cell column at the 80×24 floor. Under them,
the Disconnect card on the left, and on the right the version with a `RELEASE` or `DEV BUILD` badge, the
terminal RTT line, and where releases live. `internal/version` carries a version and no channel (a release
sets it from its tag, a local build leaves it as `dev`), so the badge is what can be told from the version
and no channel is invented; there is no support address, and the page says where release information lives
(the repository's GitHub releases) instead.

*Dialogs.* One anatomy in `component.DialogCanvas`: a title row in the variant's colour with an optional
badge (`IN BETA`), the body, optional rows of keys in brass, and action cards one cell inside the border
and one apart, so no two borders touch in either look. A dialog is as tall as its content
(`component.DialogSize`). Actions are the same `component.Control`s as every other card, with their keys
as badges: CANCEL `esc`, RESIGN and DISCONNECT `y`, CLOSE `esc`, and the promotion pieces `q r b n`.
Resign, disconnect, problem, locked (Multiplayer and Watch Live), the Archive explanation, the gameplay
help and promotion all use it. A draw offer is not a dialog: it is the inline strip on the board (a warning
chip and the keys in the keybar), as `redesign/00` requires, so a running clock is never covered.

*Resize prompt.* Below 80×24 the frame is painted on the canvas: the mark in brass, "Make this terminal
larger", the size needed in the danger colour and the size the terminal is. The wording shortens, then
drops lines, as the terminal shrinks; the two sizes are the last thing to go.

*Plain.* Plain mode keeps a row of air where a card or a token box would touch another border (Play, Help,
Result), and Setup is the single column of one-line choices at every size, as Profile already was.

*Also.* The bot's plate says "bot · level 3 · normal" under its persona's name, from the model's
opponent detail (the line the Resume card already used).

## What this supersedes

In `docs/redesign/`, this folder replaces the **visual** decisions only: the five chrome identities
and the "reverse video" focus cue in `00` ("Focus is redundant by design"), the title-in-border box
anatomy in `00` and `01`, the pill rows of `02`/`04`, and the string-assembled `Panel`/`PadRow`/
`joinColumns` layout in `01`/`04`/`05`/`06`. The tabbed information architecture, focus regions,
semantic action ids, responsive bands, honest locked states and the board-size policy stand.
Older docs keep their status as records of completed work.

## Out of scope

Anything in `sim`, `match`, `bot`, `store` (beyond the PR 4 migration and its read-only player stats), the server or the PTY code;
new features (archive, spectating, multiplayer); sound; animation beyond the clock; a cross-fleet
widget library.
