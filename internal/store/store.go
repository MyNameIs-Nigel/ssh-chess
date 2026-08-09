// Package store is the SQLite persistence layer. It owns all SQL in the
// project: a versioned, forward-only schema, accounts keyed by public-key
// fingerprint, and matches keyed by id.
//
// The schema is unusually small for a game, and that is the point. A match is
// its move list (docs/01-multiplayer-first-architecture.md): there is no
// serialised board, no encoded position blob and no state version to migrate,
// because the position is always rebuilt by replaying the UCI text through
// internal/sim. Resume, reconnect, spectator join, archive playback and PGN
// export are the same replay, so the storage layer has exactly one thing to
// keep safe.
//
// The clock is three integer columns in the open rather than part of a blob,
// for the same reason: an operator should be able to read a stuck game's clock
// with sqlite3 and understand it.
//
// Write serialisation: the pool is capped at a single connection, so this
// process never issues concurrent writes. Per-match mutation is additionally
// serialised by the match actor (internal/match), which is the sole writer of
// its row while it is live.
package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"

	_ "modernc.org/sqlite" // pure-Go, cgo-free driver (static builds)
)

// Errors the store returns for bad input or a missing row. They are sentinels
// so callers can branch without matching on message text.
var (
	// ErrInvalidKey means a fingerprint or match id failed validation at the
	// storage boundary.
	ErrInvalidKey = errors.New("store: invalid fingerprint or match id")
	// ErrNotFound means no row matched.
	ErrNotFound = errors.New("store: not found")
	// ErrAlreadyEnded means EndMatch was called on a finished match. It is an
	// error rather than a silent overwrite: two endings for one game means
	// something upstream lost track of the result.
	ErrAlreadyEnded = errors.New("store: match already ended")
)

// Store is the open database handle.
type Store struct {
	db *sql.DB
}

// Open opens (creating if needed) the database at path, applies pending
// migrations, and returns the store. The file and its directory get
// restrictive permissions: the database holds every player's games.
func Open(ctx context.Context, path string) (*Store, error) {
	dir := filepath.Dir(path)
	if dir != "." && dir != "" {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			return nil, fmt.Errorf("store: create db dir: %w", err)
		}
	}

	dsn := "file:" + url.PathEscape(path) +
		"?_pragma=busy_timeout(5000)" +
		"&_pragma=journal_mode(WAL)" +
		"&_pragma=synchronous(NORMAL)" +
		"&_pragma=foreign_keys(1)"
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("store: open: %w", err)
	}
	// A single connection serialises all reads and writes (see package doc).
	db.SetMaxOpenConns(1)

	st := &Store{db: db}
	if err := st.verifyWAL(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	if err := st.migrate(ctx); err != nil {
		_ = db.Close()
		return nil, err
	}
	// Best-effort permission tightening (chmod is advisory on Windows).
	_ = os.Chmod(path, 0o600)
	return st, nil
}

// Close closes the underlying database.
func (st *Store) Close() error { return st.db.Close() }

// verifyWAL hard-fails when the journal mode is not WAL. Litestream replicates
// by shipping WAL frames, so a database that quietly fell back to rollback
// journalling is a database that is not being backed up
// (../ssh-arcadelobby/docs/06-fleet-data-durability.md).
func (st *Store) verifyWAL(ctx context.Context) error {
	var mode string
	if err := st.db.QueryRowContext(ctx, "PRAGMA journal_mode").Scan(&mode); err != nil {
		return fmt.Errorf("store: read journal mode: %w", err)
	}
	if mode != "wal" {
		return fmt.Errorf("store: WAL mode required, database reports %q", mode)
	}
	return nil
}

// IntegrityCheck runs SQLite's own consistency check. cmd/restore-check calls
// it against a restored replica before trusting it.
func (st *Store) IntegrityCheck(ctx context.Context) error {
	var result string
	if err := st.db.QueryRowContext(ctx, "PRAGMA integrity_check").Scan(&result); err != nil {
		return fmt.Errorf("store: integrity check: %w", err)
	}
	if result != "ok" {
		return fmt.Errorf("store: integrity check failed: %s", result)
	}
	return nil
}
