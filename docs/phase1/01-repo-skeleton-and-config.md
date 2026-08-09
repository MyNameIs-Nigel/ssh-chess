# Phase 1 · 01 — Repo Skeleton & Config

**Phase:** 1 · **Depends on:** nothing · **Blocks:** every other doc ·
**Parallel-safe with:** phase1/02

## Goal

Stand up `ssh-chess` as a fleet-standard Go repo so that every later task drops into a shape it
already recognises. When this task is done the repo builds, vets, tests and boots — it just has
nothing to say yet. Someone who has worked in `ssh-farm` or `ssh-moonminer` should be able to open
this repo and find every file exactly where they expect.

Copy aggressively here. Config parsing, logging setup, the boot sequence and the two `cmd/` entry
points are solved problems in the sibling repos; the only interesting decisions are which env vars
chess needs that the others do not, and which fleet concepts chess deliberately drops.

## References

| File | What to take |
| --- | --- |
| `../ssh-moonminer/internal/config/config.go` | **Copy this shape wholesale** — struct, `Load()`, `envOr`/`envIntOr`/`envFloatOr`/`envDurationOr` helpers, parse-then-validate ordering, error message style |
| `../ssh-moonminer/internal/version/version.go` | The two-const file and its package doc explaining the fleet version scheme |
| `../ssh-moonminer/internal/log/log.go` | `New(level, format) *slog.Logger` |
| `../ssh-moonminer/internal/app/app.go` | The boot/shutdown sequence — **canonical**, mirror it step for step |
| `../ssh-moonminer/cmd/ssh-moonminer/main.go` | The six-line production entry point |
| `../ssh-moonminer/cmd/dev-moonminer/main.go` | The `setDefaultEnv` dev entry point and its package doc |
| `../ssh-moonminer/data/embed.go` | `//go:embed *.toml` in a root-level `data` package |
| `../ssh-moonminer/internal/content/content.go` | `Load(overrideDir)` and the `fs.FS` indirection that makes `CHESS_DATA_DIR` work |
| `../ssh-moonminer/.gitignore` | The four lines |

## Deliverables

- `go.mod` — module `github.com/mynameis-nigel/ssh-chess`, `go 1.26.4`
- `.gitignore`
- `internal/version/` — `version.go`
- `internal/log/` — `log.go`
- `internal/config/` — `config.go`, `config_test.go`
- `internal/content/` — `content.go`, `content_test.go`
- `data/` — `embed.go`, `timecontrols.toml`
- `internal/app/` — `app.go`
- `cmd/ssh-chess/` — `main.go`
- `cmd/dev-chess/` — `main.go`

## Spec

### `internal/version`

```go
const Version = "1.0.0"
const Channel = "alpha"
```

Carry over the package doc from `../ssh-moonminer/internal/version/version.go` verbatim in intent:
the fleet scheme is `<channel>.<major>.<minor>`, 1 = alpha and 2 = beta, and this constant becomes
the literal SSH version-exchange banner that the arcade router's prober reads live. Bumping it is
the only place a release changes — `games.toml` needs no edit.

Phase 3's beta cutover bumps this to `2.0.0` / `"beta"`.

### `internal/config`

One `Config` struct, `Load() (Config, error)`, `ListenAddr() string`. Parse every field, *then*
validate in a flat block, exactly as moonminer does.

| Env var | Field | Default | Validation |
| --- | --- | --- | --- |
| `CHESS_LISTEN_HOST` | `ListenHost` | `0.0.0.0` | — |
| `CHESS_LISTEN_PORT` | `ListenPort` | `22` | 1–65535 |
| `CHESS_HOST_KEY_PATH` | `HostKeyPath` | `var/ssh_host_key` | non-empty |
| `CHESS_IDLE_TIMEOUT` | `IdleTimeout` | `30m` | ≥ 0 |
| `CHESS_MAX_SESSIONS_PER_KEY` | `MaxSessionsPerKey` | `2` | ≥ 1 |
| `CHESS_MAX_CONNECTIONS` | `MaxConnections` | `100` | ≥ 1 |
| `CHESS_DEFAULT_SLOT` | `DefaultSlot` | `default` | survives `identity.SanitizeSlot` |
| `CHESS_LOG_LEVEL` | `LogLevel` | `info` | — |
| `CHESS_LOG_FORMAT` | `LogFormat` | `text` | `text` or `json` |
| `CHESS_RATE_LIMIT_PER_SECOND` | `RateLimitPerSecond` | `2` | > 0 |
| `CHESS_RATE_LIMIT_BURST` | `RateLimitBurst` | `5` | ≥ 1 |
| `CHESS_RATE_LIMIT_MAX_IPS` | `RateLimitMaxEntries` | `1000` | ≥ 1 |
| `CHESS_DB_PATH` | `DBPath` | `var/chess.db` | non-empty |
| `CHESS_AUTOSAVE_INTERVAL` | `AutosaveInterval` | `10s` | ≥ 1s |
| `CHESS_DATA_DIR` | `DataDir` | `""` | raw `os.Getenv` |
| `CHESS_PROXY_KEYS_PATH` | `ProxyKeysPath` | `""` | raw `os.Getenv` |
| `CHESS_THEME` | `Theme` | `phosphor` | must name a registered theme |
| `CHESS_DEV_MODE` | `DevMode` | unset = false | `os.Getenv(...) != ""` |
| `CHESS_MATCH_STALE_AFTER` | `MatchStaleAfter` | `24h` | ≥ 1m |
| `CHESS_STOCKFISH_PATH` | `StockfishPath` | `/usr/local/bin/stockfish` | — (missing binary is not fatal) |
| `CHESS_MAX_ENGINES` | `MaxEngines` | `4` | ≥ 0 (`0` disables Stockfish entirely) |
| `CHESS_ENGINE_HASH_MB` | `EngineHashMB` | `16` | ≥ 1 |
| `CHESS_ENGINE_THREADS` | `EngineThreads` | `1` | ≥ 1 |
| `CHESS_ENGINE_TIMEOUT` | `EngineTimeout` | `10s` | ≥ 1s |
| `CHESS_MAX_SPECTATORS` | `MaxSpectators` | `32` | ≥ 0 |

Fields for phases not yet built (`MaxSpectators`, the engine block) are parsed and validated from
Phase 1 so the config surface is stable and the compose file never needs a second edit. They are
simply unread until their phase lands.

**Two fleet concepts chess deliberately keeps but does not use as its siblings do:**

- **`CHESS_DEFAULT_SLOT`.** The proxied-identity wire format is `<fp-hex64>.<slot>` and parsing it
  is mandatory (`../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md`), so the field exists
  and is honoured. But chess has no per-slot saves — all state keys on the fingerprint alone.
  **Do not wire `Slot` into the match schema.** A doc comment on the field must say so.
- **No `CHESS_SESSION_POLICY`.** ssh-farm and Moon Miner arbitrate two sessions fighting over one
  save. Chess allows a player two concurrent sessions (`MaxSessionsPerKey = 2`) because browsing
  the archive while a game waits is reasonable; the contention that actually matters is two
  sessions holding the *same seat in the same match*, which `phase2/02` resolves with seat-level
  takeover. Account-level policy is the wrong altitude.

### `internal/content` and `data/`

`data/embed.go` is the whole embed surface:

```go
// Package data embeds game content TOML files for self-contained builds.
package data

import "embed"

//go:embed *.toml
var FS embed.FS
```

`content.Load(overrideDir string) (*Content, error)` swaps `data.FS` for `os.DirFS(overrideDir)`
when `CHESS_DATA_DIR` is set — that `fs.FS` indirection is the entire override mechanism, exactly
as in `../ssh-moonminer/internal/content/content.go`. Decode, then validate with
`fmt.Errorf("content: <what> must <constraint>")` messages.

Phase 1 ships one file. `phase2/03` adds `botlevels.toml`; `phase2/04` adds `handles.toml`.

```toml
# data/timecontrols.toml
# Presets offered on the lobby screen. `id` is stable and persisted in
# matches.time_control; `label` is display-only and may change freely.

[[timecontrol]]
id           = "bullet-1-0"
label        = "1+0 BULLET"
initial_ms   = 60000
increment_ms = 0
order        = 10

[[timecontrol]]
id           = "blitz-3-2"
label        = "3+2 BLITZ"
initial_ms   = 180000
increment_ms = 2000
order        = 20

[[timecontrol]]
id           = "blitz-5-3"
label        = "5+3 BLITZ"
initial_ms   = 300000
increment_ms = 3000
order        = 30

[[timecontrol]]
id           = "rapid-10-0"
label        = "10+0 RAPID"
initial_ms   = 600000
increment_ms = 0
order        = 40

[[timecontrol]]
id           = "untimed"
label        = "UNTIMED"
initial_ms   = 0
increment_ms = 0
untimed      = true
order        = 50
```

Validation: ids unique and non-empty, `order` unique, exactly one entry may set `untimed`, and
every non-untimed entry needs `initial_ms > 0`.

### `internal/app`

Mirror `../ssh-moonminer/internal/app/app.go` step for step. The Phase 1 sequence is a strict
subset — steps marked *(later)* are added by the doc named:

1. `config.Load()` — errors via the default `slog` (the logger does not exist yet).
2. `log.New(cfg.LogLevel, cfg.LogFormat)`, then `slog.SetDefault`.
3. `content.Load(cfg.DataDir)`.
4. `store.Open(ctx, cfg.DBPath)` + `defer st.Close()` — *(phase2/04)*.
5. `identity.LoadProxyKeys(cfg.ProxyKeysPath)` → `identity.NewResolver(...)` — *(phase1/05)*.
6. `match.NewManager(...)` + `server.RegisterShutdownHook(mgr.Shutdown)` — *(phase2/02)*.
7. `bot.NewPool(...)` + shutdown hook — *(phase2/03)*.
8. `server.New(cfg, logger, ...)` — *(phase1/05)*.
9. `signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)`.
10. Serve in a goroutine; a non-`ssh.ErrServerClosed` error logs and pushes `SIGTERM` to `done`.
11. If `cfg.DevMode`, `logger.Warn("dev mode enabled — never set CHESS_DEV_MODE in production")`.
12. Block on the signal; build a 30 s shutdown context; `RunShutdownHooks` **before**
    `srv.Shutdown` so matches flush while the listener is still up; log `"shutdown complete"`.

Every failure path is `logger.Error(...)` then `os.Exit(1)`.

### `cmd/ssh-chess` and `cmd/dev-chess`

Production is six lines calling `app.Run()`. Dev presets env then calls the *identical*
`app.Run()` — zero behavioural divergence in code is the point, so the boot path is provably the
same.

```go
func main() {
	setDefaultEnv("CHESS_LISTEN_PORT", "2222")
	setDefaultEnv("CHESS_DB_PATH", "var/dev/chess-dev.db")
	setDefaultEnv("CHESS_HOST_KEY_PATH", "var/dev/ssh_host_key")
	setDefaultEnv("CHESS_LOG_LEVEL", "debug")
	setDefaultEnv("CHESS_DEV_MODE", "1")
	setDefaultEnv("CHESS_IDLE_TIMEOUT", "8760h") // dev sessions shouldn't idle-kick

	app.Run()
}
```

### `.gitignore`

```
var/
*.db
ssh_host_key
bin/
```

## Acceptance criteria

- [ ] `go build ./...`, `go vet ./...` and `go test ./...` all pass from a clean checkout.
- [ ] `go run ./cmd/dev-chess` boots, logs `dev mode enabled`, and exits cleanly on SIGINT with
      `shutdown complete`.
- [ ] `config_test.go` covers, table-driven: every default; a bad value for each typed field
      producing an error that **names the env var**; `CHESS_MAX_ENGINES=0` accepted;
      `CHESS_LISTEN_PORT=70000` rejected; `CHESS_LOG_FORMAT=xml` rejected.
- [ ] `content_test.go` proves `CHESS_DATA_DIR` overrides the embedded TOML, and that a
      `timecontrols.toml` with duplicate ids, a duplicate `order`, two `untimed` entries, or a
      zero `initial_ms` on a timed entry each fail `Load` with a message naming the problem.
- [ ] `internal/config`'s `DefaultSlot` field carries a doc comment stating that chess parses the
      slot for protocol conformance but never keys state on it.
- [ ] Config is the only package that reads the process environment, enforced by a test that walks
      `internal/` and `cmd/` for `os.Getenv` / `os.Environ` calls. Assert on the *calls*, not on a
      `grep` for `CHESS_`: step 11's dev-mode warning names `CHESS_DEV_MODE` in its message text
      and `cmd/dev-chess` names every variable it seeds, so the prefix has legitimate uses outside
      `internal/config` while the reads do not. `ssh.Session.Environ` is unrelated — that is the
      client's environment arriving over the wire.
- [ ] `internal/version.Version` is `"1.0.0"` and `Channel` is `"alpha"`.

## Out of scope / handoffs

- The wish server, identity resolution and the version banner wiring — `phase1/05`.
- Anything visual — `phase1/02`.
- `internal/store`, `internal/match`, `internal/bot` — Phase 2. Leave the `app.Run()` steps for
  them commented as `// phase2/04: open the store` rather than stubbed with fake types.
- `Dockerfile`, workflows, compose — `phase2/06`.
