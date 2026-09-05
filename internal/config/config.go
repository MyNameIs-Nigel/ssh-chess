// Package config turns CHESS_* environment variables into a validated
// Config. It is the only package in the tree that reads the environment —
// everything else takes a Config (or a field of one) as an argument, which
// is what keeps the boot path testable and the env surface discoverable in
// one file.
package config

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Config holds server settings from CHESS_* environment variables.
type Config struct {
	ListenHost          string
	ListenPort          int
	HostKeyPath         string
	IdleTimeout         time.Duration
	MaxSessionsPerKey   int
	MaxConnections      int
	LogLevel            string
	LogFormat           string
	RateLimitPerSecond  float64
	RateLimitBurst      int
	RateLimitMaxEntries int
	DBPath              string
	AutosaveInterval    time.Duration
	DataDir             string
	ProxyKeysPath       string
	Theme               string
	BoardTheme          string
	BoardSize           string
	DevMode             bool
	MatchStaleAfter     time.Duration

	// DefaultSlot is the save slot used when a connection supplies none.
	//
	// Chess parses the slot purely for protocol conformance: the arcade
	// router's proxied-username wire format is <fp-hex64>.<slot> and a game
	// that cannot parse it cannot authenticate arcade players at all (see
	// ../ssh-arcadelobby/docs/02-bridge-and-identity-protocol.md). But unlike
	// ssh-farm and Moon Miner, chess never keys state on the slot — accounts
	// and matches key on the fingerprint alone, and matches.* has no slot
	// column. Do not wire this into the match schema.
	DefaultSlot string

	// Engine block — parsed and validated from Phase 1 so the config surface
	// is stable and deploy/docker-compose.yml never needs a second edit, but
	// unread until phase2/03 (bots) and phase3/03 (spectators) land.
	StockfishPath string
	MaxEngines    int
	EngineHashMB  int
	EngineThreads int
	EngineTimeout time.Duration
	MaxSpectators int
}

// Load reads configuration from the environment.
func Load() (Config, error) {
	var err error
	cfg := Config{
		ListenHost:    envOr("CHESS_LISTEN_HOST", "0.0.0.0"),
		HostKeyPath:   envOr("CHESS_HOST_KEY_PATH", "var/ssh_host_key"),
		DefaultSlot:   envOr("CHESS_DEFAULT_SLOT", "default"),
		LogLevel:      envOr("CHESS_LOG_LEVEL", "info"),
		LogFormat:     envOr("CHESS_LOG_FORMAT", "text"),
		DBPath:        envOr("CHESS_DB_PATH", "var/chess.db"),
		Theme:         envOr("CHESS_THEME", "ivory"),
		BoardTheme:    envOr("CHESS_BOARD_THEME", "match"),
		BoardSize:     envOr("CHESS_BOARD_SIZE", "auto"),
		StockfishPath: envOr("CHESS_STOCKFISH_PATH", "/usr/local/bin/stockfish"),
		DataDir:       os.Getenv("CHESS_DATA_DIR"),
		ProxyKeysPath: os.Getenv("CHESS_PROXY_KEYS_PATH"),
		DevMode:       os.Getenv("CHESS_DEV_MODE") != "",
	}
	if cfg.ListenPort, err = envIntOr("CHESS_LISTEN_PORT", 22); err != nil {
		return Config{}, err
	}
	if cfg.IdleTimeout, err = envDurationOr("CHESS_IDLE_TIMEOUT", 30*time.Minute); err != nil {
		return Config{}, err
	}
	if cfg.MaxSessionsPerKey, err = envIntOr("CHESS_MAX_SESSIONS_PER_KEY", 2); err != nil {
		return Config{}, err
	}
	if cfg.MaxConnections, err = envIntOr("CHESS_MAX_CONNECTIONS", 100); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitPerSecond, err = envFloatOr("CHESS_RATE_LIMIT_PER_SECOND", 2); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitBurst, err = envIntOr("CHESS_RATE_LIMIT_BURST", 5); err != nil {
		return Config{}, err
	}
	if cfg.RateLimitMaxEntries, err = envIntOr("CHESS_RATE_LIMIT_MAX_IPS", 1000); err != nil {
		return Config{}, err
	}
	if cfg.AutosaveInterval, err = envDurationOr("CHESS_AUTOSAVE_INTERVAL", 10*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.MatchStaleAfter, err = envDurationOr("CHESS_MATCH_STALE_AFTER", 24*time.Hour); err != nil {
		return Config{}, err
	}
	if cfg.MaxEngines, err = envIntOr("CHESS_MAX_ENGINES", 4); err != nil {
		return Config{}, err
	}
	if cfg.EngineHashMB, err = envIntOr("CHESS_ENGINE_HASH_MB", 16); err != nil {
		return Config{}, err
	}
	if cfg.EngineThreads, err = envIntOr("CHESS_ENGINE_THREADS", 1); err != nil {
		return Config{}, err
	}
	if cfg.EngineTimeout, err = envDurationOr("CHESS_ENGINE_TIMEOUT", 10*time.Second); err != nil {
		return Config{}, err
	}
	if cfg.MaxSpectators, err = envIntOr("CHESS_MAX_SPECTATORS", 32); err != nil {
		return Config{}, err
	}

	if cfg.ListenPort < 1 || cfg.ListenPort > 65535 {
		return Config{}, fmt.Errorf("CHESS_LISTEN_PORT must be 1-65535, got %d", cfg.ListenPort)
	}
	if cfg.HostKeyPath == "" {
		return Config{}, fmt.Errorf("CHESS_HOST_KEY_PATH must not be empty")
	}
	if cfg.IdleTimeout < 0 {
		return Config{}, fmt.Errorf("CHESS_IDLE_TIMEOUT must not be negative")
	}
	if cfg.MaxSessionsPerKey < 1 {
		return Config{}, fmt.Errorf("CHESS_MAX_SESSIONS_PER_KEY must be at least 1")
	}
	if cfg.MaxConnections < 1 {
		return Config{}, fmt.Errorf("CHESS_MAX_CONNECTIONS must be at least 1")
	}
	if cfg.LogFormat != "text" && cfg.LogFormat != "json" {
		return Config{}, fmt.Errorf("CHESS_LOG_FORMAT must be text or json, got %q", cfg.LogFormat)
	}
	if cfg.RateLimitPerSecond <= 0 {
		return Config{}, fmt.Errorf("CHESS_RATE_LIMIT_PER_SECOND must be positive")
	}
	if cfg.RateLimitBurst < 1 {
		return Config{}, fmt.Errorf("CHESS_RATE_LIMIT_BURST must be at least 1")
	}
	if cfg.RateLimitMaxEntries < 1 {
		return Config{}, fmt.Errorf("CHESS_RATE_LIMIT_MAX_IPS must be at least 1")
	}
	if cfg.DBPath == "" {
		return Config{}, fmt.Errorf("CHESS_DB_PATH must not be empty")
	}
	if cfg.AutosaveInterval < time.Second {
		return Config{}, fmt.Errorf("CHESS_AUTOSAVE_INTERVAL must be at least 1s")
	}
	if cfg.MatchStaleAfter < time.Minute {
		return Config{}, fmt.Errorf("CHESS_MATCH_STALE_AFTER must be at least 1m")
	}
	if _, ok := theme.ChromeByName(cfg.Theme); !ok {
		// Fail fast with the valid names rather than falling back to the
		// default: silently ignoring a typo in CHESS_THEME would leave an
		// operator staring at a game that does not look the way they asked.
		return Config{}, fmt.Errorf("CHESS_THEME must be one of %s, got %q",
			strings.Join(theme.ChromeSortedNames(), ", "), cfg.Theme)
	}
	if cfg.BoardTheme != "match" {
		if _, ok := theme.BoardByName(cfg.BoardTheme); !ok {
			return Config{}, fmt.Errorf("CHESS_BOARD_THEME must be match or one of %s, got %q",
				strings.Join(theme.BoardSortedNames(), ", "), cfg.BoardTheme)
		}
	}
	if _, ok := theme.ParseBoardSize(cfg.BoardSize); !ok {
		return Config{}, fmt.Errorf("CHESS_BOARD_SIZE must be one of %s, got %q",
			strings.Join(theme.BoardSizeNames(), ", "), cfg.BoardSize)
	}
	slot := identity.SanitizeSlot(cfg.DefaultSlot)
	if slot == "" {
		return Config{}, fmt.Errorf("CHESS_DEFAULT_SLOT must sanitize to 1-32 characters")
	}
	cfg.DefaultSlot = slot
	if cfg.MaxEngines < 0 {
		return Config{}, fmt.Errorf("CHESS_MAX_ENGINES must not be negative")
	}
	if cfg.EngineHashMB < 1 {
		return Config{}, fmt.Errorf("CHESS_ENGINE_HASH_MB must be at least 1")
	}
	if cfg.EngineThreads < 1 {
		return Config{}, fmt.Errorf("CHESS_ENGINE_THREADS must be at least 1")
	}
	if cfg.EngineTimeout < time.Second {
		return Config{}, fmt.Errorf("CHESS_ENGINE_TIMEOUT must be at least 1s")
	}
	if cfg.MaxSpectators < 0 {
		return Config{}, fmt.Errorf("CHESS_MAX_SPECTATORS must not be negative")
	}
	return cfg, nil
}

// ListenAddr is the host:port the SSH server binds.
func (c Config) ListenAddr() string {
	return fmt.Sprintf("%s:%d", c.ListenHost, c.ListenPort)
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envIntOr(key string, fallback int) (int, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	n, err := strconv.Atoi(v)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid integer %q", key, v)
	}
	return n, nil
}

func envFloatOr(key string, fallback float64) (float64, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	f, err := strconv.ParseFloat(v, 64)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid float %q", key, v)
	}
	return f, nil
}

func envDurationOr(key string, fallback time.Duration) (time.Duration, error) {
	v := os.Getenv(key)
	if v == "" {
		return fallback, nil
	}
	d, err := time.ParseDuration(v)
	if err != nil {
		return 0, fmt.Errorf("%s: invalid duration %q", key, v)
	}
	return d, nil
}
