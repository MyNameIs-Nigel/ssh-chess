// Command restore-check is the durability drills' verification step
// (../../etc/litestream.yml, ../../docs/phase2/04-store-durability-and-resume.md,
// and ssh-farm's scripts/restore-drill/ which the fleet reuses): given a
// restored ssh-chess SQLite file, it runs SQLite's own integrity_check and
// then replays every in-progress match's move list through internal/sim.
//
// The replay is the part that matters. A restore that produces a well-formed
// database is not necessarily a restore that produces playable games: because
// a match persists as its UCI move list and the position is always rebuilt by
// replaying it (docs/01-multiplayer-first-architecture.md), a truncated or
// corrupted moves column is a game that will never load again. A restore that
// decodes to an illegal position is not a restore.
//
// It also prints the newest heartbeat across live matches, so the calling
// drill script can compute an observed RPO against its own recorded
// kill/restore timestamps.
//
// It never writes to the database — a read-only verification tool, safe to run
// against a restore before deciding whether to serve it.
package main

import (
	"context"
	"flag"
	"fmt"
	"os"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

func main() {
	dbPath := flag.String("db", "", "path to the ssh-chess SQLite database to verify")
	flag.Parse()
	if *dbPath == "" {
		fmt.Fprintln(os.Stderr, "restore-check: -db is required")
		os.Exit(2)
	}
	if err := run(context.Background(), *dbPath); err != nil {
		fmt.Fprintf(os.Stderr, "restore-check: FAIL: %v\n", err)
		os.Exit(1)
	}
}

func run(ctx context.Context, dbPath string) error {
	st, err := store.Open(ctx, dbPath)
	if err != nil {
		return fmt.Errorf("open %s: %w", dbPath, err)
	}
	defer func() { _ = st.Close() }()

	version, err := st.SchemaVersion(ctx)
	if err != nil {
		return fmt.Errorf("schema version: %w", err)
	}
	fmt.Printf("schema: v%d\n", version)

	if err := st.IntegrityCheck(ctx); err != nil {
		return fmt.Errorf("integrity check: %w", err)
	}
	fmt.Println("integrity: ok")

	rows, err := st.InProgress(ctx)
	if err != nil {
		return fmt.Errorf("list in-progress matches: %w", err)
	}

	var (
		latestMs int64
		plies    int
	)
	for _, row := range rows {
		g, err := sim.Replay(sim.StartPosition(), row.Moves, sim.TimeControl{Untimed: true})
		if err != nil {
			return fmt.Errorf("replay match %s: %w", row.ID, err)
		}
		plies += g.Ply()
		if row.LastSeenAtMs > latestMs {
			latestMs = row.LastSeenAtMs
		}
	}

	fmt.Printf("matches: %d in progress, %d plies replayed ok\n", len(rows), plies)
	fmt.Printf("latest_heartbeat_ms: %d\n", latestMs)
	return nil
}
