# Phase 2 · 04 — Store, Durability & Resume

**Phase:** 2 · **Depends on:** phase1/01 · **Blocks:** phase2/02, phase3/04 ·
**Parallel-safe with:** phase2/01

## Goal

Persist matches so that a disconnect, a restart or a redeploy costs a player nothing — not their
position, not their move list, and not the clock time the server was not running.

The schema is small because `01-multiplayer-first-architecture.md` already did the hard thinking:
**a match is its move list.** There is no serialised board, no encoded position blob, no state
version to migrate. A row holds the UCI moves, the clock, and who was playing; everything else is
a replay away.

Also here: `internal/handle`, which turns a key fingerprint into the stable public name a player
is known by.

## References

| File | What to take |
| --- | --- |
| `../ssh-farm/internal/store/store.go` | **Copy this shape wholesale** — the DSN, `SetMaxOpenConns(1)`, `verifyWAL`, the `store:` error prefix on every path, key validation at the boundary |
| `../ssh-farm/internal/store/migrations.go` | Append-only `[]string` with `PRAGMA user_version`, each step in a transaction *with* its version bump |
| `../ssh-farm/internal/store/store.go` (`GateRename`) | The check-and-mutate-in-one-transaction precedent, and `RowsAffected() == 0` treated as a real error |
| `../ssh-farm/internal/game/reconcile.go` | The idempotent, tolerant, run-once boot pass |
| `../ssh-farm/internal/moderation/generate.go` | `Generate(fingerprint)` and `Suffix(fingerprint)` — take these two functions, leave the rest |
| `../ssh-arcadelobby/docs/06-fleet-data-durability.md` | **Canonical.** Litestream + S3; the instance is disposable, the bucket is not |

## Deliverables

- `internal/store/` — `store.go`, `migrations.go`, `matches.go`, `accounts.go`, `store_test.go`
- `internal/handle/` — `handle.go`, `handle_test.go`
- `data/handles.toml` — adjective and noun word lists
- `internal/match/reconcile.go` — the boot pass
- `etc/litestream.yml`
- `cmd/restore-check/` — verifies a Litestream restore

## Spec

### Open

Identical to its siblings, for the same reasons:

```go
dsn := "file:" + url.PathEscape(path) +
	"?_pragma=busy_timeout(5000)" +
	"&_pragma=journal_mode(WAL)" +
	"&_pragma=synchronous(NORMAL)" +
	"&_pragma=foreign_keys(1)"
db, err := sql.Open("sqlite", dsn)
db.SetMaxOpenConns(1)
```

Then `verifyWAL` (hard-fail if the journal mode is not `wal` — Litestream requires it), then
`migrate`, then `os.Chmod(path, 0o600)`. Parent directory `0o700`. Driver import is blank:
`_ "modernc.org/sqlite"`.

Single connection means the process never issues concurrent writes, which is what makes the actor
model safe without any further locking discipline.

### Schema

Migration 1:

```sql
CREATE TABLE accounts (
	fingerprint TEXT PRIMARY KEY,
	public_key  TEXT NOT NULL,
	handle      TEXT NOT NULL,
	theme       TEXT,                                       -- player's chosen theme name; NULL = CHESS_THEME
	first_seen  INTEGER NOT NULL,
	last_seen   INTEGER NOT NULL
);

CREATE TABLE matches (
	id              TEXT PRIMARY KEY,
	white_fp        TEXT REFERENCES accounts(fingerprint),  -- NULL when a bot holds the seat
	black_fp        TEXT REFERENCES accounts(fingerprint),
	white_bot       INTEGER NOT NULL DEFAULT 0,             -- level 1-6, 0 = human
	black_bot       INTEGER NOT NULL DEFAULT 0,
	time_control    TEXT NOT NULL,                          -- id from data/timecontrols.toml
	moves           TEXT NOT NULL DEFAULT '',               -- space-separated UCI. The save.
	white_ms        INTEGER NOT NULL,                       -- remaining as of turn_started_at
	black_ms        INTEGER NOT NULL,
	turn_started_at INTEGER NOT NULL,                       -- unix MILLIseconds
	last_seen_at    INTEGER NOT NULL,                       -- unix MILLIseconds; the heartbeat
	private         INTEGER NOT NULL DEFAULT 0,
	started_at      INTEGER NOT NULL,                       -- unix seconds
	ended_at        INTEGER,                                -- unix seconds; NULL = in progress
	result          TEXT,                                   -- '1-0' | '0-1' | '1/2-1/2' | '*'
	termination     TEXT
);

CREATE INDEX idx_matches_white_active ON matches(white_fp) WHERE ended_at IS NULL;
CREATE INDEX idx_matches_black_active ON matches(black_fp) WHERE ended_at IS NULL;
CREATE INDEX idx_matches_white_done   ON matches(white_fp, ended_at DESC);
CREATE INDEX idx_matches_black_done   ON matches(black_fp, ended_at DESC);
CREATE INDEX idx_matches_live         ON matches(started_at) WHERE ended_at IS NULL;
```

Notes that will otherwise be rediscovered painfully:

- **`turn_started_at` and `last_seen_at` are milliseconds; `started_at` and `ended_at` are
  seconds.** This is the deliberate split from `01-multiplayer-first-architecture.md` § Rule 4.
  Every millisecond column carries a `-- unix MILLIseconds` comment, and every Go field is
  named `…Ms`.
- **No `slot` column anywhere.** Chess parses the proxied slot for protocol conformance and then
  discards it (`phase1/01`). A slot column would invite someone to key state on it.
- **No `state` blob and no `state_version`.** Both siblings have them; chess does not need them,
  because the move list *is* the state. Resist adding one "just for the clock" — the clock is
  three integer columns and belongs in the open.
- Partial indexes make the two hot queries (`ActiveFor` and the watchable list) index-only.
- **`accounts.theme` is nullable and validated at read time, not write time.** A player's chosen
  theme is stored as its literal name string, not an enum or a foreign key, so a theme retired in a
  future release does not orphan a row — `phase2/05`'s theme resolution falls back to `CHESS_THEME`
  for any name `theme.ByName` no longer recognises, the same way an unset row does.

### API

```go
func Open(ctx context.Context, path string) (*Store, error)
func (st *Store) Close() error

func (st *Store) TouchAccount(ctx context.Context, fingerprint, publicKey, handle string, now int64) error
func (st *Store) Handle(ctx context.Context, fingerprint string) (string, error)
func (st *Store) SetTheme(ctx context.Context, fingerprint, themeName string) error
func (st *Store) Theme(ctx context.Context, fingerprint string) (string, error)  // "" if unset

func (st *Store) CreateMatch(ctx context.Context, m MatchRow) error
func (st *Store) LoadMatch(ctx context.Context, id string) (MatchRow, error)
func (st *Store) SaveMatch(ctx context.Context, id string, moves string, whiteMs, blackMs,
	turnStartedAtMs, lastSeenAtMs int64) error
func (st *Store) EndMatch(ctx context.Context, id, result, termination string, endedAt int64) error

func (st *Store) ActiveFor(ctx context.Context, fingerprint string) (MatchRow, bool, error)
func (st *Store) LiveMatches(ctx context.Context) ([]MatchRow, error)      // watchable list
func (st *Store) InProgress(ctx context.Context) ([]MatchRow, error)       // boot reconcile
func (st *Store) ArchiveFor(ctx context.Context, fingerprint string, limit, offset int) ([]MatchRow, error)
func (st *Store) CountArchive(ctx context.Context, fingerprint string) (int, error)
func (st *Store) Record(ctx context.Context, fingerprint string) (Record, error)

func (st *Store) IntegrityCheck(ctx context.Context) error  // PRAGMA integrity_check
func (st *Store) SchemaVersion(ctx context.Context) (int, error)
```

Transaction pattern, error style and the `RowsAffected() == 0` rule are ssh-farm's; do not invent
variations. Every error is `fmt.Errorf("store: <op>: %w", err)`.

`SaveMatch` is the autosave path and is called every 10 s per live match. It is a single-row
update by primary key — cheap enough that batching would be premature.

### Handles

```go
package handle

func For(fingerprint string) string // "IRON BISHOP #7fq3"
func Name(fingerprint string) string
func Suffix(fingerprint string) string
```

Take `../ssh-farm/internal/moderation/generate.go` and nothing else. `sha256(fingerprint)`, then
`h[0] % len(adjectives)` and `h[1] % len(nouns)`, uppercased, from `data/handles.toml`. `Suffix`
is the last 5 characters of the base64 fingerprint — ~30 bits, so collisions are rare and harmless
because it disambiguates rather than identifies, and it makes impersonating another player's
displayed name pointless.

Handles are **deterministic and permanent**. The `accounts.handle` column is a denormalised copy
for querying, written once on first sight and never updated.

The word lists must be chosen so that **every** adjective × noun pair is inoffensive, since there
is no filter downstream — that is the whole point of not having player-chosen names. Test it
exhaustively (see acceptance criteria). Chess-flavoured words are welcome (`IRON BISHOP`,
`QUIET ROOK`, `NIGHT GAMBIT`) but not required.

### Resume

`match.Manager.Resume(ctx, id)`:

1. `LoadMatch`.
2. `sim.Replay(startPosition, row.Moves, timeControl)` — rebuild the position from the move list.
3. Restore the clock from `white_ms`, `black_ms`, `turn_started_at`.
4. Spawn the actor, rearm the flag timer.

If `Replay` fails, the row is corrupt. Log at error with the match id, mark the match
`result = '*'`, `termination = 'corrupt'`, and **do not crash** — one bad row must not stop the
process from serving everyone else. This is the same tolerance
`../ssh-farm/internal/game/reconcile.go` shows for undecodable blobs.

### The boot reconcile: crediting downtime

Runs once, after `store.Open` and before the listener starts.

```go
func Reconcile(ctx context.Context, st *store.Store, nowMs int64,
	staleAfter time.Duration, log *slog.Logger) error
```

For every row with `ended_at IS NULL`:

```
downtime = nowMs - last_seen_at
if downtime > staleAfter:      retire it — ended_at = last_seen_at/1000,
                               result = '*', termination = 'abandoned'
else:                          turn_started_at += downtime
                               last_seen_at     = nowMs
```

The player is credited exactly the wall time the process was not running, and not a millisecond
more. Time they spent disconnected while the server was up still counts against them, which is the
intended rule from `01-multiplayer-first-architecture.md`.

`*` is PGN's own marker for an unfinished game, so the archive and `phase3/04`'s exporter need no
special case for abandonment.

The pass is idempotent — running it twice in a row credits nothing the second time, because
`last_seen_at` was advanced. Test that directly.

### Durability

Follow `../ssh-arcadelobby/docs/06-fleet-data-durability.md`. `etc/litestream.yml` mirrors
`../ssh-moonminer/etc/litestream.yml` exactly, with `${CHESS_DB_PATH}` and a 72 h retention.
Production sets only `LITESTREAM_REPLICA_URL` and `LITESTREAM_S3_REGION` so the EC2 instance role
supplies credentials. Dev leaves `LITESTREAM_REPLICA_URL` unset, which skips replication entirely.

`cmd/restore-check/` restores from the replica into a temp path and runs `IntegrityCheck` plus a
`Replay` of every in-progress match — a restore that decodes to an illegal position is not a
restore.

## Acceptance criteria

- [ ] Migrations apply from an empty file and are idempotent on reopen; `SchemaVersion` reports 1.
- [ ] A `MatchRow` survives create → save → reopen → load with every field intact.
- [ ] `ActiveFor` returns a player's in-progress match whichever seat they hold, and returns
      `false` once it ends.
- [ ] `EndMatch` on an already-ended match is an error, not a silent overwrite.
- [ ] `SaveMatch` against a missing id returns an error (`RowsAffected() == 0`).
- [ ] Resume: play 20 moves, close the store, reopen, `Replay`, and assert the position, clock and
      SAN list are identical to before.
- [ ] Resume of a row whose `moves` contain an illegal move marks it `corrupt` and does not panic
      or abort the boot.
- [ ] Reconcile credits downtime to the millisecond against a synthetic clock; running it twice
      credits once; a match older than `staleAfter` is retired with `result = '*'`.
- [ ] `handle.For` is stable across processes and identical for the same fingerprint.
- [ ] `SetTheme` then reopen then `Theme` returns the same name; an account that never called
      `SetTheme` returns `""`, not an error.
- [ ] `SetTheme` with a name `theme.ByName` does not recognise still writes (the row is not itself
      validated — `phase2/05`'s resolution is where an unknown name falls back).
- [ ] **Every** adjective × noun pair in `data/handles.toml` is generated and asserted to be
      inoffensive against a small blocked-substring corpus in `testdata/`, matching how
      `../ssh-farm` tests `TestGenerateAllPairsPassFilter`.
- [ ] `go test -race ./internal/store/...` passes with concurrent readers and one writer.
- [ ] `cmd/restore-check` succeeds against a locally-seeded MinIO replica and fails loudly on a
      truncated database.

## Out of scope / handoffs

- The actor that calls this — `phase2/02`.
- The archive UI and PGN — `phase3/04`. This task provides `ArchiveFor` and `CountArchive`; it
  renders nothing.
- Ratings. There is no rating column and there is not going to be one
  (`00-concept-and-scope.md`).
- Custom names, rename gating, denylists, moderation. Designed away by generated handles; the port
  path is documented in `00-concept-and-scope.md` if that ever changes.
