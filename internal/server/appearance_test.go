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

// TestResolveAppearance table-drives the redesign/02 fallback policy: the
// required "Existing users and defaults" examples, plus independent
// per-field fallback for an unrecognized literal in any one of the three
// stored values. resolveAppearanceFrom is a pure function of cfg and a
// preference value, so these run against a server with no store attached.
func TestResolveAppearance(t *testing.T) {
	srv, err := New(testConfig(t), applog.New("error", "text"), identity.NewResolver("default", nil), tui.Deps{})
	if err != nil {
		t.Fatal(err)
	}
	// testConfig sets Theme=phosphor, BoardTheme=match, BoardSize=auto.

	cases := []struct {
		name       string
		pref       store.AppearancePreference
		wantChrome string
		wantBoard  string
		wantSize   string
	}{
		{
			name:       "no account at all resolves to configured chrome/board/size",
			pref:       store.AppearancePreference{},
			wantChrome: "phosphor",
			wantBoard:  "phosphor",
			wantSize:   "auto",
		},
		{
			name:       "stored chrome, new columns empty derives board from that chrome",
			pref:       store.AppearancePreference{Chrome: "parchment"},
			wantChrome: "parchment",
			wantBoard:  "parchment",
			wantSize:   "auto",
		},
		{
			name:       "stored chrome, board and size all explicit",
			pref:       store.AppearancePreference{Chrome: "parchment", Board: "ivory", Size: "large"},
			wantChrome: "parchment",
			wantBoard:  "ivory",
			wantSize:   "large",
		},
		{
			name:       "retired chrome falls back to config, valid board is retained",
			pref:       store.AppearancePreference{Chrome: "solarized-retired", Board: "ivory"},
			wantChrome: "phosphor",
			wantBoard:  "ivory",
			wantSize:   "auto",
		},
		{
			name:       "brutalist chrome retains a stored board preference",
			pref:       store.AppearancePreference{Chrome: "brutalist", Board: "ivory"},
			wantChrome: "brutalist",
			wantBoard:  "ivory",
			wantSize:   "auto",
		},
		{
			name:       "unrecognized stored board with no recognized stored chrome falls to config",
			pref:       store.AppearancePreference{Board: "retired-board"},
			wantChrome: "phosphor",
			wantBoard:  "phosphor",
			wantSize:   "auto",
		},
		{
			// Step 3/4 (config) is reached because the *board* is unrecognized
			// (step 2 requires an empty stored board, not merely a bad one) —
			// and with CHESS_BOARD_THEME=match, config resolves to a board
			// matching whichever chrome actually resolved, Ivory here, not the
			// raw CHESS_THEME default.
			name:       "unrecognized stored board with a recognized stored chrome falls to config, matching the resolved chrome",
			pref:       store.AppearancePreference{Chrome: "ivory", Board: "retired-board"},
			wantChrome: "ivory",
			wantBoard:  "ivory",
			wantSize:   "auto",
		},
		{
			name:       "unrecognized stored size falls back to configured size independently",
			pref:       store.AppearancePreference{Chrome: "ivory", Board: "ivory", Size: "gigantic"},
			wantChrome: "ivory",
			wantBoard:  "ivory",
			wantSize:   "auto",
		},
		{
			name:       "empty stored values behave exactly like no account",
			pref:       store.AppearancePreference{Chrome: "", Board: "", Size: ""},
			wantChrome: "phosphor",
			wantBoard:  "phosphor",
			wantSize:   "auto",
		},
	}

	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got := srv.resolveAppearanceFrom(c.pref)
			if got.Chrome.Name != c.wantChrome {
				t.Errorf("Chrome = %q, want %q", got.Chrome.Name, c.wantChrome)
			}
			if got.Board.Name != c.wantBoard {
				t.Errorf("Board = %q, want %q", got.Board.Name, c.wantBoard)
			}
			if got.Size.String() != c.wantSize {
				t.Errorf("Size = %q, want %q", got.Size.String(), c.wantSize)
			}
		})
	}
}

// TestResolveAppearanceWithLiteralBoardConfig covers CHESS_BOARD_THEME set to
// a literal name rather than "match" — the literal wins over a chrome match
// whenever no stored board preference exists at all.
func TestResolveAppearanceWithLiteralBoardConfig(t *testing.T) {
	cfg := testConfig(t)
	cfg.BoardTheme = "neon"
	srv, err := New(cfg, applog.New("error", "text"), identity.NewResolver("default", nil), tui.Deps{})
	if err != nil {
		t.Fatal(err)
	}

	got := srv.resolveAppearanceFrom(store.AppearancePreference{})
	if got.Board.Name != "neon" {
		t.Errorf("Board = %q, want the configured literal neon", got.Board.Name)
	}

	// A recognized stored chrome with no stored board still derives from the
	// stored chrome, not the configured literal — redesign/02's step 2 must
	// precede config.
	got = srv.resolveAppearanceFrom(store.AppearancePreference{Chrome: "parchment"})
	if got.Board.Name != "parchment" {
		t.Errorf("Board = %q, want parchment (derived from the stored chrome, ahead of the configured literal)", got.Board.Name)
	}
}

// TestResolveAppearanceFreshAccountDefaults is the "New account under
// defaults" example verbatim: Ivory/Ivory/Auto when config is untouched.
func TestResolveAppearanceFreshAccountDefaults(t *testing.T) {
	cfg := testConfig(t)
	cfg.Theme = "ivory"
	cfg.BoardTheme = "match"
	cfg.BoardSize = "auto"
	srv, err := New(cfg, applog.New("error", "text"), identity.NewResolver("default", nil), tui.Deps{})
	if err != nil {
		t.Fatal(err)
	}

	got := srv.resolveAppearanceFrom(store.AppearancePreference{})
	if got.Chrome.Name != "ivory" || got.Board.Name != "ivory" || got.Size.String() != "auto" {
		t.Errorf("fresh-account defaults = %s/%s/%s, want ivory/ivory/auto",
			got.Chrome.Name, got.Board.Name, got.Size)
	}
}

// TestResolveAppearanceReadsTheStore is resolveAppearance's own coverage (as
// opposed to resolveAppearanceFrom's pure-function table above): it must
// read a real stored preference and fall back to config-only defaults when
// the account row does not exist yet.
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
	if err := st.SetAppearance(ctx, accountFP, store.AppearancePreference{Chrome: "parchment", Board: "ivory", Size: "large"}); err != nil {
		t.Fatalf("set appearance: %v", err)
	}

	resolved = srv.resolveAppearance(ctx, accountFP)
	if resolved.Appearance.Chrome.Name != "parchment" || resolved.Appearance.Board.Name != "ivory" ||
		resolved.Appearance.Size != theme.SizeLarge {
		t.Errorf("resolveAppearance = %+v, want parchment/ivory/large", resolved.Appearance)
	}
	if resolved.Preference.Chrome != "parchment" || resolved.Preference.Board != "ivory" || resolved.Preference.Size != "large" {
		t.Errorf("Preference = %+v, want the literal stored values", resolved.Preference)
	}
}

// TestNewPlayersGetClubhouseAndWalnut: with the shipped configuration
// defaults (CHESS_THEME unset, CHESS_BOARD_THEME=match) a player with nothing
// stored gets the finished look. Walnut is not named "clubhouse", so this also
// proves the "match" sentinel falls through to the default board rather than
// to a board that does not exist.
func TestNewPlayersGetClubhouseAndWalnut(t *testing.T) {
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

	for name, tc := range map[string]struct {
		pref                  store.AppearancePreference
		wantChrome, wantBoard string
	}{
		"nothing stored":                                  {store.AppearancePreference{}, "clubhouse", "walnut"},
		"clubhouse stored, no board":                      {store.AppearancePreference{Chrome: "clubhouse"}, "clubhouse", "walnut"},
		"new names round-trip":                            {store.AppearancePreference{Chrome: "clubhouse", Board: "walnut"}, "clubhouse", "walnut"},
		"an existing player keeps ivory":                  {store.AppearancePreference{Chrome: "ivory", Board: "ivory", Size: "large"}, "ivory", "ivory"},
		"an old chrome-only row keeps its matching board": {store.AppearancePreference{Chrome: "neon"}, "neon", "neon"},
	} {
		got := srv.resolveAppearanceFrom(tc.pref)
		if got.Chrome.Name != tc.wantChrome || got.Board.Name != tc.wantBoard {
			t.Errorf("%s: got %s/%s, want %s/%s", name, got.Chrome.Name, got.Board.Name, tc.wantChrome, tc.wantBoard)
		}
	}
}
