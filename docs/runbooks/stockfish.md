# Runbook: The Stockfish Engine Pool

Operator guide for GAMBIT's bot engine in production.

**Assumptions.** You are on the `play.ssharcade.dev` host with `docker` access. The chess service
is `chess` in `/srv/ssharcade/docker-compose.yml`. Everything here is safe to run against a live
server unless a step says otherwise.

**The one thing to know first:** Stockfish is a *strength* dependency, not a *correctness* one. If
the engine is broken, missing, or slow, GAMBIT falls back to its built-in native bot and keeps
serving. Bots get weaker. Nothing breaks. So an engine problem is a next-morning issue, not a
page.

## Is the engine alive?

```bash
docker compose exec chess /usr/local/bin/stockfish bench 2>&1 | tail -5
```

A nodes/second figure means the binary runs and its evaluation network is embedded. `Bad file` or
`no such file` means the image was built wrong — rebuild with the `phase2/06` Dockerfile.

Check what the app thinks, at boot:

```bash
docker compose logs chess | grep -i stockfish
```

| Log line | Meaning |
| --- | --- |
| `stockfish ready engine="Stockfish 17.1" path=... max_engines=4` | Pool is live |
| `stockfish unavailable, all bots fall back to the native engine` | Degraded. Bots still work, weaker |
| `engine returned illegal move` | Serious — see below |
| `engine timeout, falling back to native` | Occasional is fine; frequent means overload |

## Symptom: bots feel weak / all levels feel the same

Almost always the pool is unavailable and everything is falling back to native. Check the boot log
above. Common causes:

1. **`CHESS_STOCKFISH_PATH` wrong or empty.** `docker compose exec chess env | grep CHESS_STOCK`.
2. **`CHESS_MAX_ENGINES=0`.** That disables the pool entirely; it is the documented kill switch.
3. **Binary built for the wrong architecture.** If `bench` dies with an illegal-instruction error,
   the image was built with `ARCH=x86-64-avx2` or similar on a CPU that lacks it. Rebuild with
   `ARCH=x86-64` — see `phase2/06`, which explains why the baseline target is deliberate.
4. **Missing C++ runtime.** If `bench` dies with a wall of
   `Error relocating /usr/local/bin/stockfish: _ZSt4cout: symbol not found`, the runtime stage
   lost its `libstdc++`. The engine is dynamically linked against it (Stockfish's `profile-build`
   silently ignores `EXTRALDFLAGS`, so `-static` cannot be made to stick), and the Dockerfile
   installs it for exactly this reason. This is a build regression, not a runtime fault — the
   game itself is static and will have started fine, so only the bots are affected.

## Symptom: moves are slow, `engine timeout` in the logs

The pool is saturated. Each bot move borrows an engine for the duration of its think.

```bash
docker compose logs chess --since 30m | grep -c 'engine timeout'
docker stats --no-stream chess
```

Options, in order of preference:

1. **Raise `CHESS_MAX_ENGINES`** (default 4) — only if memory allows. Budget roughly
   `CHESS_ENGINE_HASH_MB` + ~15 MB of overhead per engine, on top of the Go process.
2. **Raise `mem_limit`** on the chess service first if it is near its ceiling.
3. **Lower `CHESS_ENGINE_HASH_MB`** (default 16) — more concurrent engines for the same memory, at
   a small strength cost that nobody will notice below level 6.

Timeouts are self-healing: the move falls back to native and play continues. A steady trickle is
acceptable. A steady stream means capacity.

## Symptom: `engine returned illegal move`

The app validated the engine's `bestmove` against `internal/sim`, rejected it, killed that engine
and answered with the native bot. Working as designed — `internal/sim` is the sole authority on
legality (`01-multiplayer-first-architecture.md`).

Repeated occurrences mean a genuinely broken engine binary or a protocol bug. Capture the log line
(it includes the engine's raw output and the position), then pin the engine off:

```bash
docker compose exec chess sh -c 'echo $CHESS_STOCKFISH_PATH'
# set CHESS_MAX_ENGINES=0 in docker-compose.yml, then:
docker compose up -d chess
```

That forces native-only immediately. Games in progress survive the restart with downtime credited.

## Forcing native-only mode

Two ways, both taking effect on the next container start:

```yaml
CHESS_MAX_ENGINES: "0"        # preferred — keeps the path configured
# or
CHESS_STOCKFISH_PATH: ""      # unconfigures it entirely
```

```bash
cd /srv/ssharcade && docker compose up -d chess
```

Bots drop to the native negamax engine at each level's `native_depth`. Level 1 is unaffected — it
is native-only by design.

## Restarting the chess service safely

```bash
cd /srv/ssharcade
docker compose restart chess
```

Safe during live games. `stop_grace_period: 45s` sits above the app's 30 s flush budget, so every
match is written before exit, and the boot reconcile credits back the downtime so nobody is
flagged for the restart (`phase2/04`).

**One asymmetry worth remembering:** only the *chess process's* downtime is credited. If the
**router** restarts and chess does not, chess was up and the clock legitimately ran — the player
to move loses whatever the router deploy took. That is intentional (`phase3/02`); router deploys
are rare by design.

## Upgrading Stockfish

1. Bump `SF_VERSION` in the `Dockerfile` stockfish stage to a release tag.
2. Confirm the build still runs `bench` successfully in-stage — that is the gate that catches a
   missing evaluation network.
3. Keep `ARCH=x86-64`.
4. Update the `NOTICE` with the new version and source URL — the image ships GPL-3.0 software and
   the source offer must name what is actually inside it (`phase2/06`).
5. Merge to `main`; the release workflow builds and publishes. Then deploy it by hand —
   `../ssh-arcadelobby/deploy/README.md` § "Deploying by hand".

Expect a slower first build: the stockfish stage is cached by buildx and only rebuilds when
`SF_VERSION` changes.

**Do not "tidy" the stockfish stage's `apk add` line into `build-base`.** It looks like the
obvious simplification and it breaks the build in a way that reads as a Stockfish bug.
`build-base` pulls in `fortify-headers`, whose `stdio.h` declares `vsnprintf`
`__always_inline__`, and the `-flto` link then fails with *"inlining failed in call to
'always_inline' 'vsnprintf'"* pointing several frames deep into libstdc++'s `std::to_string`.
Neither `-U_FORTIFY_SOURCE` nor `-fno-lto` via `EXTRACXXFLAGS` gets round it. The Dockerfile
installs `g++ make musl-dev binutils` — build-base minus that one package — and says so at
length at the point it matters.

## What is deliberately not here

- **Analysis for players.** No eval bars, no hints, no post-game review
  (`00-concept-and-scope.md`). The pool has no API for it and should not grow one.
- **Pondering.** `go ponder` is never sent; it would hold an engine for the opponent's entire
  think.
- **Per-match engines.** Engines are acquired per *move*. A process held for a 10-minute game is
  ten minutes of resident memory doing nothing.
