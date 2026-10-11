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
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

type sessionKey struct{}

type sessionState struct {
	id         identity.SessionIdentity
	proxied    bool
	handle     string
	appearance theme.Appearance
	pref       store.AppearancePreference
	resumeID   string
	record     store.Record
}

// Server wraps the Wish SSH server.
type Server struct {
	cfg      config.Config
	logger   *slog.Logger
	ssh      *ssh.Server
	identity *identity.Resolver

	// defaultChrome and defaultSize are the boot-validated config defaults
	// used by resolveAppearanceFrom. Board has no equivalent field: its
	// configured default depends on the resolved chrome (the "match"
	// sentinel), so it is computed per-resolution by configuredBoard rather
	// than once at boot.
	defaultChrome theme.ChromeTheme
	defaultSize   theme.BoardSize

	deps tui.Deps
}

// New constructs the SSH server.
//
// deps carries what a session needs from the rest of the process — the match
// manager, the store, the content and the engine pool. It is passed whole
// rather than as four fields so that adding a fifth is a change in app.Run
// and nowhere else.
func New(cfg config.Config, logger *slog.Logger, resolver *identity.Resolver, deps tui.Deps) (*Server, error) {
	if err := ensureHostKeyDir(cfg.HostKeyPath); err != nil {
		return nil, err
	}
	chrome, ok := theme.ChromeByName(cfg.Theme)
	if !ok {
		return nil, fmt.Errorf("unknown theme %q", cfg.Theme)
	}
	size, ok := theme.ParseBoardSize(cfg.BoardSize)
	if !ok {
		return nil, fmt.Errorf("unknown board size %q", cfg.BoardSize)
	}
	if cfg.BoardTheme != "match" {
		if _, ok := theme.BoardByName(cfg.BoardTheme); !ok {
			return nil, fmt.Errorf("unknown board theme %q", cfg.BoardTheme)
		}
	}

	limits := NewSessionLimits(cfg.MaxConnections, cfg.MaxSessionsPerKey, resolver)
	rl := ratelimiter.NewRateLimiter(rate.Limit(cfg.RateLimitPerSecond), cfg.RateLimitBurst, cfg.RateLimitMaxEntries)
	if deps.IdleTimeout == 0 {
		deps.IdleTimeout = cfg.IdleTimeout
	}
	srv := &Server{
		cfg: cfg, logger: logger, identity: resolver,
		defaultChrome: chrome, defaultSize: size,
		deps: deps,
	}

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
			scopeSession(),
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
// It also opens the player's account: their handle, their stored theme, their
// record, and the id of a match they left running. All of that is read once,
// here, so the model starts with everything it needs and never has to ask the
// database a question mid-keystroke.
func (srv *Server) attachSession() func(ssh.Handler) ssh.Handler {
	return func(next ssh.Handler) ssh.Handler {
		return func(s ssh.Session) {
			resolved, err := srv.identity.Resolve(s)
			if err != nil {
				// A malformed proxied username is a hard failure. It must
				// never fall back to treating the connection as direct: the
				// wire key on a proxied session is the *router's*, so falling
				// back would collapse every arcade player onto one account.
				if errors.Is(err, identity.ErrGuestRequiresKey) {
					_, _ = io.WriteString(s, identity.GuestRequiresKeyMessage())
				} else if errors.Is(err, identity.ErrProxiedIdentity) {
					_, _ = io.WriteString(s, identity.ProxiedIdentityMessage())
				} else {
					_, _ = io.WriteString(s, "Could not verify identity. Please try again.\r\n")
				}
				s.Exit(1)
				return
			}

			state := &sessionState{
				id:         resolved.Identity,
				proxied:    resolved.Proxied,
				appearance: srv.defaultAppearance(),
			}
			srv.openAccount(s.Context(), state, resolved.Identity, resolved.PublicKey)

			srv.logger.Debug("session",
				"fingerprint", resolved.Identity.Fingerprint,
				"handle", state.handle,
				"proxied", resolved.Proxied,
				"resuming", state.resumeID != "")

			s.Context().SetValue(sessionKey{}, state)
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
	return tui.NewGame(tui.Session{
		Identity:   state.id,
		Handle:     state.handle,
		Appearance: state.appearance,
		Preference: state.pref,
		Width:      width,
		Height:     height,
		ResumeID:   state.resumeID,
		Record:     state.record,
	}, srv.deps), nil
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
