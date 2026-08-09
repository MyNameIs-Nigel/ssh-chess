# GAMBIT — chess over SSH

```
ssh play.ssharcade.dev
```

Part of the **ssharcade** fleet. Your SSH public key is your account; there is nothing to install
and nothing to sign up for. Pick GAMBIT from the arcade menu and you are on a board.

```
┌◇ GAMBIT ──────────────────────────────── 3+2 BLITZ ┐
│  8 ♜ ♞ ♝ ♛ ♚ ♝ ♞ ♜    QUIET ROOK #9dm1    04:58    │
│  7 ♟ ♟ ♟ ♟ ♟ ♟ ♟ ♟    ● to move                    │
│  6 · · · · · · · ·                                 │
│  5 · · · · · · · ·     1. e4    e5                 │
│  4 · · · · ♙ · · ·     2. Nf3   Nc6                │
│  3 · · · · · · · ·                                 │
│  2 ♙ ♙ ♙ ♙ · ♙ ♙ ♙     IRON BISHOP #7fq3  04:52    │
│  1 ♖ ♘ ♗ ♕ ♔ ♗ ♘ ♖                                 │
│    a b c d e f g h                                 │
└─ ↑↓←→ MOVE · ENTER SELECT · TYPE NOTATION · ? HELP ┘
```

## What it is

Real chess with real clocks. Play a bot at one of six strengths, or queue up against another
person connected to the same arcade. Bullet, blitz, rapid, or untimed. Move with the arrow keys,
the mouse, or by typing algebraic notation — whichever you reach for first.

Games are unrated. There is no ladder to climb and no number to protect, which means there is no
reason not to play the sharp line.

## Status

Alpha, in build. See [`docs/README.md`](docs/README.md) — the `docs/` folder is the complete
specification, split into three phases:

| Phase | What it delivers |
| --- | --- |
| **1 — Proof of Concept** | Repo skeleton, theme system, the standalone screen gallery, SSH server |
| **2 — Single Player (Alpha)** | Rules engine, match actor, clocks, bot opponents, persistence |
| **3 — Multiplayer (Beta)** | Matchmaking queue, friend challenges, spectating, archive + PGN |

## Commands

Go 1.26+, pure Go (`CGO_ENABLED=0`).

```bash
go build ./...                              # build
go vet ./...                                # vet
go test ./...                               # all tests
go test ./internal/sim -run 'TestPerft'     # single test
```

Preview the look without running the game — every screen, in every theme, from fixture data:

```bash
go run ./cmd/chess-gallery -list
go run ./cmd/chess-gallery -screen=board -theme=phosphor
go run ./cmd/chess-gallery -all
```

Run the game standalone (your SSH key is the account; data lands in gitignored `var/`):

```bash
go run ./cmd/dev-chess
ssh -p 2222 -o StrictHostKeyChecking=accept-new localhost
```

## Deploying

`main` deploys for real. Every push to `main` builds the `ghcr.io` image and redeploys the live
`play.ssharcade.dev` host. **Work on a task branch named after the doc you are implementing**, e.g.
`phase2/01-rules-engine-and-perft`.

## Fleet siblings

| Repo | What it is |
| --- | --- |
| `../ssh-arcadelobby` | The router. Owns the canonical bridge, identity, registry and durability docs |
| `../ssh-farm` | Idle Farmer. The worked example of the actor, store and shutdown patterns |
| `../ssh-moonminer` | Moon Miner. The worked example of the server, theme and dev-command patterns |
