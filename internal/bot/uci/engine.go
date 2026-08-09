package uci

import (
	"context"
	"fmt"
	"io"
	"log/slog"
	"os/exec"
	"strings"
	"sync"
)

// engine is one Stockfish child process.
//
// It is not safe for concurrent use: the pool hands one out at a time, which
// is also what the protocol requires — UCI is a conversation, not a service.
type engine struct {
	cmd    *exec.Cmd
	stdin  io.WriteCloser
	out    *reader
	name   string
	log    *slog.Logger
	killed bool

	// exited is closed once Wait returns, so Shutdown can be sure the process
	// is really gone rather than merely signalled.
	exited   chan struct{}
	killOnce sync.Once
}

// spawn starts an engine and completes the uci handshake.
func spawn(ctx context.Context, path string, args []string, log *slog.Logger) (*engine, error) {
	cmd := exec.Command(path, args...)
	isolate(cmd)

	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, fmt.Errorf("uci: stdin: %w", err)
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, fmt.Errorf("uci: stdout: %w", err)
	}
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return nil, fmt.Errorf("uci: stderr: %w", err)
	}
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("uci: start %s: %w", path, err)
	}

	e := &engine{
		cmd:    cmd,
		stdin:  stdin,
		out:    newReader(stdout),
		log:    log,
		exited: make(chan struct{}),
	}
	go drainStderr(stderr, log)
	go func() {
		defer close(e.exited)
		_ = cmd.Wait()
	}()

	if err := e.handshake(ctx); err != nil {
		e.kill()
		return nil, err
	}
	return e, nil
}

// handshake runs uci → uciok and records the engine's reported name.
func (e *engine) handshake(ctx context.Context) error {
	if err := e.send("uci"); err != nil {
		return err
	}
	_, err := e.out.await(ctx, hasPrefix("uciok"), func(line string) {
		if name, ok := parseEngineName(line); ok {
			e.name = name
		}
	})
	if err != nil {
		return fmt.Errorf("uci: handshake: %w", err)
	}
	return nil
}

// isready is the synchronisation point the protocol gives us: the engine
// answers readyok only once it has finished digesting everything sent before.
func (e *engine) isready(ctx context.Context) error {
	if err := e.send("isready"); err != nil {
		return err
	}
	if _, err := e.out.await(ctx, hasPrefix("readyok"), nil); err != nil {
		return fmt.Errorf("uci: isready: %w", err)
	}
	return nil
}

// Options is what the caller wants from one search.
type Options struct {
	// MoveTimeMs is the budget, passed straight to `go movetime`.
	MoveTimeMs int64
	// Elo asks the engine to play down to a rating. Zero means full strength,
	// and UCI_LimitStrength is then not sent at all.
	Elo int
	// Threads and HashMB come from CHESS_ENGINE_THREADS / CHESS_ENGINE_HASH_MB.
	Threads int
	HashMB  int
}

// bestmove runs one search and returns the engine's answer verbatim, as UCI
// text. Validating it is the caller's job, and it is not optional.
func (e *engine) bestmove(ctx context.Context, moves string, opt Options) (string, error) {
	settings := []string{
		fmt.Sprintf("setoption name Threads value %d", opt.Threads),
		fmt.Sprintf("setoption name Hash value %d", opt.HashMB),
	}
	if opt.Elo > 0 {
		settings = append(settings,
			"setoption name UCI_LimitStrength value true",
			fmt.Sprintf("setoption name UCI_Elo value %d", opt.Elo))
	} else {
		// A reused engine may have been limited for a weaker level last time.
		settings = append(settings, "setoption name UCI_LimitStrength value false")
	}
	settings = append(settings, "ucinewgame")

	for _, line := range settings {
		if err := e.send(line); err != nil {
			return "", err
		}
	}
	if err := e.isready(ctx); err != nil {
		return "", err
	}

	// The persisted move list, used verbatim. One serialisation format
	// everywhere is worth more than a marginal optimisation.
	position := "position startpos"
	if moves != "" {
		position += " moves " + moves
	}
	if err := e.send(position); err != nil {
		return "", err
	}
	if err := e.send(fmt.Sprintf("go movetime %d", opt.MoveTimeMs)); err != nil {
		return "", err
	}

	line, err := e.out.await(ctx, hasPrefix("bestmove"), nil)
	if err != nil {
		return "", fmt.Errorf("uci: waiting for bestmove: %w", err)
	}
	return parseBestmove(line)
}

func (e *engine) send(line string) error {
	if e.killed {
		return ErrUnavailable
	}
	if _, err := io.WriteString(e.stdin, line+"\n"); err != nil {
		return fmt.Errorf("uci: write %q: %w", firstWord(line), err)
	}
	return nil
}

// requestQuit asks the engine to exit on its own and stops sending to it.
// Safe to call more than once.
//
// A healthy engine exits on `quit` and gets to flush whatever it wanted to.
// A hung one never reads the line, which is what the kill is for.
func (e *engine) requestQuit() {
	e.killOnce.Do(func() {
		e.killed = true
		_, _ = io.WriteString(e.stdin, "quit\n")
		_ = e.stdin.Close()
	})
}

// kill ends the engine and everything it started, immediately. This is the
// answer to an engine that has misbehaved: no grace, and it is not reused.
func (e *engine) kill() {
	e.requestQuit()
	killGroup(e.cmd)
}

// wait blocks until the process is gone, bounded by ctx.
func (e *engine) wait(ctx context.Context) {
	select {
	case <-e.exited:
	case <-ctx.Done():
	}
}

func firstWord(s string) string {
	if i := strings.IndexByte(s, ' '); i >= 0 {
		return s[:i]
	}
	return s
}
