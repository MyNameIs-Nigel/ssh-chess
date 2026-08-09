// Command dev-chess runs the same server as cmd/ssh-chess with dev-friendly
// defaults: a fixed local port, its own var/dev/ database (never touches a
// real player's var/chess.db), verbose logging, and no idle kick.
//
//	go run ./cmd/dev-chess
//	ssh -p 2222 -o StrictHostKeyChecking=accept-new localhost
//
// Every default below is only applied if the corresponding CHESS_* env var
// isn't already set, so `FOO=bar go run ./cmd/dev-chess` still works for
// one-off overrides. Note that this is the one place outside internal/config
// that names CHESS_* variables — it writes defaults, it never reads config.
package main

import (
	"os"

	"github.com/mynameis-nigel/ssh-chess/internal/app"
)

func main() {
	setDefaultEnv("CHESS_LISTEN_PORT", "2222")
	setDefaultEnv("CHESS_DB_PATH", "var/dev/chess-dev.db")
	setDefaultEnv("CHESS_HOST_KEY_PATH", "var/dev/ssh_host_key")
	setDefaultEnv("CHESS_LOG_LEVEL", "debug")
	setDefaultEnv("CHESS_DEV_MODE", "1")
	setDefaultEnv("CHESS_IDLE_TIMEOUT", "8760h") // dev sessions shouldn't idle-kick

	app.Run()
}

func setDefaultEnv(key, val string) {
	if _, ok := os.LookupEnv(key); !ok {
		os.Setenv(key, val)
	}
}
