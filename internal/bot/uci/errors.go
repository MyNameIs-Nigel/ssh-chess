package uci

import "errors"

// Errors this package returns. Every one of them means the same thing to a
// caller — answer this move with the native engine — so they are sentinels for
// logging and testing rather than for branching.
var (
	// ErrUnavailable means there is no engine to talk to: no path configured,
	// no engine slots, or the startup probe failed.
	ErrUnavailable = errors.New("uci: no engine available")
	// ErrProtocol means the engine said something that is not the protocol.
	ErrProtocol = errors.New("uci: protocol violation")
	// ErrNoMove means the engine reported "bestmove (none)".
	ErrNoMove = errors.New("uci: engine offered no move")
	// ErrIllegalSuggestion means the engine suggested a move that is not legal
	// in the position it was given. The engine is killed rather than reused:
	// an engine that does not know the rules cannot be trusted with the next
	// question either.
	ErrIllegalSuggestion = errors.New("uci: engine suggested an illegal move")
	// ErrClosed means the pool is shutting down.
	ErrClosed = errors.New("uci: pool is closed")
)
