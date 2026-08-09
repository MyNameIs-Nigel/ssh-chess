# Phase 2 · 01 — Rules Engine & Perft

**Phase:** 2 · **Depends on:** phase1/01 · **Blocks:** phase2/02, phase2/03, phase3/04, tests/01 ·
**Parallel-safe with:** phase2/04

## Goal

Write the chess engine: a pure, deterministic package that knows every rule and decides every
question of legality and termination. Nothing else in the codebase is allowed an opinion about
what is legal — not the TUI, not the notation parser, and emphatically not Stockfish.

Correctness here is not negotiable and it is cheaply verifiable: perft. If the node counts match
at depth 5 across the six standard positions, the move generator is right. If they do not, nothing
built on top of it is worth debugging.

## References

| File | What to take |
| --- | --- |
| `../ssh-farm/internal/sim/state.go` | The purity contract: package doc, `nowMs`-style arguments, no wall clock, no unseeded randomness |
| `../ssh-farm/internal/sim/parity_test.go` | The golden-replay test shape — `reflect.DeepEqual` against recorded end states |
| `../ssh-moonminer/internal/sim/rng.go` | Seeded splitmix64, for the native bot's tie-breaking only |
| `01-multiplayer-first-architecture.md` | Rule 4 (derived clocks) and "the move list is the save" — this package implements both |

External reference: the Chess Programming Wiki's *Perft Results* page for the canonical node
counts. The table below is transcribed from it — **verify against the source before hunting a bug
on the strength of a mismatch here.**

## Deliverables

- `internal/sim/` — `position.go`, `movegen.go`, `move.go`, `make.go`, `attacks.go`,
  `terminal.go`, `clock.go`, `fen.go`, `san.go`, `uci.go`, `zobrist.go`, `replay.go`
- `internal/sim/` tests — `perft_test.go`, `movegen_test.go`, `fen_test.go`, `san_test.go`,
  `clock_test.go`, `terminal_test.go`, `replay_test.go`
- `internal/sim/testdata/` — perft suites, FEN round-trip corpus, golden replays

## Spec

### Representation

Use an **8×8 mailbox** (`[64]Piece`) with make/unmake, not bitboards.

The reasoning is worth stating because it will look like the wrong call to anyone who has written
a chess engine before: this engine's job is to be *right*, not fast. Stockfish provides strength
(`phase2/03`); the native engine only ever searches to depth 4, and perft to depth 5 is a test
that may take a second. A mailbox implementation is roughly half the code of a bitboard one and
has far fewer places to hide an off-by-one. Optimise later, if profiling ever says to.

```go
type Color uint8; const (White Color = iota; Black)
type PieceType uint8; const (King PieceType = iota; Queen; Rook; Bishop; Knight; Pawn; NoPiece)
type Piece struct{ Type PieceType; Color Color }

type Position struct {
	Squares    [64]Piece
	ToMove     Color
	Castling   CastleRights // 4 bits: WK WQ BK BQ
	EnPassant  int          // target square, -1 when none
	HalfMove   int          // plies since the last capture or pawn move (50-move rule)
	FullMove   int
	Hash       uint64       // Zobrist, maintained incrementally
}
```

`Position` is a **value type** with no pointers or slices, so copying is a plain assignment and
purity is structural rather than a convention someone has to remember. Assert this with a test
that `Position` contains no reference types via reflection.

```go
type Move struct {
	From, To  int
	Promotion PieceType // NoPiece when not a promotion
	Flags     MoveFlags // capture, double-push, en passant, castle
}
```

### Move generation and legality

`LegalMoves(p Position) []Move` — generate pseudo-legal moves, make each, discard any that leaves
your own king attacked. The filter-after-make approach is slower than generating legal moves
directly and is chosen for the same reason as the mailbox: it is very hard to get wrong.

Every rule must be covered, and each of these has a dedicated test:

- Sliding pieces, knights, kings; pawn pushes, double pushes, captures.
- **Castling**: rights, the king not in check, the two transit squares not attacked, all squares
  between empty, and rights lost when the king *or the relevant rook* moves or is captured. The
  rook-captured-on-its-home-square case is the one everyone forgets.
- **En passant**: only immediately after a double push, and — the classic bug — **illegal when
  capturing would expose your own king along the rank**, since two pawns leave the rank at once.
- **Promotion**: all four pieces, including capture-promotions.

`Attacked(p Position, sq int, by Color) bool` backs check detection, castling and legality.

### Termination

```go
type Result uint8;      const (ResultOngoing Result = iota; WhiteWins; BlackWins; Draw)
type Termination uint8  // Checkmate, Stalemate, Timeout, Resignation, Agreement,
                        // ThreefoldRepetition, FiftyMove, InsufficientMaterial,
                        // TimeoutVsInsufficientMaterial, Abandoned

func Status(g Game) (Result, Termination, bool)
```

- **Checkmate / stalemate** — no legal moves; in check or not.
- **Threefold repetition** — same position (side to move, castling rights and en-passant target
  included) three times. Claimable by either player; **automatic at five**.
- **50-move rule** — `HalfMove >= 100`. Claimable; **automatic at 75 moves** (`HalfMove >= 150`).
- **Insufficient material** — K vs K, K+B vs K, K+N vs K, K+B vs K+B with bishops on the same
  colour square. Automatic and immediate.
- **Timeout** — from the clock. If the side that did *not* flag has insufficient material to
  deliver mate, the result is a **draw**, not a win. This rule is easy to skip and produces an
  obviously wrong result the first time it comes up.

Repetition needs position history, so it lives on `Game` rather than `Position`:

```go
type Game struct {
	Start    Position   // almost always the standard start position
	Moves    []Move
	Position Position   // derived: Start with Moves applied
	Clock    Clock
	History  []uint64   // Zobrist hash after each ply, for repetition
}

func NewGame(tc TimeControl, startedAtMs int64) Game
func Apply(g Game, mv Move, nowMs int64) (Game, error) // pure: returns a new Game
func Replay(start Position, uci string, tc TimeControl) (Game, error)
```

`Apply` returns a new `Game` rather than mutating — the actor holds exactly one `Game` and
replaces it, which makes "who mutated this" a non-question.

### Clocks

Implements Rule 4 of `01-multiplayer-first-architecture.md`. Repeated here as the normative
signature list:

```go
type Clock struct {
	InitialMs, IncrementMs int64
	WhiteMs, BlackMs       int64 // remaining as of TurnStartedAtMs
	TurnStartedAtMs        int64
	Untimed                bool
}

func Remaining(c Clock, toMove Color, nowMs int64) (whiteMs, blackMs int64)
func Flagged(c Clock, toMove Color, nowMs int64) (Color, bool)
func OnMove(c Clock, moved Color, nowMs int64) Clock
func UntilFlag(c Clock, toMove Color, nowMs int64) time.Duration
```

Only the side to move loses time. `OnMove` deducts elapsed, adds the increment, restamps
`TurnStartedAtMs`. `Untimed` short-circuits everything: `Remaining` returns the initial values,
`Flagged` is always false, `UntilFlag` returns a duration far enough out that the actor's timer
effectively never fires.

Clamp remaining time at zero — never let it go negative, or the display and the flag check will
disagree about a game that ended 30 ms ago.

### Notation

```go
func ParseFEN(s string) (Position, error)
func FEN(p Position) string
func SAN(p Position, mv Move) string            // needs the position for disambiguation
func UCI(mv Move) string                        // "e2e4", "e7e8q"
func ParseUCI(p Position, s string) (Move, error)
func UCIList(g Game) string                     // "e2e4 e7e5 g1f3" — the persisted form
```

`SAN` must produce correct disambiguation (`Nbd2`, `R1a3`, `Qh4e1`), `x` for captures, `=Q` for
promotions, `+` for check, `#` for mate, and `O-O` / `O-O-O`.

`UCIList` is what `phase2/04` persists and `phase3/04` exports; it is the single serialisation
format in the whole system.

### Perft

```go
func Perft(p Position, depth int) uint64
func PerftDivide(p Position, depth int) map[string]uint64 // per root move; the debugging tool
```

`PerftDivide` is not optional. When a count is wrong it is the only practical way to find where —
compare divides against a known-good engine and recurse into the first branch that differs.

| # | Position | d1 | d2 | d3 | d4 | d5 |
| --- | --- | --- | --- | --- | --- | --- |
| 1 | startpos | 20 | 400 | 8 902 | 197 281 | 4 865 609 |
| 2 | Kiwipete | 48 | 2 039 | 97 862 | 4 085 603 | 193 690 690 |
| 3 | `8/2p5/3p4/KP5r/1R3p1k/8/4P1P1/8 w - -` | 14 | 191 | 2 812 | 43 238 | 674 624 |
| 4 | `r3k2r/Pppp1ppp/1b3nbN/nP6/BBP1P3/q4N2/Pp1P2PP/R2Q1RK1 w kq -` | 6 | 264 | 9 467 | 422 333 | 15 833 292 |
| 5 | `rnbq1k1r/pp1Pbppp/2p5/8/2B5/8/PPP1NnPP/RNBQK2R w KQ - 1 8` | 44 | 1 486 | 62 379 | 2 103 487 | 89 941 194 |
| 6 | `r4rk1/1pp1qppp/p1np1n2/2b1p1B1/2B1P1b1/P1NP1N2/1PP1QPPP/R4RK1 w - - 0 10` | 46 | 2 079 | 89 890 | 3 894 594 | 164 075 551 |

Kiwipete is `r3k2r/p1ppqpb1/bn2pnp1/3PN3/1p2P3/2N2Q1p/PPPBBPPP/R3K2R w KQkq - 0 1`. Positions 2
and 4 are specifically chosen to catch castling, en-passant and promotion bugs — an engine that
passes position 1 to depth 6 and fails position 4 at depth 3 is the normal experience.

Run depths 1–4 for all six on every `go test`; gate depth 5 (and startpos depth 6 = 119 060 324)
behind `testing.Short()`.

## Acceptance criteria

- [ ] All six perft positions match at depths 1–4 in the default test run, and at depth 5 with
      `-short=false`.
- [ ] `PerftDivide` exists and its output is stable and sorted.
- [ ] Dedicated tests for: castling through check (illegal); castling out of check (illegal);
      castling rights lost when a rook is captured on its home square; en passant that would
      expose the king along the rank (illegal); all four promotion pieces including on a capture.
- [ ] Termination tests for every `Termination` value, including timeout-versus-insufficient-
      material resolving to a **draw**.
- [ ] Threefold is claimable at three and automatic at five; fifty-move is claimable at 50 and
      automatic at 75.
- [ ] FEN round-trips: `FEN(ParseFEN(s)) == s` over a corpus of ≥ 200 positions including
      en-passant targets, partial castling rights and high move counters.
- [ ] SAN round-trips: for every legal move in every corpus position, `ParseMove(SAN(p, mv))` (via
      `phase1/04`'s parser) yields `mv` back. This is the test that catches disambiguation bugs.
- [ ] `Replay(start, UCIList(g), tc)` reproduces `g` exactly (`reflect.DeepEqual`) — the storage
      guarantee from `01-multiplayer-first-architecture.md`, tested directly.
- [ ] A reflection test asserts `Position` contains no pointer, slice or map fields.
- [ ] `grep -rn 'time.Now\|rand\.' internal/sim` returns nothing outside seeded RNG helpers.
- [ ] Clock tests are table-driven over: increment applied on move; only the mover loses time;
      remaining clamped at zero; `UntilFlag` accurate to the millisecond; untimed short-circuits.

## Out of scope / handoffs

- Search and evaluation — `phase2/03`. This package generates and validates; it does not choose.
- Anything about *who* is moving, sessions, or persistence — `phase2/02` and `phase2/04`.
- PGN — `phase3/04`. This package provides SAN; PGN is a document format built on top.
- Opening books, tablebases, Chess960.
