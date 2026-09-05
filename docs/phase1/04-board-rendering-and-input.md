# Phase 1 · 04 — Board Rendering & Move Input

**Phase:** 1 · **Depends on:** phase1/02 · **Blocks:** phase2/05 ·
**Parallel-safe with:** phase1/03, phase1/05

> **Phase 2.5 precedence:** Square ids, highlight precedence, flip-as-presentation and cursor +
> mouse + typed-notation input remain authoritative. Redesign/06 supersedes only the fixed 3×1
> geometry, board composition and square hitbox extent; see
> [`../redesign/00-ux-vision-and-information-architecture.md`](../redesign/00-ux-vision-and-information-architecture.md).

## Goal

Draw the board properly, and let a player move a piece three different ways — cursor, mouse, or by
typing notation — without any of the three feeling like the afterthought.

All three exist because terminal chess players are not one audience. Somebody who has typed `Nf3`
for thirty years should never touch an arrow key; somebody who has never played should be able to
poke a knight and see where it can go. The cursor is the default because it is the only one that
teaches.

This task builds the input **state machine** and the notation **parser**, both against a small
interface that `phase2/01`'s engine will satisfy. In Phase 1 they are driven by a fake, which is
what lets input be finished and tested before a single chess rule exists.

## References

| File | What to take |
| --- | --- |
| `internal/tui/view/` (phase1/02) | `BoardView`, `PlayerCard`, the render signature |
| `internal/tui/hitbox/registry.go` (phase1/02) | Square hitboxes |
| `../ssh-moonminer/internal/tui/chart.go` | Cursor movement, selection and wrap conventions |
| `../ssh-farm/internal/tui/mouse.go` | `dispatchHit`, and the trick of translating clicks into synthetic key presses so mouse and keyboard share one path |
| `../ssh-moonminer/internal/tui/game.go` | The double-click window (400 ms) and `lastClickID`/`lastClickAt` bookkeeping |

## Deliverables

- `internal/tui/view/board.go` — `RenderBoard` and its helpers
- `internal/tui/input/` — `cursor.go`, `notation.go`, `input.go`, and tests for each
- `internal/tui/view/testdata/` — board golden files

## Spec

### Coordinates

Squares are `int` 0–63 with **a1 = 0, h1 = 7, a8 = 56, h8 = 63** — the standard little-endian
rank-file mapping, identical to what `phase2/01` will use, so no translation layer ever exists.

These live in `internal/tui/view` (not `internal/tui/input`), because the renderer needs them too
and the view layer is the one package both sides already import. They are named for their package
rather than against it — `view.SquareIndex`, not `view.Square`, which would collide with the
`Square` board-cell type.

```go
func SquareIndex(file, rank int) int { return rank*8 + file }
func FileOf(sq int) int              { return sq % 8 }
func RankOf(sq int) int              { return sq / 8 }
func SquareName(sq int) string       // 12 → "e2"
func ParseSquare(s string) (int, bool)
```

`BoardView.Flipped` controls presentation only. Rendering iterates display rows and maps to
squares; **nothing outside the renderer ever sees flipped coordinates.** A `Flipped` board that
leaks into move handling is the classic bug here.

### The board block

26 columns × 9 rows, fixed:

```
  8 ♜ ♞ ♝ ♛ ♚ ♝ ♞ ♜
  7 ♟ ♟ ♟ ♟ ♟ ♟ ♟ ♟
  6 · · · · · · · ·
  5 · · · · · · · ·
  4 · · · · ♙ · · ·
  3 · · · · · · · ·
  2 ♙ ♙ ♙ ♙ · ♙ ♙ ♙
  1 ♖ ♘ ♗ ♕ ♔ ♗ ♘ ♖
    a b c d e f g h
```

Cell width is 3 (`" ♞ "`). Rank labels take 2 columns plus a space. When `Flipped`, ranks descend
1→8 and files run h→a; the labels flip with them.

Highlight precedence, highest first — a square gets exactly one treatment:

1. **Check** — the king's square, `CheckSquare`. Nothing may hide it.
2. **Selected** — the piece currently picked up, `Selected`.
3. **Legal destination** — `LegalMove`. Empty squares get a centred dot glyph; occupied squares
   (captures) get a corner-marked or inverted treatment so a capture reads differently from a
   quiet move.
4. **Last move** — both `LastFrom` and `LastTo`, `LastMove`, dimmer than the above.
5. **Cursor** — a reverse-video or bracketed frame, drawn *over* whatever else applies rather than
   replacing it, so you never lose the highlight you were aiming at.
6. Base square colour from `LightSquare` / `DarkSquare`.

Under `SquareBracketed` (the `brutalist` theme) and `SquareDotted` (`parchment`) the same
precedence maps onto frame characters instead of colour. Every state must remain distinguishable
with colour off — that is the acceptance criterion, and it is worth designing for rather than
retrofitting.

| State | Frame | Note |
| --- | --- | --- |
| Check | `*K*` | |
| Selected | `(N)` | |
| Legal destination | `+N+` | empty destinations show the dot glyph between the markers |
| Last move | `-N-` | |
| Cursor, nothing under it | `[N]` | |
| Base, light square | ` N ` | |
| Base, dark square | `:N:` | |

The dark square is `:` rather than `[` so it cannot collide with the cursor. That matters because
the cursor is an **overlay**: with only two marker columns available it cannot draw its own frame
*and* preserve the one underneath, so it is rendered as **reverse video in every theme** — the one
emphasis that survives with colour switched off — and takes a frame of its own only when there is
nothing beneath it. `ansi.Strip` therefore still yields seven distinct cells, which is what the
acceptance criterion checks.

### The side panel

At the 80-column floor the board takes 26 and the panel gets what is left. Contents, in order of
what gets dropped first when narrow:

1. Both `PlayerCard`s — handle, clock, active indicator, connection state. **Never dropped.**
2. The move list, two plies per numbered row, most recent visible. **Never dropped.**
3. Status line and offer prompt. Never dropped.
4. Captured-piece trays. Dropped below 92 columns.
5. Spectator count. Dropped below 88 columns.

Move list scrolling follows the game — it pins to the latest move unless the player has scrolled
up, in which case it stays put and shows a `↓ N MORE` affordance.

### Clock rendering

| Remaining | Format | Note |
| --- | --- | --- |
| ≥ 1 h | `1:04:58` | |
| ≥ 10 s | `04:58` | |
| < 10 s | `0:09.4` | Tenths appear, and the clock renders in `Danger` |
| 0 | `0:00` | |
| Untimed | `—:—` | `--:--` in ASCII themes |

The active player's clock is emphasised; the idle one is dimmed. Below 10 s the 1 Hz render tick
is not enough — `phase2/05` raises the tick to 10 Hz while any clock is under a minute. Note that
here so the renderer is written to tolerate sub-second redraws.

### Input: the state machine

```go
type Mode uint8
const (
	ModeCursor Mode = iota // browsing; arrows move, enter picks up
	ModeHolding            // a piece is picked up; arrows move, enter drops, esc cancels
	ModeTyping             // notation buffer is open; printable keys append
	ModePromoting          // choosing a promotion piece
)

type State struct {
	Mode     Mode
	Cursor   int
	Selected int    // -1 when none
	Buffer   string // notation being typed
	Err      string // transient parse/legality message
	Pending  Move   // a promotion awaiting its piece
}
```

Transitions:

Key presses arrive as this package's own `input.Key` values, translated from bubbletea by
`internal/tui`. Keeping the framework out of here is what makes the whole state machine and the
parser testable as pure functions.

| From | Input | To |
| --- | --- | --- |
| Cursor | `↑↓←→` / `hjkl` | Cursor (clamped, no wrap — wrapping on a chessboard is disorienting) |
| Cursor | `enter`/`space` on own piece with ≥ 1 legal move | Holding |
| Cursor | `/` | Typing (empty buffer) |
| Cursor | printable `[a-h1-8KQRBNOo]` except `hjkl` | Typing (seeds the buffer) |
| Holding | `enter`/`space` on a legal destination | submit, or Promoting |
| Holding | `enter`/`space` on another own piece | Holding (reselect — never a rejection) |
| Holding | `esc` | Cursor |
| Typing | `enter` | parse; on success submit, on failure set `Err` and keep the buffer |
| Typing | `esc` | Cursor, buffer cleared |
| Typing | `backspace` on an empty buffer | Cursor |
| Promoting | `q`/`r`/`b`/`n` | submit |
| Promoting | `esc` | Holding |

**The one collision, and how it is resolved.** `h` is both a file and vim's "left". In browsing
mode movement wins, so `h` cannot seed the buffer — which is why `/` exists as an explicit "open
the notation buffer" key, and why the board keybar advertises it. `h4` is still typable: press `/`,
then type it. `j`, `k` and `l` are not file letters, so they cost nothing.

Mouse, via `hitbox`: a click on a square is exactly `move cursor there` + `enter`. Reusing the
keyboard path — the trick `../ssh-farm/internal/tui/mouse.go` uses — means mouse behaviour cannot
drift from keyboard behaviour. A click on an illegal destination while Holding **cancels** rather
than erroring; a mis-aimed click should not feel like a mistake.

### Input: the notation parser

```go
// LegalMoveSource is the whole of what the parser needs from the engine.
// phase2/01's engine satisfies it; Phase 1 tests it with a fake.
type LegalMoveSource interface {
	LegalMoves() []Move          // every legal move in the current position
	PieceAt(sq int) (Piece, bool)
	SideToMove() Color
}

func ParseMove(in string, src LegalMoveSource) (Move, error)
```

The parser resolves against the legal move list rather than reimplementing rules — so it is
correct by construction and can never disagree with the engine.

Accepted forms:

| Input | Meaning |
| --- | --- |
| `e4`, `Nf3` | Pawn / piece move, disambiguated against the legal list |
| `Nbd2`, `R1a3`, `Qh4e1` | File, rank, or full-square disambiguation |
| `exd5`, `Nxe4` | Captures; the `x` is optional (`ed5` and `Ne4` both work) |
| `e8=Q`, `e8Q`, `exd8=N` | Promotion; `=` optional |
| `O-O`, `0-0`, `oo` | Kingside castle |
| `O-O-O`, `0-0-0`, `ooo` | Queenside castle |
| `e2e4`, `e7e8q` | UCI coordinate form, always accepted |
| trailing `+`, `#`, `!`, `?` | Ignored |

Rules: case-insensitive for files, castling and promotion pieces; **case-sensitive for piece
letters**, because `b` is a file and `B` is a bishop and guessing between them is worse than
failing. Distinct errors for *no such move* (`no legal move matches "Nf6"`) and *ambiguous*
(`"Nd2" is ambiguous — try Nbd2 or Nfd2`), and the ambiguous error must list the candidates.

While typing, the board previews: if the buffer resolves to exactly one legal move, highlight its
from- and to-squares live. That turns the typed path into a teaching tool too.

## Acceptance criteria

- [ ] Golden board renders in all five themes for: start position, a middlegame with a last move
      and a selected piece showing legal dots, a position in check, and a position with a full
      capture tray.
- [ ] `Flipped: true` renders ranks 1→8 top to bottom and files h→a, with labels to match, and a
      test asserts the *square indices* referenced by highlights are identical flipped or not.
- [ ] With colour stripped (`ansi.Strip`), all six highlight states remain distinguishable in the
      `brutalist` theme — assert on the marker characters.
- [ ] The panel degrades correctly: golden renders at 80, 88, 92 and 120 columns show the
      documented drop order and never overflow.
- [ ] Clock formatting is table-driven across every boundary: `3599999`, `3600000`, `9999`,
      `10000`, `0`, untimed.
- [ ] `ParseMove` is table-driven over every accepted form above plus at least 15 rejections,
      against a fake `LegalMoveSource`. Ambiguous input names its candidates; unknown input names
      the offending string.
- [ ] `ParseMove("b4")` and `ParseMove("B4")` resolve differently (pawn move vs bishop move) or the
      latter errors — never silently the same.
- [ ] The state machine is table-driven: every row of the transition table is exercised, plus
      picking up a piece with no legal moves (stays in Cursor, sets a message) and clicking an
      illegal destination while Holding (returns to Cursor, no error).
- [ ] A cursor at a1 pressing `←` or `↓` stays at a1. No wrapping.

## Out of scope / handoffs

- Deciding whether a move is legal — `phase2/01`. Build against `LegalMoveSource` and a fake; do
  not write a rules engine here, not even a small one.
- Submitting a move to a match — `phase2/02`. This task produces a `Move` and calls a callback.
- Overlays (help, resign confirmation, draw offer) — `phase2/05`.
- The 10 Hz low-clock tick — `phase2/05`. Just do not assume redraws are 1 Hz.
