package store

import (
	"context"
	"errors"
	"testing"
)

func finishedMatch(id, white, black, tc, moves, result string, endedAt int64) MatchRow {
	m := sampleMatch(id, white, black)
	m.TimeControl, m.Moves, m.Result, m.EndedAt = tc, moves, result, endedAt
	m.Termination = "checkmate"
	return m
}

func TestPlayerStats(t *testing.T) {
	ctx := context.Background()
	st, _ := openTemp(t)
	seedAccount(t, st, "me")
	seedAccount(t, st, "them")

	// No games: the account's first-seen time and nothing else.
	got, err := st.PlayerStats(ctx, "me")
	if err != nil {
		t.Fatal(err)
	}
	if got != (PlayerStats{FirstSeen: 1000}) {
		t.Fatalf("PlayerStats with no games = %+v, want only FirstSeen", got)
	}

	for _, m := range []MatchRow{
		// Blitz three times, rapid twice; the longest game is 7 plies = 4 moves.
		finishedMatch("a", "me", "", "blitz-3-2", "e2e4 e7e5", "1-0", 10),
		finishedMatch("b", "", "me", "blitz-3-2", "e2e4 e7e5 g1f3 b8c6 f1c4 f8c5 d2d3", "0-1", 20),
		finishedMatch("c", "me", "them", "blitz-3-2", "e2e4", "1/2-1/2", 30),
		finishedMatch("d", "me", "", "rapid-10-0", "e2e4 e7e5 g1f3", "1-0", 40),
		finishedMatch("e", "me", "", "rapid-10-0", "d2d4 d7d5", "0-1", 50),
		// Not games played: abandoned, and still running. A long abandoned game
		// must not become "longest".
		finishedMatch("f", "me", "", "bullet-1-0", "e2e4 e7e5 g1f3 b8c6 f1c4 f8c5 d2d3 d7d6 c2c3 g8f6", "*", 60),
		sampleMatch("g", "me", ""),
		// Someone else's.
		finishedMatch("h", "them", "", "untimed", "e2e4 e7e5 g1f3 b8c6 f1c4 f8c5", "1-0", 70),
	} {
		if err := st.CreateMatch(ctx, m); err != nil {
			t.Fatal(err)
		}
	}

	got, err = st.PlayerStats(ctx, "me")
	if err != nil {
		t.Fatal(err)
	}
	if got.Favourite != "blitz-3-2" || got.LongestMoves != 4 || got.FirstSeen != 1000 {
		t.Errorf("PlayerStats = %+v, want favourite blitz-3-2, longest 4 moves, first seen 1000", got)
	}

	// A tie goes to the time control played most recently.
	if err := st.CreateMatch(ctx, finishedMatch("i", "me", "", "rapid-10-0", "e2e4", "1-0", 80)); err != nil {
		t.Fatal(err)
	}
	if got, _ = st.PlayerStats(ctx, "me"); got.Favourite != "rapid-10-0" {
		t.Errorf("favourite after a 3-3 tie = %q, want the more recent rapid-10-0", got.Favourite)
	}

	if _, err := st.PlayerStats(ctx, "ghost"); !errors.Is(err, ErrNotFound) {
		t.Errorf("PlayerStats for an unknown account = %v, want ErrNotFound", err)
	}
	if _, err := st.PlayerStats(ctx, ""); !errors.Is(err, ErrInvalidKey) {
		t.Errorf("PlayerStats with an empty fingerprint = %v, want ErrInvalidKey", err)
	}
}
