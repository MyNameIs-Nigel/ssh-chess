package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// MatchRow is one persisted match.
//
// Note what is not here: no board, no FEN, no position struct. Moves is the
// save (docs/01-multiplayer-first-architecture.md) and everything about the
// position is a sim.Replay away.
//
// Seats are either human (Fingerprint set, Bot 0) or bot (Fingerprint empty,
// Bot the level 1-6). The store does not enforce that pairing — internal/match
// owns seat semantics — but nothing should ever write both.
type MatchRow struct {
	ID          string
	WhiteFP     string // "" when a bot holds the seat
	BlackFP     string
	WhiteBot    int // level 1-6, 0 = human
	BlackBot    int
	TimeControl string // id from data/timecontrols.toml
	Moves       string // space-separated UCI. The save.

	// Clock columns. Milliseconds, per Rule 4's documented deviation.
	WhiteMs         int64
	BlackMs         int64
	TurnStartedAtMs int64
	LastSeenAtMs    int64 // heartbeat; bounds what a redeploy can cost a player

	Private bool

	// Lifecycle columns. Seconds, like the rest of the fleet.
	StartedAt   int64
	EndedAt     int64 // 0 while in progress
	Result      string
	Termination string
}

// Ended reports whether the match has finished.
func (m MatchRow) Ended() bool { return m.EndedAt != 0 }

const matchColumns = `id, white_fp, black_fp, white_bot, black_bot, time_control, moves,
	white_ms, black_ms, turn_started_at, last_seen_at, private,
	started_at, ended_at, result, termination`

// CreateMatch inserts a new match.
func (st *Store) CreateMatch(ctx context.Context, m MatchRow) error {
	const insertMatch = `INSERT INTO matches (id, white_fp, black_fp, white_bot, black_bot, time_control, moves,
		white_ms, black_ms, turn_started_at, last_seen_at, private,
		started_at, ended_at, result, termination)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	if m.ID == "" {
		return ErrInvalidKey
	}
	_, err := st.db.ExecContext(ctx, insertMatch,
		m.ID, nullString(m.WhiteFP), nullString(m.BlackFP), m.WhiteBot, m.BlackBot,
		m.TimeControl, m.Moves, m.WhiteMs, m.BlackMs, m.TurnStartedAtMs, m.LastSeenAtMs,
		boolInt(m.Private), m.StartedAt, nullInt(m.EndedAt), nullString(m.Result),
		nullString(m.Termination))
	if err != nil {
		return fmt.Errorf("store: create match: %w", err)
	}
	return nil
}

// LoadMatch reads one match by id.
func (st *Store) LoadMatch(ctx context.Context, id string) (MatchRow, error) {
	const selectMatchByID = `SELECT id, white_fp, black_fp, white_bot, black_bot, time_control, moves,
		white_ms, black_ms, turn_started_at, last_seen_at, private,
		started_at, ended_at, result, termination FROM matches WHERE id = ?`
	if id == "" {
		return MatchRow{}, ErrInvalidKey
	}
	row := st.db.QueryRowContext(ctx, selectMatchByID, id)
	m, err := scanMatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return MatchRow{}, ErrNotFound
	}
	if err != nil {
		return MatchRow{}, fmt.Errorf("store: load match: %w", err)
	}
	return m, nil
}

// SaveMatch is the autosave path: the move list plus the clock, by primary key.
//
// It is called every CHESS_AUTOSAVE_INTERVAL per live match, which is cheap
// enough that batching would be premature. Writing last_seen_at on every save
// is what makes the boot reconcile able to credit downtime precisely.
func (st *Store) SaveMatch(ctx context.Context, id, moves string,
	whiteMs, blackMs, turnStartedAtMs, lastSeenAtMs int64) error {
	if id == "" {
		return ErrInvalidKey
	}
	res, err := st.db.ExecContext(ctx, `
		UPDATE matches SET moves = ?, white_ms = ?, black_ms = ?,
			turn_started_at = ?, last_seen_at = ?
		WHERE id = ?`,
		moves, whiteMs, blackMs, turnStartedAtMs, lastSeenAtMs, id)
	if err != nil {
		return fmt.Errorf("store: save match: %w", err)
	}
	return requireOneRow(res, "save match")
}

// EndMatch records a final result. Ending an already-ended match is an error
// rather than a silent overwrite: two endings for one game means something
// upstream lost track of the result, and quietly taking the second one would
// hide it.
func (st *Store) EndMatch(ctx context.Context, id, result, termination string, endedAt int64) error {
	if id == "" {
		return ErrInvalidKey
	}
	tx, err := st.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("store: end match: %w", err)
	}
	defer func() { _ = tx.Rollback() }()

	var existing sql.NullInt64
	err = tx.QueryRowContext(ctx, `SELECT ended_at FROM matches WHERE id = ?`, id).Scan(&existing)
	if errors.Is(err, sql.ErrNoRows) {
		return fmt.Errorf("store: end match: %w", ErrNotFound)
	}
	if err != nil {
		return fmt.Errorf("store: end match: %w", err)
	}
	if existing.Valid {
		return fmt.Errorf("store: end match %s: %w", id, ErrAlreadyEnded)
	}

	res, err := tx.ExecContext(ctx,
		`UPDATE matches SET ended_at = ?, result = ?, termination = ? WHERE id = ?`,
		endedAt, result, termination, id)
	if err != nil {
		return fmt.Errorf("store: end match: %w", err)
	}
	if err := requireOneRow(res, "end match"); err != nil {
		return err
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("store: end match: %w", err)
	}
	return nil
}

// CreditDowntime shifts a match's turn start forward and restamps its
// heartbeat. It is the write half of the boot reconcile pass; the arithmetic
// lives in internal/match/reconcile.go where it can be read alongside the
// rule it implements.
func (st *Store) CreditDowntime(ctx context.Context, id string, turnStartedAtMs, lastSeenAtMs int64) error {
	if id == "" {
		return ErrInvalidKey
	}
	res, err := st.db.ExecContext(ctx,
		`UPDATE matches SET turn_started_at = ?, last_seen_at = ? WHERE id = ? AND ended_at IS NULL`,
		turnStartedAtMs, lastSeenAtMs, id)
	if err != nil {
		return fmt.Errorf("store: credit downtime: %w", err)
	}
	return requireOneRow(res, "credit downtime")
}

// ActiveFor returns a player's in-progress match, whichever seat they hold.
func (st *Store) ActiveFor(ctx context.Context, fingerprint string) (MatchRow, bool, error) {
	const selectActiveMatch = `SELECT id, white_fp, black_fp, white_bot, black_bot, time_control, moves,
		white_ms, black_ms, turn_started_at, last_seen_at, private,
		started_at, ended_at, result, termination FROM matches
		WHERE (white_fp = ?1 OR black_fp = ?1) AND ended_at IS NULL
		ORDER BY started_at DESC LIMIT 1`
	if fingerprint == "" {
		return MatchRow{}, false, ErrInvalidKey
	}
	row := st.db.QueryRowContext(ctx, selectActiveMatch, fingerprint)
	m, err := scanMatch(row)
	if errors.Is(err, sql.ErrNoRows) {
		return MatchRow{}, false, nil
	}
	if err != nil {
		return MatchRow{}, false, fmt.Errorf("store: active match: %w", err)
	}
	return m, true, nil
}

// LiveMatches is the watchable list: every public game still in progress.
func (st *Store) LiveMatches(ctx context.Context) ([]MatchRow, error) {
	return st.queryMatches(ctx, "live matches", `
		SELECT `+matchColumns+` FROM matches
		WHERE ended_at IS NULL AND private = 0
		ORDER BY started_at DESC`)
}

// InProgress is every unfinished match, private ones included. It is the boot
// reconcile's input, which is why it does not filter on privacy: a private
// game's clock needs crediting just as much as a public one's.
func (st *Store) InProgress(ctx context.Context) ([]MatchRow, error) {
	return st.queryMatches(ctx, "in-progress matches", `
		SELECT `+matchColumns+` FROM matches
		WHERE ended_at IS NULL
		ORDER BY started_at ASC`)
}

// ArchiveFor is a player's finished games, newest first.
func (st *Store) ArchiveFor(ctx context.Context, fingerprint string, limit, offset int) ([]MatchRow, error) {
	if fingerprint == "" {
		return nil, ErrInvalidKey
	}
	if limit <= 0 {
		limit = 20
	}
	if offset < 0 {
		offset = 0
	}
	return st.queryMatches(ctx, "archive", `
		SELECT `+matchColumns+` FROM matches
		WHERE (white_fp = ?1 OR black_fp = ?1) AND ended_at IS NOT NULL
		ORDER BY ended_at DESC LIMIT ?2 OFFSET ?3`, fingerprint, limit, offset)
}

// CountArchive is how many finished games a player has, for pagination.
func (st *Store) CountArchive(ctx context.Context, fingerprint string) (int, error) {
	if fingerprint == "" {
		return 0, ErrInvalidKey
	}
	var n int
	err := st.db.QueryRowContext(ctx, `
		SELECT COUNT(*) FROM matches
		WHERE (white_fp = ?1 OR black_fp = ?1) AND ended_at IS NOT NULL`,
		fingerprint).Scan(&n)
	if err != nil {
		return 0, fmt.Errorf("store: count archive: %w", err)
	}
	return n, nil
}

func (st *Store) queryMatches(ctx context.Context, op, query string, args ...any) ([]MatchRow, error) {
	rows, err := st.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("store: %s: %w", op, err)
	}
	defer rows.Close()

	var out []MatchRow
	for rows.Next() {
		m, err := scanMatch(rows)
		if err != nil {
			return nil, fmt.Errorf("store: %s: %w", op, err)
		}
		out = append(out, m)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("store: %s: %w", op, err)
	}
	return out, nil
}

// scanner is what QueryRow and Rows have in common.
type scanner interface{ Scan(dest ...any) error }

func scanMatch(s scanner) (MatchRow, error) {
	var (
		m           MatchRow
		whiteFP     sql.NullString
		blackFP     sql.NullString
		endedAt     sql.NullInt64
		result      sql.NullString
		termination sql.NullString
		private     int
	)
	err := s.Scan(&m.ID, &whiteFP, &blackFP, &m.WhiteBot, &m.BlackBot, &m.TimeControl,
		&m.Moves, &m.WhiteMs, &m.BlackMs, &m.TurnStartedAtMs, &m.LastSeenAtMs, &private,
		&m.StartedAt, &endedAt, &result, &termination)
	if err != nil {
		return MatchRow{}, err
	}
	m.WhiteFP = whiteFP.String
	m.BlackFP = blackFP.String
	m.EndedAt = endedAt.Int64
	m.Result = result.String
	m.Termination = termination.String
	m.Private = private != 0
	return m, nil
}

// requireOneRow turns "the UPDATE matched nothing" into a real error. A silent
// no-op write is the failure mode that loses a game without anyone noticing.
func requireOneRow(res sql.Result, op string) error {
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: %s: %w", op, err)
	}
	if n == 0 {
		return fmt.Errorf("store: %s: %w", op, ErrNotFound)
	}
	return nil
}

// nullString keeps an empty seat NULL rather than "", so the foreign key to
// accounts holds and the partial indexes stay small.
func nullString(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullInt(v int64) any {
	if v == 0 {
		return nil
	}
	return v
}

func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
