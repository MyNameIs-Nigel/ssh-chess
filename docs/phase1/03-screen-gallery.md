# Phase 1 · 03 — The Screen Gallery

**Phase:** 1 · **Depends on:** phase1/02 · **Blocks:** nothing (it is a decision tool) ·
**Parallel-safe with:** phase1/04, phase1/05

> **Phase 2.5 precedence:** Preserve the standalone, fixture-only gallery, dependency guard and
> split no-colour/coloured golden ownership. Redesign/03 supersedes the six-screen × five-theme
> matrix and old screen names with responsive scenarios, composed appearance, setup and dialogs;
> see [`../redesign/README.md`](../redesign/README.md).

## Goal

Ship `cmd/chess-gallery`: a standalone binary that renders **six screens in five themes** from
fixture data, with no SSH server, no database, no match actor and no game logic in the binary at
all. Run it, look at thirty pictures, pick the look.

This exists because deciding what GAMBIT looks like should not require GAMBIT to work. It also
keeps paying off after Phase 1 — it is the fastest way to review a styling change, and its golden
files turn "I tweaked a colour" into a reviewable diff.

## References

| File | What to take |
| --- | --- |
| `internal/tui/view/` (phase1/02) | The view-model structs and `Render*` functions this binary drives |
| `internal/tui/theme/` (phase1/02) | `All()`, `ByName()`, `Names()` |
| `../ssh-moonminer/cmd/dev-moonminer/main.go` | The long package doc comment explaining usage and rationale — match that tone |

## Deliverables

- `cmd/chess-gallery/` — `main.go`, `fixtures.go`, `main_test.go`
- `cmd/chess-gallery/testdata/golden/<screen>.<theme>.txt` — 30 golden files

The goldens live beside the gallery, not in `internal/tui/view/testdata/`, because that directory
is already occupied by `phase1/02` and `phase1/04`'s golden files — same screen/theme naming, but
rendered **with** colour from the view package's own fixtures. Two sets of files with identical
names and different content in one directory is a trap.

The split is also the useful one. The view package's coloured goldens catch palette and highlight
regressions; the gallery's `-no-color` goldens catch layout regressions and stay readable in a
diff. Neither can do the other's job: stripping ANSI erases a tinted theme's highlights entirely.

## Spec

### CLI

```
Usage: chess-gallery [flags]

  -list                 list screens and themes, then exit
  -screen  <name>       title | lobby | board | result | archive | profile   (default board)
  -theme   <name>       phosphor | ivory | brutalist | neon | parchment      (default ivory)
  -all                  render every screen in every theme, separated by labelled rules
  -width   <n>          terminal width  (default 100)
  -height  <n>          terminal height (default 30)
  -fixture <name>       which fixture set to use (default "default"); see below
  -no-color             strip all ANSI before writing
```

`-list` output is the discovery surface, so make it complete:

```
$ go run ./cmd/chess-gallery -list

screens:
  title      Splash, version, and the top-level menu
  lobby      Mode select, resume card, and watchable games
  board      The flagship: board, clocks, move list, status
  result     Game over — headline, final position, what next
  archive    Finished games, with PGN for the selected row
  profile    Your handle, record, and lifetime stats

themes:
  phosphor   Fleet house style — navy ground, cyan phosphor glow
  ivory      Light ground, walnut ink, notation-forward tournament look
  brutalist  ASCII only, no colour beyond bold/dim/reverse
  neon       Arcade cabinet — magenta and cyan on near-black
  parchment  Aged manuscript — sepia on brown, ornamental corners

fixtures:
  default    A quiet middlegame, both clocks healthy
  check      The king in check, low clock, tenths showing
  promotion  Pawn on the seventh, capture available
  endgame    K+R vs K, 50-move counter climbing
  mate       Final position of a game that ended in mate
```

`-all` writes a labelled rule between renders so the output is scannable in a pager:

```
──── board · phosphor ───────────────────────────────────────
<render>

──── board · ivory ──────────────────────────────────────────
<render>
```

### Fixtures

`fixtures.go` builds view-model structs **by hand**, as literals. It must not import
`internal/sim`, `internal/match`, `internal/store` or `internal/bot` — three of which do not exist
yet, which is precisely the point: the gallery proves the view layer is independent.

Fixture content should be realistic enough to expose layout bugs:

- Long handles (`THUNDEROUS KNIGHT #9dm1`) that test truncation.
- A move list long enough to need scrolling or elision (30+ plies).
- Clocks in every interesting state: healthy (`04:58`), under a minute (`0:09.4` — tenths appear
  below 10 s), flagged (`0:00`), and untimed (`—:—`).
- A captured-pieces tray on both sides.
- The `check` fixture must render the check highlight; the `mate` fixture the result banner.
- The lobby fixture must include one **locked** menu item so the Phase 2 multiplayer lock is
  visible from day one, plus a resume card and two watchable rows.

### Design brief for the six screens

The gallery is where these get decided, so the doc states intent rather than pixel layout. The
board screen is the flagship — it is where a player spends 95 % of their time — and the other five
should feel like the same program.

- **`title`** — the name, the version and channel (`v1.0.0 alpha`), a one-line tagline, and a
  short menu. It is the first thing a player sees after the bridge hands them over, so it must
  render in well under a screen's worth of content and never scroll.
- **`lobby`** — mode select (`PLAY A BOT`, `MULTIPLAYER 🔒`, `ARCHIVE`, `PROFILE`), a resume card
  when an unfinished game exists (`RESUME — vs ROOK, 3+2, move 14, 02:11 left`), and a watchable
  list. The resume card must be visually louder than the rest; walking away from an unfinished
  game with a running clock is the one thing a player must not miss.
- **`board`** — see `phase1/04` for the drawing rules.
- **`result`** — a headline (`CHECKMATE — YOU WIN`), the final position, the reason
  (`by checkmate on move 31`), a record line, and the actions (`REMATCH`, `ARCHIVE`, `LOBBY`).
- **`archive`** — a scrollable list of finished games, one row each
  (`#0142  vs BISHOP     3+2   1-0  checkmate   31 moves   2d ago`), with the selected row's PGN
  in a pane beneath and a hint that it can be copied out of the terminal.
- **`profile`** — handle, record, and lifetime stats (games, favourite time control, longest game,
  fastest mate, total moves). Deliberately thin: there is no rating to show, and pretending
  otherwise would be filler.

### `-no-color`

Strip with `ansi.Strip` on the way out. Useful for piping into a file, for the golden tests, and
for confirming that a theme is still legible without colour — which is a real accessibility check,
not just a convenience.

## Acceptance criteria

- [ ] `go run ./cmd/chess-gallery -list` prints all six screens, all five themes and all five
      fixtures with their descriptions.
- [ ] `go run ./cmd/chess-gallery -all` renders 30 screen/theme combinations without error, and
      every line of every render is ≤ the requested width.
- [ ] `go run ./cmd/chess-gallery -all -width 80 -height 24` is legible for all 30 — no truncated
      words mid-glyph, no wrapped rows, no lost borders.
- [ ] An unknown `-screen`, `-theme` or `-fixture` exits non-zero with a message listing the valid
      values.
- [ ] `go list -deps ./cmd/chess-gallery` contains **no** `internal/sim`, `internal/match`,
      `internal/store`, `internal/bot`, `internal/server` or `charm.land/wish/v2`. Assert this in
      `main_test.go`; it is the acceptance criterion that keeps the seam honest.
- [ ] Golden files exist for all 30 combinations at 100×30, `-no-color`, and a test regenerated
      with `-update` matches them byte for byte.
- [ ] The `check` fixture visibly highlights the checked king in all five themes; the `mate`
      fixture shows the result banner. Assert this on the **coloured** render, not on the goldens:
      a tinted theme expresses the highlight purely as a background colour, so `-no-color` output
      cannot see it. Compare against the same position with `CheckAt = -1` and require them to
      differ.
- [ ] The `mate` banner assertion goes through the theme's own `Headline` and `Fold`. `neon`
      letter-spaces headings and `brutalist` folds the em dash, so asserting on the literal string
      would either fail on those two or force them to stop being distinct.
- [ ] Clock formatting: `≥ 1 h` → `1:04:58`; `≥ 10 s` → `04:58`; `< 10 s` → `0:09.4`; flagged →
      `0:00`; untimed → `—:—` (ASCII themes: `--:--`).

## Out of scope / handoffs

- Any interactivity. The gallery renders and exits; it is not a Bubble Tea program and must never
  become one. Interactive preview belongs to the real game with `CHESS_THEME` set.
- A theme picker inside the game — `phase2/05` adds one to the profile screen if it is wanted;
  Phase 1 selects via `CHESS_THEME`.
- The board drawing rules themselves — `phase1/04`.
