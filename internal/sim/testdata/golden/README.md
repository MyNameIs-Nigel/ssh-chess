# Golden replays

Each file here is one recorded game. `TestGoldenReplays` (in `../../replay_test.go`)
replays every one of them and asserts that the engine still derives the same end
position, result, termination and SAN it derived when the file was written.

This corpus is not testing that chess works — perft and the hand-written rule tests do
that. It is testing that **stored games still decode the way they encoded**. GAMBIT
persists a match as its UCI move list and rebuilds the position by replaying it
(`docs/01-multiplayer-first-architecture.md`, "the move list is the save"), so a
move-generation change that alters any recorded value is a durability bug: it silently
rewrites everyone's saved games. That is why a golden failing is never "just update the
fixture".

## Format

```json
{
  "name": "scholars-mate",
  "start": "rnbqkbnr/pppppppp/8/8/8/8/PPPPPPPP/RNBQKBNR w KQkq - 0 1",
  "time_control": "blitz-3-2",
  "moves": "e2e4 e7e5 f1c4 b8c6 d1h5 g8f6 h5f7",
  "end_fen": "r1bqkb1r/pppp1Qpp/2n2n2/4p3/2B1P3/8/PPPP1PPP/RNB1K1NR b KQkq - 0 4",
  "result": "1-0",
  "termination": "checkmate",
  "san": ["e4", "e5", "Bc4", "Nc6", "Qh5", "Nf6", "Qxf7#"]
}
```

| Field | Meaning |
| --- | --- |
| `name` | The file's basename and the subtest name. |
| `start` | Six-field FEN. Usually the standard opening position. |
| `time_control` | The id from `data/timecontrols.toml`. Metadata only — replay is untimed, because a golden pins the rules, not the clock. |
| `moves` | The persisted form: space-separated UCI. |
| `end_fen` | `FEN(g.Position)` after the replay. |
| `result` | PGN result tag: `1-0`, `0-1`, `1/2-1/2` or `*`. |
| `termination` | `sim.Termination.String()`, or `""` for a game that is still ongoing. |
| `san` | One entry per ply. This is what catches disambiguation and check-suffix regressions. |

`result` and `termination` come from `sim.Status`, which only reports the *automatic*
endings. Resignation, draw agreement and flag falls are the match actor's decisions
(`phase2/02`), so no golden can end in one; they are covered by unit tests in
`terminal_test.go` instead.

## What is covered

| Golden | Why it is here |
| --- | --- |
| `scholars-mate` | Checkmate. Its end position is transcribed from `docs/tests/01-engine-perft-and-determinism.md` rather than recorded from this engine, so at least one entry is verified from the outside (`TestScholarsMateAgainstTheDocumentedEndFEN`). |
| `fools-mate` | Checkmate, the other colour winning. |
| `stalemate-queen-and-king` | Stalemate. |
| `insufficient-material-bare-kings` | A capture that leaves K vs K. |
| `fivefold-repetition` | Repetition, automatic at five. |
| `fifty-move-rule` | The halfmove clock reaching 150. |
| `castling-kingside-both-sides`, `castling-queenside-both-sides` | Castling for both colours, both wings, including the rook's travel and the loss of rights. |
| `en-passant` | The capture, and the target square appearing and vanishing. |
| `promotion-queen`, `promotion-rook`, `promotion-bishop`, `promotion-knight` | All four promotion pieces. The bishop and knight ones also end as insufficient-material draws, which is correct and worth pinning. |
| `capture-promotion-with-check` | A capture that promotes and gives check, so `cxb8=Q+` has to come out right. |
| `long-game-random-walk` | 96 plies from a seeded random legal walk — long enough to catch replay bugs that only appear deep into a game. |

## Adding a case

Add the inputs — name, start FEN, time-control id, UCI move list — to `goldenSources`
in `../../gencorpus_test.go`, then regenerate:

```sh
go test ./internal/sim -run TestGenerateGoldens -regen.golden
```

Review the diff before committing it. The generator derives the expected values from the
engine, so a regeneration that changes an *existing* file is the engine telling you it
now plays chess differently — read that diff, do not wave it through.

**Every engine bug that is ever fixed gets a golden here that would have caught it.**
Move-generation bugs also get a position in `../perft.epd`. That is the corpus's real
job.
