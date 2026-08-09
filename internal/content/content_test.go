package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEmbedded(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatalf("Load(\"\"): %v", err)
	}
	if len(c.TimeControls) != 5 {
		t.Fatalf("got %d time controls, want 5", len(c.TimeControls))
	}

	// Load sorts by Order, and the lobby relies on that: DefaultTimeControl is
	// simply the first entry.
	for i := 1; i < len(c.TimeControls); i++ {
		if c.TimeControls[i-1].Order > c.TimeControls[i].Order {
			t.Fatalf("time controls are not sorted by order: %+v", c.TimeControls)
		}
	}
	if got := c.DefaultTimeControl().ID; got != "bullet-1-0" {
		t.Errorf("DefaultTimeControl() = %q, want bullet-1-0", got)
	}

	tc, ok := c.TimeControl("blitz-3-2")
	if !ok {
		t.Fatal("TimeControl(blitz-3-2) not found")
	}
	if tc.InitialMs != 180000 || tc.IncrementMs != 2000 {
		t.Errorf("blitz-3-2 = %d+%d ms, want 180000+2000", tc.InitialMs, tc.IncrementMs)
	}
	if _, ok := c.TimeControl("no-such-control"); ok {
		t.Error("TimeControl(no-such-control) reported found")
	}

	untimed, ok := c.TimeControl("untimed")
	if !ok || !untimed.Untimed {
		t.Error("the untimed preset is missing or not flagged untimed")
	}
}

// TestLoadOverrideDir proves CHESS_DATA_DIR's whole mechanism: swapping the
// embedded fs.FS for a directory on disk. An operator retuning the presets
// must not need a rebuild.
func TestLoadOverrideDir(t *testing.T) {
	dir := writeTimeControls(t, `
[[timecontrol]]
id           = "hyper-30-0"
label        = "0.5+0 HYPER"
initial_ms   = 30000
increment_ms = 0
order        = 5
`)

	c, err := Load(dir)
	if err != nil {
		t.Fatalf("Load(%q): %v", dir, err)
	}
	if len(c.TimeControls) != 1 {
		t.Fatalf("got %d time controls, want the 1 from the override dir", len(c.TimeControls))
	}
	if got := c.TimeControls[0].ID; got != "hyper-30-0" {
		t.Fatalf("TimeControls[0].ID = %q, want hyper-30-0 — the embedded file won", got)
	}
	if _, ok := c.TimeControl("blitz-3-2"); ok {
		t.Error("an embedded preset survived the override")
	}
}

func TestLoadOverrideDirMissingFile(t *testing.T) {
	_, err := Load(t.TempDir())
	if err == nil {
		t.Fatal("Load on a directory with no timecontrols.toml succeeded")
	}
	if !strings.Contains(err.Error(), "timecontrols.toml") {
		t.Fatalf("error %q does not name the missing file", err)
	}
}

func TestLoadRejects(t *testing.T) {
	cases := []struct {
		name    string
		toml    string
		wantMsg string
	}{
		{
			name: "duplicate ids",
			toml: `
[[timecontrol]]
id = "blitz-3-2"
label = "3+2 BLITZ"
initial_ms = 180000
order = 10

[[timecontrol]]
id = "blitz-3-2"
label = "3+2 AGAIN"
initial_ms = 180000
order = 20
`,
			wantMsg: `id "blitz-3-2" must be unique`,
		},
		{
			name: "duplicate order",
			toml: `
[[timecontrol]]
id = "a"
label = "A"
initial_ms = 60000
order = 10

[[timecontrol]]
id = "b"
label = "B"
initial_ms = 60000
order = 10
`,
			wantMsg: "order 10 must be unique",
		},
		{
			name: "two untimed entries",
			toml: `
[[timecontrol]]
id = "untimed"
label = "UNTIMED"
untimed = true
order = 10

[[timecontrol]]
id = "casual"
label = "CASUAL"
untimed = true
order = 20
`,
			wantMsg: "at most one timecontrol may set untimed",
		},
		{
			name: "zero initial_ms on a timed entry",
			toml: `
[[timecontrol]]
id = "broken"
label = "BROKEN"
initial_ms = 0
order = 10
`,
			wantMsg: `"broken" initial_ms must be positive`,
		},
		{
			name: "negative initial_ms on a timed entry",
			toml: `
[[timecontrol]]
id = "broken"
label = "BROKEN"
initial_ms = -1000
order = 10
`,
			wantMsg: `"broken" initial_ms must be positive`,
		},
		{
			name: "negative increment",
			toml: `
[[timecontrol]]
id = "broken"
label = "BROKEN"
initial_ms = 60000
increment_ms = -1
order = 10
`,
			wantMsg: `"broken" increment_ms must not be negative`,
		},
		{
			name: "empty id",
			toml: `
[[timecontrol]]
id = ""
label = "NAMELESS"
initial_ms = 60000
order = 10
`,
			wantMsg: "id must not be empty",
		},
		{
			name: "empty label",
			toml: `
[[timecontrol]]
id = "quiet"
label = ""
initial_ms = 60000
order = 10
`,
			wantMsg: `"quiet" label must not be empty`,
		},
		{
			name:    "no entries at all",
			toml:    "# nothing here\n",
			wantMsg: "at least one entry",
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			dir := writeTimeControls(t, tc.toml)

			_, err := Load(dir)
			if err == nil {
				t.Fatal("Load succeeded, want a validation error")
			}
			if !strings.HasPrefix(err.Error(), "content: ") {
				t.Errorf("error %q is missing the content: prefix", err)
			}
			if !strings.Contains(err.Error(), tc.wantMsg) {
				t.Fatalf("error = %q, want it to contain %q", err, tc.wantMsg)
			}
		})
	}
}

func TestLoadRejectsMalformedTOML(t *testing.T) {
	dir := writeTimeControls(t, "[[timecontrol]\nid = \"broken\"\n")

	_, err := Load(dir)
	if err == nil {
		t.Fatal("Load on malformed TOML succeeded")
	}
	if !strings.Contains(err.Error(), "parse timecontrols.toml") {
		t.Fatalf("error %q does not say what failed to parse", err)
	}
}

// writeTimeControls builds an override directory holding the given
// timecontrols.toml plus a valid botlevels.toml.
//
// CHESS_DATA_DIR swaps the whole embedded fs.FS, not one file, so an override
// directory has to supply every content file — which is why these fixtures
// carry a bot-levels file they do not care about.
func writeTimeControls(t *testing.T, body string) string {
	t.Helper()
	return writeContent(t, body, validBotLevelsTOML)
}

// writeBotLevels is the mirror image: a valid time-controls file plus the
// bot-levels file under test.
func writeBotLevels(t *testing.T, body string) string {
	t.Helper()
	return writeContent(t, validTimeControlsTOML, body)
}

func writeContent(t *testing.T, timeControls, botLevels string) string {
	t.Helper()
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "timecontrols.toml"), []byte(timeControls), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "botlevels.toml"), []byte(botLevels), 0o600); err != nil {
		t.Fatal(err)
	}
	return dir
}

const validTimeControlsTOML = `
[[timecontrol]]
id           = "blitz-3-2"
label        = "3+2 BLITZ"
initial_ms   = 180000
increment_ms = 2000
order        = 10
`

// validBotLevelsTOML is the smallest file that passes validation: six levels,
// ids 1-6, unique names.
const validBotLevelsTOML = `
[[level]]
id = 1
name = "ONE"
engine = "native"
native_depth = 1
blunder_pct = 35
min_think_ms = 250
max_think_ms = 900

[[level]]
id = 2
name = "TWO"
engine = "stockfish"
uci_elo = 1320
native_depth = 2
min_think_ms = 250
max_think_ms = 1500

[[level]]
id = 3
name = "THREE"
engine = "stockfish"
uci_elo = 1600
native_depth = 3
min_think_ms = 250
max_think_ms = 1500

[[level]]
id = 4
name = "FOUR"
engine = "stockfish"
uci_elo = 1900
native_depth = 4
min_think_ms = 250
max_think_ms = 1500

[[level]]
id = 5
name = "FIVE"
engine = "stockfish"
uci_elo = 2400
native_depth = 4
min_think_ms = 250
max_think_ms = 1500

` + sixthLevelTOML

// sixthLevelTOML is split out so a test can delete exactly one level.
const sixthLevelTOML = `[[level]]
id = 6
name = "SIX"
engine = "stockfish"
native_depth = 4
min_think_ms = 250
max_think_ms = 1500
`
