package server

import (
	"context"
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// ResolvedAppearance is the composed appearance for one session plus the
// literal preference it was resolved from — the value the Profile page needs to
// know what to preview versus what to write back.
type ResolvedAppearance struct {
	Appearance theme.Appearance
	Preference store.AppearancePreference
}

// appearanceDefaults are what CHESS_THEME, CHESS_BOARD_THEME and
// CHESS_BOARD_SIZE ask for, resolved once at boot. They are the middle step of
// resolution: what a player who has not chosen gets before the built-in default.
type appearanceDefaults struct {
	board theme.BoardPalette
	plain bool
	size  theme.BoardSize
}

// configuredAppearance reads the configuration's appearance, which Load has
// already validated.
//
// There is one look now, so CHESS_THEME decides only whether plain mode is on
// (brutalist) and, through CHESS_BOARD_THEME=match, which board follows: a
// deployment that set CHESS_THEME=phosphor keeps a blue board. A literal
// CHESS_BOARD_THEME names the board itself, and brutalist there means plain,
// as it does everywhere else.
func configuredAppearance(cfg config.Config) (appearanceDefaults, error) {
	chrome, ok := theme.ParseChromeChoice(cfg.Theme)
	if !ok {
		return appearanceDefaults{}, fmt.Errorf("unknown theme %q", cfg.Theme)
	}
	size, ok := theme.ParseBoardSize(cfg.BoardSize)
	if !ok {
		return appearanceDefaults{}, fmt.Errorf("unknown board size %q", cfg.BoardSize)
	}
	choice := chrome
	if cfg.BoardTheme != "match" {
		if choice, ok = theme.ParseBoardChoice(cfg.BoardTheme); !ok {
			return appearanceDefaults{}, fmt.Errorf("unknown board theme %q", cfg.BoardTheme)
		}
		choice.Plain = choice.Plain || chrome.Plain
	}
	board, ok := theme.PaletteByName(choice.Palette)
	if !ok {
		return appearanceDefaults{}, fmt.Errorf("board theme %q resolves to no palette", cfg.BoardTheme)
	}
	return appearanceDefaults{board: board, plain: choice.Plain, size: size}, nil
}

// resolveAppearanceFrom resolves a (possibly entirely empty) stored preference.
// Every field is resolved on its own: a stored value this release recognises,
// else the configured default, else the built-in one.
//
//	Board    a stored palette, else CHESS_BOARD_THEME (or CHESS_THEME), else Walnut
//	Pieces   a stored style, else Pixel
//	Labels   a stored choice, else on
//	Plain    a stored choice, else on only if CHESS_THEME asks for brutalist
//	Size     a stored size, else CHESS_BOARD_SIZE, else Auto
//
// An unrecognised stored literal falls through to the next step for that field
// alone — one bad field never discards the others. The stored chrome is not read
// at all: Clubhouse is the only look, and the v3 migration has already folded
// what players stored there into Board and Plain.
func (srv *Server) resolveAppearanceFrom(pref store.AppearancePreference) theme.Appearance {
	a := theme.Default()
	a.Board, a.Size = srv.defaults.board, srv.defaults.size

	if pref.Board != "" {
		if p, ok := theme.PaletteByName(pref.Board); ok {
			a.Board = p
		} else {
			srv.logger.Debug("stored board is not recognized; using the configured default", "stored", pref.Board)
		}
	}
	if pref.Pieces != "" {
		if p, ok := theme.ParsePieceStyle(pref.Pieces); ok {
			a.Pieces = p
		} else {
			srv.logger.Debug("stored piece style is not recognized; using the default", "stored", pref.Pieces)
		}
	}
	a.Labels = pref.Labels.Or(a.Labels)
	if pref.Size != "" {
		if s, ok := theme.ParseBoardSize(pref.Size); ok {
			a.Size = s
		} else {
			srv.logger.Debug("stored board size is not recognized; using the configured default", "stored", pref.Size)
		}
	}
	return a.WithPlain(pref.Plain.Or(srv.defaults.plain))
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
