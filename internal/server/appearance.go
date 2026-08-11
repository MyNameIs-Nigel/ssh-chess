package server

import (
	"context"

	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// ResolvedAppearance is the composed appearance for one session plus the
// literal preference it was resolved from — the value a future Profile UI
// needs to know what to preview versus what to write back
// (redesign/02, "Session and model state").
type ResolvedAppearance struct {
	Appearance theme.Appearance
	Preference store.AppearancePreference
}

// resolveAppearanceFrom applies the redesign/02 fallback policy to a
// (possibly entirely empty) stored preference, resolving chrome, board and
// size independently:
//
// Chrome: a recognized stored theme, else the configured CHESS_THEME.
//
// Board: a recognized stored board_theme; else, only when the stored chrome
// choice was itself recognized, a board matching that resolved chrome name
// (an account that predates independent boards keeps looking the way it
// did); else the configured CHESS_BOARD_THEME when it names a literal board,
// or a board matching the resolved chrome when configured as "match"; else
// DefaultBoard().
//
// Size: a recognized stored board_size, else the configured
// CHESS_BOARD_SIZE, else SizeAuto.
//
// An unrecognized stored literal falls through to the next step for that
// field alone — one bad field never discards the other two.
func (srv *Server) resolveAppearanceFrom(pref store.AppearancePreference) theme.Appearance {
	chrome := srv.defaultChrome
	storedChromeOK := false
	if pref.Chrome != "" {
		if c, ok := theme.ChromeByName(pref.Chrome); ok {
			chrome, storedChromeOK = c, true
		} else {
			srv.logger.Debug("stored chrome theme is not registered; using the configured default",
				"stored", pref.Chrome)
		}
	}

	var board theme.BoardTheme
	switch {
	case pref.Board != "":
		if b, ok := theme.BoardByName(pref.Board); ok {
			board = b
		} else {
			srv.logger.Debug("stored board theme is not registered; using the configured default",
				"stored", pref.Board)
			board = srv.configuredBoard(chrome)
		}
	case storedChromeOK:
		if b, ok := theme.BoardByName(chrome.Name); ok {
			board = b
		} else {
			board = theme.DefaultBoard()
		}
	default:
		board = srv.configuredBoard(chrome)
	}

	size := srv.defaultSize
	if pref.Size != "" {
		if s, ok := theme.ParseBoardSize(pref.Size); ok {
			size = s
		} else {
			srv.logger.Debug("stored board size is not recognized; using the configured default",
				"stored", pref.Size)
		}
	}

	return theme.Appearance{Chrome: chrome, Board: board, Size: size}
}

// configuredBoard applies CHESS_BOARD_THEME, resolving the "match" sentinel
// against the already-resolved chrome.
func (srv *Server) configuredBoard(chrome theme.ChromeTheme) theme.BoardTheme {
	if srv.cfg.BoardTheme != "match" {
		if b, ok := theme.BoardByName(srv.cfg.BoardTheme); ok {
			return b
		}
	}
	if b, ok := theme.BoardByName(chrome.Name); ok {
		return b
	}
	return theme.DefaultBoard()
}

// defaultAppearance is the config-only resolution: what a session gets
// before any store read, or when there is no store at all.
func (srv *Server) defaultAppearance() theme.Appearance {
	return srv.resolveAppearanceFrom(store.AppearancePreference{})
}

// resolveAppearance resolves a session's appearance against the store. It
// assumes srv.deps.Store is non-nil; callers guard that the same way
// openAccount already guards every other store read.
func (srv *Server) resolveAppearance(ctx context.Context, fingerprint string) ResolvedAppearance {
	pref, err := srv.deps.Store.Appearance(ctx, fingerprint)
	if err != nil {
		srv.logger.Error("could not read the player's appearance preference",
			"fingerprint", fingerprint, "error", err)
		pref = store.AppearancePreference{}
	}
	return ResolvedAppearance{Appearance: srv.resolveAppearanceFrom(pref), Preference: pref}
}
