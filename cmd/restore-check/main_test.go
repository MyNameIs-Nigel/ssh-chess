package main

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

// seedDB writes a database that looks like a real restore: an account, two
// unfinished games and one finished one.
func seedDB(t *testing.T, moves ...string) string {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "chess.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	if err := st.TouchAccount(ctx, "fp", "ssh-ed25519 AAAA", "IRON BISHOP #7fq3", 1_700_000_000); err != nil {
		t.Fatalf("touch: %v", err)
	}
	for i, mv := range moves {
		row := store.MatchRow{
			ID:              string(rune('a' + i)),
			WhiteFP:         "fp",
			BlackBot:        3,
			TimeControl:     "blitz-3-2",
			Moves:           mv,
			WhiteMs:         170_000,
			BlackMs:         175_000,
			TurnStartedAtMs: 1_700_000_000_000,
			LastSeenAtMs:    1_700_000_010_000 + int64(i),
			StartedAt:       1_700_000_000,
		}
		if err := st.CreateMatch(ctx, row); err != nil {
			t.Fatalf("create %s: %v", row.ID, err)
		}
	}
	if err := st.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	return path
}

func TestRestoreCheckAcceptsAGoodDatabase(t *testing.T) {
	path := seedDB(t, "e2e4 e7e5 g1f3 b8c6", "d2d4 d7d5", "")
	if err := run(context.Background(), path); err != nil {
		t.Errorf("run on a healthy restore: %v", err)
	}
}

// TestRestoreCheckRejectsAnUndecodableMoveList is the reason this tool replays
// rather than only running integrity_check: SQLite is perfectly happy with a
// moves column that no longer describes a game.
func TestRestoreCheckRejectsAnUndecodableMoveList(t *testing.T) {
	path := seedDB(t, "e2e4 e7e5 e2e4")
	err := run(context.Background(), path)
	if err == nil {
		t.Fatal("a match whose move list will not replay must fail the check")
	}
	if !strings.Contains(err.Error(), "replay match") {
		t.Errorf("error = %v, want it to name the replay failure", err)
	}
}

func TestRestoreCheckRejectsATruncatedDatabase(t *testing.T) {
	path := seedDB(t, "e2e4 e7e5")

	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Size() < 2048 {
		t.Fatalf("seeded database is only %d bytes; nothing to truncate", info.Size())
	}
	// Lop off the tail, the way a half-finished restore would.
	if err := os.Truncate(path, info.Size()/2); err != nil {
		t.Fatalf("truncate: %v", err)
	}
	// A WAL alongside a truncated main file would let SQLite recover; a real
	// half-restore has neither.
	_ = os.Remove(path + "-wal")
	_ = os.Remove(path + "-shm")

	if err := run(context.Background(), path); err == nil {
		t.Error("a truncated database must fail loudly, not quietly pass")
	}
}

func TestRestoreCheckRejectsAMissingFile(t *testing.T) {
	// A path with no database is an empty database once SQLite creates it, so
	// what must fail here is a path that cannot be opened at all.
	dir := t.TempDir()
	if err := run(context.Background(), filepath.Join(dir, "no-such-dir", "x", "chess.db")); err == nil {
		// MkdirAll would create it; use a path blocked by a regular file.
		blocker := filepath.Join(dir, "blocker")
		if err := os.WriteFile(blocker, []byte("not a directory"), 0o600); err != nil {
			t.Fatalf("write blocker: %v", err)
		}
		if err := run(context.Background(), filepath.Join(blocker, "chess.db")); err == nil {
			t.Error("an unopenable path must fail")
		}
	}
}
