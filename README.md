# GAMBIT — chess over SSH

[![CI](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/ci.yml)
[![Release](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/release.yml/badge.svg?event=release)](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/release.yml)

```sh
ssh ssharcade.dev
```

Part of the **ssharcade** fleet. Your SSH public key is your account; there is nothing to install
and nothing to sign up for. Pick GAMBIT from the arcade menu and you are on a board.

![GAMBIT: the board, the clocks and the move list](docs/media/board.png)

## What it is

Real chess with real clocks. Play a bot at one of four strengths, or queue up against another
person connected to the same arcade. Bullet, blitz, rapid, or untimed. Move with the arrow keys,
the mouse, or by typing algebraic notation — whichever you reach for first.

Games are unrated. There is no ladder to climb and no number to protect, which means there is no
reason not to play the sharp line.

![The Play page: Resume with a running clock, the four bots, and the hero](docs/media/play.png)

A game ends on a screen of its own: the final position, how it ended in a word, the facts of the
game, and a rematch one key away.

![The result screen after a checkmate](docs/media/result.png)

The look is one thing, a chess club after dark: billiard-green ground, ivory ink, brass for focus
and for your own clock, a walnut board and pixel-art pieces that fill their squares. Choose
Tournament (green) or Slate (blue) squares, figurine or letter pieces, or the plain mode (no colour,
ASCII only) on the Profile page. Everything has a keyboard path and a mouse path, and the smallest
terminal it draws on is 80x24.

## Status

**Alpha.** Bot play works end to end: four strengths, five time controls, server-authoritative
clocks, and a game you can walk away from and come back to. Human-vs-human is built for but not
switched on — the current lobby shows `MULTIPLAYER` locked.

**The Clubhouse overhaul is done:** Play, Games, Profile, Help, New game, the board, the result
screen and every dialog share one design ([`docs/redesign-v2/`](docs/redesign-v2/README.md)).
**Phase 3 is next:** two human seats, then matchmaking, spectating and the archive.

See [`docs/README.md`](docs/README.md) — the `docs/` folder is the complete specification, split
into delivery phases:

| Phase | What it delivers | |
| --- | --- | --- |
| **1 — Proof of Concept** | Repo skeleton, theme system, the standalone screen gallery, SSH server | done |
| **2 — Single Player (Alpha)** | Rules engine, match actor, clocks, bot opponents, persistence | done |
| **2.5 — TUI Redesign** | Tabbed dashboard, boxed controls, the Clubhouse look, pixel pieces, scalable board | done |
| **3 — Multiplayer (Beta)** | Matchmaking queue, friend challenges, spectating, archive + PGN | next |

Phase 3 adds no new actor concepts, and that is a design constraint rather than an observation.
Seats take drivers, so a bot is an ordinary subscriber and swapping one for a second human is not
a special case — see [`docs/01-multiplayer-first-architecture.md`](docs/01-multiplayer-first-architecture.md),
which every Phase 2 and 3 doc is written against.

## Commands

Go 1.26+, pure Go (`CGO_ENABLED=0`).

```bash
go build ./...                              # build
go vet ./...                                # vet
go test ./...                               # all tests
go test ./internal/sim -run 'TestPerft'     # single test
```

Preview the current look without running the game — every screen, on every board and in every piece
style, in Clubhouse or plain, from fixture data. The scenario gallery is specified in
[`docs/redesign/03-gallery-and-responsive-prototypes.md`](docs/redesign/03-gallery-and-responsive-prototypes.md);
`scripts/tui-tools` turns its output into the images above (`node scripts/tui-tools/tui.mjs media scripts/tui-tools/media.json`).

```bash
go run ./cmd/chess-gallery -list
go run ./cmd/chess-gallery -screen=board -board-theme=slate -pieces=letters
go run ./cmd/chess-gallery -screen=result -fixture=result-win -width=120 -height=32
go run ./cmd/chess-gallery -screen=profile -plain
go run ./cmd/chess-gallery -all
```

Run the game standalone (your SSH key is the account; data lands in gitignored `var/`):

```bash
go run ./cmd/dev-chess
ssh -p 2222 -o StrictHostKeyChecking=accept-new localhost
```

Native bots share one search slot across all matches. Low, Easy, Normal and Hard target depths 1, 2, 4 and 8. Set `CHESS_ENABLE_HARD=true` to offer Hard. Move budgets include queue time. Debug logs record queue time, search time, budget, and completed depth. A queued bot whose budget expires plays the first legal move.

Reproduce the CPU measurements with `go test ./internal/bot -run '^$' -bench 'BudgetedMoves|ContendedNormal|HumanMoveWithBots' -benchmem -count=2 -cpu=1`. The contention benchmark reports time per three replies. The human-move benchmark measures rule processing while bots search.

```bash
docker compose up --build          # host 22 -> container 2222
```

## Deploying

Published releases build Linux AMD64 and ARM64 images. See the release guide below for deployment details.

**Work on a task branch named after the doc you are implementing** — but note the separator is a
dash, not a slash: `phase2-01-rules-engine-and-perft`. Long-lived integration branches named
`phase1`/`phase2` occupy those ref paths, so git cannot also create `phase2/01-…` beneath them.
This is the one place ssh-chess's branch convention differs from its fleet siblings.

Redesign follows the same constraint: use `redesign-<nn>-<slug>` and open every task PR into the
long-lived `redesign` branch, never directly into `main`. See
[`docs/redesign/README.md`](docs/redesign/README.md) for the exact task branches and dependencies.

## Fleet siblings

| Repo | What it is |
| --- | --- |
| `../ssh-arcadelobby` | The router. Owns the canonical bridge, identity, registry and durability docs |
| `../ssh-farm` | Idle Farmer. The worked example of the actor, store and shutdown patterns |
| `../ssh-moonminer` | Moon Miner. The worked example of the server, theme and dev-command patterns |


## Licence

MIT — see [`LICENSE`](LICENSE).

## Key-only access

GAMBIT requires SSH public-key login for every mode, including bots. It has no
guest-enable setting. The arcade may display Chess to guests as `KEY REQUIRED`,
but the backend independently refuses any trusted-proxy `guest.*` assertion
before session capacity, account loading or match initialization. Direct users
still authenticate with their own key; the SSH username does not select guest mode.
Generate a key locally with `ssh-keygen -t ed25519` and reconnect to play.

## Releases

See [Publishing a release](docs/releasing.md) for versioning, GitHub environment
setup, deployment order, and rollback. Production deploys on published releases.
