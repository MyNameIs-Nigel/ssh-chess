package server

import (
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/config"
	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	applog "github.com/mynameis-nigel/ssh-chess/internal/log"
	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// appearanceServer builds a server whose configuration asks for the given theme,
// board theme and board size.
func appearanceServer(t *testing.T, themeName, boardTheme, size string) *Server {
	t.Helper()
	cfg := testConfig(t)
	cfg.Theme, cfg.BoardTheme, cfg.BoardSize = themeName, boardTheme, size
	srv, err := New(cfg, applog.New("error", "text"), identity.NewResolver("default", nil), tui.Deps{})
	if err != nil {
		t.Fatalf("CHESS_THEME=%s CHESS_BOARD_THEME=%s CHESS_BOARD_SIZE=%s: %v", themeName, boardTheme, size, err)
	}
	return srv
}

// summary is an appearance as one comparable line.
func summary(a theme.Appearance) string {
	s := a.Board.Name + "/" + a.Pieces.String() + "/" + a.Size.String()
	if !a.Labels {
		s += "/no-labels"
	}
	if a.Plain() {
		s += "/plain"
	}
	return s
}

// TestResolveAppearance table-drives the resolution policy: a stored value this
// release recognises, else the configured default, else the built-in one — each
// field on its own, so one unrecognised value never discards the others.
// resolveAppearanceFrom is a pure function of the configuration and a preference,
// so these run against a server with no store attached.
func TestResolveAppearance(t *testing.T) {
	// testConfig sets CHESS_THEME=phosphor, CHESS_BOARD_THEME=match, size auto:
	// a retired name, whose board was the blue one, so the configured board is
	// Slate and a stored value is told apart from the built-in Walnut.
	srv := appearanceServer(t, "phosphor", "match", "auto")

	cases := []struct {
		name string
		pref store.AppearancePreference
		want string
	}{
		{"nothing stored is the configured board and the built-in rest", store.AppearancePreference{}, "slate/pixel/auto"},
		{"a stored board wins over the configured one", store.AppearancePreference{Board: "tournament"}, "tournament/pixel/auto"},
		{"a stored board of the built-in default is still stored", store.AppearancePreference{Board: "walnut"}, "walnut/pixel/auto"},
		{"a stored piece style", store.AppearancePreference{Pieces: "letters"}, "slate/letters/auto"},
		{"labels stored off", store.AppearancePreference{Labels: store.FlagOff}, "slate/pixel/auto/no-labels"},
		{"labels stored on", store.AppearancePreference{Labels: store.FlagOn}, "slate/pixel/auto"},
		{"plain stored on", store.AppearancePreference{Plain: store.FlagOn}, "slate/pixel/auto/plain"},
		{"a stored size wins over the configured one", store.AppearancePreference{Size: "large"}, "slate/pixel/large"},
		{
			"every field stored",
			store.AppearancePreference{Board: "tournament", Pieces: "figurine", Size: "compact", Labels: store.FlagOff, Plain: store.FlagOn},
			"tournament/figurine/compact/no-labels/plain",
		},

		// An unrecognised literal falls through for that field alone.
		{"an unknown board falls to the configured one", store.AppearancePreference{Board: "retired-board"}, "slate/pixel/auto"},
		{"an unknown piece style falls to pixel", store.AppearancePreference{Pieces: "emoji"}, "slate/pixel/auto"},
		{"an unknown size falls to the configured one", store.AppearancePreference{Size: "gigantic"}, "slate/pixel/auto"},
		{
			"one bad field does not discard the others",
			store.AppearancePreference{Board: "retired-board", Pieces: "letters", Size: "large", Plain: store.FlagOn},
			"slate/letters/large/plain",
		},
		// The v3 migration rewrote retired names into current ones, so the resolver
		// reads only current ones: a retired name that is somehow still there is
		// simply unknown, and the player gets the configured board.
		{"a retired board name is unknown here", store.AppearancePreference{Board: "ivory"}, "slate/pixel/auto"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			if got := summary(srv.resolveAppearanceFrom(c.pref)); got != c.want {
				t.Errorf("resolved %s, want %s", got, c.want)
			}
		})
	}
}

// TestConfiguredDefaultsKeepEveryOldValue: CHESS_THEME and CHESS_BOARD_THEME take
// every value they ever took, and each means what it nearly always meant. A
// deployment file written before four themes were retired still boots, and what
// it gets is the nearest thing that exists.
func TestConfiguredDefaultsKeepEveryOldValue(t *testing.T) {
	for _, c := range []struct {
		theme, board, want string
	}{
		// CHESS_THEME alone, with CHESS_BOARD_THEME=match: brutalist is plain and
		// every other name is Clubhouse, with the board that name came with.
		{"clubhouse", "match", "walnut/pixel/auto"},
		{"ivory", "match", "walnut/pixel/auto"},
		{"parchment", "match", "walnut/pixel/auto"},
		{"phosphor", "match", "slate/pixel/auto"},
		{"neon", "match", "slate/pixel/auto"},
		{"brutalist", "match", "walnut/pixel/auto/plain"},

		// CHESS_BOARD_THEME as a literal, under the default chrome.
		{"clubhouse", "walnut", "walnut/pixel/auto"},
		{"clubhouse", "tournament", "tournament/pixel/auto"},
		{"clubhouse", "slate", "slate/pixel/auto"},
		{"clubhouse", "ivory", "walnut/pixel/auto"},
		{"clubhouse", "parchment", "walnut/pixel/auto"},
		{"clubhouse", "phosphor", "slate/pixel/auto"},
		{"clubhouse", "neon", "slate/pixel/auto"},
		{"clubhouse", "brutalist", "walnut/pixel/auto/plain"},

		// Both: plain from either, the board from the literal.
		{"brutalist", "tournament", "tournament/pixel/auto/plain"},
		{"phosphor", "ivory", "walnut/pixel/auto"},
		{"ivory", "neon", "slate/pixel/auto"},
	} {
		t.Run(c.theme+"+"+c.board, func(t *testing.T) {
			srv := appearanceServer(t, c.theme, c.board, "auto")
			if got := summary(srv.defaultAppearance()); got != c.want {
				t.Errorf("CHESS_THEME=%s CHESS_BOARD_THEME=%s gives %s, want %s", c.theme, c.board, got, c.want)
			}
		})
	}
}

// TestAStoredPlainChoiceBeatsTheConfiguredOne: a deployment that defaults to
// plain still lets a player turn it off, and one that does not lets them turn it
// on — the stored choice is the first step of resolution, whichever way it points.
func TestAStoredPlainChoiceBeatsTheConfiguredOne(t *testing.T) {
	plainByDefault := appearanceServer(t, "brutalist", "match", "auto")
	if !plainByDefault.defaultAppearance().Plain() {
		t.Fatal("setup: brutalist did not default to plain")
	}
	if plainByDefault.resolveAppearanceFrom(store.AppearancePreference{Plain: store.FlagOff}).Plain() {
		t.Error("a player who turned plain off was put back in it by CHESS_THEME=brutalist")
	}
	if !plainByDefault.resolveAppearanceFrom(store.AppearancePreference{}).Plain() {
		t.Error("a player who never chose lost the configured plain default")
	}

	coloured := appearanceServer(t, "clubhouse", "match", "auto")
	if !coloured.resolveAppearanceFrom(store.AppearancePreference{Plain: store.FlagOn}).Plain() {
		t.Error("a stored plain choice was ignored")
	}
}

// TestConfiguredSize: CHESS_BOARD_SIZE is the default for a player who never
// chose one, and every value it ever took still parses.
func TestConfiguredSize(t *testing.T) {
	for _, size := range theme.BoardSizeNames() {
		srv := appearanceServer(t, "clubhouse", "match", size)
		if got := srv.defaultAppearance().Size.String(); got != size {
			t.Errorf("CHESS_BOARD_SIZE=%s gives %s", size, got)
		}
	}
}

// TestResolveAppearanceReadsTheStore is resolveAppearance's own coverage (as
// opposed to resolveAppearanceFrom's pure-function table above): it must read a
// real stored preference and fall back to config-only defaults when the account
// row does not exist yet.
func TestResolveAppearanceReadsTheStore(t *testing.T) {
	srv, st := storeServer(t)
	ctx := t.Context()

	// No account yet: resolveAppearance must not fail, and must fall back to
	// config-only defaults exactly like defaultAppearance().
	resolved := srv.resolveAppearance(ctx, "fp-nobody")
	want := srv.defaultAppearance()
	if resolved.Appearance != want {
		t.Errorf("resolveAppearance with no account = %+v, want the config default %+v", resolved.Appearance, want)
	}

	if err := st.TouchAccount(ctx, accountFP, accountKey, "IRON BISHOP #7fq3", 1000); err != nil {
		t.Fatalf("touch: %v", err)
	}
	stored := store.AppearancePreference{Board: "tournament", Pieces: "figurine", Size: "large", Labels: store.FlagOff, Plain: store.FlagOn}
	if err := st.SetAppearance(ctx, accountFP, stored); err != nil {
		t.Fatalf("set appearance: %v", err)
	}

	resolved = srv.resolveAppearance(ctx, accountFP)
	if got, want := summary(resolved.Appearance), "tournament/figurine/large/no-labels/plain"; got != want {
		t.Errorf("resolveAppearance = %s, want %s", got, want)
	}
	if resolved.Preference != stored {
		t.Errorf("Preference = %+v, want the literal stored values %+v", resolved.Preference, stored)
	}
}

// TestNewPlayersGetClubhouseWalnutAndPixel: with the shipped configuration
// defaults (CHESS_THEME unset, CHESS_BOARD_THEME=match) a player with nothing
// stored gets the finished look — lettered pixel pieces on a Walnut board.
func TestNewPlayersGetClubhouseWalnutAndPixel(t *testing.T) {
	t.Setenv("CHESS_THEME", "")
	t.Setenv("CHESS_BOARD_THEME", "")
	t.Setenv("CHESS_BOARD_SIZE", "")
	cfg, err := config.Load()
	if err != nil {
		t.Fatal(err)
	}
	cfg.HostKeyPath, cfg.DBPath = testConfig(t).HostKeyPath, testConfig(t).DBPath
	srv, err := New(cfg, applog.New("error", "text"), identity.NewResolver("default", nil), tui.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	got := srv.defaultAppearance()
	if summary(got) != "walnut/pixel/auto" || !got.Labels || got.Plain() {
		t.Errorf("a new player gets %s (labels %v), want walnut/pixel/auto with labels on and colour", summary(got), got.Labels)
	}
}
