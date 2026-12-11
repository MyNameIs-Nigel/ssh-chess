package config

import (
	"strings"
	"testing"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// allEnv is every CHESS_* variable Load reads. clearEnv blanks all of them so
// a developer's own environment can never change what these tests assert, and
// so a new variable added to Load without being added here shows up as a
// flaky default test rather than passing silently.
var allEnv = []string{
	"CHESS_LISTEN_HOST",
	"CHESS_LISTEN_PORT",
	"CHESS_HOST_KEY_PATH",
	"CHESS_IDLE_TIMEOUT",
	"CHESS_MAX_SESSIONS_PER_KEY",
	"CHESS_MAX_CONNECTIONS",
	"CHESS_DEFAULT_SLOT",
	"CHESS_LOG_LEVEL",
	"CHESS_LOG_FORMAT",
	"CHESS_RATE_LIMIT_PER_SECOND",
	"CHESS_RATE_LIMIT_BURST",
	"CHESS_RATE_LIMIT_MAX_IPS",
	"CHESS_DB_PATH",
	"CHESS_AUTOSAVE_INTERVAL",
	"CHESS_DATA_DIR",
	"CHESS_PROXY_KEYS_PATH",
	"CHESS_THEME",
	"CHESS_BOARD_THEME",
	"CHESS_BOARD_SIZE",
	"CHESS_DEV_MODE",
	"CHESS_ENABLE_HARD",
	"CHESS_MATCH_STALE_AFTER",
	"CHESS_MAX_SPECTATORS",
}

func clearEnv(t *testing.T) {
	t.Helper()
	for _, k := range allEnv {
		t.Setenv(k, "")
	}
}

func TestLoadDefaults(t *testing.T) {
	clearEnv(t)

	cfg, err := Load()
	if err != nil {
		t.Fatalf("Load() with a blank environment: %v", err)
	}

	checks := []struct {
		name string
		got  any
		want any
	}{
		{"ListenHost", cfg.ListenHost, "0.0.0.0"},
		{"ListenPort", cfg.ListenPort, 22},
		{"HostKeyPath", cfg.HostKeyPath, "var/ssh_host_key"},
		{"IdleTimeout", cfg.IdleTimeout, 30 * time.Minute},
		{"MaxSessionsPerKey", cfg.MaxSessionsPerKey, 2},
		{"MaxConnections", cfg.MaxConnections, 100},
		{"DefaultSlot", cfg.DefaultSlot, "default"},
		{"LogLevel", cfg.LogLevel, "info"},
		{"LogFormat", cfg.LogFormat, "text"},
		{"RateLimitPerSecond", cfg.RateLimitPerSecond, float64(2)},
		{"RateLimitBurst", cfg.RateLimitBurst, 5},
		{"RateLimitMaxEntries", cfg.RateLimitMaxEntries, 1000},
		{"DBPath", cfg.DBPath, "var/chess.db"},
		{"AutosaveInterval", cfg.AutosaveInterval, 10 * time.Second},
		{"DataDir", cfg.DataDir, ""},
		{"ProxyKeysPath", cfg.ProxyKeysPath, ""},
		{"Theme", cfg.Theme, "clubhouse"},
		{"BoardTheme", cfg.BoardTheme, "match"},
		{"BoardSize", cfg.BoardSize, "auto"},
		{"DevMode", cfg.DevMode, false},
		{"EnableHard", cfg.EnableHard, false},
		{"MatchStaleAfter", cfg.MatchStaleAfter, 24 * time.Hour},
		{"MaxSpectators", cfg.MaxSpectators, 32},
	}
	for _, c := range checks {
		if c.got != c.want {
			t.Errorf("%s = %v, want %v", c.name, c.got, c.want)
		}
	}
}

func TestListenAddr(t *testing.T) {
	clearEnv(t)
	t.Setenv("CHESS_LISTEN_HOST", "127.0.0.1")
	t.Setenv("CHESS_LISTEN_PORT", "2225")

	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if got := cfg.ListenAddr(); got != "127.0.0.1:2225" {
		t.Fatalf("ListenAddr() = %q, want %q", got, "127.0.0.1:2225")
	}
}

// TestLoadRejects covers both halves of the parse-then-validate split: an
// unparseable value for every typed field, and an out-of-range value for
// every field with a documented constraint. Every error must name the
// environment variable at fault — an operator reading a boot failure in a
// container log has nothing else to go on.
func TestLoadRejects(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
	}{
		// Unparseable values, one per typed field.
		{"port not an integer", "CHESS_LISTEN_PORT", "twenty-two"},
		{"idle timeout not a duration", "CHESS_IDLE_TIMEOUT", "soon"},
		{"sessions per key not an integer", "CHESS_MAX_SESSIONS_PER_KEY", "two"},
		{"connections not an integer", "CHESS_MAX_CONNECTIONS", "lots"},
		{"rate limit not a float", "CHESS_RATE_LIMIT_PER_SECOND", "fast"},
		{"burst not an integer", "CHESS_RATE_LIMIT_BURST", "five"},
		{"max ips not an integer", "CHESS_RATE_LIMIT_MAX_IPS", "thousand"},
		{"autosave not a duration", "CHESS_AUTOSAVE_INTERVAL", "often"},
		{"stale after not a duration", "CHESS_MATCH_STALE_AFTER", "a day"},
		{"max spectators not an integer", "CHESS_MAX_SPECTATORS", "many"},

		// Out-of-range values.
		{"port too high", "CHESS_LISTEN_PORT", "70000"},
		{"port zero", "CHESS_LISTEN_PORT", "0"},
		{"port negative", "CHESS_LISTEN_PORT", "-1"},
		{"idle timeout negative", "CHESS_IDLE_TIMEOUT", "-1s"},
		{"sessions per key zero", "CHESS_MAX_SESSIONS_PER_KEY", "0"},
		{"connections zero", "CHESS_MAX_CONNECTIONS", "0"},
		{"log format unknown", "CHESS_LOG_FORMAT", "xml"},
		{"rate limit zero", "CHESS_RATE_LIMIT_PER_SECOND", "0"},
		{"rate limit negative", "CHESS_RATE_LIMIT_PER_SECOND", "-1"},
		{"burst zero", "CHESS_RATE_LIMIT_BURST", "0"},
		{"max ips zero", "CHESS_RATE_LIMIT_MAX_IPS", "0"},
		{"autosave below one second", "CHESS_AUTOSAVE_INTERVAL", "500ms"},
		{"stale after below one minute", "CHESS_MATCH_STALE_AFTER", "30s"},
		{"max spectators negative", "CHESS_MAX_SPECTATORS", "-1"},
		{"unknown theme", "CHESS_THEME", "solarized"},
		{"unknown board theme", "CHESS_BOARD_THEME", "solarized"},
		{"unknown board size", "CHESS_BOARD_SIZE", "huge"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(tc.key, tc.value)

			_, err := Load()
			if err == nil {
				t.Fatalf("Load() with %s=%q succeeded, want an error", tc.key, tc.value)
			}
			if !strings.Contains(err.Error(), tc.key) {
				t.Fatalf("error %q does not name %s", err, tc.key)
			}
		})
	}
}

// TestLoadAccepts guards the values that look wrong but are deliberate.
func TestLoadAccepts(t *testing.T) {
	cases := []struct {
		name  string
		key   string
		value string
		check func(*testing.T, Config)
	}{
		{
			name: "max spectators zero disables spectating",
			key:  "CHESS_MAX_SPECTATORS", value: "0",
			check: func(t *testing.T, c Config) {
				if c.MaxSpectators != 0 {
					t.Fatalf("MaxSpectators = %d, want 0", c.MaxSpectators)
				}
			},
		},
		{
			name: "idle timeout zero means no idle kick",
			key:  "CHESS_IDLE_TIMEOUT", value: "0s",
			check: func(t *testing.T, c Config) {
				if c.IdleTimeout != 0 {
					t.Fatalf("IdleTimeout = %v, want 0", c.IdleTimeout)
				}
			},
		},
		{
			name: "dev mode is any non-empty value",
			key:  "CHESS_DEV_MODE", value: "0",
			check: func(t *testing.T, c Config) {
				if !c.DevMode {
					t.Fatal("DevMode = false, want true — any non-empty value enables it")
				}
			},
		},
		{
			name: "json log format",
			key:  "CHESS_LOG_FORMAT", value: "json",
			check: func(t *testing.T, c Config) {
				if c.LogFormat != "json" {
					t.Fatalf("LogFormat = %q, want json", c.LogFormat)
				}
			},
		},
		{
			name: "a registered theme",
			key:  "CHESS_THEME", value: "brutalist",
			check: func(t *testing.T, c Config) {
				if c.Theme != "brutalist" {
					t.Fatalf("Theme = %q, want brutalist", c.Theme)
				}
			},
		},
		{
			name: "a registered board theme",
			key:  "CHESS_BOARD_THEME", value: "brutalist",
			check: func(t *testing.T, c Config) {
				if c.BoardTheme != "brutalist" {
					t.Fatalf("BoardTheme = %q, want brutalist", c.BoardTheme)
				}
			},
		},
		{
			name: "a registered board size",
			key:  "CHESS_BOARD_SIZE", value: "large",
			check: func(t *testing.T, c Config) {
				if c.BoardSize != "large" {
					t.Fatalf("BoardSize = %q, want large", c.BoardSize)
				}
			},
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv(tc.key, tc.value)

			cfg, err := Load()
			if err != nil {
				t.Fatalf("Load() with %s=%q: %v", tc.key, tc.value, err)
			}
			tc.check(t, cfg)
		})
	}
}

// TestUnknownThemeListsTheValidNames: an operator who typos CHESS_THEME gets
// the answer in the boot failure rather than a game that silently looks wrong.
func TestUnknownThemeListsTheValidNames(t *testing.T) {
	clearEnv(t)
	t.Setenv("CHESS_THEME", "solarized")

	_, err := Load()
	if err == nil {
		t.Fatal("an unknown theme was accepted")
	}
	for _, name := range []string{"clubhouse", "phosphor", "ivory", "brutalist", "neon", "parchment"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not list the valid theme %q", err, name)
		}
	}
}

// TestUnknownBoardThemeListsTheValidNames mirrors CHESS_THEME's error
// contract for the new CHESS_BOARD_THEME variable.
func TestUnknownBoardThemeListsTheValidNames(t *testing.T) {
	clearEnv(t)
	t.Setenv("CHESS_BOARD_THEME", "solarized")

	_, err := Load()
	if err == nil {
		t.Fatal("an unknown board theme was accepted")
	}
	for _, name := range []string{"walnut", "tournament", "slate", "phosphor", "ivory", "brutalist", "neon", "parchment"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not list the valid board theme %q", err, name)
		}
	}
}

// TestUnknownBoardSizeListsTheValidNames mirrors the same contract for
// CHESS_BOARD_SIZE.
func TestUnknownBoardSizeListsTheValidNames(t *testing.T) {
	clearEnv(t)
	t.Setenv("CHESS_BOARD_SIZE", "huge")

	_, err := Load()
	if err == nil {
		t.Fatal("an unknown board size was accepted")
	}
	for _, name := range []string{"auto", "compact", "standard", "large"} {
		if !strings.Contains(err.Error(), name) {
			t.Errorf("error %q does not list the valid board size %q", err, name)
		}
	}
}

// TestBoardThemeAcceptsTheMatchSentinel: "match" is a resolution rule, not a
// stored board theme name, and must not be rejected as an unknown literal.
func TestBoardThemeAcceptsTheMatchSentinel(t *testing.T) {
	clearEnv(t)
	t.Setenv("CHESS_BOARD_THEME", "match")

	cfg, err := Load()
	if err != nil {
		t.Fatalf("CHESS_BOARD_THEME=match rejected: %v", err)
	}
	if cfg.BoardTheme != "match" {
		t.Fatalf("BoardTheme = %q, want match", cfg.BoardTheme)
	}
}

// TestEveryNameThatWasValidIsStillAccepted is the compatibility promise to an
// operator's deployment file: every CHESS_THEME and CHESS_BOARD_THEME value that
// parsed before the retirement of four themes still does, and so does every name
// that exists now. The lists are spelled out here rather than read from the
// theme package, because a name quietly dropped from that package would drop
// out of this test with it.
func TestEveryNameThatWasValidIsStillAccepted(t *testing.T) {
	for _, name := range []string{"clubhouse", "phosphor", "ivory", "brutalist", "neon", "parchment"} {
		t.Run("chrome/"+name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("CHESS_THEME", name)
			cfg, err := Load()
			if err != nil {
				t.Fatalf("CHESS_THEME=%s rejected: %v", name, err)
			}
			if cfg.Theme != name {
				t.Errorf("Theme = %q, want the literal value kept", cfg.Theme)
			}
		})
	}
	for _, name := range []string{"match", "walnut", "phosphor", "ivory", "brutalist", "neon", "parchment", "tournament", "slate"} {
		t.Run("board/"+name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("CHESS_BOARD_THEME", name)
			if _, err := Load(); err != nil {
				t.Fatalf("CHESS_BOARD_THEME=%s rejected: %v", name, err)
			}
		})
	}
	for _, name := range []string{"auto", "compact", "standard", "large"} {
		t.Run("size/"+name, func(t *testing.T) {
			clearEnv(t)
			t.Setenv("CHESS_BOARD_SIZE", name)
			if _, err := Load(); err != nil {
				t.Fatalf("CHESS_BOARD_SIZE=%s rejected: %v", name, err)
			}
		})
	}
}

// TestNamesTheThemePackageListsAreAccepted: what an error message lists is what
// Load takes.
func TestNamesTheThemePackageListsAreAccepted(t *testing.T) {
	for _, name := range theme.ChromeChoiceNames() {
		clearEnv(t)
		t.Setenv("CHESS_THEME", name)
		if _, err := Load(); err != nil {
			t.Errorf("CHESS_THEME=%s is listed but rejected: %v", name, err)
		}
	}
	for _, name := range theme.BoardChoiceNames() {
		clearEnv(t)
		t.Setenv("CHESS_BOARD_THEME", name)
		if _, err := Load(); err != nil {
			t.Errorf("CHESS_BOARD_THEME=%s is listed but rejected: %v", name, err)
		}
	}
}

func TestEnableHard(t *testing.T) {
	clearEnv(t)
	t.Setenv("CHESS_ENABLE_HARD", "true")
	cfg, err := Load()
	if err != nil || !cfg.EnableHard {
		t.Fatalf("hard enabled = %t, error = %v", cfg.EnableHard, err)
	}
}
