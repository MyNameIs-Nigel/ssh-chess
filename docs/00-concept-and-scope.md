# 00 — Concept & Scope

**Reference doc, not a task.** Read it once, then never guess about scope again.

## What GAMBIT is

Chess over SSH, with real clocks, for people who already live in a terminal.

You connect to the arcade, pick GAMBIT, and you are two keystrokes from a game. There is no
account to create — your SSH public key is your identity, the same as every other game on the
fleet. There is no client to install. There is no rating to protect.

That last one is a design decision, not an omission. See "What GAMBIT is not" below.

## The delivery sequence

### Phase 1 — Proof of Concept

Prove the whole stack end to end while it is still cheap to change your mind about how it looks.

By the end of Phase 1 you can:

- Run `go run ./cmd/chess-gallery -all` and see **six screens rendered in five distinct visual
  themes**, from fixture data, with no server and no game logic involved.
- `ssh` into a locally running `ssh-chess` and be shown the real title screen in the chosen theme.
- See GAMBIT appear in the local arcade lobby as `● GAMBIT` instead of `○ PACKET DERBY`.

There is no chess yet. Phase 1 is deliberately a *shell with a face* — the durable result is the
pure view seam and fleet-standard shell, not a permanently settled visual design. Phase 2 used
that provisional face while it built the game.

### Phase 2 — Single Player (Alpha)

A complete, correct, playable game of chess against a bot, with clocks that count and results that
persist.

By the end of Phase 2 you can:

- Choose a bot strength (four levels) and a time control (bullet through rapid, or untimed).
- Play a full legal game — castling, en passant, promotion, threefold repetition, the 50-move
  rule, insufficient material — with a clock that flags you if you dawdle.
- Disconnect mid-game and find the position, the clock and the move list waiting when you return.
- Survive a redeploy without losing a game or being flagged for the downtime.
- Watch `MULTIPLAYER` sit visible and locked on the lobby screen.

**Phase 2 is where the multiplayer architecture is actually built.** The match actor, the event
fan-out, the clocks and the persistence layer are all written for two humans and merely *used* by
one human and one bot. See `01-multiplayer-first-architecture.md`.

### Phase 2.5 — Tabbed TUI Redesign

Replace the provisional Phase 1 visual shell before adding more destinations to it.

By the end of Phase 2.5:

- A normal connection lands on a `PLAY | GAMES | PROFILE | HELP` dashboard.
- Primary actions are boxed, fully clickable controls with colour-independent focus.
- Chrome theme, board theme and requested board size are independent and persistent.
- The board grows to the largest safe requested geometry the complete gameplay layout can fit.
- Multiplayer, Watch and Archive have honest future homes but still no Phase 3 behavior.

[`redesign/00-ux-vision-and-information-architecture.md`](redesign/00-ux-vision-and-information-architecture.md)
is the normative interface contract. This phase changes presentation and navigation only: actor
authority, derived clocks, replay, persistence and the product exclusions below remain settled.

### Phase 3 — Multiplayer (Beta)

Fill the multiplayer surfaces reserved by Phase 2.5.

By the end of Phase 3 you can:

- Join a queue for a time control and be paired with whoever has been waiting longest.
- Generate a challenge code, send it to a friend, and play them directly.
- Reconnect into a live human game after a dropped connection, clock still running.
- Spectate someone else's game from Games.
- Browse your finished games and export any of them as PGN.

The version bumps from `1.x.y` (alpha) to `2.x.y` (beta), which the arcade router picks up live
from the SSH banner and which retires the lobby's alpha-warning gate for this game.

## Locked decisions

These came out of scoping and are not open for rediscussion inside a task doc. If one turns out to
be wrong, change it *here* first, then update every doc that cites it.

| Decision | Value | Where it is specified |
| --- | --- | --- |
| Menu name | **GAMBIT** | `phase2/06` (registry entry) |
| Registry id / compose service | `chess` | `phase2/06` |
| Env prefix | `CHESS_*` | `phase1/01` |
| Rules authority | Own pure-Go engine in `internal/sim` | `phase2/01` |
| Bot strength | Stockfish over UCI, native negamax fallback | `phase2/03` |
| Clocks | Server-authoritative, real-time, from Phase 1 | `01-…-architecture.md`, `phase2/02` |
| Time controls | 1+0, 3+2, 5+3, 10+0, untimed | `data/timecontrols.toml`, `phase2/05` |
| Bot levels | Four, each a piece: PAWN (Low), KNIGHT (Easy), BISHOP (Normal), QUEEN (Hard) | `data/botlevels.toml`, `phase2/03` |
| Matchmaking | Unrated; pair by longest wait; plus challenge codes | `phase3/01` |
| Disconnect policy | Clock keeps running; reconnect any time | `phase3/02` |
| Input | Cursor + mouse + typed algebraic, all three | `phase1/04` |
| Player names | Generated from key fingerprint, not chosen | `phase2/04` (`internal/handle`) |
| Interface | Tabbed Clubhouse; boxed controls; independent chrome, board and size | `redesign/00` |

## What GAMBIT is not

Each of these is a deliberate exclusion. A task doc that finds itself needing one of them should
stop and raise it, not quietly build it.

**Not rated.** No Elo, no ladder, no leaderboard, no rank. The queue pairs on wait time alone.

This removes a surprising amount of machinery: no rating schema, no two-row atomic rating
transaction, no leaderboard engine, no ladder screen, and — critically — no incentive to smurf,
sandbag, stall or engine-assist. Anti-cheat is a large, thankless, permanently unfinished project
that only becomes necessary once there is something to win. There isn't.

**Not player-named.** Handles are generated deterministically from your key fingerprint —
`IRON BISHOP #7fq3` — and are stable forever. Names are public (an opponent sees yours, a
spectator sees both), so player-chosen names would drag in the entire moderation surface that
`../ssh-farm/internal/moderation/` exists to handle: validation, normalisation, a leet-folding
denylist, a rename rate limiter, retroactive render-time re-checking, and a runbook for taking
abuse reports. Generated handles design all of it away.

If custom names are ever wanted, the port is well understood — `../ssh-farm/docs/gameplay/03-farm-names-and-moderation.md`
is the spec and `../ssh-farm/docs/runbooks/moderation.md` is the runbook. It is a deferral, not a
dead end.

**No chat.** Two people in a terminal with a text box is a moderation problem with no upside for a
chess game. Draw offers, resignation and rematch requests cover everything play actually needs.

**No engine analysis for players.** No eval bar, no best-move arrows, no post-game computer
review. Stockfish is in the image to *be* an opponent, not to coach. Exporting PGN and pasting it
into a site that does this properly is one keystroke away, which is the right amount of effort.

**No variants.** Standard chess only. No Chess960, no bughouse, no atomic.

**No tournaments, no puzzles, no openings trainer.** All are good ideas for a game that has
finished being a game first.

**No correspondence play.** Both players are connected simultaneously or the clock is running.
Async chess is a different product with a different architecture.

## Where this game sits in the fleet

GAMBIT is the **third** live game and the **first multiplayer** one. That makes it the first game
where two SSH sessions share mutable state, which is the whole reason
`01-multiplayer-first-architecture.md` exists.

One fleet-level consequence worth flagging early: adding GAMBIT makes four repos that each vendor
their own copy of the proxied-identity parser. `../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md`
explicitly says *"Games vendor/copy `Parse` — it's ~40 lines; a shared module is overkill at fleet
size 2. Revisit at 4+ games."* We are now at that threshold. This build **still vendors** (see
`phase1/05`) to avoid coupling a new game's schedule to a fleet-wide refactor, but the trigger
condition has been met and should be raised as fleet work once GAMBIT is live.
