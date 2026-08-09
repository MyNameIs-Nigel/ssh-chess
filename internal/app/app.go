// Package app holds the shared server boot/shutdown sequence used by both
// cmd/ssh-chess (production) and cmd/dev-chess (local dev, with CHESS_DEV_MODE
// and friends pre-set before Run is called). Both entry points call this same
// function so the boot path is provably identical in dev and production.
package app

import (
	"context"
	"errors"
	"log/slog"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/charmbracelet/ssh"

	"github.com/mynameis-nigel/ssh-chess/internal/bot/uci"
	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	applog "github.com/mynameis-nigel/ssh-chess/internal/log"
	"github.com/mynameis-nigel/ssh-chess/internal/match"
	"github.com/mynameis-nigel/ssh-chess/internal/server"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui"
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

	// 4. The store, then the boot reconcile.
	//
	//    Reconcile runs before the listener comes up, and that ordering is the
	//    point: it credits every in-progress match the wall time the process
	//    was not running, and a player who reconnected first would have been
	//    charged for the redeploy before the credit landed.
	bootCtx, cancelBoot := context.WithTimeout(context.Background(), 60*time.Second)
	st, err := store.Open(bootCtx, cfg.DBPath)
	if err != nil {
		cancelBoot()
		logger.Error("store open failed", "path", cfg.DBPath, "error", err)
		os.Exit(1)
	}
	defer func() { _ = st.Close() }()

	if _, err := match.Reconcile(bootCtx, st, time.Now().UnixMilli(), cfg.MatchStaleAfter, logger); err != nil {
		// A reconcile that cannot even read the table is worth failing on: it
		// means the database is not usable, and serving from it would only
		// discover that one player at a time.
		cancelBoot()
		logger.Error("boot reconcile failed", "error", err)
		os.Exit(1)
	}
	cancelBoot()

	// 5. Identity. An empty CHESS_PROXY_KEYS_PATH yields no proxy keys, which
	//    means direct-only — the dev default.
	proxyKeys, err := identity.LoadProxyKeys(cfg.ProxyKeysPath)
	if err != nil {
		logger.Error("proxy keys load failed", "error", err)
		os.Exit(1)
	}
	resolver := identity.NewResolver(cfg.DefaultSlot, proxyKeys)
	logger.Debug("identity ready", "proxy_keys", len(proxyKeys))

	// 6. The match registry.
	matches := match.NewManager(st, c, logger, cfg.AutosaveInterval, cfg.MatchStaleAfter, cfg.MaxSpectators)
	server.RegisterShutdownHook(matches.Shutdown)

	// 7. The Stockfish pool. NewPool probes once, here, and a failed probe is
	//    a warn rather than a fatal: a missing engine means every bot falls
	//    back to the native search, which is a degraded deployment and not a
	//    broken one. The game must still boot and still be playable.
	//
	//    Registered after the match manager so the hooks run matches-first:
	//    flushing a game may need one last engine move, and killing the
	//    engines before the games are safe would be the wrong order.
	pool := uci.NewPool(cfg, logger)
	server.RegisterShutdownHook(pool.Shutdown)

	// 8. The SSH server.
	srv, err := server.New(cfg, logger, resolver, tui.Deps{
		Matches:     matches,
		Store:       st,
		Content:     c,
		Engine:      pool,
		Log:         logger,
		IdleTimeout: cfg.IdleTimeout,
	})
	if err != nil {
		logger.Error("server init failed", "error", err)
		os.Exit(1)
	}

	// 9. Signal handling.
	done := make(chan os.Signal, 1)
	signal.Notify(done, os.Interrupt, syscall.SIGINT, syscall.SIGTERM)

	// 10. Serve.
	go func() {
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
			logger.Error("listen failed", "error", err)
			done <- syscall.SIGTERM
		}
	}()

	// 11. Dev mode is loud on purpose.
	if cfg.DevMode {
		logger.Warn("dev mode enabled — never set CHESS_DEV_MODE in production")
	}

	// 12. Block, then drain. Shutdown hooks run BEFORE srv.Shutdown so that
	//     from phase2/02 every match flushes while the listener is still up.
	sig := <-done
	logger.Info("shutdown signal", "signal", sig.String())

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	if err := server.RunShutdownHooks(shutdownCtx); err != nil {
		logger.Error("shutdown hook failed", "error", err)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil && !errors.Is(err, ssh.ErrServerClosed) {
		logger.Error("shutdown failed", "error", err)
		os.Exit(1)
	}
	logger.Info("shutdown complete")
}
