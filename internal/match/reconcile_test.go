package match

import (
	"context"
	"io"
	"log/slog"
	"path/filepath"
	"reflect"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

const (
	// A fixed "now" so every assertion below is exact arithmetic rather than
	// a tolerance around the wall clock. internal/sim never reads the clock
	// and neither does this pass; both take nowMs.
	nowMs   = int64(1_700_000_600_000)
	startMs = int64(1_700_000_000_000)
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func openStore(t *testing.T) (*store.Store, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "chess.db")
	st, err := store.Open(context.Background(), path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	return st, path
}

func seedMatch(t *testing.T, st *store.Store, m store.MatchRow) store.MatchRow {
	t.Helper()
	ctx := context.Background()
	if m.WhiteFP != "" {
		if err := st.TouchAccount(ctx, m.WhiteFP, "key", "HANDLE", m.StartedAt); err != nil {
			t.Fatalf("touch %s: %v", m.WhiteFP, err)
		}
	}
	if err := st.CreateMatch(ctx, m); err != nil {
		t.Fatalf("create %s: %v", m.ID, err)
	}
	return m
}

// turnHeldMs is how long the side to move had already been thinking when the
// process went down. Seeding it makes the credit assertion meaningful: the
// clock has to read the same before and after, not merely be non-zero.
const turnHeldMs = 20_000

func liveMatch(id string, lastSeenAtMs int64) store.MatchRow {
	return store.MatchRow{
		ID:              id,
		WhiteFP:         "fp-white",
		BlackBot:        3,
		TimeControl:     "blitz-3-2",
		Moves:           "e2e4 e7e5 g1f3",
		WhiteMs:         170_000,
		BlackMs:         175_000,
		TurnStartedAtMs: lastSeenAtMs - turnHeldMs,
		LastSeenAtMs:    lastSeenAtMs,
		StartedAt:       startMs / 1000,
	}
}

// remainingFor reads a row's clock the way the actor would.
func remainingFor(row store.MatchRow, atMs int64) (whiteMs, blackMs int64) {
	return sim.Remaining(sim.Clock{
		InitialMs:       180_000,
		IncrementMs:     2_000,
		WhiteMs:         row.WhiteMs,
		BlackMs:         row.BlackMs,
		TurnStartedAtMs: row.TurnStartedAtMs,
	}, sim.White, atMs)
}

// TestReconcileCreditsDowntimeExactly is the rule from
// 01-multiplayer-first-architecture.md: a player is credited the wall time the
// process was not running, and not a millisecond more.
func TestReconcileCreditsDowntimeExactly(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	// Last heartbeat 45.5 s before now: that is exactly the downtime.
	const downMs = 45_500
	before := seedMatch(t, st, liveMatch("m1", nowMs-downMs))

	// What the player saw the instant the process died.
	wasWhiteMs, _ := remainingFor(before, before.LastSeenAtMs)
	if wasWhiteMs != 170_000-turnHeldMs {
		t.Fatalf("precondition: white had %d ms, want %d", wasWhiteMs, 170_000-turnHeldMs)
	}

	stats, err := Reconcile(ctx, st, nowMs, 24*time.Hour, quiet)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if stats != (ReconcileStats{Scanned: 1, Credited: 1}) {
		t.Errorf("stats = %+v, want one scanned and one credited", stats)
	}

	got, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if want := before.TurnStartedAtMs + downMs; got.TurnStartedAtMs != want {
		t.Errorf("turn_started_at = %d, want %d (shifted by the downtime)", got.TurnStartedAtMs, want)
	}
	if got.LastSeenAtMs != nowMs {
		t.Errorf("last_seen_at = %d, want %d", got.LastSeenAtMs, nowMs)
	}

	// The credit is exact: the clock now reads what it read then, to the
	// millisecond. The player was charged nothing for the outage.
	nowWhiteMs, _ := remainingFor(got, nowMs)
	if nowWhiteMs != wasWhiteMs {
		t.Errorf("white has %d ms after the credit, want the %d ms they had when the process went down",
			nowWhiteMs, wasWhiteMs)
	}

	// But time they spend after we come back still counts against them.
	laterWhiteMs, _ := remainingFor(got, nowMs+5_000)
	if laterWhiteMs != wasWhiteMs-5_000 {
		t.Errorf("five seconds after the restart white has %d ms, want %d", laterWhiteMs, wasWhiteMs-5_000)
	}
}

func TestReconcileIsIdempotent(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	seedMatch(t, st, liveMatch("m1", nowMs-30_000))

	if _, err := Reconcile(ctx, st, nowMs, 24*time.Hour, quiet); err != nil {
		t.Fatalf("first pass: %v", err)
	}
	first, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}

	// Running again at the same instant must credit nothing, because the
	// first pass advanced last_seen_at to now.
	if _, err := Reconcile(ctx, st, nowMs, 24*time.Hour, quiet); err != nil {
		t.Fatalf("second pass: %v", err)
	}
	second, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if second != first {
		t.Errorf("a second reconcile changed the row\n got %+v\nwas %+v", second, first)
	}
}

func TestReconcileRetiresStaleMatches(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	lastSeen := nowMs - int64(25*time.Hour/time.Millisecond)
	seedMatch(t, st, liveMatch("stale", lastSeen))
	seedMatch(t, st, liveMatch("fresh", nowMs-1_000))

	stats, err := Reconcile(ctx, st, nowMs, 24*time.Hour, quiet)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if stats.Retired != 1 || stats.Credited != 1 {
		t.Errorf("stats = %+v, want one retired and one credited", stats)
	}

	stale, err := st.LoadMatch(ctx, "stale")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !stale.Ended() {
		t.Fatal("the stale match must be ended")
	}
	if stale.Result != "*" {
		t.Errorf("result = %q, want PGN's marker for an unfinished game", stale.Result)
	}
	if stale.Termination != TerminationAbandoned {
		t.Errorf("termination = %q, want %q", stale.Termination, TerminationAbandoned)
	}
	if want := lastSeen / 1000; stale.EndedAt != want {
		t.Errorf("ended_at = %d, want the last heartbeat %d — not when we noticed", stale.EndedAt, want)
	}

	if fresh, _ := st.LoadMatch(ctx, "fresh"); fresh.Ended() {
		t.Error("a match inside the staleness window must not be retired")
	}
}

// TestReconcileQuarantinesACorruptMoveList is the tolerance rule: one bad row
// must not stop the process from serving everyone else.
func TestReconcileQuarantinesACorruptMoveList(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)

	corrupt := liveMatch("corrupt", nowMs-1_000)
	corrupt.Moves = "e2e4 e7e5 e2e4" // the second e2e4 is not legal
	seedMatch(t, st, corrupt)
	seedMatch(t, st, liveMatch("healthy", nowMs-1_000))

	stats, err := Reconcile(ctx, st, nowMs, 24*time.Hour, quiet)
	if err != nil {
		t.Fatalf("reconcile must not fail because of one bad row: %v", err)
	}
	if stats.Corrupt != 1 || stats.Credited != 1 {
		t.Errorf("stats = %+v, want one corrupt and one credited", stats)
	}

	got, err := st.LoadMatch(ctx, "corrupt")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !got.Ended() || got.Result != "*" || got.Termination != TerminationCorrupt {
		t.Errorf("corrupt row = %+v, want ended with result '*' and termination %q",
			got, TerminationCorrupt)
	}
	if healthy, _ := st.LoadMatch(ctx, "healthy"); healthy.Ended() {
		t.Error("a healthy match must survive its neighbour being retired")
	}
}

func TestReconcileHandlesAClockThatWentBackwards(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	// A restored replica whose heartbeat is in the future, or an NTP step.
	before := seedMatch(t, st, liveMatch("m1", nowMs+60_000))

	if _, err := Reconcile(ctx, st, nowMs, 24*time.Hour, quiet); err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	got, err := st.LoadMatch(ctx, "m1")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if got.TurnStartedAtMs != before.TurnStartedAtMs {
		t.Errorf("turn_started_at = %d, want it unchanged at %d — nobody is credited for time that has not happened",
			got.TurnStartedAtMs, before.TurnStartedAtMs)
	}
}

func TestReconcileIgnoresFinishedMatches(t *testing.T) {
	ctx := context.Background()
	st, _ := openStore(t)
	seedMatch(t, st, liveMatch("done", nowMs-int64(48*time.Hour/time.Millisecond)))
	if err := st.EndMatch(ctx, "done", "1-0", "checkmate", startMs/1000); err != nil {
		t.Fatalf("end: %v", err)
	}

	stats, err := Reconcile(ctx, st, nowMs, 24*time.Hour, quiet)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if stats != (ReconcileStats{}) {
		t.Errorf("stats = %+v, want nothing scanned", stats)
	}
	got, _ := st.LoadMatch(ctx, "done")
	if got.Result != "1-0" {
		t.Errorf("a finished match was rewritten: %+v", got)
	}
}

func TestReconcileOnAnEmptyDatabase(t *testing.T) {
	st, _ := openStore(t)
	stats, err := Reconcile(context.Background(), st, nowMs, 24*time.Hour, quiet)
	if err != nil {
		t.Fatalf("reconcile: %v", err)
	}
	if stats != (ReconcileStats{}) {
		t.Errorf("stats = %+v, want zeroes", stats)
	}
}

// TestResumeRebuildsTheGameFromTheMoveList is the storage guarantee end to
// end: play twenty moves, close the database, reopen it, and rebuild the game
// from nothing but the persisted UCI text and three clock integers.
//
// This is the code path behind resume, reconnect, spectator join, archive
// playback and PGN export — all five are this function
// (docs/01-multiplayer-first-architecture.md, "the move list is the save").
func TestResumeRebuildsTheGameFromTheMoveList(t *testing.T) {
	ctx := context.Background()
	st, path := openStore(t)

	tc := sim.TimeControl{ID: "blitz-3-2", InitialMs: 180_000, IncrementMs: 2_000}
	before := sim.NewGame(tc, startMs)
	moveAt := startMs
	for i := 0; i < 20; i++ {
		moves := sim.LegalMoves(before.Position)
		if len(moves) == 0 {
			t.Fatalf("game ended after %d plies", i)
		}
		moveAt += 1_500 // each side thinks for a second and a half
		var err error
		if before, err = sim.Apply(before, moves[i%len(moves)], moveAt); err != nil {
			t.Fatalf("ply %d: %v", i+1, err)
		}
	}

	row := store.MatchRow{
		ID:              "resume-me",
		WhiteFP:         "fp-white",
		BlackBot:        3,
		TimeControl:     tc.ID,
		Moves:           sim.UCIList(before),
		WhiteMs:         before.Clock.WhiteMs,
		BlackMs:         before.Clock.BlackMs,
		TurnStartedAtMs: before.Clock.TurnStartedAtMs,
		LastSeenAtMs:    moveAt,
		StartedAt:       startMs / 1000,
	}
	seedMatch(t, st, row)

	// Close it completely: nothing survives in memory.
	if err := st.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	reopened, err := store.Open(ctx, path)
	if err != nil {
		t.Fatalf("reopen: %v", err)
	}
	defer func() { _ = reopened.Close() }()

	loaded, err := reopened.LoadMatch(ctx, "resume-me")
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	after, err := sim.Replay(sim.StartPosition(), loaded.Moves, tc)
	if err != nil {
		t.Fatalf("replay: %v", err)
	}
	after = after.WithClock(sim.Clock{
		InitialMs:       tc.InitialMs,
		IncrementMs:     tc.IncrementMs,
		WhiteMs:         loaded.WhiteMs,
		BlackMs:         loaded.BlackMs,
		TurnStartedAtMs: loaded.TurnStartedAtMs,
	})

	if after.Position != before.Position {
		t.Errorf("position\n got %s\nwant %s", sim.FEN(after.Position), sim.FEN(before.Position))
	}
	if after.Clock != before.Clock {
		t.Errorf("clock\n got %+v\nwant %+v", after.Clock, before.Clock)
	}
	if !reflect.DeepEqual(sim.SANList(after), sim.SANList(before)) {
		t.Errorf("SAN\n got %v\nwant %v", sim.SANList(after), sim.SANList(before))
	}
	if !reflect.DeepEqual(after.Moves, before.Moves) {
		t.Error("move lists differ after a round trip through the database")
	}
}
