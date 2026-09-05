# Phase 3 · 01 — Matchmaking Queue & Challenges

**Phase:** 3 · **Depends on:** phase3/02 · **Blocks:** phase3/03 ·
**Parallel-safe with:** phase3/04

> **Phase 2.5 prerequisite:** Implement this only after redesign/07. Queue ordering, challenge
> codes and `internal/queue` ownership below remain authoritative; visual lobby/queue sketches do
> not. Unlock and extend the Multiplayer control in the redesign's Play surface using its
> component/focus contract instead of adding a second navigation system. See
> [`../redesign/README.md`](../redesign/README.md).

## Goal

Get two strangers onto the same board, and give two friends a way to skip the queue.

Matchmaking is **unrated**: there is no Elo, no ladder, no rank, and the queue pairs on wait time
alone (`00-concept-and-scope.md`). That is a much smaller problem than rated matchmaking, and this
doc should stay small to match. The queue's entire job is: hold people who want a game, notice
when two of them want the same one, create the match, and hand both of them a subscriber.

Everything about pairing lives in `internal/queue`. **`internal/match` gains nothing** — the queue
calls `Manager.Create` exactly as `phase2/05` does for bot games.

## References

| File | What to take |
| --- | --- |
| `internal/match/` (phase2/02) | `Manager.Create`, `Spec`, `Occupant`, `Join` |
| `phase3/02` | Two human seats, presence, reconnect — this doc assumes it works |
| `../ssh-farm/internal/game/manager.go` | The registry-under-one-mutex pattern, and `closing` refusing new entrants during shutdown |
| `01-multiplayer-first-architecture.md` | "What Phase 3 actually adds" — the queue must stay in that table's right-hand column |

## Deliverables

- `internal/queue/` — `queue.go`, `challenge.go`, `queue_test.go`, `challenge_test.go`
- `internal/tui/` — queue/challenge flows behind Play → Multiplayer, using the redesign's
  component/focus contract
- `internal/app/app.go` — construct the queue, register its shutdown hook

## Spec

### The queue

One actor per process, not one per time control. It holds a slice of waiting entrants per time
control and pairs on every change.

```go
type Entry struct {
	Fingerprint string
	Handle      string
	TimeControl string    // id from data/timecontrols.toml
	JoinedAtMs  int64
	Colour      Preference // PrefRandom | PrefWhite | PrefBlack
}

type Ticket struct {
	Matched  <-chan string // receives the match id, then closes
	Position func() (rank, total int)
	Cancel   func()
}

func (q *Queue) Join(ctx context.Context, e Entry) (*Ticket, error)
func (q *Queue) Depth(tc string) int
func (q *Queue) Shutdown(ctx context.Context) error
```

Pairing rules, in full:

1. Within one time control, pair the **two longest-waiting** entrants. That is the whole algorithm.
2. Never pair a fingerprint with itself — two sessions from the same key must not be matched
   together. Check explicitly; it is the obvious way to test multiplayer and would otherwise
   produce a very confusing game.
3. Colour: if the preferences are compatible, honour them; otherwise assign by seeded coin flip
   from the match id. A player asking for White who waits more than 60 s is offered a random-colour
   match instead, so a queue of same-preference players cannot deadlock.
4. On pairing: `Manager.Create` with both occupants as fingerprints, then send the id to both
   tickets and close both channels.
5. **Cross-time-control matching is out.** A player in the 1+0 queue is not offered a 10+0 game.
   With a small population that means longer waits; it also means nobody is surprised by the game
   they get, which matters more.

### Leaving the queue

Three ways out, all of which must work:

- Explicit cancel (`esc` or `q` on the queue screen).
- Session disconnect — the ticket's `ctx` is the SSH session context, so its cancellation removes
  the entrant. **This is the one that gets forgotten**, and it produces ghost entrants that pair
  with nobody and hold a slot forever.
- Process shutdown — `Shutdown` cancels every ticket with a message and returns.

An entrant who has already been paired cannot cancel; the match exists and their clock is running.
Make `Cancel` after `Matched` a no-op, not an error.

### The queue screen

```
  ┌◇ SEARCHING ──────────────────────────────────────────┐
  │                                                       │
  │              3+2 BLITZ                                │
  │                                                       │
  │              ⠋  waiting  0:24                         │
  │              2 players in this queue                  │
  │                                                       │
  │              Nobody about? Play a bot, or send a       │
  │              friend a challenge code.                  │
  └─ ESC CANCEL ──────────────────────────────────────────┘
```

Show the elapsed wait and the queue depth. After 45 s with no match, surface the bot and challenge
options — an empty arcade should offer a way out rather than a spinner.

### Challenge codes

```go
func (c *Challenges) Create(ctx context.Context, e Entry) (code string, t *Ticket, err error)
func (c *Challenges) Accept(ctx context.Context, code string, e Entry) (matchID string, err error)
```

- Codes are **6 characters** from an unambiguous alphabet — `23456789ABCDEFGHJKLMNPQRSTUVWXYZ`
  (no `0`/`O`, no `1`/`I`/`l`). ~1 billion combinations; collisions are handled by regenerating,
  not by hoping.
- Generated from `crypto/rand`, never from the seeded sim RNG.
- **Expire after 10 minutes** or when accepted, whichever is first. An expired or unknown code
  gives one error message — `no such challenge (codes expire after 10 minutes)` — so the code
  space cannot be probed for near-misses.
- The creator waits on a ticket exactly as a queue entrant does, and their disconnect cancels the
  challenge.
- The accepter's time control comes from the **challenge**, not from their own selection. The
  creator picked it; showing the accepter what they are accepting before they confirm is a
  UI requirement.
- Challenge matches are created with `Spec.Private = true`, so they are not listed as watchable
  (`phase3/03`).
- Rate-limit challenge creation to 5 outstanding per fingerprint.

The screens: a create screen showing the code big enough to read out loud over a call, and an
accept screen with a 6-character input that is case-insensitive and ignores spaces and hyphens.

### Unlocking Multiplayer

Phase 2.5 renders a locked Multiplayer control under Play. Replace its locked explanation with a
nested flow containing boxed Quick Match, Create Challenge and Accept Code actions. Queue depth is
a real badge sourced from `Depth`, not fixture copy. Preserve the redesign's focus restoration,
responsive layout and keyboard/mouse semantic-action parity.

Watch remains under Games and is unlocked by `phase3/03`; do not duplicate it in Multiplayer.
There is no return to the Phase 2 lobby row menu.

Also bump `internal/version` to `2.0.0` / `"beta"`. The router reads that off the SSH banner live,
which moves GAMBIT out of the alpha channel and retires the lobby's alpha-warning gate for it —
no `games.toml` edit and no router deploy required.

## Acceptance criteria

- [ ] Two entrants in the same time control pair within one cycle; the third waits.
- [ ] Two entrants with **the same fingerprint** never pair with each other, even when they are
      the only two waiting.
- [ ] Entrants in different time controls never pair.
- [ ] Longest-waiting pairs first, verified with a synthetic clock and four entrants.
- [ ] Colour preferences are honoured when compatible; two `PrefWhite` entrants still pair after
      the 60 s fallback, with colours assigned deterministically from the match id.
- [ ] Cancelling the session context removes the entrant — assert `Depth` returns to 0 and that a
      later joiner does not pair with the ghost.
- [ ] `Cancel` after `Matched` is a no-op.
- [ ] `Shutdown` cancels every waiting ticket and returns within the context deadline; no
      goroutine leaks (assert with `goleak` or a manual count).
- [ ] Challenge codes: created, accepted, and the match starts with the **creator's** time control.
- [ ] An expired code, an unknown code and an already-accepted code all return the same error text.
- [ ] Codes contain no `0`, `O`, `1`, `I` or `l`.
- [ ] More than 5 outstanding challenges per fingerprint is refused.
- [ ] Play → Multiplayer exposes boxed Quick Match, Create Challenge and Accept Code actions;
      Games → Watch remains owned by phase3/03 and no lobby row submenu returns.
- [ ] `go list -deps ./internal/match` does **not** contain `internal/queue` — the dependency runs
      one way only.
- [ ] `internal/version.Version == "2.0.0"` and `Channel == "beta"`; a raw TCP dial reads
      `SSH-2.0-2.0.0`.
- [ ] `go test -race ./internal/queue/...` with 50 concurrent joins and cancels.

## Out of scope / handoffs

- Anything about the match itself once created — `phase2/02` and `phase3/02`.
- Ratings, seeding, skill-based pairing. Not happening; `00-concept-and-scope.md`.
- Spectating — `phase3/03`.
- Rematch between two humans: `phase2/05`'s rematch action already creates a new match with
  swapped colours, and needs only to route through `Manager.Create` with two human occupants.
