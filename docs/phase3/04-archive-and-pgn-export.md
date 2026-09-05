# Phase 3 · 04 — Archive & PGN Export

**Phase:** 3 · **Depends on:** phase2/01, phase2/04 · **Blocks:** nothing ·
**Parallel-safe with:** phase3/01, phase3/03

> **Phase 2.5 prerequisite:** Implement this only after redesign/07. Archive queries, replay,
> pagination and PGN semantics below remain authoritative; the fixed screen sketch does not. Put
> Archive under Games and use the redesign's responsive table, playback and gameplay component
> contracts. See [`../redesign/README.md`](../redesign/README.md).

## Goal

Let a player look back at their finished games, step through one move by move, and get standard
PGN out of the terminal and into whatever they want to analyse it with.

The exporter is the payoff for `01-multiplayer-first-architecture.md`'s "the move list is the
save": PGN is not a stored format, it is a **render of a replay**. `internal/store` hands over a
UCI string, `internal/sim` replays it into SAN, and `internal/pgn` wraps that in tags. If the
export is wrong, the engine is wrong — there is no third place for a bug to hide.

## References

| File | What to take |
| --- | --- |
| `internal/sim/` (phase2/01) | `Replay`, `SAN`, `Result`, `Termination` |
| `internal/store/` (phase2/04) | `ArchiveFor`, `CountArchive`, `LoadMatch`, `Record`, `MatchRow` |
| `internal/tui/view/` (phase1/02) | `ArchiveView`, `ArchiveRow` |
| `../ssh-arcadelobby/internal/lobby/view.go` | The paginated-list rendering convention |

PGN reference: the PGN specification's seven-tag roster and movetext rules. Only the export half is
needed — GAMBIT never imports PGN.

## Deliverables

- `internal/pgn/` — `pgn.go`, `pgn_test.go`
- `internal/tui/` — the archive screen with the playback pane and the PGN view
- Tests — `internal/tui/archive_test.go`

## Spec

### The archive list

```
  ┌◇ ARCHIVE ─────────────────────────────── 24 games ───┐
  │  ▸ vs QUIET ROOK #9dm1   3+2    1-0  mate      31  2d │
  │    vs ROOK · LEVEL 4     10+0   0-1  resigned  24  3d │
  │    vs PALE KNIGHT #k2v8  1+0    ½-½  repeat    58  5d │
  │    vs BISHOP · LEVEL 3   3+2    1-0  time      19  1w │
  │                                                       │
  │  ─────────────────────────────────────────────────    │
  │  1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O …    │
  │                                            page 1/3   │
  └─ ↑↓ · ENTER REPLAY · P PGN · ←→ PAGE · ESC BACK ──────┘
```

- 20 rows per page, newest first, from `ArchiveFor(fp, limit, offset)`.
- The result column is from the **player's** point of view — a win is a win whichever colour they
  had. Storing `1-0` and rendering "you won" is the right split; do not persist a per-player view.
- Relative dates (`2d`, `1w`) with the absolute date on the detail pane.
- Bot opponents render as `ROOK · LEVEL 4`; humans as their handle.

### Playback

`ENTER` opens the selected game on the board in playback mode:

- `←` / `→` step one ply; `↑` / `↓` jump ten; `home` / `end` to the start and end.
- The board is `phase1/04`'s renderer with the move list highlighting the current ply.
- No clocks tick. Show each side's **remaining time at that ply** if it is worth reconstructing;
  if not, show the final clocks and move on — this is a nice-to-have, not a requirement.
- `f` flips, `p` shows PGN, `esc` returns to the list.

Playback state is a ply index into a replayed `sim.Game`. Do not re-replay from scratch on every
keypress — replay once into a `[]sim.Position` on open. A 60-move game is 120 positions, which is
nothing to hold and makes stepping instant.

### PGN

```go
type Header struct {
	Event, Site, Date, Round, White, Black, Result string
	TimeControl, Termination string
	UTCDate, UTCTime         string
}

func Render(row store.MatchRow, g sim.Game) (string, error)
func Headers(row store.MatchRow) Header
```

Output shape:

```
[Event "GAMBIT casual"]
[Site "play.ssharcade.dev"]
[Date "2026.08.08"]
[Round "-"]
[White "IRON BISHOP #7fq3"]
[Black "QUIET ROOK #9dm1"]
[Result "1-0"]
[TimeControl "180+2"]
[Termination "Normal"]
[UTCDate "2026.08.08"]
[UTCTime "19:42:11"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O Be7 6. Re1 b5 7. Bb3 d6
8. c3 O-O 9. h3 Nb8 10. d4 Nbd7 1-0
```

Rules that make the difference between "valid PGN" and "PGN a tool will actually load":

- The **seven-tag roster** (`Event`, `Site`, `Date`, `Round`, `White`, `Black`, `Result`) is
  mandatory and must come first, in that order. Optional tags follow.
- `Date` is `YYYY.MM.DD`; unknown fields are `"?"`; `Round` is `"-"` for a casual game.
- `TimeControl` is PGN's own `seconds+increment` format (`"180+2"`), **not** GAMBIT's internal id.
  Untimed is `"-"`.
- `Termination` is `"Normal"` for mate, resignation, stalemate and agreement; `"Time forfeit"` for
  a flag; `"Abandoned"` for `result = '*'`. Do not invent values — tools switch on this tag.
- Movetext wraps at **80 columns**, breaking between tokens, never inside a move number or a move.
- The result repeats at the end of the movetext. A PGN without it is technically incomplete and
  some parsers reject it.
- Exactly one blank line between the tag pair section and the movetext.
- An unfinished game is `*` in both the tag and the movetext terminator.

### Getting it out of the terminal

`p` shows the PGN in a full-screen pane, unstyled and unwrapped beyond the 80-column movetext
wrap, so a terminal selection copies clean text. No box drawing around it, no ANSI inside it, no
line numbers — anything decorative comes back with the paste.

Add a footer: `Select and copy · this is standard PGN`. Do not attempt OSC 52 clipboard writes:
support is patchy, it fails silently when absent, and it can be disabled server-side in ways the
game cannot detect. A pane that is obviously copyable beats a copy button that sometimes lies.

### Profile stats

The profile screen (`phase1/03` designed it) fills from `store.Record`:

```
  GAMES        24        W 13  ·  L 8  ·  D 3
  FAVOURITE    3+2 BLITZ (11 games)
  LONGEST      58 moves vs PALE KNIGHT #k2v8
  FASTEST WIN  11 moves vs KNIGHT · LEVEL 2
  PLAYING SINCE  2026.07.02
```

Deliberately thin — there is no rating to show, and inventing a metric to fill the space would be
worse than the space.

## Acceptance criteria

- [ ] `pgn.Render` output for a 40-move game parses cleanly in an independent PGN parser (verify
      once by hand against a public tool; keep the output as a golden file thereafter).
- [ ] The seven-tag roster is present, first, and in order, for every game.
- [ ] `TimeControl` renders `180+2`, `60+0`, `600+0` and `-` for untimed.
- [ ] `Termination` is `Normal` / `Time forfeit` / `Abandoned` for the corresponding terminations,
      table-driven over every `sim.Termination` value.
- [ ] Movetext wraps at 80 columns and never splits a move or its number.
- [ ] A game ending in a draw renders `1/2-1/2` in both the tag and the terminator.
- [ ] An abandoned game (`result = '*'`) renders `*` in both places and does not error.
- [ ] **Round trip:** for 50 generated games, `Render` then extract the SAN tokens and re-apply
      them through `internal/sim` — the final position matches the stored move list's replay.
      This is the test that proves export cannot silently drift from the engine.
- [ ] The PGN pane contains no ANSI escapes — assert `ansi.Strip(out) == out`.
- [ ] Archive pagination is correct at the boundaries: 0 games, exactly 20, 21, and 200.
- [ ] Results render from the player's perspective on both colours.
- [ ] Playback steps forward and back correctly, clamps at both ends, and `home`/`end` work.
- [ ] Opening a 100-move game's playback replays once, not per keypress — assert by counting
      `sim.Replay` calls with a test hook or by benchmarking the step operation.

## Out of scope / handoffs

- PGN **import**. GAMBIT never reads PGN.
- Engine analysis, eval bars, blunder detection, accuracy scores. Excluded in
  `00-concept-and-scope.md`; exporting to a site that does this well is the intended path.
- Sharing or publishing games anywhere outside the player's own terminal.
- Deleting archived games. If it is ever wanted it is a store method and a confirm dialog, but a
  match archive that can be edited is worth less than one that cannot.
