package server

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"os"
	"path/filepath"

	"charm.land/wish/v2"
	"charm.land/wish/v2/bubbletea"
	"charm.land/wish/v2/logging"
	"charm.land/wish/v2/ratelimiter"
	"github.com/charmbracelet/ssh"
	"golang.org/x/time/rate"

	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/tui"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

type sessionKey struct{}

type sessionState struct {
	id      identity.SessionIdentity
	proxied bool
}

// Server wraps the Wish SSH server.
type Server struct {
	cfg      config.Config
	logger   *slog.Logger
	ssh      *ssh.Server
	identity *identity.Resolver
	theme    theme.Theme
}

// New constructs the SSH server.
func New(cfg config.Config, logger *slog.Logger, resolver *identity.Resolver) (*Server, error) {
	if err := ensureHostKeyDir(cfg.HostKeyPath); err != nil {
		return nil, err
	}
	th, ok := theme.ByName(cfg.Theme)
	if !ok {
		return nil, fmt.Errorf("unknown theme %q", cfg.Theme)
	}

	limits := NewSessionLimits(cfg.MaxConnections, cfg.MaxSessionsPerKey, resolver)
	rl := ratelimiter.NewRateLimiter(rate.Limit(cfg.RateLimitPerSecond), cfg.RateLimitBurst, cfg.RateLimitMaxEntries)
	srv := &Server{cfg: cfg, logger: logger, identity: resolver, theme: th}

	s, err := wish.NewServer(
		wish.WithAddress(cfg.ListenAddr()),
		wish.WithHostKeyPath(cfg.HostKeyPath),
		wish.WithIdleTimeout(cfg.IdleTimeout),
		withVersion(version.Version),
		// Any key is accepted: the key *is* the account. There is nothing to
		// authenticate against, only somebody to identify.
		wish.WithPublicKeyAuth(func(_ ssh.Context, key ssh.PublicKey) bool { return key != nil }),
		// Middleware runs bottom-up, so the effective inbound order is
		// logging → rate limit → session caps → PTY requirement → session
		// attach → Bubble Tea.
		wish.WithMiddleware(
			bubbletea.MiddlewareWithProgramHandler(srv.newTeaProgram),
			srv.attachSession(),
			RequirePTY(),
			limits.Middleware(),
			ratelimiter.Middleware(rl),
			logging.Middleware(),
		),
	)
	if err != nil {
		return nil, fmt.Errorf("create ssh server: %w", err)
	}
	srv.ssh = s
	return srv, nil
}

// withVersion embeds the fleet version in the SSH version-exchange banner (on
// the wire as "SSH-2.0-1.0.0"), so the arcade router's health-check prober
// reads it live on every probe cycle instead of a hand-maintained games.toml
// field — see ../../ssh-arcadelobby/docs/03-games-registry-and-health.md.
//
// It is hand-rolled because wish has no wrapper for it.
func withVersion(v string) ssh.Option {
	return func(srv *ssh.Server) error {
		srv.Version = v
		return nil
	}
}

// attachSession resolves the player's identity and stashes it on the SSH
// context.
//
// It satisfies obligation 1 of the four in
// ../../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md: identity
// resolution branches proxied vs direct in exactly one place.
//
// In Phase 1 it opens nothing — there is no match to open yet. phase2/02 adds
// reconnect lookup and match attachment here; this is written so that is an
// insertion rather than a rewrite.
func (srv *Server) attachSession() func(ssh.Handler) ssh.Handler {
	return func(next ssh.Handler) ssh.Handler {
		return func(s ssh.Session) {
			resolved, err := srv.identity.Resolve(s)
			if err != nil {
				// A malformed proxied username is a hard failure. It must
				// never fall back to treating the connection as direct: the
				// wire key on a proxied session is the *router's*, so falling
				// back would collapse every arcade player onto one account.
				if errors.Is(err, identity.ErrProxiedIdentity) {
					_, _ = io.WriteString(s, identity.ProxiedIdentityMessage())
				} else {
					_, _ = io.WriteString(s, "Could not verify identity. Please try again.\r\n")
				}
				s.Exit(1)
				return
			}

			srv.logger.Debug("session",
				"fingerprint", resolved.Identity.Fingerprint,
				"proxied", resolved.Proxied)

			s.Context().SetValue(sessionKey{}, &sessionState{
				id:      resolved.Identity,
				proxied: resolved.Proxied,
			})
			next(s)
		}
	}
}

func (srv *Server) teaHandler(s ssh.Session) (tui.Model, []tui.ProgramOption) {
	state, _ := s.Context().Value(sessionKey{}).(*sessionState)
	if state == nil {
		return tui.NewErrScreen(), nil
	}
	width, height := 80, 24
	if pty, _, ok := s.Pty(); ok {
		width, height = pty.Window.Width, pty.Window.Height
	}
	return tui.NewGame(state.id, srv.theme, width, height), nil
}

// ListenAndServe starts serving and blocks.
func (srv *Server) ListenAndServe() error {
	srv.logger.Info("ssh server listening", "addr", srv.cfg.ListenAddr(), "version", version.Version)
	return srv.ssh.ListenAndServe()
}

// Shutdown stops accepting connections and waits for the context.
func (srv *Server) Shutdown(ctx context.Context) error {
	return srv.ssh.Shutdown(ctx)
}

func ensureHostKeyDir(path string) error {
	dir := filepath.Dir(path)
	if dir == "." || dir == "" {
		return nil
	}
	return os.MkdirAll(dir, 0o700)
}
