// Package app holds the shared server boot/shutdown sequence used by both
// cmd/ssh-chess (production) and cmd/dev-chess (local dev, with CHESS_DEV_MODE
// and friends pre-set before Run is called). Both entry points call this same
// function so the boot path is provably identical in dev and production.
package app

import (
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/content"
	applog "github.com/mynameis-nigel/ssh-chess/internal/log"
)

// Run loads config from the environment and serves until an interrupt or
// terminate signal, exiting the process on unrecoverable startup errors.
//
// The sequence is docs/phase1/01-repo-skeleton-and-config.md's twelve steps.
// Steps that belong to packages not yet built are marked with the doc that
// adds them; they are deliberately left as comments rather than stubbed with
// placeholder types, so the boot order is readable now and each later task is
// an insertion rather than a rewrite.
func Run() {
	// 1. Config, reported through the default logger — ours does not exist yet.
	cfg, err := config.Load()
	if err != nil {
		slog.Error("config", "error", err)
		os.Exit(1)
	}

	// 2. The real logger.
	logger := applog.New(cfg.LogLevel, cfg.LogFormat)
	slog.SetDefault(logger)

	// 3. Game content.
	c, err := content.Load(cfg.DataDir)
	if err != nil {
		logger.Error("content load failed", "error", err)
		os.Exit(1)
	}
	logger.Debug("content loaded", "time_controls", len(c.TimeControls))

	// 4. phase2/04: store.Open(ctx, cfg.DBPath) + defer st.Close(), then the
	//    boot reconcile that credits back downtime to in-progress matches.
	// 5. phase1/05: identity.LoadProxyKeys(cfg.ProxyKeysPath) → identity.NewResolver.
	// 6. phase2/02: match.NewManager(...) + server.RegisterShutdownHook(mgr.Shutdown).
	// 7. phase2/03: bot.NewPool(...) + its shutdown hook.
	// 8. phase1/05: server.New(cfg, logger, ...).

	// 9. Signal handling.
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	// 10. phase1/05: serve in a goroutine; a non-ssh.ErrServerClosed error logs
	//     and pushes SIGTERM to done.

	// 11. Dev mode is loud on purpose.
	if cfg.DevMode {
		logger.Warn("dev mode enabled — never set CHESS_DEV_MODE in production")
	}

	// 12. Block, then drain. phase1/05 adds the 30s shutdown context and runs
	//     the shutdown hooks BEFORE srv.Shutdown, so matches flush while the
	//     listener is still up.
	sig := <-done
	logger.Info("shutdown signal", "signal", sig.String())
	logger.Info("shutdown complete")
}
