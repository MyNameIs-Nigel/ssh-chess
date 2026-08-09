// Package uci speaks the Universal Chess Interface to Stockfish as a child
// process.
//
// Two rules govern everything here, and both come from
// docs/phase2/03-bot-drivers-native-and-stockfish.md:
//
//  1. Stockfish suggests; internal/sim decides. Every move that arrives over
//     the pipe is parsed and checked against the legal move list before it can
//     touch a board. A malfunctioning, hostile or maliciously-substituted
//     engine binary must be able to degrade bot strength and nothing else.
//  2. An engine failure must never end a match. A timeout, a crash, garbage
//     output, an exhausted pool — every one of them is an error the caller
//     answers with the native engine for that move. The player sees a slightly
//     weaker move, not a lost game.
//
// The subset of the protocol used is small on purpose: uci, isready,
// ucinewgame, setoption, position, go, bestmove. No pondering, no analysis, no
// info parsing beyond the engine's name.
package uci

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"log/slog"
	"strings"
)

// reader turns an engine's stdout into a channel of lines.
//
// A goroutine rather than a deadline on the pipe, because a pipe's read
// deadline is not portable and a blocked read cannot be cancelled. With the
// lines on a channel, every wait in this package is a select against a context
// and a hung engine costs one goroutine until the process is killed.
type reader struct {
	lines chan string
	done  chan struct{}
}

func newReader(out io.Reader) *reader {
	r := &reader{
		lines: make(chan string, 64),
		done:  make(chan struct{}),
	}
	go func() {
		defer close(r.done)
		defer close(r.lines)
		sc := bufio.NewScanner(out)
		// Engines are chatty at high depth; the default 64 KiB is plenty, but
		// a long info line must not kill the scanner.
		sc.Buffer(make([]byte, 0, 8192), 1<<20)
		for sc.Scan() {
			select {
			case r.lines <- sc.Text():
			case <-r.done:
				return
			}
		}
	}()
	return r
}

// next reads one line, bounded by ctx. A closed pipe reports io.EOF.
func (r *reader) next(ctx context.Context) (string, error) {
	select {
	case line, ok := <-r.lines:
		if !ok {
			return "", io.EOF
		}
		return line, nil
	case <-ctx.Done():
		return "", ctx.Err()
	}
}

// await reads until a line satisfies match, and returns it. Everything read on
// the way is handed to observe, which is how the engine's name is captured
// during the handshake.
func (r *reader) await(ctx context.Context, match func(string) bool, observe func(string)) (string, error) {
	for {
		line, err := r.next(ctx)
		if err != nil {
			return "", err
		}
		if observe != nil {
			observe(line)
		}
		if match(line) {
			return line, nil
		}
	}
}

func hasPrefix(prefix string) func(string) bool {
	return func(line string) bool { return strings.HasPrefix(line, prefix) }
}

// drainStderr logs an engine's diagnostics. It is never discarded: when an
// engine misbehaves this is the only thing that says why.
func drainStderr(errOut io.Reader, log *slog.Logger) {
	sc := bufio.NewScanner(errOut)
	sc.Buffer(make([]byte, 0, 4096), 1<<16)
	for sc.Scan() {
		log.Debug("stockfish stderr", "line", sc.Text())
	}
}

// parseBestmove pulls the move out of a "bestmove e2e4 ponder e7e5" line.
//
// "(none)" and "0000" mean the engine believes there are no moves. It is not
// asked to have an opinion about that — internal/sim already knows — so both
// are treated as no answer.
func parseBestmove(line string) (string, error) {
	fields := strings.Fields(line)
	if len(fields) < 2 || fields[0] != "bestmove" {
		return "", fmt.Errorf("%w: %q", ErrProtocol, line)
	}
	move := fields[1]
	if move == "(none)" || move == "0000" || move == "" {
		return "", fmt.Errorf("%w: engine reports no move", ErrNoMove)
	}
	return move, nil
}

// parseEngineName pulls the engine's name out of an "id name Stockfish 17"
// line.
func parseEngineName(line string) (string, bool) {
	const prefix = "id name "
	if !strings.HasPrefix(line, prefix) {
		return "", false
	}
	name := strings.TrimSpace(strings.TrimPrefix(line, prefix))
	return name, name != ""
}
