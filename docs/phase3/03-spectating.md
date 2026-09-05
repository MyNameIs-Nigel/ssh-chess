# Phase 3 · 03 — Spectating

**Phase:** 3 · **Depends on:** phase3/01, phase3/02 · **Blocks:** nothing ·
**Parallel-safe with:** phase3/04

> **Phase 2.5 prerequisite:** Implement this only after redesign/07. Watchability, privacy,
> spectator limits and non-blocking subscriber behavior below remain authoritative. Replace the
> old lobby/list visuals with the redesign's Watch surface under Games and its read-only gameplay
> layout; see [`../redesign/README.md`](../redesign/README.md).

## Goal

Let anyone in the lobby watch a live game, board updating as it is played.

The actor already supports this — a spectator is a `*Subscriber` with `RoleSpectator` whose
`Submit` returns `ErrNotAPlayer`, and `phase2/02` built the non-blocking fan-out specifically so
that a wedged watcher cannot stall a game. This task is the list, the screen and the limits.

## References

| File | What to take |
| --- | --- |
| `internal/match/` (phase2/02) | `Watch`, `RoleSpectator`, `Live()`, `Spec.Private`, `MaxSpectators` |
| `01-multiplayer-first-architecture.md` | Rule 3 — the reason this task is small |
| `internal/tui/` (phase2/05) | The board model, reused read-only |
| `../ssh-arcadelobby/internal/lobby/view.go` | The list-with-cursor rendering convention |

## Deliverables

- `internal/match/` — the watchable listing, if `phase2/02` left `Live()` as a stub
- `internal/tui/` — the watch list screen and spectator board mode
- Tests — `internal/match/spectate_test.go`, `internal/tui/spectate_test.go`

## Spec

### What is watchable

```go
type Listing struct {
	ID          string
	White       string // handle, or "ROOK · LEVEL 4"
	Black       string
	TimeControl string
	Ply         int
	Spectators  int
	StartedAt   int64
}

func (m *Manager) Live() []Listing
```

A match is listed when it is in progress **and** `Spec.Private` is false. Sort by spectator count
descending, then by ply descending — the busiest and most advanced games first, which is a
reasonable proxy for "most interesting" without needing to evaluate anything.

Privacy defaults, which are the only judgement call in this task:

| Match origin | Default | Rationale |
| --- | --- | --- |
| Queue (`phase3/01`) | **Public** | You joined an open queue on a public arcade |
| Challenge code | **Private** | You arranged this with one specific person |
| Bot game | **Private** | Nobody wants an audience for their first game against PAWN |

Bot games being private is the important one. Learning in public is a deterrent, and a lobby list
full of level-1 games is not worth watching anyway. Do not add a toggle — a per-match privacy
setting is a preference screen and a persisted column for a feature nobody asked for. If players
ask to share a bot game, revisit then.

Players are **not** told who is watching, only how many. A spectator count is ambient pressure;
named spectators would be a social feature this game is not trying to have.

### The watch screen

```
  ┌◇ WATCHING ───────────────────────────────────────────┐
  │  3 games in progress                                  │
  │                                                       │
  │  ▸ IRON BISHOP #7fq3  vs  QUIET ROOK #9dm1            │
  │      3+2 BLITZ · move 21 · 2 watching                 │
  │    NIGHT GAMBIT #a0zz vs  PALE KNIGHT #k2v8           │
  │      10+0 RAPID · move 8                              │
  └─ ↑↓ SELECT · ENTER WATCH · R REFRESH · ESC BACK ──────┘
```

Refreshes on a 3 s tick and on `r`. An empty list says so plainly and points at the queue.

### Spectator board mode

Reuse the `phase2/05` board model with a spectator flag:

- No cursor, no selection, no notation entry, no resign/draw keys. Input is `f` to flip, `esc` to
  leave, `?` for help.
- Both players' clocks run and both `PlayerCard`s render; neither is "you".
- A `WATCHING` marker in the chrome so there is no ambiguity about whether your keypresses matter.
- On `EventResult`, show the result and offer `[ENTER] WATCH ANOTHER` / `[ESC] LOBBY` rather than
  the player result screen (there is no rematch to offer).

Joining mid-game is the same `EventSync`-first path every subscriber takes — the spectator gets a
full snapshot including the move list, so they can read the game so far.

### Limits

- `CHESS_MAX_SPECTATORS` (default 32) per match. `Watch` beyond it returns
  `ErrSpectatorsFull`, surfaced as `THIS GAME IS FULL — TRY ANOTHER`.
- A spectator counts against `CHESS_MAX_SESSIONS_PER_KEY` like any other session.
- Watching is **read-only, always**: `Submit` from `RoleSpectator` returns `ErrNotAPlayer` for
  every intent, already enforced in `phase2/02`. Re-test it here at the UI boundary, because "the
  UI does not offer the key" is not a security property.

### Leaving

Detaching a spectator fans out an updated count and nothing else. Spectators never affect the
match: not its lifecycle, not its clock, not when the actor stops. An actor with a finished game
and only spectators attached stops when the last one leaves, exactly as `phase2/02` specifies.

## Acceptance criteria

- [ ] `Live()` lists public in-progress matches only; challenge and bot matches never appear.
- [ ] Sort order is spectators desc, then ply desc, and is stable.
- [ ] A spectator joining mid-game receives `EventSync` first and renders the correct position and
      full move list.
- [ ] Every subsequent move reaches the spectator.
- [ ] `Submit` from a spectator returns `ErrNotAPlayer` for **every** intent type, tested at the
      match boundary rather than through the UI.
- [ ] No spectator key binding can produce a `Submit` — assert by feeding every printable key to
      the spectator model and checking no intent was sent.
- [ ] `CHESS_MAX_SPECTATORS` is enforced; the 33rd watcher gets `ErrSpectatorsFull`.
- [ ] **The slow-spectator test, again at this level:** with one spectator that never reads, the
      two players complete a 40-move game with no stall, and the slow spectator's channel ends
      with an `EventSync` matching the final position.
- [ ] 20 spectators on one match all receive all moves under `-race`.
- [ ] Spectators leaving does not stop a live actor; the last spectator leaving a *finished* match
      does.
- [ ] The spectator count updates on the watch list within one refresh cycle.

## Out of scope / handoffs

- Naming or listing individual spectators.
- Spectator chat. No chat anywhere (`00-concept-and-scope.md`).
- Watching finished games move by move — that is archive playback, `phase3/04`.
- Any privacy toggle or persisted preference. Defaults only, per the table above.
