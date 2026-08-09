# Tests 03 — End-to-End, Durability & Restore

**Phase:** 3 · **Depends on:** phase2/06, phase3/02 · **Blocks:** nothing ·
**Parallel-safe with:** nothing (it is the last verification task)

## Goal

Prove the whole thing works over a real SSH connection, survives a restart, and can be restored
from S3 with nothing lost.

`tests/01` and `tests/02` test packages. This one tests **the deployed system**: a real listener, a
real SSH client, a real SQLite file, a real Litestream replica. It is the suite that answers "is
it safe to redeploy during a game?" — which, for a game with running clocks, is the question that
matters most.

## References

| File | What to take |
| --- | --- |
| `../ssh-moonminer/internal/server/server_test.go` | `testsession.Listen` harness; the raw-TCP banner assertion |
| `../ssh-farm/internal/server/integration_test.go` | Driving a session end to end over a real listener |
| `../ssh-farm/internal/game/game_test.go` | `TestShutdownFlushesAndKicksEveryone` — the redeploy-loses-nothing shape |
| `../ssh-farm/cmd/restore-check/` | The Litestream restore verifier |
| `../ssh-farm/scripts/restore-drill/` | The MinIO-backed drill |
| `../ssh-arcadelobby/docs/06-fleet-data-durability.md` | **Canonical.** The durability contract |

## Deliverables

- `internal/server/e2e_test.go` — real listener, real SSH clients
- `internal/server/identity_e2e_test.go` — proxied identity through a fake router
- `internal/store/restart_test.go` — restart and downtime-credit survival
- `cmd/restore-check/` — restore verification (created in `phase2/04`, exercised here)
- `scripts/restore-drill/` — MinIO drill script + README

## Spec

### The harness

`charm.land/wish/v2/testsession` for a real listener on an ephemeral port, and
`golang.org/x/crypto/ssh` as the client. Each test gets its own `t.TempDir()` with its own DB and
host key.

Build a two-client harness — the whole point of Phase 3 is two people — that connects two SSH
clients with different keys and drives both through the TUI by writing keystrokes and reading the
rendered frames.

Frame assertions must tolerate ANSI: strip with `ansi.Strip` and match on substrings, never on
exact bytes. A test that breaks when a border character changes will be deleted by the next person
rather than fixed.

### End-to-end scenarios

1. **Banner.** Raw TCP dial reads `SSH-2.0-<version>` — no handshake, exactly as
   `../ssh-moonminer/internal/server/server_test.go` does. This is what the arcade router's prober
   consumes, so it is a fleet contract, not an internal detail.
2. **Bot game, full.** Connect, navigate to setup, pick level 1 and a short time control, play to
   a terminal result, see the result screen, confirm the archive row exists.
3. **Two humans, full.** Two clients, hardcoded pairing, complete game, both see every move,
   result persists once with the correct orientation for each.
4. **Disconnect and reconnect.** Client A drops mid-game; client B sees the disconnect banner; A
   reconnects with the same key and lands directly on the board with the right position and a
   clock reflecting the elapsed time.
5. **Flag on an absent player.** A drops and never returns; their clock runs out; the match ends on
   time; B sees the result; the row persists.
6. **Spectator.** A third client watches, sees moves live, and cannot move — assert by sending
   every board keybinding and checking the position never changes.
7. **No PTY.** `ssh -T` prints the interactive-terminal message and exits **0**.
8. **Session caps.** Exceeding `CHESS_MAX_SESSIONS_PER_KEY` is refused with the expected message.

### Proxied identity

Stand up a fake router: generate a proxy keypair, write the public half to a file, point
`CHESS_PROXY_KEYS_PATH` at it, and connect using the proxy key with a username of
`<fp-hex64>.<slot>` plus an `ARCADE_PLAYER_KEY` env request.

Assert:

- Two different players through the same proxy key get **different handles and different
  archives** — the regression test for the worst possible identity bug.
- A malformed proxied username is refused with the proxied-identity message and **never** falls
  back to treating the proxy key as a player.
- A direct connection with the same player key resolves to the **same** account as the proxied
  one. This is what makes an arcade player and a direct-SSH player the same person, and it is
  asserted by playing a game one way and finding it in the archive the other way.
- Per-key session caps do not collapse: two proxied players are both admitted with
  `CHESS_MAX_SESSIONS_PER_KEY=1`.

### Restart and downtime

The redeploy-loses-nothing suite:

1. Start a match, play 10 moves, note the clocks.
2. `Manager.Shutdown` with a real context, then close the store.
3. Advance the injected clock by 45 s to simulate a deploy.
4. Reopen the store, run the reconcile, restart the manager.
5. Assert: position identical; move list identical; `turn_started_at` shifted forward by exactly
   45 s; the side to move has the **same remaining time** as before the shutdown.
6. Reconnect both clients and play on to a result.

Plus:

- Running the reconcile twice credits once.
- A match whose `last_seen_at` is older than `CHESS_MATCH_STALE_AFTER` is retired with
  `result = '*'` and `termination = 'abandoned'` rather than credited.
- SIGTERM during an active move flushes; a fresh process finds the move applied.
- A corrupt `moves` value marks the match `corrupt` and does **not** stop the process from serving
  other matches — assert by having a good match and a bad match in the same file.

### Restore drill

Against a local MinIO, mirroring `../ssh-farm/scripts/restore-drill/`:

1. Boot with `LITESTREAM_REPLICA_URL` pointed at MinIO.
2. Play games, including one left in progress.
3. Delete the local DB entirely.
4. `litestream restore`.
5. `cmd/restore-check`: `PRAGMA integrity_check`, then **replay every match's move list** and
   assert each produces a legal position.

That last step is the one that matters and the one a generic restore check would miss: a database
that restores but whose move lists no longer replay is not a successful restore. Because the move
list is the save, replay *is* the integrity check.

Document the drill in `scripts/restore-drill/README.md` with the exact commands, so it can be run
by hand against production's replica during an incident.

### CI

- Everything except the restore drill runs in CI with `go test -race ./...`.
- **CI has no Stockfish.** Every scenario must pass with `CHESS_STOCKFISH_PATH=""`, which also
  exercises the native fallback on the real path rather than only in unit tests.
- The restore drill needs MinIO and is run manually before a release; note that in the README and
  in `../TODO.md` rather than pretending it is automated.

## Acceptance criteria

- [ ] All eight end-to-end scenarios pass over a real listener.
- [ ] Two players through one proxy key get different accounts, handles and archives.
- [ ] A direct connection and a proxied connection with the same key resolve to the same account,
      proven by playing a game one way and finding it the other.
- [ ] A malformed proxied username never falls back to direct.
- [ ] The restart suite passes, with downtime credited to the second.
- [ ] Double reconcile credits once; a stale match is retired, not credited.
- [ ] A corrupt match row is isolated and the process still serves.
- [ ] The restore drill completes against MinIO and `cmd/restore-check` replays every match.
- [ ] `cmd/restore-check` **fails** on a deliberately truncated database — assert the negative,
      or the check proves nothing.
- [ ] The whole suite passes with `CHESS_STOCKFISH_PATH=""`.
- [ ] `go test -race ./...` passes in CI, 10 consecutive runs, no flakes.
- [ ] `scripts/restore-drill/README.md` is accurate enough to follow under pressure.

## Out of scope / handoffs

- Engine correctness — `tests/01`.
- Actor-level concurrency — `tests/02`.
- Load and capacity testing. If a capacity limit is discovered, record it in
  `runbooks/stockfish.md`.
- Testing the arcade router itself. Its own suite covers it; here the router is a fake that speaks
  the protocol.
