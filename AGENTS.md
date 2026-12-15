# Working on ssh-chess

GAMBIT is ssharcade's SSH chess game. The fleet configuration retains its menu entry and specifies zero replicas during the development pause. Local development supports playing bots, saved matches, clocks, and terminal rendering.

## Where to work

| Path | Responsibility |
| --- | --- |
| `cmd/ssh-chess/`, `internal/app/`, `internal/server/` | Bootstrap and SSH sessions |
| `internal/sim/`, `internal/match/` | Chess rules and replay, match lifecycle, and authoritative clocks |
| `internal/bot/` | Budgeted native bot search and match driver |
| `internal/store/`, `internal/identity/` | Durable match records and SSH identity |
| `internal/tui/`, `internal/tui/view/` | Interaction and rendering |
| `internal/tui/canvas/`, `internal/tui/theme/`, `internal/tui/component/` | The cell canvas every frame is painted on, colour tokens, and the controls, tabs, dialogs, header band and footer drawn onto it |
| `internal/tui/sprite/` | Pixel art as pure data and draw functions: the six piece bitmaps, square-state overlays, the 7-pixel font, the position thumbnail and the Play page's hero knight (no Bubble Tea) |
| `cmd/chess-gallery/` | Reproducible visual fixtures for boards, layouts, and dialogs |

Start with [the docs index](docs/README.md) and [the match architecture](docs/01-multiplayer-first-architecture.md). For anything visual read [the Clubhouse overhaul](docs/redesign-v2/README.md): every frame is drawn on a `canvas`, so never assemble a screen by joining styled strings. The phase documents describe design history and planned work. Check the current code before using them as a status tracker. Keep chess rules and authoritative time outside the TUI.

## Tools and verification

- Run `go build ./...`, `go vet ./...`, and `go test ./...` with the Go version in `go.mod`. Focus on `./internal/sim` for rules, `./internal/match` for lifecycle and clocks, and `./internal/tui/...` for input and layout.
- Use `go run ./cmd/chess-gallery -list` for deterministic board fixtures (`-screen sprites` is the piece sheet), and `go run ./cmd/dev-chess` for an interactive local session.
- Follow the [terminal capture guide](scripts/tui-tools/README.md) to capture the real SSH dashboard and Help, including the terminal RTT display. Use PNG for layout and GIF for transitions.
- Work on a branch and open a PR against `main`. The sibling `ssh-arcadelobby/deploy/docker-compose.yml` controls fleet activation. Review the current release workflow before any production release work.
- Merging to `main` deploys to **staging** (not production): after CI passes, `.github/workflows/staging.yml` builds the Dockerfile's `staging` target (no Litestream) for linux/arm64 and rolls it out with `scripts/deploy/remote-deploy-staging.sh` (no rollback). Keep `production` the last Dockerfile stage — release and CI builds name no target. `remote-deploy-staging.sh`, `test_deploy_staging.py` and `scripts/ci/check-staging-image.sh` are shared verbatim across the fleet.
