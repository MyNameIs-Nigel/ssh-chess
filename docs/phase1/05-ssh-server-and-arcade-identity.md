# Phase 1 · 05 — SSH Server & Arcade Identity

**Phase:** 1 · **Depends on:** phase1/01, phase1/02 · **Blocks:** phase2/05, phase2/06 ·
**Parallel-safe with:** phase1/03, phase1/04

## Goal

Put GAMBIT on a port. By the end of this task you can `ssh` into it directly *and* reach it
through a locally-running arcade router, and in both cases the game knows who you are.

This is also where Phase 1 becomes a real proof of concept rather than a gallery: the last step
replaces the dead `packetderby` placeholder in the **dev** registries with a live `chess` entry,
so the local fleet menu shows `● GAMBIT` and bridging into it lands on the title screen.

## References

| File | What to take |
| --- | --- |
| `../ssh-moonminer/internal/server/server.go` | **Copy this shape wholesale** — `wish.NewServer` options, the middleware stack, `withVersion`, `SaveManager`-style interface seam, `teaHandler` |
| `../ssh-moonminer/internal/server/teaprogram.go` | **Copy verbatim** — the Windows PTY colour-profile forcing and `cursorDownWriter`, plus the `mouseModel` wrapper that sets `v.MouseMode` |
| `../ssh-moonminer/internal/server/{limits.go,pty.go,shutdown.go}` | Session caps, the PTY guard, the shutdown hook registry |
| `../ssh-moonminer/internal/identity/{identity.go,proxy.go,resolver.go}` | **Vendor these** — fingerprinting, `ParseProxiedUsername`, `Resolver` |
| `../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md` | **Canonical.** The protocol. Read the "What games must change" section and satisfy all four items |
| `../ssh-arcadelobby/docs/03-games-registry-and-health.md` | The registry schema and the live-version-detection contract |
| `../ssh-arcadelobby/games.local.toml` | The local-fleet registry format |
| `../scripts/dev-local-fleet.sh` | How the local fleet boots games |

## Deliverables

- `internal/identity/` — `identity.go`, `proxy.go`, `resolver.go`, `identity_test.go`,
  `resolver_test.go`
- `internal/server/` — `server.go`, `limits.go`, `pty.go`, `shutdown.go`, `teaprogram.go`,
  `server_test.go`
- `internal/tui/` — a minimal `Game` model rendering the title screen through
  `view.RenderTitle`, plus `NewErrScreen()`
- `internal/app/app.go` — wire steps 5 and 8 of the boot sequence
- **In `../ssh-arcadelobby` (separate repo, separate branch/PR):** `games.toml` and
  `games.local.toml` edits
- **In `../scripts/dev-local-fleet.sh`:** boot GAMBIT alongside the farm

## Spec

### Identity — vendor, do not invent

Copy `../ssh-moonminer/internal/identity/` essentially unchanged. The protocol is v1 and the
username wire format is `<64 lowercase hex chars>.<slot>` where the hex is
`sha256(playerPublicKey.Marshal())`.

The rules that matter, restated because getting one wrong is a security bug rather than a
correctness one:

- If the connecting key **exactly matches** a configured proxy key (`bytes.Equal` on `Marshal()`),
  the session is proxied and identity comes from the username. Otherwise it is direct and identity
  comes from the key itself.
- **Never fall back from proxied to direct** on a malformed username. That would collapse every
  arcade player onto the router's own key — one shared account for the entire internet. A parse
  failure is a hard error that writes `ProxiedIdentityMessage()` and exits.
- The player's authorized-keys line arrives in the `ARCADE_PLAYER_KEY` environment variable. Store
  it if present; never require it; ignore it on non-proxied connections.
- Both paths produce the same `SessionIdentity{Fingerprint, Slot}`. `Proxied` distinguishes them
  for logging only.

`CHESS_PROXY_KEYS_PATH` unset means direct-only, which is the dev default.

### The four game-side obligations

From `../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md`. Each needs a line in the code
saying which obligation it satisfies:

1. **Identity resolution** branches proxied vs direct — one function, above.
2. **Per-key session caps key on the resolved player fingerprint**, never the wire key. Keying on
   the wire key would give every arcade player a single shared bucket, so the second player through
   the router would be refused. `limits.go` takes the `*identity.Resolver` for exactly this.
3. **Per-IP rate limiting at the game only ever sees the router's private IP.** The router is the
   real public enforcement point. Keep the limiter for direct dev connections and set it generous
   in production compose (`phase2/06` sets `CHESS_RATE_LIMIT_PER_SECOND: "50"`).
4. **Listen only on the private Docker network.** No `ports:` on the chess service, ever.

### The server

```go
s, err := wish.NewServer(
	wish.WithAddress(cfg.ListenAddr()),
	wish.WithHostKeyPath(cfg.HostKeyPath),
	wish.WithIdleTimeout(cfg.IdleTimeout),
	withVersion(version.Version),
	wish.WithPublicKeyAuth(func(_ ssh.Context, key ssh.PublicKey) bool { return key != nil }),
	wish.WithMiddleware(
		bubbletea.MiddlewareWithProgramHandler(srv.newTeaProgram),
		srv.attachSession(),
		RequirePTY(),
		limits.Middleware(),
		ratelimiter.Middleware(rl),
		logging.Middleware(),
	),
)
```

**Middleware runs bottom-up**, so the effective inbound order is logging → rate limit → session
caps → PTY requirement → session attach → Bubble Tea. Any key is accepted; the key *is* the
account.

`withVersion` is a hand-rolled `ssh.Option` because wish has no wrapper:

```go
// withVersion embeds the fleet version in the SSH version-exchange banner (on the
// wire as "SSH-2.0-1.0.0"), so the arcade router's health-check prober reads it live
// on every probe cycle instead of a hand-maintained games.toml field — see
// ../../ssh-arcadelobby/docs/03-games-registry-and-health.md.
func withVersion(v string) ssh.Option {
	return func(srv *ssh.Server) error { srv.Version = v; return nil }
}
```

### `attachSession` in Phase 1

The middleware resolves identity, stashes it on the SSH context, and calls `next`. It does **not**
open a match — there is nothing to open yet. Its Phase 2 form (`phase2/02`) adds reconnect lookup
and match attachment; write it so that is an insertion, not a rewrite.

Failure messages are written with `\r\n` line endings and exit non-zero:

- proxied-identity error → `identity.ProxiedIdentityMessage()`
- any other resolve error → `Could not verify identity. Please try again.\r\n`

### The Phase 1 TUI model

A single Bubble Tea model that renders `view.RenderTitle` in the theme from `cfg.Theme`, handles
`q` / `ctrl+c` to quit, and shows the resolved handle placeholder. That is all. It exists to prove
the transport, the PTY, the theme and the identity all line up.

`view.TitleView` therefore gains a `Handle` field. Rendering it is not decoration: it is how a
player — and this task's acceptance test — can see that the bridge resolved their identity at all.
The placeholder is the first eight characters of the fingerprint until `phase2/04` builds
`internal/handle` and turns it into a real name.

Keep `Model = tea.Model` and `ProgramOption = tea.ProgramOption` aliases in `internal/tui` so
`internal/server` never imports bubbletea directly — the same trick both sibling games use.

**Copy `teaprogram.go` verbatim.** Its two fixes are non-obvious and load-bearing: wish's Windows
build does not force a colour profile for emulated PTYs (so every lipgloss style is stripped), and
Bubble Tea's diff renderer emits a bare `\n` for cursor-down which Windows consoles treat as
CR+LF (so partial updates smear left). Both are already solved in
`../ssh-moonminer/internal/server/teaprogram.go`; do not re-derive them.

### The dev registry swap

`packetderby` is a placeholder with no repo, no compose service and no listener — it has always
rendered `○ OFFLINE`. Replace it, in `../ssh-arcadelobby`, on its own branch.

`games.toml` (the dev default registry) — replace the `packetderby` block:

```toml
[[games]]
id      = "chess"
name    = "GAMBIT"
tagline = "Bots or humans. Real clocks."
descriptors = ["chess", "strategy", "multiplayer"]
addr    = "chess:22"
order   = 30
# version: live-detected from the SSH banner, not set here (see docs/03).
```

`games.local.toml` (the local fleet) — append:

```toml
[[games]]
id      = "chess"
name    = "GAMBIT"
tagline = "Bots or humans. Real clocks."
descriptors = ["chess", "strategy", "multiplayer"]
addr    = "127.0.0.1:2225"
order   = 30
# version: live-detected, same as the others above.
```

Constraints from `../ssh-arcadelobby/internal/registry/registry.go`: `id` must match
`^[a-z0-9-]{1,24}$`, `name` must be unique across entries, `addr` must parse via
`net.SplitHostPort`. Omit `version` entirely — it is a fallback for games without live detection,
and GAMBIT has live detection from its first commit.

**`../ssh-arcadelobby/deploy/games.toml` (production) is deliberately not touched here** — that
swap lands in `phase2/06` together with the compose service, so production never lists a game that
has no container. Note when editing it that the file has **no trailing newline**.

`../scripts/dev-local-fleet.sh` gains a GAMBIT build + launch on `:2225`, matching how it already
handles the farm.

## Acceptance criteria

- [ ] `go run ./cmd/dev-chess` then
      `ssh -p 2222 -o StrictHostKeyChecking=accept-new localhost` renders the title screen.
- [ ] Connecting without a PTY (`ssh -T`) prints the "needs an interactive terminal" message and
      exits **0**, not 1.
- [ ] A raw TCP dial to the listener reads a first line beginning `SSH-2.0-1.0.0` — test it
      exactly as `../ssh-moonminer/internal/server/server_test.go` does, without an SSH handshake.
- [ ] `resolver_test.go` covers: direct connection; proxied connection with a valid username;
      proxied with a malformed username (**hard error, no direct fallback**); proxied with an
      unknown-but-valid-looking key (treated as direct); `ARCADE_PLAYER_KEY` present and absent.
- [ ] Two concurrent proxied sessions for **different** players are both admitted with
      `CHESS_MAX_SESSIONS_PER_KEY=1` — the regression test for obligation 2.
- [ ] `./scripts/dev-local-fleet.sh` shows `● GAMBIT` in the lobby, and selecting it bridges to
      the title screen; stopping the chess process flips it to `○ OFFLINE` within one probe cycle.
- [ ] The `../ssh-arcadelobby` registry change is opened as a PR and **left unmerged** until it is
      wanted. Merging no longer restarts anything by itself (there is no deploy job since
      2026-09-04), but the router restart that drops every bridged session on the fleet is still
      what deploying it costs. The change is inert in production either way — the live router
      reads `deploy/games.toml`, which `phase2/06` owns — so there is no urgency.
- [ ] `rtk grep -rn 'packetderby' ../ssh-arcadelobby --include=*.toml` returns only
      `deploy/games.toml` (retired in `phase2/06`).
- [ ] `../ssh-arcadelobby` still passes `go build ./... && go vet ./... && go test ./...` after
      the registry edits. Note that `internal/lobby/lobby_test.go` and
      `internal/store/store_test.go` use `"derby"` / `"packetderby"` as arbitrary fixture ids —
      those are test-local strings, not registry references, and need no change.

## Out of scope / handoffs

- Match attachment and reconnect in `attachSession` — `phase2/02`.
- Production registry, compose service, Dockerfile, workflows — `phase2/06`.
- Real screens beyond the title — `phase2/05`.
- The shared-`proxyproto`-module question.
  `../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md` says to revisit vendoring
  at 4+ games and GAMBIT is the fourth. This task **still vendors**, deliberately, so a new game's
  schedule is not coupled to a fleet-wide refactor. Raise it as fleet work once GAMBIT is live —
  see `00-concept-and-scope.md`.

## Guest protocol v2 boundary

Chess remains key-only. A trusted proxy username beginning `guest.` returns
`GAMBIT requires an SSH key. Reconnect with a key to play.` with CRLF and a
nonzero session exit. This happens during identity resolution, before caps or
account/match setup. Malformed keyed proxy frames retain the existing refusal;
direct keyed usernames resembling guest tokens remain normal keyed identities.
There is deliberately no guest-enable switch. Session context values are scoped
to a shell channel instead of the shared SSH transport.

Regression tests exercise both token and malformed guest assertions through a
real SSH session backed by SQLite and check that accounts and matches stay empty.
The lobby supplies the separate UI/launch gate in the fleet guest-access plan.
