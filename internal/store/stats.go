package store

import (
	"context"
	"database/sql"
	"errors"
	"fmt"
)

// PlayerStats is what a Profile page says about a player beyond their record,
// read straight off the rows the store already keeps: nothing here is a counter
// of its own that could drift from the games it describes.
type PlayerStats struct {
	// FirstSeen is when the account was created, unix seconds.
	FirstSeen int64
	// Favourite is the id of the time control the player has finished the most
	// games in (ties go to the one played most recently), or "" with no games.
	Favourite string
	// LongestMoves is the longest finished game in full moves, 0 with no games.
	LongestMoves int
}

// finishedWhere selects a player's finished games with a result. An abandoned
// match ('*') is not a game played, which is the same line Record draws.
const finishedWhere = `(white_fp = ?1 OR black_fp = ?1) AND ended_at IS NOT NULL
	AND result IN ('1-0', '0-1', '1/2-1/2')`

// PlayerStats reads a player's stats. A player with no finished games gets the
// zero values for the last two, not an error.
func (st *Store) PlayerStats(ctx context.Context, fingerprint string) (PlayerStats, error) {
	const selectFavouriteTimeControl = `
		SELECT time_control FROM matches WHERE ` + finishedWhere + `
		GROUP BY time_control
		ORDER BY COUNT(*) DESC, MAX(ended_at) DESC, time_control
		LIMIT 1`
	const selectLongestGame = `
		SELECT COALESCE(MAX(CASE WHEN moves = '' THEN 0
			ELSE LENGTH(moves) - LENGTH(REPLACE(moves, ' ', '')) + 1 END), 0)
		FROM matches WHERE ` + finishedWhere
	if fingerprint == "" {
		return PlayerStats{}, ErrInvalidKey
	}
	var s PlayerStats
	err := st.db.QueryRowContext(ctx,
		`SELECT first_seen FROM accounts WHERE fingerprint = ?`, fingerprint).Scan(&s.FirstSeen)
	if errors.Is(err, sql.ErrNoRows) {
		return PlayerStats{}, ErrNotFound
	}
	if err != nil {
		return PlayerStats{}, fmt.Errorf("store: read first seen: %w", err)
	}

	err = st.db.QueryRowContext(ctx, selectFavouriteTimeControl, fingerprint).Scan(&s.Favourite)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return PlayerStats{}, fmt.Errorf("store: read favourite time control: %w", err)
	}

	// moves is a space-separated list of plies, so a game's length is its
	// spaces plus one, and its full moves half that, rounded up.
	var plies int
	err = st.db.QueryRowContext(ctx, selectLongestGame, fingerprint).Scan(&plies)
	if err != nil {
		return PlayerStats{}, fmt.Errorf("store: read longest game: %w", err)
	}
	s.LongestMoves = (plies + 1) / 2
	return s, nil
}
