package uci

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

var quiet = slog.New(slog.NewTextHandler(io.Discard, nil))

func testConfig(path string) config.Config {
	return config.Config{
		StockfishPath: path,
		MaxEngines:    2,
		EngineHashMB:  1,
		EngineThreads: 1,
		EngineTimeout: 2 * time.Second,
	}
}

// newFakePool builds a pool that spawns this test binary as its engine.
func newFakePool(t *testing.T, mode string, tweak func(*config.Config)) *Pool {
	t.Helper()
	cfg := testConfig(os.Args[0])
	if tweak != nil {
		tweak(&cfg)
	}
	p := &Pool{
		path:    cfg.StockfishPath,
		args:    fakeEngineArgs(mode, ""),
		max:     cfg.MaxEngines,
		threads: cfg.EngineThreads,
		hashMB:  cfg.EngineHashMB,
		timeout: cfg.EngineTimeout,
		log:     quiet,
	}
	if p.max > 0 {
		p.sem = make(chan struct{}, p.max)
	}
	p.probe()
	t.Cleanup(func() {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = p.Shutdown(ctx)
	})
	return p
}

func startGame() sim.Game {
	return sim.NewGame(sim.TimeControl{ID: "blitz-3-2", InitialMs: 180_000, IncrementMs: 2_000}, 0)
}

func TestPoolPlaysANormalMove(t *testing.T) {
	p := newFakePool(t, modeNormal, nil)
	if !p.Available() {
		t.Fatal("the pool must be available after a successful probe")
	}
	if got := p.EngineID(); got != "FakeFish 1.0" {
		t.Errorf("engine id = %q, want the name from the handshake", got)
	}

	mv, err := p.Best(t.Context(), startGame(), Options{MoveTimeMs: 50})
	if err != nil {
		t.Fatalf("Best: %v", err)
	}
	if sim.UCI(mv) != "e2e4" {
		t.Errorf("move = %s, want e2e4", sim.UCI(mv))
	}
}

// TestPoolRejectsAnIllegalSuggestion is rule 1: Stockfish suggests,
// internal/sim decides. A hostile or broken engine must be able to degrade bot
// strength and nothing else.
func TestPoolRejectsAnIllegalSuggestion(t *testing.T) {
	p := newFakePool(t, modeIllegal, nil)

	_, err := p.Best(t.Context(), startGame(), Options{MoveTimeMs: 50})
	if !errors.Is(err, ErrIllegalSuggestion) {
		t.Fatalf("Best = %v, want ErrIllegalSuggestion", err)
	}

	// The engine is killed rather than parked: one that does not know the
	// rules cannot be trusted with the next question either.
	p.mu.Lock()
	parked := len(p.free)
	p.mu.Unlock()
	if parked != 0 {
		t.Errorf("%d engines were returned to the pool after suggesting an illegal move", parked)
	}
}

func TestPoolHandlesEveryWayAnEngineMisbehaves(t *testing.T) {
	for _, tc := range []struct {
		name string
		mode string
		want error // nil means "any error"
	}{
		{"bestmove (none)", modeNoMove, ErrNoMove},
		{"garbage on the wire", modeGarbage, ErrProtocol},
		{"an illegal move", modeIllegal, ErrIllegalSuggestion},
		{"a crash mid-search", modeCrash, nil},
		{"a hang", modeHang, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := newFakePool(t, tc.mode, func(c *config.Config) {
				// Keep the hang case quick: the deadline is the budget plus
				// this, and the test should not wait two seconds for it.
				c.EngineTimeout = 300 * time.Millisecond
			})
			_, err := p.Best(t.Context(), startGame(), Options{MoveTimeMs: 20})
			if err == nil {
				t.Fatalf("%s must be an error", tc.name)
			}
			if tc.want != nil && !errors.Is(err, tc.want) {
				t.Errorf("error = %v, want %v", err, tc.want)
			}
			// Whatever went wrong, the pool is still usable afterwards.
			if p.Available() != true {
				t.Error("one bad move must not take the pool offline")
			}
		})
	}
}

func TestPoolIsUnavailableWithoutAPath(t *testing.T) {
	p := NewPool(config.Config{StockfishPath: "", MaxEngines: 4, EngineTimeout: time.Second}, quiet)
	if p.Available() {
		t.Error("no path configured must mean no engine")
	}
	if _, err := p.Best(t.Context(), startGame(), Options{MoveTimeMs: 10}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Best = %v, want ErrUnavailable", err)
	}
	if err := p.Shutdown(t.Context()); err != nil {
		t.Errorf("Shutdown on an unavailable pool: %v", err)
	}
}

func TestPoolIsUnavailableWithNoEngineSlots(t *testing.T) {
	cfg := testConfig(os.Args[0])
	cfg.MaxEngines = 0
	p := NewPool(cfg, quiet)
	if p.Available() {
		t.Error("MaxEngines of zero must mean no engine")
	}
}

// TestProbeFailsCleanlyOnABinaryThatIsNotAnEngine is the /bin/false case from
// the spec: something runnable that is not Stockfish.
func TestProbeFailsCleanlyOnABinaryThatIsNotAnEngine(t *testing.T) {
	for _, path := range []string{"/bin/false", "/nonexistent/stockfish"} {
		t.Run(path, func(t *testing.T) {
			cfg := testConfig(path)
			cfg.EngineTimeout = 500 * time.Millisecond
			p := NewPool(cfg, quiet)
			if p.Available() {
				t.Errorf("%s must not probe as an available engine", path)
			}
			if _, err := p.Best(t.Context(), startGame(), Options{MoveTimeMs: 10}); !errors.Is(err, ErrUnavailable) {
				t.Errorf("Best = %v, want ErrUnavailable", err)
			}
		})
	}
}

func TestProbeFailsWhenTheHandshakeNeverCompletes(t *testing.T) {
	p := newFakePool(t, modeNoHandshake, func(c *config.Config) {
		c.EngineTimeout = 300 * time.Millisecond
	})
	if p.Available() {
		t.Error("an engine that never answers uciok must not probe as available")
	}
}

// TestPoolExhaustion is the spec's concurrency case: one engine, three
// concurrent callers, nobody deadlocks.
func TestPoolExhaustion(t *testing.T) {
	p := newFakePool(t, modeSlow, func(c *config.Config) { c.MaxEngines = 1 })

	var wg sync.WaitGroup
	errs := make(chan error, 3)
	start := time.Now()
	for i := 0; i < 3; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			mv, err := p.Best(ctx, startGame(), Options{MoveTimeMs: 20})
			if err != nil {
				errs <- err
				return
			}
			if sim.UCI(mv) != "e2e4" {
				errs <- errors.New("wrong move: " + sim.UCI(mv))
			}
		}()
	}
	wg.Wait()
	close(errs)
	for err := range errs {
		t.Errorf("concurrent Best: %v", err)
	}
	// Serialised through one engine, three 150 ms searches take at least
	// 450 ms. If they finished much faster the semaphore is not bounding
	// anything.
	if elapsed := time.Since(start); elapsed < 300*time.Millisecond {
		t.Errorf("three searches through one engine took %v; the semaphore is not holding", elapsed)
	}

	p.mu.Lock()
	parked := len(p.free)
	p.mu.Unlock()
	if parked > 1 {
		t.Errorf("%d engines parked, want at most MaxEngines=1", parked)
	}
}

func TestBestRespectsACancelledContext(t *testing.T) {
	p := newFakePool(t, modeSlow, func(c *config.Config) { c.MaxEngines = 1 })
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := p.Best(ctx, startGame(), Options{MoveTimeMs: 20}); err == nil {
		t.Error("a cancelled context must not produce a move")
	}
}

// TestShutdownLeavesNoChildren is the orphan check. The fake engine writes a
// file as it exits, so its death is observable rather than assumed.
func TestShutdownLeavesNoChildren(t *testing.T) {
	dir := t.TempDir()
	exitFile := filepath.Join(dir, "engine-exited")

	cfg := testConfig(os.Args[0])
	p := &Pool{
		path:    cfg.StockfishPath,
		args:    fakeEngineArgs(modeNormal, exitFile),
		max:     cfg.MaxEngines,
		threads: cfg.EngineThreads,
		hashMB:  cfg.EngineHashMB,
		timeout: cfg.EngineTimeout,
		log:     quiet,
	}
	p.sem = make(chan struct{}, p.max)
	p.probe()
	if !p.Available() {
		t.Fatal("probe failed")
	}
	if _, err := p.Best(t.Context(), startGame(), Options{MoveTimeMs: 20}); err != nil {
		t.Fatalf("Best: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if err := p.Shutdown(ctx); err != nil {
		t.Fatalf("Shutdown: %v", err)
	}
	if _, err := os.Stat(exitFile); err != nil {
		t.Errorf("the engine process did not exit: %v", err)
	}
	if p.Available() {
		t.Error("a shut-down pool must not report itself available")
	}
	if _, err := p.Best(context.Background(), startGame(), Options{MoveTimeMs: 10}); !errors.Is(err, ErrUnavailable) {
		t.Errorf("Best after Shutdown = %v, want ErrUnavailable", err)
	}
	// Twice is safe.
	if err := p.Shutdown(ctx); err != nil {
		t.Errorf("second Shutdown: %v", err)
	}
}

func TestEngineIsReusedRatherThanRespawned(t *testing.T) {
	p := newFakePool(t, modeNormal, nil)
	for i := 0; i < 5; i++ {
		if _, err := p.Best(t.Context(), startGame(), Options{MoveTimeMs: 20}); err != nil {
			t.Fatalf("move %d: %v", i, err)
		}
		p.mu.Lock()
		parked := len(p.free)
		p.mu.Unlock()
		if parked != 1 {
			t.Fatalf("after move %d there are %d parked engines, want 1 warm one", i, parked)
		}
	}
}

func TestParseBestmove(t *testing.T) {
	for _, tc := range []struct {
		name, line, want string
		wantErr          error
	}{
		{"plain", "bestmove e2e4", "e2e4", nil},
		{"with ponder", "bestmove e2e4 ponder e7e5", "e2e4", nil},
		{"promotion", "bestmove e7e8q", "e7e8q", nil},
		{"none", "bestmove (none)", "", ErrNoMove},
		{"null", "bestmove 0000", "", ErrNoMove},
		{"no move field", "bestmove", "", ErrProtocol},
		{"not a bestmove line", "info depth 12", "", ErrProtocol},
		{"empty", "", "", ErrProtocol},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := parseBestmove(tc.line)
			if tc.wantErr != nil {
				if !errors.Is(err, tc.wantErr) {
					t.Fatalf("error = %v, want %v", err, tc.wantErr)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if got != tc.want {
				t.Errorf("move = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestParseEngineName(t *testing.T) {
	if got, ok := parseEngineName("id name Stockfish 17"); !ok || got != "Stockfish 17" {
		t.Errorf("parseEngineName = %q, %v", got, ok)
	}
	if _, ok := parseEngineName("id author someone"); ok {
		t.Error("an author line is not a name")
	}
	if _, ok := parseEngineName("id name   "); ok {
		t.Error("a blank name is not a name")
	}
}
