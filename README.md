# GAMBIT — chess over SSH

[![CI](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/ci.yml/badge.svg?branch=main)](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/ci.yml)
[![Release](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/release.yml/badge.svg?event=release)](https://github.com/MyNameIs-Nigel/ssh-chess/actions/workflows/release.yml)

```sh
ssh ssharcade.dev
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

**Alpha.** Bot play works end to end: six strengths, five time controls, server-authoritative
clocks, and a game you can walk away from and come back to. Human-vs-human is built for but not
switched on — the current lobby shows `MULTIPLAYER` locked.

**Phase 2.5 is next:** a documentation-first
[Tabbed Clubhouse redesign](docs/redesign/README.md) replaces the title/lobby row menu with boxed
controls, `PLAY | GAMES | PROFILE | HELP`, independent chrome/board appearance and scalable boards.
Its implementation PRs merge into the dedicated `redesign` branch. Phase 3 starts only after that
sequence lands.

See [`docs/README.md`](docs/README.md) — the `docs/` folder is the complete specification, split
into delivery phases:

| Phase | What it delivers | |
| --- | --- | --- |
| **1 — Proof of Concept** | Repo skeleton, theme system, the standalone screen gallery, SSH server | done |
| **2 — Single Player (Alpha)** | Rules engine, match actor, clocks, bot opponents, persistence | done |
| **2.5 — TUI Redesign** | Tabbed dashboard, boxed controls, composed appearance, scalable board | next |
| **3 — Multiplayer (Beta)** | Matchmaking queue, friend challenges, spectating, archive + PGN | downstream |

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

Preview the current Phase 2 look without running the game — every screen, in every theme, from
fixture data. The planned scenario-based redesign CLI is specified in
[`docs/redesign/03-gallery-and-responsive-prototypes.md`](docs/redesign/03-gallery-and-responsive-prototypes.md).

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

Bots fall back to a built-in native engine when Stockfish is absent, so `dev-chess` is playable
with nothing installed. To play against the real thing locally, point `CHESS_STOCKFISH_PATH` at a
Stockfish binary, or run the container, which ships one:

```bash
docker compose up --build          # host 22 -> container 2222
```

## Deploying

`main` publishes for real. Every push to `main` builds and pushes the `ghcr.io` image; it does
not deploy. Serving that image on `play.ssharcade.dev` is a manual
`docker compose pull chess && docker compose up -d chess`
(`../ssh-arcadelobby/deploy/README.md` § "Deploying by hand") — the self-hosted runners the fleet
deployed with were removed on 2026-09-04, ahead of these repos going public.

**Work on a task branch named after the doc you are implementing** — but note the separator is a
dash, not a slash: `phase2-01-rules-engine-and-perft`. Long-lived integration branches named
`phase1`/`phase2` occupy those ref paths, so git cannot also create `phase2/01-…` beneath them.
This is the one place ssh-chess's branch convention differs from its fleet siblings.

Redesign follows the same constraint: use `redesign-<nn>-<slug>` and open every task PR into the
long-lived `redesign` branch, never directly into `main`. See
[`docs/redesign/README.md`](docs/redesign/README.md) for the exact task branches and dependencies.

The image ships **Stockfish**, which is GPL-3.0. GAMBIT talks to it over UCI as a separate
process and is not itself GPL-derived, but the published image distributes it — see
[`NOTICE`](NOTICE) and [`LICENSES/`](LICENSES). Bumping the engine means updating the `NOTICE`
too; [`docs/runbooks/stockfish.md`](docs/runbooks/stockfish.md) has the checklist.

## Fleet siblings

| Repo | What it is |
| --- | --- |
| `../ssh-arcadelobby` | The router. Owns the canonical bridge, identity, registry and durability docs |
| `../ssh-farm` | Idle Farmer. The worked example of the actor, store and shutdown patterns |
| `../ssh-moonminer` | Moon Miner. The worked example of the server, theme and dev-command patterns |


## Licence

MIT — see [`LICENSE`](LICENSE).

GAMBIT's own code is MIT, but the published image also contains an unmodified
Stockfish build, which is GPL-3.0. That is an arms-length arrangement — separate
process, UCI over stdio, no linking or vendoring — and the obligations it does
carry (pinned version, full licence text, written source offer) are discharged in
[`NOTICE`](NOTICE) and [`LICENSES/`](LICENSES). Bumping the engine means updating
both.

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
