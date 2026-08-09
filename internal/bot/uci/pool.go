package uci

import (
	"context"
	"fmt"
	"log/slog"
	"sync"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
)

// Pool hands out Stockfish processes, one per move.
//
// Per move, not per match: an engine is only needed while it is thinking, and
// a process held for the length of a ten-minute game is ten minutes of
// resident memory doing nothing. Warm processes go back on a free list and are
// reused after ucinewgame.
type Pool struct {
	path    string
	args    []string // test hook; empty in production
	max     int
	threads int
	hashMB  int
	timeout time.Duration
	log     *slog.Logger

	// sem bounds the number of engines alive at once.
	sem chan struct{}

	mu        sync.Mutex
	free      []*engine
	closed    bool
	available bool
	engineID  string
}

// NewPool probes for an engine and returns a pool.
//
// The probe is the whole of the "is Stockfish here?" question, asked once at
// boot: spawn one engine, complete the handshake, log what it says it is. A
// failure is a warn, not a fatal — a missing engine is a degraded deployment,
// not a failed one, and the game must still boot and still be playable.
func NewPool(cfg config.Config, log *slog.Logger) *Pool {
	if log == nil {
		log = slog.Default()
	}
	p := &Pool{
		path:    cfg.StockfishPath,
		max:     cfg.MaxEngines,
		threads: cfg.EngineThreads,
		hashMB:  cfg.EngineHashMB,
		timeout: cfg.EngineTimeout,
		log:     log,
	}
	if p.max > 0 {
		p.sem = make(chan struct{}, p.max)
	}
	p.probe()
	return p
}

// probe spawns one engine to find out whether there is an engine at all, and
// keeps it: the first bot to move then does not pay the startup cost.
func (p *Pool) probe() {
	if p.path == "" || p.max <= 0 {
		p.log.Warn("stockfish unavailable, all bots fall back to the native engine",
			"reason", "not configured", "path", p.path, "max_engines", p.max)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), p.timeout)
	defer cancel()

	e, err := spawn(ctx, p.path, p.args, p.log)
	if err != nil {
		p.log.Warn("stockfish unavailable, all bots fall back to the native engine",
			"path", p.path, "error", err)
		return
	}

	// The probe's engine is kept rather than killed, so the first bot to move
	// does not pay the startup cost. It holds no semaphore slot: a parked
	// engine is not thinking, and the semaphore bounds searches in flight.
	p.mu.Lock()
	p.available = true
	p.engineID = e.name
	p.free = append(p.free, e)
	p.mu.Unlock()

	p.log.Info("stockfish ready", "engine", e.name, "path", p.path, "max_engines", p.max)
}

// Available reports whether there is an engine to talk to. False means the
// path is empty, MaxEngines is zero, or the probe failed.
func (p *Pool) Available() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.available && !p.closed
}

// EngineID is what the engine called itself during the handshake, for logs.
func (p *Pool) EngineID() string {
	p.mu.Lock()
	defer p.mu.Unlock()
	return p.engineID
}

// Best asks the engine for a move and validates the answer.
//
// Validation is the point of this function. The move is parsed with
// sim.ParseUCI, which resolves it against the legal move list, so an engine
// that returns nonsense, a move from another position, or an outright illegal
// move gets ErrIllegalSuggestion and is killed rather than returned to the
// pool — an engine that does not know the rules cannot be trusted with the
// next question either. Every error here means the same thing to a caller:
// answer this move with the native engine.
func (p *Pool) Best(ctx context.Context, g sim.Game, opt Options) (sim.Move, error) {
	if !p.Available() {
		return sim.NullMove, ErrUnavailable
	}
	opt.Threads = p.threads
	opt.HashMB = p.hashMB

	// Wait for a slot. The bot is genuinely thinking and is spending its own
	// clock, so waiting here is honest; if ctx expires first that is a
	// fallback, not an error worth shouting about.
	select {
	case p.sem <- struct{}{}:
	case <-ctx.Done():
		return sim.NullMove, fmt.Errorf("uci: waiting for an engine: %w", ctx.Err())
	}
	defer func() { <-p.sem }()

	e, err := p.take(ctx)
	if err != nil {
		return sim.NullMove, err
	}

	searchCtx, cancel := context.WithTimeout(ctx, p.searchDeadline(opt))
	defer cancel()

	answer, err := e.bestmove(searchCtx, sim.UCIList(g), opt)
	if err != nil {
		// A hung engine is killed, not waited on, and a crashed one is not
		// reused.
		p.log.Warn("stockfish move failed, falling back to the native engine",
			"engine", e.name, "error", err)
		e.kill()
		return sim.NullMove, err
	}

	mv, parseErr := sim.ParseUCI(g.Position, answer)
	if parseErr != nil {
		p.log.Warn("stockfish suggested a move that is not legal; killing the engine",
			"engine", e.name, "bestmove", answer, "fen", sim.FEN(g.Position), "error", parseErr)
		e.kill()
		return sim.NullMove, fmt.Errorf("%w: %q: %w", ErrIllegalSuggestion, answer, parseErr)
	}

	p.put(e)
	return mv, nil
}

// searchDeadline is how long to wait for a bestmove: the move budget plus the
// configured slack, so a normal search is never cut off by its own deadline
// but a hung engine still is.
func (p *Pool) searchDeadline(opt Options) time.Duration {
	return time.Duration(opt.MoveTimeMs)*time.Millisecond + p.timeout
}

// take returns a warm engine, or starts a new one.
func (p *Pool) take(ctx context.Context) (*engine, error) {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil, ErrClosed
	}
	if n := len(p.free); n > 0 {
		e := p.free[n-1]
		p.free = p.free[:n-1]
		p.mu.Unlock()
		return e, nil
	}
	p.mu.Unlock()

	spawnCtx, cancel := context.WithTimeout(ctx, p.timeout)
	defer cancel()
	e, err := spawn(spawnCtx, p.path, p.args, p.log)
	if err != nil {
		p.log.Warn("could not start stockfish", "path", p.path, "error", err)
		return nil, err
	}
	return e, nil
}

// put parks a healthy engine for reuse, or kills it if there is no room.
func (p *Pool) put(e *engine) {
	p.mu.Lock()
	park := !p.closed && len(p.free) < p.max
	if park {
		p.free = append(p.free, e)
	}
	p.mu.Unlock()
	if !park {
		e.kill()
	}
}

// Shutdown kills every engine and waits for the processes to be gone, bounded
// by ctx. Leaving orphaned engines behind after a redeploy is how a host runs
// out of memory a week later.
func (p *Pool) Shutdown(ctx context.Context) error {
	p.mu.Lock()
	if p.closed {
		p.mu.Unlock()
		return nil
	}
	p.closed = true
	p.available = false
	engines := p.free
	p.free = nil
	p.mu.Unlock()

	// Ask everyone to leave first, then wait, then insist. A `quit` an engine
	// actually reads lets it exit cleanly; SIGKILL straight away denies it
	// that for no benefit, and makes "did it exit?" impossible to observe.
	for _, e := range engines {
		e.requestQuit()
	}
	grace := time.After(quitGrace)
	for _, e := range engines {
		select {
		case <-e.exited:
		case <-grace:
		case <-ctx.Done():
		}
	}
	for _, e := range engines {
		e.kill()
	}
	for _, e := range engines {
		e.wait(ctx)
	}
	if len(engines) > 0 {
		p.log.Info("stockfish pool shut down", "engines", len(engines))
	}
	return ctx.Err()
}

// quitGrace is how long a well-behaved engine gets to exit on its own before
// the pool stops asking.
const quitGrace = 500 * time.Millisecond
