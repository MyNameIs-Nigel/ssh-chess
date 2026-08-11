package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// TouchAccount records that fingerprint connected at now (unix seconds),
// creating the account row on first sight — trust on first use, as everywhere
// else on the arcade.
//
// handle is written once and never updated. It is a denormalised copy of
// handle.For(fingerprint), kept so archive and watch queries can name a player
// without recomputing; the generator is the source of truth, and it is a pure
// function of the fingerprint, so the two cannot drift unless the word lists
// change — which is exactly the change handle_test.go makes you notice.
func (st *Store) TouchAccount(ctx context.Context, fingerprint, publicKey, handle string, now int64) error {
	if fingerprint == "" {
		return ErrInvalidKey
	}
	_, err := st.db.ExecContext(ctx, `
		INSERT INTO accounts (fingerprint, public_key, handle, first_seen, last_seen)
		VALUES (?, ?, ?, ?, ?)
		ON CONFLICT (fingerprint) DO UPDATE SET
			last_seen  = excluded.last_seen,
			public_key = excluded.public_key`,
		fingerprint, publicKey, handle, now, now)
	if err != nil {
		return fmt.Errorf("store: touch account: %w", err)
	}
	return nil
}

// Handle returns the stored handle for a fingerprint.
func (st *Store) Handle(ctx context.Context, fingerprint string) (string, error) {
	if fingerprint == "" {
		return "", ErrInvalidKey
	}
	var h string
	err := st.db.QueryRowContext(ctx,
		`SELECT handle FROM accounts WHERE fingerprint = ?`, fingerprint).Scan(&h)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: read handle: %w", err)
	}
	return h, nil
}

// AppearancePreference is a player's literal stored appearance choice, one
// field per independent preference. A field is "" when the player never
// chose it, which is the common case for a fresh account and is not an
// error.
//
// Literals are not validated against the theme registries here — an
// identity retired in a future release must not orphan a row, so resolution
// (internal/server) is what falls back for a name it no longer recognises,
// the same path an account that never chose one takes.
type AppearancePreference struct {
	Chrome string
	Board  string
	Size   string
}

// SetAppearance writes chrome, board and size in one statement, so a rapid
// sequence of preference changes can never land as a mixed state where one
// field is newer than the others. It validates that the account exists, not
// that the literals name a registered theme — an unknown value stays
// writable for the same retirement-safe reason SetTheme documents below.
func (st *Store) SetAppearance(ctx context.Context, fingerprint string, p AppearancePreference) error {
	if fingerprint == "" {
		return ErrInvalidKey
	}
	res, err := st.db.ExecContext(ctx,
		`UPDATE accounts SET theme = ?, board_theme = ?, board_size = ? WHERE fingerprint = ?`,
		p.Chrome, p.Board, p.Size, fingerprint)
	if err != nil {
		return fmt.Errorf("store: set appearance: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: set appearance: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("store: set appearance: %w", ErrNotFound)
	}
	return nil
}

// Appearance returns a player's stored appearance preference. Each field
// reads "" for a column that is NULL — an account that predates this
// preference, or one that simply never chose a value for it.
func (st *Store) Appearance(ctx context.Context, fingerprint string) (AppearancePreference, error) {
	if fingerprint == "" {
		return AppearancePreference{}, ErrInvalidKey
	}
	var chrome, board, size sql.NullString
	err := st.db.QueryRowContext(ctx,
		`SELECT theme, board_theme, board_size FROM accounts WHERE fingerprint = ?`, fingerprint).
		Scan(&chrome, &board, &size)
	if errors.Is(err, sql.ErrNoRows) {
		return AppearancePreference{}, ErrNotFound
	}
	if err != nil {
		return AppearancePreference{}, fmt.Errorf("store: read appearance: %w", err)
	}
	return AppearancePreference{Chrome: chrome.String, Board: board.String, Size: size.String}, nil
}

// SetTheme records a player's chosen chrome theme by its literal name.
//
// Deprecated: use SetAppearance, which writes all three preferences
// atomically. Retained as a thin wrapper over the same accounts.theme column
// for callers not yet moved over; scheduled for removal in redesign/07.
func (st *Store) SetTheme(ctx context.Context, fingerprint, themeName string) error {
	if fingerprint == "" {
		return ErrInvalidKey
	}
	res, err := st.db.ExecContext(ctx,
		`UPDATE accounts SET theme = ? WHERE fingerprint = ?`, themeName, fingerprint)
	if err != nil {
		return fmt.Errorf("store: set theme: %w", err)
	}
	n, err := res.RowsAffected()
	if err != nil {
		return fmt.Errorf("store: set theme: %w", err)
	}
	if n == 0 {
		return fmt.Errorf("store: set theme: %w", ErrNotFound)
	}
	return nil
}

// Theme returns a player's chosen chrome theme name, or "" when they never
// chose one. An unset theme is not an error — it is the common case.
//
// Deprecated: use Appearance, which reads all three preferences atomically.
// Scheduled for removal in redesign/07.
func (st *Store) Theme(ctx context.Context, fingerprint string) (string, error) {
	if fingerprint == "" {
		return "", ErrInvalidKey
	}
	var name sql.NullString
	err := st.db.QueryRowContext(ctx,
		`SELECT theme FROM accounts WHERE fingerprint = ?`, fingerprint).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	if err != nil {
		return "", fmt.Errorf("store: read theme: %w", err)
	}
	return name.String, nil
}

// Record is a player's win/loss/draw tally over finished games.
type Record struct {
	Wins, Losses, Draws int
}

// Record counts a player's finished games. Unfinished and abandoned games
// (result '*') count for nothing, which is what makes an abandoned match
// harmless rather than a loss someone has to appeal.
func (st *Store) Record(ctx context.Context, fingerprint string) (Record, error) {
	if fingerprint == "" {
		return Record{}, ErrInvalidKey
	}
	var rec Record
	err := st.db.QueryRowContext(ctx, `
		SELECT
			COALESCE(SUM(CASE WHEN (white_fp = ?1 AND result = '1-0')
			                    OR (black_fp = ?1 AND result = '0-1') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN (white_fp = ?1 AND result = '0-1')
			                    OR (black_fp = ?1 AND result = '1-0') THEN 1 ELSE 0 END), 0),
			COALESCE(SUM(CASE WHEN result = '1/2-1/2' THEN 1 ELSE 0 END), 0)
		FROM matches
		WHERE (white_fp = ?1 OR black_fp = ?1) AND ended_at IS NOT NULL`,
		fingerprint).Scan(&rec.Wins, &rec.Losses, &rec.Draws)
	if err != nil {
		return Record{}, fmt.Errorf("store: read record: %w", err)
	}
	return rec, nil
}
