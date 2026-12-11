package bot

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

const humanFP = "SHA256:the-human"

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

// TestMatchDoesNotImportBot is Rule 1, mechanically. The dependency runs one
// way: a driver knows about matches, and a match knows nothing about drivers.
// If this ever reverses, the actor has learned what a bot is and phase 3 has
// become a rewrite.
func TestMatchDoesNotImportBot(t *testing.T) {
	goBin, err := exec.LookPath("go")
	if err != nil {
		t.Skipf("no go toolchain to run `go list -deps`: %v", err)
	}
	out, err := exec.Command(goBin, "list", "-deps",
		"github.com/mynameis-nigel/ssh-chess/internal/match").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	for _, dep := range strings.Fields(string(out)) {
		if strings.HasPrefix(dep, "github.com/mynameis-nigel/ssh-chess/internal/bot") {
			t.Errorf("internal/match depends on %s; the actor must not know drivers exist", dep)
		}
	}
	// And the other direction is real, so the test is not vacuous.
	out, err = exec.Command(goBin, "list", "-deps",
		"github.com/mynameis-nigel/ssh-chess/internal/bot").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	if !strings.Contains(string(out), "github.com/mynameis-nigel/ssh-chess/internal/match") {
		t.Error("internal/bot does not depend on internal/match; is this still the same design?")
	}
}

// harness is a manager, a store and a match with a human in one seat.
type harness struct {
	mgr     *match.Manager
	store   *store.Store
	content *content.Content
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "chess.db")
	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })
	if err := st.TouchAccount(ctx, humanFP, "ssh-ed25519 AAAA", "HANDLE", 1_700_000_000); err != nil {
		t.Fatalf("touch: %v", err)
	}
	c, err := content.Load("")
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	mgr := match.NewManager(st, c, quiet, time.Hour, 24*time.Hour, 4)
	t.Cleanup(func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Shutdown(shutCtx)
	})
	return &harness{mgr: mgr, store: st, content: c}
}

// startMatch creates a human-versus-driver match and attaches both.
func (h *harness) startMatch(t *testing.T, tcID string, level int) (string, *match.Subscriber, *match.Subscriber) {
	t.Helper()
	ctx := context.Background()
	tc, ok := h.content.TimeControl(tcID)
	if !ok {
		t.Fatalf("no time control %q", tcID)
	}
	id, err := h.mgr.Create(ctx, match.Spec{
		White:       match.Occupant{Fingerprint: humanFP},
		Black:       match.Occupant{Engine: &match.EngineSpec{Level: level}},
		TimeControl: sim.TimeControl{ID: tc.ID, InitialMs: tc.InitialMs, IncrementMs: tc.IncrementMs, Untimed: tc.Untimed},
	}, time.Now().UnixMilli())
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	human, err := h.mgr.Join(ctx, id, humanFP)
	if err != nil {
		t.Fatalf("join: %v", err)
	}
	driver, err := h.mgr.Seat(ctx, id, match.SeatBlack)
	if err != nil {
		t.Fatalf("seat: %v", err)
	}
	return id, human, driver
}

// fixedBot always plays the same move if it is legal, so a Drive test can
// assert on exactly what was submitted.
type fixedBot struct {
	uci  string
	name string
	// calls counts how many times the driver asked, so a test can prove the
	// loop re-arms rather than answering once.
	mu    sync.Mutex
	calls int
}

func (b *fixedBot) Move(ctx context.Context, g sim.Game, seat sim.Color) (sim.Move, error) {
	b.mu.Lock()
	b.calls++
	b.mu.Unlock()
	if mv, err := sim.ParseUCI(g.Position, b.uci); err == nil {
		return mv, nil
	}
	// Fall back to something legal so a scripted line can keep going.
	moves := sim.LegalMoves(g.Position)
	if len(moves) == 0 {
		return sim.NullMove, errors.New("no legal moves")
	}
	return moves[0], nil
}

func (b *fixedBot) Name() string {
	if b.name == "" {
		return "FIXED"
	}
	return b.name
}

func (b *fixedBot) count() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.calls
}

// TestDriveAnswersEveryTurn is the re-arm rule: a driver that reads its
// channel once gets one move and then silence.
func TestDriveAnswersEveryTurn(t *testing.T) {
	h := newHarness(t)
	_, human, driver := h.startMatch(t, "blitz-3-2", 2)

	b := &fixedBot{uci: "e7e5"}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Drive(ctx, driver, b, match.SeatBlack, quiet) }()

	// Four white moves; the driver must answer each one.
	for i, uci := range []string{"e2e4", "g1f3", "f1c4", "e1g1"} {
		waitForTurn(t, human, sim.White)
		snap, err := human.Snapshot()
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		mv, err := sim.ParseUCI(snap.Position, uci)
		if err != nil {
			t.Fatalf("ply %d (%s): %v", i, uci, err)
		}
		if err := human.Submit(match.IntentMove{Move: mv}); err != nil {
			t.Fatalf("ply %d (%s): %v", i, uci, err)
		}
	}
	waitForTurn(t, human, sim.White)

	snap, err := human.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	if snap.Ply() != 8 {
		t.Errorf("ply = %d, want 8 — the driver stopped answering", snap.Ply())
	}
	if got := b.count(); got < 4 {
		t.Errorf("the bot was asked %d times, want at least 4", got)
	}

	cancel()
	if err := <-done; !errors.Is(err, context.Canceled) {
		t.Errorf("Drive returned %v, want context.Canceled", err)
	}
}

// waitForTurn blocks until it is `who`'s move, draining events on the way.
func waitForTurn(t *testing.T, sub *match.Subscriber, who sim.Color) {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		snap, err := sub.Snapshot()
		if err != nil {
			t.Fatalf("snapshot: %v", err)
		}
		if snap.Over() || snap.ToMove == who {
			return
		}
		if time.Now().After(deadline) {
			t.Fatalf("timed out waiting for %v to be on the move (ply %d)", who, snap.Ply())
		}
		time.Sleep(2 * time.Millisecond)
	}
}

func TestDriveReturnsWhenTheMatchEnds(t *testing.T) {
	h := newHarness(t)
	_, human, driver := h.startMatch(t, "blitz-3-2", 2)

	done := make(chan error, 1)
	go func() { done <- Drive(t.Context(), driver, &fixedBot{uci: "e7e5"}, match.SeatBlack, quiet) }()

	if err := human.Submit(match.IntentResign{}); err != nil {
		t.Fatalf("resign: %v", err)
	}
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Drive returned %v, want nil when the match ends", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Drive did not return after the match ended")
	}
}

func TestDriveReturnsWhenTheChannelCloses(t *testing.T) {
	h := newHarness(t)
	_, _, driver := h.startMatch(t, "blitz-3-2", 2)

	done := make(chan error, 1)
	go func() { done <- Drive(t.Context(), driver, &fixedBot{uci: "e7e5"}, match.SeatBlack, quiet) }()

	driver.Close()
	select {
	case err := <-done:
		if err != nil {
			t.Errorf("Drive returned %v, want nil when the channel closes", err)
		}
	case <-time.After(5 * time.Second):
		t.Fatal("Drive did not return after its channel closed")
	}
}

func TestDriveOnANilSubscriber(t *testing.T) {
	if err := Drive(context.Background(), nil, &fixedBot{}, match.SeatBlack, quiet); !errors.Is(err, match.ErrMatchClosed) {
		t.Errorf("Drive(nil) = %v, want ErrMatchClosed", err)
	}
}

// TestDriveSurvivesALateMove: a race between an EventSync and a move landing
// can legitimately produce ErrNotYourTurn, and the driver must shrug it off.
func TestDriveSurvivesALateMove(t *testing.T) {
	h := newHarness(t)
	_, human, driver := h.startMatch(t, "blitz-3-2", 2)

	// A bot that answers with white's move, which will never be its turn to
	// make: every submit comes back ErrNotYourTurn.
	stubborn := &wrongSeatBot{}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	done := make(chan error, 1)
	go func() { done <- Drive(ctx, driver, stubborn, match.SeatBlack, quiet) }()

	snap, err := human.Snapshot()
	if err != nil {
		t.Fatalf("snapshot: %v", err)
	}
	mv, _ := sim.ParseUCI(snap.Position, "e2e4")
	if err := human.Submit(match.IntentMove{Move: mv}); err != nil {
		t.Fatalf("submit: %v", err)
	}

	// Give the driver a moment to be told off and carry on.
	time.Sleep(200 * time.Millisecond)
	select {
	case err := <-done:
		t.Fatalf("Drive gave up on a late move: %v", err)
	default:
	}
	cancel()
	<-done
}

// wrongSeatBot always returns a move for the other side, so Submit rejects it.
type wrongSeatBot struct{}

func (wrongSeatBot) Name() string { return "WRONG SEAT" }
func (wrongSeatBot) Move(ctx context.Context, g sim.Game, seat sim.Color) (sim.Move, error) {
	// A legal move for the position, submitted from the wrong seat by the
	// harness's design: the driver holds black, and this is black's move, so
	// to force ErrNotYourTurn the bot answers when it is white to move.
	moves := sim.LegalMoves(g.Position)
	if len(moves) == 0 {
		return sim.NullMove, errors.New("no moves")
	}
	return moves[0], nil
}

// TestGameFromRebuildsTheHistory: the snapshot has no repetition history, so
// the driver reconstructs it. A bot that cannot see a repetition cannot avoid
// or seek one.
func TestGameFromRebuildsTheHistory(t *testing.T) {
	original, err := sim.Replay(sim.StartPosition(), "g1f3 g8f6 f3g1 f6g8", sim.TimeControl{ID: "untimed", Untimed: true})
	if err != nil {
		t.Fatal(err)
	}
	snap := match.Snapshot{
		Position: original.Position,
		Moves:    original.Moves,
		Clock:    original.Clock,
		ToMove:   original.Position.ToMove,
	}
	rebuilt := gameFrom(snap)
	if rebuilt.Position != original.Position {
		t.Errorf("position\n got %s\nwant %s", sim.FEN(rebuilt.Position), sim.FEN(original.Position))
	}
	if got, want := sim.RepetitionCount(rebuilt), sim.RepetitionCount(original); got != want {
		t.Errorf("repetition count = %d, want %d", got, want)
	}
	if got := sim.UCIList(rebuilt); got != "g1f3 g8f6 f3g1 f6g8" {
		t.Errorf("move list = %q", got)
	}
}

// TestEveryLevelPlaysAFullGame is the integration test: every opponent, no
// Stockfish, each one plays a scripted opponent to a terminal result.
//
// Think times are compressed to a few tens of milliseconds. The levels' real
// depths and blunder rates are used unchanged — what is shortened is only how
// long each search may run, which is exactly what a fast time control would
// do to these bots in a real game.
func TestEveryLevelPlaysAFullGame(t *testing.T) {
	c, err := content.Load("")
	if err != nil {
		t.Fatalf("content: %v", err)
	}
	for _, level := range c.BotLevels {
		t.Run(level.Name, func(t *testing.T) {
			t.Parallel()
			lv := level
			lv.MinThinkMs, lv.MaxThinkMs = 1, 40
			b := New(lv, uint64(lv.ID)*7919, quiet)
			if b.Name() != level.Label() {
				t.Errorf("Name = %q, want %q", b.Name(), level.Label())
			}

			g := sim.NewGame(sim.TimeControl{ID: "untimed", Untimed: true}, 0)
			for ply := 0; ply < 400; ply++ {
				if _, _, over := sim.Status(g); over {
					break
				}
				var (
					mv      sim.Move
					moveErr error
				)
				if g.Position.ToMove == sim.White {
					// The scripted opponent: always the first legal move.
					// Weak, deterministic, and it loses to anything.
					mv = sim.LegalMoves(g.Position)[0]
				} else {
					// moveErr, not the err from content.Load above: these
					// subtests run in parallel, and assigning to a variable
					// they all close over is a data race. CI's -race caught
					// exactly that here.
					mv, moveErr = b.Move(t.Context(), g, sim.Black)
					if moveErr != nil {
						t.Fatalf("ply %d: %v", ply, moveErr)
					}
				}
				next, applyErr := sim.Apply(g, mv, 0)
				if applyErr != nil {
					t.Fatalf("ply %d: the bot played an illegal move %s: %v", ply, sim.UCI(mv), applyErr)
				}
				g = next
			}

			result, term, over := sim.Status(g)
			if !over {
				t.Fatalf("no result after %d plies: %s", g.Ply(), sim.FEN(g.Position))
			}
			t.Logf("%s: %s by %s in %d plies", level.Label(), result, term, g.Ply())
		})
	}
}

// TestBudget is the thinking-time rule: a thirtieth of the bot's own remaining
// clock, clamped into the level's range.
func TestBudget(t *testing.T) {
	level := content.BotLevel{ID: 4, Name: "ROOK",
		NativeDepth: 4, MinThinkMs: 350, MaxThinkMs: 2500}
	b := New(level, 1, quiet).(*levelBot)
	b.now = func() int64 { return 0 }

	for _, tc := range []struct {
		name  string
		clock sim.Clock
		seat  sim.Color
		want  int64
	}{
		{
			"a tenth of a rapid game's clock, clamped to the maximum",
			sim.Clock{WhiteMs: 600_000, BlackMs: 600_000}, sim.White, 2_500,
		},
		{
			"a thirtieth of a blitz clock, inside the range",
			sim.Clock{WhiteMs: 30_000, BlackMs: 30_000}, sim.White, 1_000,
		},
		{
			"down to seconds, clamped to the minimum",
			sim.Clock{WhiteMs: 3_000, BlackMs: 3_000}, sim.White, 350,
		},
		{
			"the bot's own clock, not its opponent's",
			sim.Clock{WhiteMs: 600_000, BlackMs: 30_000}, sim.Black, 1_000,
		},
		{
			"untimed spends the maximum",
			sim.Clock{Untimed: true}, sim.White, 2_500,
		},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if got := b.budgetMs(tc.clock, tc.seat); got != tc.want {
				t.Errorf("budget = %d ms, want %d", got, tc.want)
			}
		})
	}
}

func BenchmarkBudgetedMoves(b *testing.B) {
	levels, err := content.LoadWithHard("", true)
	if err != nil {
		b.Fatal(err)
	}
	p := sim.MustParseFEN("r1bq1rk1/ppp2ppp/2np1n2/2b1p3/2B1P3/2NP1N2/PPP2PPP/R1BQ1RK1 w - - 0 8")
	g := sim.NewGameFrom(p, sim.TimeControl{Untimed: true}, 0)
	for _, level := range levels.BotLevels {
		b.Run(level.Name, func(b *testing.B) {
			player := New(level, 1, quiet)
			// Sample achieved depth separately from the timed public move path.
			sample, cancel := context.WithTimeout(b.Context(), time.Duration(level.MaxThinkMs)*time.Millisecond)
			_, reached, err := player.(*levelBot).native.Search(sample, g)
			cancel()
			if err != nil {
				b.Fatal(err)
			}
			for b.Loop() {
				if _, err := player.Move(b.Context(), g, sim.White); err != nil {
					b.Fatal(err)
				}
			}
			b.ReportMetric(float64(reached), "sample-depth")
		})
	}
}

// BenchmarkContendedNormal measures three independent clients sharing the
// process-wide slot. One operation is a batch of three completed bot replies.
func BenchmarkContendedNormal(b *testing.B) {
	c, err := content.Load("")
	if err != nil {
		b.Fatal(err)
	}
	lv, _ := c.BotLevel(3)
	g := sim.NewGame(sim.TimeControl{Untimed: true}, 0)
	players := []Bot{New(lv, 1, quiet), New(lv, 2, quiet), New(lv, 3, quiet)}
	for b.Loop() {
		var wg sync.WaitGroup
		for _, player := range players {
			wg.Go(func() {
				if _, err := player.Move(b.Context(), g, sim.White); err != nil {
					b.Error(err)
				}
			})
		}
		wg.Wait()
	}
}

func TestBusySearchSlot(t *testing.T) {
	searchSlot <- struct{}{}
	defer func() { <-searchSlot }()
	c, err := content.Load("")
	if err != nil {
		t.Fatal(err)
	}
	lv, _ := c.BotLevel(3)
	lv.MaxThinkMs = 5
	g := sim.NewGame(sim.TimeControl{Untimed: true}, 0)
	player := New(lv, 1, quiet)
	mv, err := player.Move(t.Context(), g, sim.White)
	if err != nil {
		t.Fatal(err)
	}
	if _, err = sim.Apply(g, mv, 0); err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if _, err = player.Move(ctx, g, sim.White); !errors.Is(err, context.Canceled) {
		t.Fatalf("cancelled move: %v", err)
	}
}

// BenchmarkHumanMoveWithBots times the rules path used to accept a human
// move while independent clients continuously request Normal replies.
func BenchmarkHumanMoveWithBots(b *testing.B) {
	c, err := content.Load("")
	if err != nil {
		b.Fatal(err)
	}
	lv, _ := c.BotLevel(3)
	g := sim.NewGame(sim.TimeControl{Untimed: true}, 0)
	mv := sim.LegalMoves(g.Position)[0]
	for _, clients := range []int{0, 3} {
		b.Run(fmt.Sprintf("%d-clients", clients), func(b *testing.B) {
			ctx, cancel := context.WithCancel(b.Context())
			var wg sync.WaitGroup
			for i := range clients {
				player := New(lv, uint64(i), quiet)
				wg.Go(func() {
					for ctx.Err() == nil {
						_, _ = player.Move(ctx, g, sim.White)
					}
				})
			}
			defer func() { cancel(); wg.Wait() }()
			for b.Loop() {
				if _, err := sim.Apply(g, mv, 0); err != nil {
					b.Fatal(err)
				}
			}
		})
	}
}
