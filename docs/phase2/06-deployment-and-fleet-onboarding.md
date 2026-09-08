# Phase 2 · 06 — Deployment & Fleet Onboarding

**Phase:** 2 · **Depends on:** phase1/05, phase2/03, phase2/04 · **Blocks:** nothing ·
**Parallel-safe with:** phase2/05

## Goal

Put GAMBIT on `play.ssharcade.dev` as the arcade's third live game, replacing the `packetderby`
placeholder in the production registry.

Most of this is copy-work from the two games already deployed. The genuinely new part is
**shipping Stockfish**: a second binary inside a hardened, read-only, non-root container, which
brings a build decision, a portability trap and a licensing obligation with it.

## References

| File | What to take |
| --- | --- |
| `../ssh-moonminer/Dockerfile` | **Copy this shape wholesale** — three stages, alpine runtime, uid 65532 |
| `../ssh-moonminer/entrypoint.sh` | Host-key seeding from a read-only host mount into a **temp path**, the litestream restore, `exec litestream replicate`. No `mc`, no background seed-back, no AWS credential — removed 2026-09-08 |
| `../ssh-moonminer/etc/litestream.yml` | The env-expansion shape and 72 h retention |
| `../ssh-moonminer/.github/workflows/{ci.yml,release.yml}` | CI verbatim; release differs only in image name and service |
| `../ssh-arcadelobby/deploy/templates/game-release.yml.example` | The release template with `<GAME>` placeholders |
| `../ssh-arcadelobby/deploy/docker-compose.yml` | The game-service block — copy `moonminer`'s and the `farm` block's comment about `*_PROXY_KEYS_PATH` |
| `../ssh-arcadelobby/deploy/README.md` | Host runbook: deploying by hand, IAM, redeploying one service |
| `../ssh-arcadelobby/docs/04-deployment-and-cicd.md` | **Canonical.** "Adding a game touches the compose file and `games.toml`, never the router binary" |

## Deliverables

- `Dockerfile`, `entrypoint.sh`, `docker-compose.yml` (repo-local standalone)
- `.github/workflows/ci.yml`, `.github/workflows/release.yml`
- `LICENSES/STOCKFISH-GPL-3.0.txt` and a `NOTICE` describing the source offer
- **In `../ssh-arcadelobby`:** the `chess` service in `deploy/docker-compose.yml`, the
  `chess-data` volume, the `deploy/games.toml` swap

## Spec

### The Stockfish build stage

Three things to get right, each of which fails in a different way:

**Build from pinned source.** Do not assume an Alpine package exists — verify before relying on
one, and prefer source so the version is pinned and reproducible:

```dockerfile
# ---- stockfish ----
FROM alpine:3.22 AS stockfish
ARG SF_VERSION=sf_17.1
RUN apk add --no-cache build-base git
RUN git clone --depth 1 --branch ${SF_VERSION} https://github.com/official-stockfish/Stockfish.git /sf
WORKDIR /sf/src
# ARCH=x86-64 is deliberate. See the note below — do NOT use x86-64-avx2/bmi2.
RUN make -j"$(nproc)" profile-build ARCH=x86-64 && strip stockfish
```

**Use `ARCH=x86-64`, not `x86-64-avx2` or `x86-64-bmi2`.** The tuned targets are meaningfully
faster and will `SIGILL` on any EC2 instance type whose CPU lacks the instructions. The fleet runs
on one host today, but the failure mode — a crash the moment a bot is asked to move, on some
instance types and not others — is expensive to diagnose and cheap to avoid. The baseline build is
far stronger than any of the six levels needs.

**Confirm the NNUE net is embedded.** Modern Stockfish builds fetch and embed their evaluation
network at build time; a binary that expects an external `.nnue` file will not find one on a
read-only root filesystem. Verify in the build stage:

```dockerfile
RUN ./stockfish bench 2>&1 | tail -5   # fails loudly here rather than in production
```

Copy it into the runtime stage at `/usr/local/bin/stockfish`, owned by root and mode `0755`.
Executing from a read-only path is fine; `cap_drop: ALL` and `no-new-privileges` do not prevent
`fork`/`exec`.

### Licensing

Stockfish is **GPL-3.0**. GAMBIT talks to it as a separate process over UCI, which is the
arms-length arrangement every chess GUI uses and which leaves this repo's own licence unaffected.
But the published `ghcr.io` image *distributes* Stockfish, so the image must carry:

- Stockfish's full `LICENSE` at `/usr/share/licenses/stockfish/LICENSE`.
- A `NOTICE` naming the exact version and commit and offering the corresponding source — the
  upstream tag URL satisfies this.

Add both in the Dockerfile, not as an afterthought in a README. `ssh-chess`'s own code is not
GPL-derived: it must not link, vendor or copy Stockfish source, and `internal/bot/uci` must
communicate only over stdin/stdout.

### Dockerfile shape

Four stages: `build` (Go), `stockfish` (above), `litestream`, and the `alpine:3.22` runtime. (The `mc` stage was removed on 2026-09-08 along with the static AWS credential it needed.)
Runtime mirrors moonminer's exactly:

```dockerfile
ENV CHESS_LISTEN_PORT=2222 \
    CHESS_HOST_KEY_PATH=/var/lib/chess/ssh_host_key \
    CHESS_DB_PATH=/var/lib/chess/chess.db \
    CHESS_STOCKFISH_PATH=/usr/local/bin/stockfish \
    HOME=/tmp
EXPOSE 2222
VOLUME ["/var/lib/chess"]
USER nonroot:nonroot
ENTRYPOINT ["/entrypoint.sh"]
```

`HOME=/tmp` is retained for any future tool on a read-only rootfs, though nothing needs it now (`mc` used to fail silently saving its
config otherwise). `entrypoint.sh` is moonminer's with the paths swapped — including the temp-path
host-key restore, whose comment explains that a bare `>` redirect creates a 0-byte file that fools
the app's key-exists check and crashes with "ssh: no key found".

### Compose service

Add to `../ssh-arcadelobby/deploy/docker-compose.yml`, copying the `moonminer` block:

```yaml
  chess:
    image: ghcr.io/mynameis-nigel/ssh-chess:latest
    # NO ports: — private network only; the router is the only way in.
    environment:
      CHESS_LISTEN_PORT: "2222"
      CHESS_DB_PATH: /var/lib/chess/chess.db
      CHESS_HOST_KEY_PATH: /var/lib/chess/ssh_host_key
      CHESS_PROXY_KEYS_PATH: /etc/chess/proxy_keys   # ← omitting this breaks identity
      CHESS_RATE_LIMIT_PER_SECOND: "50"
      CHESS_MAX_ENGINES: "4"
      CHESS_ENGINE_HASH_MB: "16"
      LITESTREAM_REPLICA_URL: s3://ssharcade-snoigel-data/chess/db
      LITESTREAM_S3_REGION: us-east-1
      CHESS_HOST_KEY_SOURCE: /etc/chess/hostkey/ssh_host_key
    volumes:
      - chess-data:/var/lib/chess
      - ./private/keys/chess:/etc/chess/hostkey:ro
      - ./proxy_keys:/etc/chess/proxy_keys:ro
    networks: [ssharcade]
    restart: unless-stopped
    stop_grace_period: 45s
    read_only: true
    tmpfs:
      - /tmp
    cap_drop:
      - ALL
    security_opt:
      - no-new-privileges:true
    mem_limit: 512m     # NOT 256m — see below
    cpus: 1.0
```

Plus `chess-data: {}` under the top-level `volumes:`.

Two deviations from the sibling services, both deliberate:

- **`mem_limit: 512m`.** Four Stockfish processes at 16 MB hash each, plus process overhead, plus
  the Go runtime, does not fit in 256 m. If the limit must stay at 256 m, drop `CHESS_MAX_ENGINES`
  to 2 — but raising the limit is the better trade on a host with headroom.
- **`stop_grace_period: 45s`** is inherited and is correct: it sits above the app's internal 30 s
  flush budget, and matches now have engine processes to reap as well.

Carry over the `farm` block's comment verbatim in spirit: **omitting `CHESS_PROXY_KEYS_PATH`
collapses every player onto one identity.** It is the single most important variable not to forget.

### Production registry swap

Replace the `packetderby` block in `../ssh-arcadelobby/deploy/games.toml`:

```toml
[[games]]
id      = "chess"
name    = "GAMBIT"
tagline = "Bots or humans. Real clocks."
descriptors = ["chess", "strategy", "multiplayer"]
addr    = "chess:2222"
host_key = ""
order   = 30
# version: live-detected from the SSH banner, same as farm and moonminer above.
```

**The file currently has no trailing newline** (it ends mid-line at `version = "1.0.0"`), so a
naive append concatenates onto that line. Rewrite the block rather than appending, and leave the
file with a trailing newline.

Drop the `version` key entirely — GAMBIT has live detection from its first commit, and
`../ssh-arcadelobby/docs/03-games-registry-and-health.md` says to leave it unset for any game
already wired for it. This also
retires the last static `version` in the fleet's registry.

Note that the router hot-reloads `games.toml` on mtime change, so the swap takes effect within one
probe cycle (~15 s) with no router restart. GAMBIT is channel `alpha` (`1.x.y`), so the lobby will
show its one-time alpha-warning overlay before bridging — that is expected and correct until the
Phase 3 beta cutover.

### CI/CD

`ci.yml` is copied verbatim from `../ssh-moonminer/.github/workflows/ci.yml`: `go vet`, `go build`,
`go test -race`, on PRs and non-`main` pushes.

`release.yml` follows `../ssh-arcadelobby/deploy/templates/game-release.yml.example`: `test`, then
`publish` (buildx → ghcr, tags `latest` and `sha-<short>`), and stop. There is no `deploy` job.
Merging to `main` publishes an image; `docker compose pull chess && docker compose up -d chess`
in `/srv/ssharcade` is run by hand.

The Stockfish build stage makes image builds meaningfully slower. Add a buildx cache
(`cache-from`/`cache-to: type=gha`) so the stage is rebuilt only when `SF_VERSION` changes.

**Do not register a self-hosted runner for this repo.** The original version of this doc called
for one; that was reversed on 2026-09-04 and all four runners were removed. A self-hosted runner
cannot survive this repo going public — for `pull_request` events GitHub reads the workflow file
from the PR head, so a fork PR can retarget `runs-on:` at the `self-hosted` label and run its own
code on the production host. Deploys are manual until the OIDC + SSM path replaces them:
`../ssh-arcadelobby/deploy/README.md` § "Deploying by hand".

**`main` deploys for real.** Do not commit to `main`. Branch per doc.

### Fleet documentation to update

Not optional — these are how the next person finds out GAMBIT exists:

- `../ssh-arcadelobby/deploy/docker-compose.yml` header readiness block.
- `../ssh-arcadelobby/deploy/README.md` first-boot `docker compose ps` expectations.
- `../ssh-arcadelobby/README.md` and `docs/README.md` fleet tables.
- `../ssh-moonminer/docs/README.md` reference-projects table, if it enumerates the fleet.
- `../CLAUDE.md` workspace layout table — add the `ssh-chess/` row.
- `../TODO.md` — the repository-summary row and the per-doc status table.

## Acceptance criteria

- [ ] `docker build .` succeeds and the image is under ~120 MB.
- [ ] `docker run --rm <img> /usr/local/bin/stockfish bench` completes and reports a nodes/second
      figure — proves the binary runs and its net is embedded.
- [ ] The container runs as uid 65532 with a read-only root filesystem and still spawns Stockfish
      successfully — the check that `cap_drop: ALL` does not block `exec`.
- [ ] `docker run` with `LITESTREAM_REPLICA_URL` unset logs the dev-mode notice and serves.
- [ ] A local `docker compose up` of router + chess shows `● GAMBIT` in the lobby, bridges in, and
      a bot game is playable end to end.
- [ ] `docker compose stop chess` flips the entry to `○ OFFLINE` within one probe cycle plus
      damping; `start` brings it back.
- [ ] `docker compose stop chess` with a live match, then `start`, resumes that match at the right
      position with downtime credited (`phase2/04`).
- [ ] No chess port is reachable from the public internet — `nmap` the Elastic IP and see only 22.
- [ ] The published image contains Stockfish's `LICENSE` and the `NOTICE` with its version.
- [ ] `../ssh-arcadelobby` passes `go build ./... && go vet ./... && go test ./...` after the
      registry and compose edits, and `deploy/games.toml` ends with a newline.
- [ ] `rtk grep -rn 'packetderby' ../ssh-arcadelobby --include=*.toml` returns nothing.
- [x] ~~The `deploy` job runs on the self-hosted runner and completes.~~ Withdrawn 2026-09-04:
      there is no `deploy` job. Instead — merging to `main` publishes the image, and
      `docker compose pull chess && up -d chess` on the host serves it.

## Out of scope / handoffs

- Rotating the proxy key — `../ssh-arcadelobby/deploy/README.md` owns it.
- Host bootstrap, IAM policies, S3 bucket creation — already done for the fleet.
- The beta version bump (`2.0.0`) — Phase 3, once multiplayer ships.
- Operating the engine pool day to day — `runbooks/stockfish.md`.
