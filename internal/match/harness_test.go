package match

import (
	"context"
	"io"
	"log/slog"
	"math/rand/v2"
	"path/filepath"
	"sync"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
)

const (
	fpWhite = "SHA256:white-player-fingerprint"
	fpBlack = "SHA256:black-player-fingerprint"
	// baseMs is a fixed instant so every clock assertion is exact arithmetic
	// rather than a tolerance around the wall clock.
	baseMs = int64(1_700_000_000_000)
)

// testClock is the manager's time source under test.
//
// It starts frozen, so a flag fall can be adjudicated by moving the clock
// rather than by sleeping. Run() switches it to real time for the handful of
// tests that genuinely exercise the flag *timer*, which needs wall time to
// fire against.
type testClock struct {
	mu     sync.Mutex
	ms     int64
	auto   bool
	origin time.Time
}

func newTestClock() *testClock { return &testClock{ms: baseMs} }

func (c *testClock) now() int64 {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.auto {
		return c.ms + time.Since(c.origin).Milliseconds()
	}
	return c.ms
}

// advance moves a frozen clock forward.
func (c *testClock) advance(d time.Duration) {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.ms += d.Milliseconds()
}

// run lets the clock track wall time from here.
func (c *testClock) run() {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.auto = true
	c.origin = time.Now()
}

type harness struct {
	t     *testing.T
	mgr   *Manager
	store *store.Store
	clock *testClock
	path  string
}

func newHarness(t *testing.T) *harness {
	t.Helper()
	return newHarnessWithAutosave(t, time.Hour)
}

// newHarnessWithAutosave builds a manager whose autosave tick is long enough
// not to interfere, unless a test is about the tick itself.
func newHarnessWithAutosave(t *testing.T, autosave time.Duration) *harness {
	t.Helper()
	ctx := context.Background()
	path := filepath.Join(t.TempDir(), "chess.db")

	st, err := store.Open(ctx, path)
	if err != nil {
		t.Fatalf("open store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	for _, fp := range []string{fpWhite, fpBlack} {
		if err := st.TouchAccount(ctx, fp, "ssh-ed25519 AAAA", "HANDLE "+fp, baseMs/1000); err != nil {
			t.Fatalf("touch %s: %v", fp, err)
		}
	}

	c, err := content.Load("")
	if err != nil {
		t.Fatalf("load content: %v", err)
	}

	clock := newTestClock()
	mgr := NewManager(st, c, slog.New(slog.NewTextHandler(io.Discard, nil)), autosave, 24*time.Hour, 8)
	mgr.now = clock.now
	t.Cleanup(func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Shutdown(shutCtx)
	})

	return &harness{t: t, mgr: mgr, store: st, clock: clock, path: path}
}

// reopen builds a second manager over the same database file, the way a
// redeploy does.
func (h *harness) reopen(t *testing.T) *harness {
	t.Helper()
	ctx := context.Background()
	st, err := store.Open(ctx, h.path)
	if err != nil {
		t.Fatalf("reopen store: %v", err)
	}
	t.Cleanup(func() { _ = st.Close() })

	c, err := content.Load("")
	if err != nil {
		t.Fatalf("load content: %v", err)
	}
	clock := newTestClock()
	clock.ms = h.clock.now()
	mgr := NewManager(st, c, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Hour, 24*time.Hour, 8)
	mgr.now = clock.now
	t.Cleanup(func() {
		shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = mgr.Shutdown(shutCtx)
	})
	return &harness{t: t, mgr: mgr, store: st, clock: clock, path: h.path}
}

// timeControl looks up a preset from the real content files.
func (h *harness) timeControl(id string) sim.TimeControl {
	h.t.Helper()
	c, err := content.Load("")
	if err != nil {
		h.t.Fatalf("load content: %v", err)
	}
	tc, ok := c.TimeControl(id)
	if !ok {
		h.t.Fatalf("no time control %q", id)
	}
	return simTimeControl(tc)
}

// createHumanMatch starts a match with a person in both seats, which is what
// most of these tests want: two subscribers whose intents are both accepted.
func (h *harness) createHumanMatch(tc sim.TimeControl, private bool) string {
	h.t.Helper()
	id, err := h.mgr.Create(context.Background(), Spec{
		White:       Occupant{Fingerprint: fpWhite},
		Black:       Occupant{Fingerprint: fpBlack},
		TimeControl: tc,
		Private:     private,
	}, h.clock.now())
	if err != nil {
		h.t.Fatalf("create match: %v", err)
	}
	return id
}

func (h *harness) join(id, fingerprint string) *Subscriber {
	h.t.Helper()
	sub, err := h.mgr.Join(context.Background(), id, fingerprint)
	if err != nil {
		h.t.Fatalf("join %s as %s: %v", id, fingerprint, err)
	}
	return sub
}

func (h *harness) watch(id string) (*Subscriber, error) {
	return h.mgr.Watch(context.Background(), id)
}

// nextEvent reads one event, failing rather than hanging.
func nextEvent(t *testing.T, sub *Subscriber) Event {
	t.Helper()
	select {
	case ev, ok := <-sub.Events():
		if !ok {
			t.Fatal("event channel closed while an event was expected")
		}
		return ev
	case <-time.After(3 * time.Second):
		t.Fatal("timed out waiting for an event")
	}
	return nil
}

// expectSync reads the EventSync every subscriber gets on attach.
func expectSync(t *testing.T, sub *Subscriber) Snapshot {
	t.Helper()
	ev := nextEvent(t, sub)
	sync, ok := ev.(EventSync)
	if !ok {
		t.Fatalf("first event is %T, want EventSync", ev)
	}
	return sync.Snap
}

// nextOfType reads events until one of type T arrives, so a test can ignore
// the presence and clock traffic it does not care about.
func nextOfType[T Event](t *testing.T, sub *Subscriber) T {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case ev, ok := <-sub.Events():
			if !ok {
				var zero T
				t.Fatalf("event channel closed while waiting for %T", zero)
			}
			if typed, is := ev.(T); is {
				return typed
			}
		case <-deadline:
			var zero T
			t.Fatalf("timed out waiting for %T", zero)
		}
	}
}

// expectClosed asserts a channel closes, draining whatever is still queued.
func expectClosed(t *testing.T, sub *Subscriber) {
	t.Helper()
	deadline := time.After(3 * time.Second)
	for {
		select {
		case _, ok := <-sub.Events():
			if !ok {
				return
			}
		case <-deadline:
			t.Fatal("timed out waiting for the event channel to close")
		}
	}
}

// legalLine is a deterministic sequence of legal moves from the start
// position, long enough for the test that asks for it.
func legalLine(t *testing.T, plies int) []sim.Move {
	t.Helper()
	for seed := uint64(1); seed < 500; seed++ {
		rng := rand.New(rand.NewPCG(seed, 0x5EED))
		g := sim.NewGame(sim.TimeControl{Untimed: true}, 0)
		var line []sim.Move
		for len(line) < plies {
			if _, _, over := sim.Status(g); over {
				break
			}
			moves := sim.LegalMoves(g.Position)
			mv := moves[rng.IntN(len(moves))]
			next, err := sim.Apply(g, mv, 0)
			if err != nil {
				t.Fatalf("building a line: %v", err)
			}
			g = next
			line = append(line, mv)
		}
		if len(line) >= plies {
			return line[:plies]
		}
	}
	t.Fatalf("no seed produced a %d-ply legal line", plies)
	return nil
}
