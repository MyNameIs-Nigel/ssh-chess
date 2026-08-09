// Package content loads and validates game data from TOML.
//
// Balance lives in data/*.toml rather than in Go, and the whole override
// mechanism is one fs.FS swap: CHESS_DATA_DIR replaces the embedded files
// with a directory on disk, so an operator can retune without a rebuild.
package content

import (
	"fmt"
	"io/fs"
	"os"
	"sort"

	"github.com/BurntSushi/toml"

	"github.com/mynameis-nigel/ssh-chess/data"
)

// TimeControl is one preset offered on the lobby screen. ID is stable and
// persisted in matches.time_control; Label is display-only.
type TimeControl struct {
	ID          string `toml:"id"`
	Label       string `toml:"label"`
	InitialMs   int64  `toml:"initial_ms"`
	IncrementMs int64  `toml:"increment_ms"`
	Untimed     bool   `toml:"untimed"`
	Order       int    `toml:"order"`
}

type timeControlsFile struct {
	TimeControls []TimeControl `toml:"timecontrol"`
}

// BotLevel is one of the six opponents. Levels are content rather than code so
// an operator can retune difficulty without a rebuild.
//
// NativeDepth is set even on a Stockfish level: the engine may be missing,
// hung or returning nonsense, and a level with no defined fallback would be a
// level that cannot be played.
type BotLevel struct {
	ID          int    `toml:"id"`
	Name        string `toml:"name"`
	Engine      string `toml:"engine"` // "native" | "stockfish"
	UCIElo      int    `toml:"uci_elo"`
	NativeDepth int    `toml:"native_depth"`
	BlunderPct  int    `toml:"blunder_pct"`
	MinThinkMs  int64  `toml:"min_think_ms"`
	MaxThinkMs  int64  `toml:"max_think_ms"`
}

// Engine values.
const (
	EngineNative    = "native"
	EngineStockfish = "stockfish"
)

// UsesStockfish reports whether this level asks for the external engine.
func (b BotLevel) UsesStockfish() bool { return b.Engine == EngineStockfish }

// LimitStrength reports whether Stockfish should be asked to play down to
// UCIElo. Level 6 sets no elo and plays at full strength.
func (b BotLevel) LimitStrength() bool { return b.UCIElo > 0 }

// Label is how the level is shown to a player: "ROOK · LEVEL 4".
func (b BotLevel) Label() string { return fmt.Sprintf("%s · LEVEL %d", b.Name, b.ID) }

type botLevelsFile struct {
	Levels []BotLevel `toml:"level"`
}

// BotLevelCount is how many opponents there are. It is fixed rather than
// derived: the difficulty screen is laid out for exactly six.
const BotLevelCount = 6

// Content is the validated game data set.
type Content struct {
	TimeControls []TimeControl
	BotLevels    []BotLevel
}

// Load reads content from overrideDir or the embedded files.
func Load(overrideDir string) (*Content, error) {
	var fsys fs.FS = data.FS
	if overrideDir != "" {
		fsys = os.DirFS(overrideDir)
	}
	var tf timeControlsFile
	if err := decodeTOML(fsys, "timecontrols.toml", &tf); err != nil {
		return nil, err
	}
	var bf botLevelsFile
	if err := decodeTOML(fsys, "botlevels.toml", &bf); err != nil {
		return nil, err
	}
	c := &Content{TimeControls: tf.TimeControls, BotLevels: bf.Levels}
	if err := c.validate(); err != nil {
		return nil, err
	}
	sort.SliceStable(c.TimeControls, func(i, j int) bool {
		return c.TimeControls[i].Order < c.TimeControls[j].Order
	})
	sort.SliceStable(c.BotLevels, func(i, j int) bool {
		return c.BotLevels[i].ID < c.BotLevels[j].ID
	})
	return c, nil
}

// BotLevel looks up an opponent by its level number.
func (c *Content) BotLevel(id int) (BotLevel, bool) {
	for _, lv := range c.BotLevels {
		if lv.ID == id {
			return lv, true
		}
	}
	return BotLevel{}, false
}

// TimeControl looks up a preset by its stable id.
func (c *Content) TimeControl(id string) (TimeControl, bool) {
	for _, tc := range c.TimeControls {
		if tc.ID == id {
			return tc, true
		}
	}
	return TimeControl{}, false
}

// DefaultTimeControl is the lowest-ordered preset — what the lobby starts on.
func (c *Content) DefaultTimeControl() TimeControl {
	if len(c.TimeControls) == 0 {
		return TimeControl{}
	}
	return c.TimeControls[0]
}

func (c *Content) validate() error {
	if err := c.validateTimeControls(); err != nil {
		return err
	}
	return c.validateBotLevels()
}

// validateBotLevels is stricter than the time controls' validation, because
// the difficulty screen and the fallback path both index by level number: ids
// must be exactly 1..BotLevelCount with no gaps, so no lookup can miss.
func (c *Content) validateBotLevels() error {
	if len(c.BotLevels) != BotLevelCount {
		return fmt.Errorf("content: botlevels must define exactly %d levels, got %d",
			BotLevelCount, len(c.BotLevels))
	}
	ids := make(map[int]bool, len(c.BotLevels))
	names := make(map[string]bool, len(c.BotLevels))
	for _, lv := range c.BotLevels {
		if lv.ID < 1 || lv.ID > BotLevelCount {
			return fmt.Errorf("content: botlevel id %d must be 1-%d", lv.ID, BotLevelCount)
		}
		if ids[lv.ID] {
			return fmt.Errorf("content: botlevel id %d appears twice", lv.ID)
		}
		ids[lv.ID] = true
		if lv.Name == "" {
			return fmt.Errorf("content: botlevel %d name must not be empty", lv.ID)
		}
		if names[lv.Name] {
			return fmt.Errorf("content: botlevel name %q must be unique", lv.Name)
		}
		names[lv.Name] = true
		switch lv.Engine {
		case EngineNative, EngineStockfish:
		default:
			return fmt.Errorf("content: botlevel %d engine %q must be %q or %q",
				lv.ID, lv.Engine, EngineNative, EngineStockfish)
		}
		if lv.BlunderPct < 0 || lv.BlunderPct > 100 {
			return fmt.Errorf("content: botlevel %d blunder_pct %d must be 0-100", lv.ID, lv.BlunderPct)
		}
		// Every level needs a usable native depth, Stockfish levels included:
		// that is the fallback, and an undefined fallback is an unplayable
		// level the first time the engine misbehaves.
		if lv.NativeDepth < 1 {
			return fmt.Errorf("content: botlevel %d native_depth %d must be at least 1 — it is the fallback",
				lv.ID, lv.NativeDepth)
		}
		if lv.MinThinkMs < 0 {
			return fmt.Errorf("content: botlevel %d min_think_ms must not be negative", lv.ID)
		}
		if lv.MinThinkMs > lv.MaxThinkMs {
			return fmt.Errorf("content: botlevel %d min_think_ms %d exceeds max_think_ms %d",
				lv.ID, lv.MinThinkMs, lv.MaxThinkMs)
		}
		if lv.UCIElo < 0 {
			return fmt.Errorf("content: botlevel %d uci_elo must not be negative", lv.ID)
		}
	}
	for id := 1; id <= BotLevelCount; id++ {
		if !ids[id] {
			return fmt.Errorf("content: botlevels is missing level %d", id)
		}
	}
	return nil
}

func (c *Content) validateTimeControls() error {
	if len(c.TimeControls) == 0 {
		return fmt.Errorf("content: timecontrols must define at least one entry")
	}
	ids := make(map[string]bool, len(c.TimeControls))
	orders := make(map[int]string, len(c.TimeControls))
	untimed := ""
	for _, tc := range c.TimeControls {
		if tc.ID == "" {
			return fmt.Errorf("content: timecontrol id must not be empty")
		}
		if ids[tc.ID] {
			return fmt.Errorf("content: timecontrol id %q must be unique", tc.ID)
		}
		ids[tc.ID] = true
		if tc.Label == "" {
			return fmt.Errorf("content: timecontrol %q label must not be empty", tc.ID)
		}
		if prev, dup := orders[tc.Order]; dup {
			return fmt.Errorf("content: timecontrol order %d must be unique (%q and %q share it)", tc.Order, prev, tc.ID)
		}
		orders[tc.Order] = tc.ID
		if tc.IncrementMs < 0 {
			return fmt.Errorf("content: timecontrol %q increment_ms must not be negative", tc.ID)
		}
		if tc.Untimed {
			if untimed != "" {
				return fmt.Errorf("content: at most one timecontrol may set untimed (%q and %q both do)", untimed, tc.ID)
			}
			untimed = tc.ID
			continue
		}
		if tc.InitialMs <= 0 {
			return fmt.Errorf("content: timecontrol %q initial_ms must be positive", tc.ID)
		}
	}
	return nil
}

func decodeTOML(fsys fs.FS, name string, v any) error {
	b, err := fs.ReadFile(fsys, name)
	if err != nil {
		return fmt.Errorf("content: read %s: %w", name, err)
	}
	if err := toml.Unmarshal(b, v); err != nil {
		return fmt.Errorf("content: parse %s: %w", name, err)
	}
	return nil
}
