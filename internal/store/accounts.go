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

// Flag is a stored on/off choice that can also be "never chosen": the third
// state is what lets a deployment's configured default apply to a player who has
// not touched the setting, rather than freezing whatever the default was the day
// they first connected.
type Flag uint8

// The three states of a Flag. The zero value is unset.
const (
	FlagUnset Flag = iota
	FlagOn
	FlagOff
)

// FlagOf is the Flag for a chosen value.
func FlagOf(on bool) Flag {
	if on {
		return FlagOn
	}
	return FlagOff
}

// Or resolves the flag: its value when chosen, def when not.
func (f Flag) Or(def bool) bool {
	switch f {
	case FlagOn:
		return true
	case FlagOff:
		return false
	}
	return def
}

// arg is the flag as a SQL argument: NULL, 1 or 0.
func (f Flag) arg() any {
	switch f {
	case FlagOn:
		return 1
	case FlagOff:
		return 0
	}
	return nil
}

func flagFrom(v sql.NullInt64) Flag {
	switch {
	case !v.Valid:
		return FlagUnset
	case v.Int64 != 0:
		return FlagOn
	}
	return FlagOff
}

// AppearancePreference is a player's literal stored appearance choice, one
// field per independent preference. A field is "" (or FlagUnset) when the
// player never chose it, which is the common case for a fresh account and is not
// an error.
//
// Literals are not validated against the theme registries here — an identity
// retired in a future release must not orphan a row, so resolution
// (internal/server) is what falls back for a name it no longer recognises, the
// same path an account that never chose one takes.
//
// There is no chrome field. The accounts.theme column still exists, because a
// column is never dropped, but nothing reads or writes it: Clubhouse is the one
// look, and v3 of the schema folded what players had stored there into board and
// plain.
type AppearancePreference struct {
	// Board is the palette name, Pieces the piece style, Size the board size.
	Board  string
	Pieces string
	Size   string
	// Labels is whether pixel pieces carry their SAN letter; Plain is plain
	// mode, the colour-free ASCII accessibility switch.
	Labels Flag
	Plain  Flag
}

// SetAppearance writes every appearance field in one statement, so a rapid
// sequence of preference changes can never land as a mixed state where one field
// is newer than the others. It validates that the account exists, not that the
// literals name a palette or style — an unknown value stays writable for the same
// retirement-safe reason AppearancePreference documents.
func (st *Store) SetAppearance(ctx context.Context, fingerprint string, p AppearancePreference) error {
	if fingerprint == "" {
		return ErrInvalidKey
	}
	res, err := st.db.ExecContext(ctx, `
		UPDATE accounts SET board_theme = ?, piece_style = ?, board_size = ?, piece_labels = ?, plain = ?
		WHERE fingerprint = ?`,
		nullString(p.Board), nullString(p.Pieces), nullString(p.Size), p.Labels.arg(), p.Plain.arg(), fingerprint)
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

// Appearance returns a player's stored appearance preference. Each field reads
// "" (or FlagUnset) for a column that is NULL — an account that predates this
// preference, or one that simply never chose a value for it.
func (st *Store) Appearance(ctx context.Context, fingerprint string) (AppearancePreference, error) {
	if fingerprint == "" {
		return AppearancePreference{}, ErrInvalidKey
	}
	var board, pieces, size sql.NullString
	var labels, plain sql.NullInt64
	err := st.db.QueryRowContext(ctx,
		`SELECT board_theme, piece_style, board_size, piece_labels, plain FROM accounts WHERE fingerprint = ?`,
		fingerprint).Scan(&board, &pieces, &size, &labels, &plain)
	if errors.Is(err, sql.ErrNoRows) {
		return AppearancePreference{}, ErrNotFound
	}
	if err != nil {
		return AppearancePreference{}, fmt.Errorf("store: read appearance: %w", err)
	}
	return AppearancePreference{
		Board: board.String, Pieces: pieces.String, Size: size.String,
		Labels: flagFrom(labels), Plain: flagFrom(plain),
	}, nil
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
