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

// Content is the validated game data set.
type Content struct {
	TimeControls []TimeControl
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
	c := &Content{TimeControls: tf.TimeControls}
	if err := c.validate(); err != nil {
		return nil, err
	}
	sort.SliceStable(c.TimeControls, func(i, j int) bool {
		return c.TimeControls[i].Order < c.TimeControls[j].Order
	})
	return c, nil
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
