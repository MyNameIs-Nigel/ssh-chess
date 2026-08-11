package store

import (
	"context"
	"fmt"
)

// migrations are applied in order on startup. The schema version lives in
// SQLite's user_version pragma; each step runs inside a transaction together
// with its own version bump, so a crash mid-migration leaves the database at
// the previous version. Steps are forward-only, ordered, and never destructive
// to existing player data.
var migrations = []string{
	// v1: accounts by key fingerprint, matches by id.
	//
	// Three things about this schema are deliberate and worth defending
	// against a future "improvement":
	//
	//   - There is no state blob and no state_version, unlike both sibling
	//     games. The move list is the state. A clock column is not a reason to
	//     add one; the clock is three integers and belongs in the open.
	//   - There is no slot column. Chess parses the arcade router's proxied
	//     slot for protocol conformance and then discards it (phase1/01); a
	//     column would invite someone to key state on it.
	//   - turn_started_at and last_seen_at are unix MILLIseconds while
	//     started_at and ended_at are unix seconds. That split is the
	//     documented deviation in 01-multiplayer-first-architecture.md § Rule
	//     4: a 1+0 bullet game cannot be adjudicated at second resolution, but
	//     everything outside the clock stays in the fleet's units so the
	//     schema still reads like its siblings'.
	`CREATE TABLE accounts (
		fingerprint TEXT PRIMARY KEY,
		public_key  TEXT NOT NULL,
		handle      TEXT NOT NULL,
		theme       TEXT,
		first_seen  INTEGER NOT NULL,
		last_seen   INTEGER NOT NULL
	);

	CREATE TABLE matches (
		id              TEXT PRIMARY KEY,
		white_fp        TEXT REFERENCES accounts(fingerprint),
		black_fp        TEXT REFERENCES accounts(fingerprint),
		white_bot       INTEGER NOT NULL DEFAULT 0,
		black_bot       INTEGER NOT NULL DEFAULT 0,
		time_control    TEXT NOT NULL,
		moves           TEXT NOT NULL DEFAULT '',
		white_ms        INTEGER NOT NULL,
		black_ms        INTEGER NOT NULL,
		turn_started_at INTEGER NOT NULL,
		last_seen_at    INTEGER NOT NULL,
		private         INTEGER NOT NULL DEFAULT 0,
		started_at      INTEGER NOT NULL,
		ended_at        INTEGER,
		result          TEXT,
		termination     TEXT
	);

	CREATE INDEX idx_matches_white_active ON matches(white_fp) WHERE ended_at IS NULL;
	CREATE INDEX idx_matches_black_active ON matches(black_fp) WHERE ended_at IS NULL;
	CREATE INDEX idx_matches_white_done   ON matches(white_fp, ended_at DESC);
	CREATE INDEX idx_matches_black_done   ON matches(black_fp, ended_at DESC);
	CREATE INDEX idx_matches_live         ON matches(started_at) WHERE ended_at IS NULL;`,

	// v2 (redesign/02): independent board theme and board size preferences.
	//
	// accounts.theme stays exactly as it is and becomes the stored *chrome*
	// theme — renaming or copying it would be a needless risk to an existing
	// column for no behavioural gain. Both new columns are nullable and
	// deliberately not backfilled: NULL is meaningful (see internal/server's
	// resolution policy) rather than merely "unset", and a migration is the
	// wrong place to encode that policy — resolution already knows the
	// registries and can derive the right fallback at read time, including
	// preserving a retired literal without rewriting history.
	`ALTER TABLE accounts ADD COLUMN board_theme TEXT;
	ALTER TABLE accounts ADD COLUMN board_size  TEXT;`,
}

func (st *Store) migrate(ctx context.Context) error {
	var current int
	if err := st.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&current); err != nil {
		return fmt.Errorf("store: read schema version: %w", err)
	}
	if current > len(migrations) {
		return fmt.Errorf("store: database schema version %d is newer than supported %d", current, len(migrations))
	}

	for v := current; v < len(migrations); v++ {
		tx, err := st.db.BeginTx(ctx, nil)
		if err != nil {
			return fmt.Errorf("store: begin migration %d: %w", v+1, err)
		}
		if _, err := tx.ExecContext(ctx, migrations[v]); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: apply migration %d: %w", v+1, err)
		}
		if _, err := tx.ExecContext(ctx, fmt.Sprintf("PRAGMA user_version = %d", v+1)); err != nil {
			_ = tx.Rollback()
			return fmt.Errorf("store: bump schema version to %d: %w", v+1, err)
		}
		if err := tx.Commit(); err != nil {
			return fmt.Errorf("store: commit migration %d: %w", v+1, err)
		}
	}
	return nil
}

// SchemaVersion returns the database's current schema version.
func (st *Store) SchemaVersion(ctx context.Context) (int, error) {
	var v int
	if err := st.db.QueryRowContext(ctx, "PRAGMA user_version").Scan(&v); err != nil {
		return 0, fmt.Errorf("store: read schema version: %w", err)
	}
	return v, nil
}
