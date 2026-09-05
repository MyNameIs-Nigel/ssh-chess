# Phase 3 · 02 — Two Human Seats & Reconnect

**Phase:** 3 · **Depends on:** phase2/02, phase2/05 · **Blocks:** phase3/01, phase3/03 ·
**Parallel-safe with:** nothing (it is the first Phase 3 task)

> **Phase 2.5 prerequisite:** Implement this only after redesign/07. Two-seat, presence, offer and
> reconnect semantics below remain authoritative; visual layout follows redesign/05–06. Reconnect
> to a live human match still lands directly on the board because its clock may be running. That
> is intentionally different from a player's deliberate `esc` to the Play/Resume dashboard. See
> [`../redesign/README.md`](../redesign/README.md).

## Goal

Put a second person in the second seat.

If Phases 1 and 2 were built to their documents, this task is mostly *verification* — the actor
already accepts two subscribers, the events already fan out, the clocks already run for whoever is
disconnected, and reconnect is already `ActiveFor` then `Join`. What is genuinely new is small:
presence indication, the etiquette of offers between two humans, and a body of tests that drives
two models at once.

**Do this task first in Phase 3**, before matchmaking. Wire two humans together with a hardcoded
pairing in a test, prove it works, and only then build the queue that produces the pairing. If it
turns out something in `internal/match` has to change, that is the signal to fix
`01-multiplayer-first-architecture.md` and the Phase 2 code — not to special-case it here.

## References

| File | What to take |
| --- | --- |
| `01-multiplayer-first-architecture.md` | **Normative.** § "What Phase 3 actually adds" is this task's spec in miniature |
| `internal/match/` (phase2/02) | Seats, takeover, `EventPresence`, `ActiveFor`, `Join` |
| `internal/tui/` (phase2/05) | The human driver loop, duplicated for the opponent in tests |
| `internal/bot/bot.go` (phase2/03) | `Drive` — the reference for what a seat driver looks like |

## Deliverables

- `internal/match/` — presence bookkeeping and the disconnect/reconnect paths, if `phase2/02` left
  any of it stubbed
- `internal/tui/` — presence indicators, the disconnect banner, opponent-aware offer UI
- `internal/server/server.go` — reconnect on connect
- Tests — `internal/match/twoseat_test.go`, `internal/tui/twoplayer_test.go`

## Spec

### Reconnect

On session attach (`internal/server`), after identity resolves:

```go
if id, ok := mgr.ActiveFor(ctx, fingerprint); ok {
	// land the player straight on the board
}
```

There is no separate resume API. `ActiveFor` finds the match — resident or not — and `Join`
rehydrates it from the store if needed by replaying its UCI move list (`phase2/04`). Taking an
occupied seat is a takeover (`phase2/02`), so a stale session from a half-dead connection is
displaced without a handshake.

Land the player **directly on the board**, not on the lobby with a resume card. Their clock is
running; a menu between them and the game is time they cannot get back. The lobby resume card
exists for the case where they pressed `esc` deliberately.

### Presence

`EventPresence{Seat, Connected}` already fires on attach and detach. The UI shows it plainly:

- The opponent's `PlayerCard` dims and gains a marker (`◌ AWAY` / `[away]` in ASCII themes).
- A status line appears: `OPPONENT DISCONNECTED — their clock is running`.
- On return: `OPPONENT RECONNECTED`, cleared after a few seconds.

That second line is the whole disconnect policy, stated to the player at the moment it matters.
The rule is only fair if it is legible — a player who does not know their opponent's clock is
running will sit and wait politely instead of playing on.

**Nothing pauses.** No grace period, no freeze, no claim button. The clock is the abandonment
timer (`01-multiplayer-first-architecture.md` § Rule 4), and when it runs out the match ends on
time exactly as if the opponent had sat there.

### The redeploy interaction

A router restart drops every bridged session at once, so both players are disconnected
simultaneously and both clocks... only one runs, because only one side is to move. On restart:

- `phase2/04`'s reconcile credits back the process downtime.
- **Router downtime is not credited** — only the game process's own. If the router restarts and
  the chess container does not, the chess process was up and the clock legitimately ran.

That asymmetry is intentional and worth documenting in the runbook: a router-only redeploy costs
the player to move whatever the deploy took. Router deploys are rare by design
(`../ssh-arcadelobby/docs/README.md`), and the alternative — a game process trusting the router to
tell it when to pause — is a far worse coupling.

### Offers between two humans

`phase2/02` built offers with two players in mind. Now they get used, and the etiquette matters:

- A draw offer shows on the opponent's screen as a non-blocking prompt (`[Y] ACCEPT · [N] DECLINE`)
  that does **not** steal input focus. They must be able to keep thinking, and keep moving —
  making a move is an implicit decline, which is standard and which the actor already implements
  by clearing offers on the next move.
- The offerer sees `DRAW OFFERED — awaiting reply`, and cannot re-offer for 10 plies.
- Resignation is immediate for both, with a confirmation only on the resigning side.
- Rematch after a result: one player proposes, the other accepts, colours swap. If the proposer
  disconnects before acceptance, the offer dies with their subscriber.

### Bot games are unchanged

A single-player match is still a match with `bot.Drive` on one seat. Nothing in this task may
introduce a code path that distinguishes them — the acceptance criteria include running the
existing Phase 2 bot tests unmodified.

## Acceptance criteria

- [ ] **The two-model test:** two `internal/tui` models driven in one test process play a complete
      game against each other to checkmate, exchanging moves through one actor. This is the
      headline test of Phase 3.
- [ ] Every move by one model appears on the other — a 20-move game asserts all 20, which fails
      immediately if either side lost the event re-arm.
- [ ] Disconnecting one seat: the match continues, the clock runs, the remaining player sees the
      disconnect banner, and the absent player's flag falls and ends the match on time.
- [ ] Reconnecting mid-game lands directly on the board with the correct position, move list and
      clock, and the opponent sees `EventPresence{Connected:true}`.
- [ ] Reconnecting to a match evicted from memory rehydrates it from the store and produces an
      identical position to a fresh replay.
- [ ] Seat takeover: a second session for the same fingerprint displaces the first, and the first
      model receives a closed channel and exits cleanly rather than hanging.
- [ ] Both players disconnecting leaves the actor running and the clock advancing; the flag still
      fires and the result still persists with nobody watching.
- [ ] A draw offer does not block the recipient's input, and making a move declines it.
- [ ] Process restart mid-game: both players reconnect, the position is right, and downtime is
      credited (composes `phase2/04`'s reconcile with a live two-human match).
- [ ] **All Phase 2 bot tests pass unmodified.**
- [ ] `grep -rn 'isBot\|isHuman\|IsSpectator' internal/match` still returns nothing.
- [ ] `go test -race ./...` with two models and one actor under concurrent load.

## Out of scope / handoffs

- How the two players found each other — `phase3/01`. Test with a hardcoded `Manager.Create`.
- Spectators — `phase3/03`.
- Chat. Not happening (`00-concept-and-scope.md`).
- Any form of pause, adjournment or claim-victory button. The clock is the timer; adding a second
  mechanism would mean two sources of truth about when a game ends.
