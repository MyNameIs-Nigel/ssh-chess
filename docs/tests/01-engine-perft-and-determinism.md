# Tests 01 — Engine Perft & Determinism

**Phase:** 2 · **Depends on:** phase2/01 · **Blocks:** nothing ·
**Parallel-safe with:** tests/02, phase2/06

## Goal

Prove the chess engine is correct, and prove it stays that way.

`phase2/01` lists per-feature acceptance criteria. This task builds the **suite** that outlives
them: the perft corpus, the golden replays, the notation round-trips, and the property tests that
catch the bugs nobody thought to write a case for.

The stakes are higher than usual because of "the move list is the save"
(`01-multiplayer-first-architecture.md`). A move-generation bug does not just produce a wrong game
— it produces stored games that decode into a different position than they encoded from. Engine
correctness is a durability property here, not only a gameplay one.

## References

| File | What to take |
| --- | --- |
| `../ssh-farm/internal/sim/parity_test.go` | The golden-replay shape: recorded start, scripted actions, `reflect.DeepEqual` against a recorded end |
| `../ssh-farm/internal/sim/testdata/v1/README.md` | How to document a golden corpus so it can be regenerated |
| `phase2/01` | The perft table and the rule list |

External: the Chess Programming Wiki *Perft Results* page. **Transcribe from the source, do not
trust a table copied through two documents** — including the one in `phase2/01`.

## Deliverables

- `internal/sim/perft_test.go`
- `internal/sim/testdata/perft.epd` — position + expected counts, one per line
- `internal/sim/testdata/positions.fen` — ≥ 200 positions for round-trip corpora
- `internal/sim/testdata/golden/*.json` — recorded games with start, moves, end state
- `internal/sim/testdata/golden/README.md` — how the corpus was generated and how to extend it
- `internal/sim/property_test.go`

## Spec

### Perft

Drive from an EPD-style file rather than a Go table, so adding a position is a data change:

```
rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1 ;D1 20 ;D2 400 ;D3 8902 ;D4 197281 ;D5 4865609
```

- Depths 1–4 for all six standard positions on every `go test`. Target: under 10 s total.
- Depth 5 (and startpos depth 6 = 119 060 324) gated behind `testing.Short()`.
- On a mismatch, the failure message must run `PerftDivide` at the failing depth and print the
  per-root-move counts. A bare `got 197280, want 197281` costs an hour; a divide costs a minute.

Add positions beyond the standard six as bugs are found — every movegen bug fixed gets a position
in `perft.epd` that would have caught it. That file is the engine's regression history.

### Golden replays

The storage guarantee, tested directly:

```json
{
  "name": "scholars-mate",
  "start": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
  "time_control": "blitz-3-2",
  "moves": "e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7",
  "end_fen": "r1bqkb1r/pppp1Qpp/2n2n2/4p3/2B1P3/8/PPPP1PPP/RNB1K1NR b KQkq - 0 4",
  "result": "1-0",
  "termination": "checkmate",
  "san": ["e4","e5","Bc4","Nc6","Qh5","Nf6","Qxf7#"]
}
```

For every golden: `sim.Replay(start, moves, tc)` must produce `end_fen`, `result`, `termination`
and the exact SAN list. Cover at minimum — checkmate, stalemate, threefold, fifty-move,
insufficient material, castling both sides, en passant, all four promotions, a
capture-promotion-with-check, and one long game of 80+ moves.

Include a **regression golden for every engine bug ever fixed.** That is the corpus's real job.

### Notation round-trips

Over `positions.fen`:

- `FEN(ParseFEN(s)) == s` — byte-identical, including halfmove and fullmove counters.
- For every legal move in every position: `ParseMove(SAN(p, mv), src) == mv`. This is the
  disambiguation test, and it is worth thousands of hand-written cases.
- `ParseUCI(p, UCI(mv)) == mv`.
- `Replay(start, UCIList(g), tc)` deep-equals `g`.

Include positions specifically constructed for disambiguation: three knights that can reach one
square, two rooks on the same rank *and* file, a pawn capture where two pawns can take.

### Property tests

Randomised, seeded, reproducible — print the seed on failure:

1. **Random legal walk.** Play 200 random legal moves from the start position, 1 000 times. Assert
   after every ply: exactly one king per side; `Position.Hash` equals a freshly computed Zobrist;
   `HalfMove` resets on captures and pawn moves and only then; `FEN` round-trips.
2. **Make/unmake symmetry.** For every legal move in a random position, make it, unmake it, and
   assert the `Position` is bit-identical (`reflect.DeepEqual`). This finds castling-rights and
   en-passant restoration bugs faster than anything else.
3. **Legality is symmetric under mirroring.** Mirror a position vertically and swap colours; the
   legal move count must be identical. Catches asymmetric pawn and castling code.
4. **Determinism across processes.** Replay the same golden in two `os/exec`'d test processes and
   compare output hashes. In-process determinism can hide map-iteration dependence that a fresh
   process exposes.
5. **No wall clock, no unseeded randomness:** an AST test over `internal/sim` asserting no
   reference to `time.Now` and no use of `math/rand`'s global functions.

### Benchmarks

Not performance targets, just a tripwire so a 10× regression is visible:

```go
func BenchmarkPerft4(b *testing.B)
func BenchmarkLegalMoves(b *testing.B)
func BenchmarkReplay80Ply(b *testing.B)
```

`BenchmarkReplay80Ply` matters most — it is on the resume, reconnect and spectator-join paths, and
if it ever costs milliseconds something has gone wrong.

## Acceptance criteria

- [ ] `go test ./internal/sim/...` runs perft depths 1–4 for all six positions in under 10 s.
- [ ] `go test -short=false ./internal/sim/...` runs depth 5 for all six and depth 6 for startpos.
- [ ] A deliberately introduced movegen bug (e.g. omit en-passant generation) fails perft at
      position 3 depth 3 or shallower — verify by making the change, watching it fail, and
      reverting. Note the observed failure in the test file's header comment.
- [ ] A perft failure message includes `PerftDivide` output.
- [ ] ≥ 12 goldens covering every termination type; all replay exactly.
- [ ] SAN round-trip passes over every legal move in ≥ 200 positions.
- [ ] All five property tests pass over ≥ 1 000 seeded iterations and print the seed on failure.
- [ ] `testdata/golden/README.md` documents the format and how to add a case.
- [ ] `go test -race ./internal/sim/...` passes (the package should have no concurrency at all —
      this asserts that stays true).
- [ ] Benchmarks run and are recorded in the README for future comparison.

## Out of scope / handoffs

- Actor, clock and concurrency testing — `tests/02`.
- End-to-end and durability — `tests/03`.
- Bot strength. There is no "the engine plays well" test; strength is Stockfish's job and the
  native bot only has to be deterministic and legal.
