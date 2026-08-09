package content

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestLoadEmbeddedBotLevels(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatalf("Load(\"\"): %v", err)
	}
	if len(c.BotLevels) != BotLevelCount {
		t.Fatalf("got %d bot levels, want %d", len(c.BotLevels), BotLevelCount)
	}
	for i, lv := range c.BotLevels {
		if lv.ID != i+1 {
			t.Fatalf("levels are not sorted by id: %+v", c.BotLevels)
		}
	}

	one, ok := c.BotLevel(1)
	if !ok {
		t.Fatal("BotLevel(1) not found")
	}
	if one.Engine != EngineNative {
		t.Errorf("level 1 engine = %q, want native — Stockfish cannot be made this weak", one.Engine)
	}
	if one.BlunderPct == 0 {
		t.Error("level 1 must blunder; that is what makes it beatable on day one")
	}
	if one.UsesStockfish() {
		t.Error("level 1 must not ask for Stockfish")
	}

	six, _ := c.BotLevel(6)
	if !six.UsesStockfish() {
		t.Error("level 6 must use Stockfish")
	}
	if six.LimitStrength() {
		t.Error("level 6 must not limit strength")
	}
	if got := six.Label(); got != "KING · LEVEL 6" {
		t.Errorf("label = %q, want \"KING · LEVEL 6\"", got)
	}

	// Every Stockfish level carries a fallback depth, because the engine can
	// always be missing.
	for _, lv := range c.BotLevels {
		if lv.NativeDepth < 1 {
			t.Errorf("level %d has no native fallback depth", lv.ID)
		}
		if lv.MinThinkMs <= 0 {
			t.Errorf("level %d has no minimum think time; an instant reply reads as a lookup table", lv.ID)
		}
	}
	if _, ok := c.BotLevel(7); ok {
		t.Error("BotLevel(7) reported found")
	}
}

func TestLoadRejectsBotLevels(t *testing.T) {
	// Each fixture is the valid file with exactly one thing wrong, so a
	// failure names the rule that caught it rather than the first rule to
	// notice a generally broken file.
	replace := func(old, with string) string {
		out := strings.Replace(validBotLevelsTOML, old, with, 1)
		if out == validBotLevelsTOML {
			t.Fatalf("fixture replace of %q changed nothing", old)
		}
		return out
	}

	cases := []struct {
		name    string
		toml    string
		wantMsg string
	}{
		{"an id outside the range", replace("id = 3", "id = 7"), "botlevel id 7 must be 1-6"},
		{"a duplicate id", replace("id = 3", "id = 2"), "botlevel id 2 appears twice"},
		{"a duplicate name", replace(`name = "THREE"`, `name = "TWO"`), `botlevel name "TWO" must be unique`},
		{"an empty name", replace(`name = "THREE"`, `name = ""`), "botlevel 3 name must not be empty"},
		{"blunder_pct of 101", replace("blunder_pct = 35", "blunder_pct = 101"), "blunder_pct 101 must be 0-100"},
		{"a negative blunder_pct", replace("blunder_pct = 35", "blunder_pct = -1"), "blunder_pct -1 must be 0-100"},
		{
			"min_think_ms above max_think_ms",
			replace("min_think_ms = 250\nmax_think_ms = 900", "min_think_ms = 2000\nmax_think_ms = 900"),
			"min_think_ms 2000 exceeds max_think_ms 900",
		},
		{
			"a stockfish level with no native_depth",
			replace("uci_elo = 1600\nnative_depth = 3", "uci_elo = 1600"),
			"botlevel 3 native_depth 0 must be at least 1",
		},
		{"an unknown engine", replace(`engine = "native"`, `engine = "leela"`), `engine "leela" must be`},
		{"a missing level", strings.Replace(validBotLevelsTOML, sixthLevelTOML, "", 1), "must define exactly 6 levels, got 5"},
		{"nothing at all", "# no levels here\n", "must define exactly 6 levels, got 0"},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			_, err := Load(writeBotLevels(t, tc.toml))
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

func TestLoadOverrideDirNeedsBotLevelsToo(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "timecontrols.toml"), []byte(validTimeControlsTOML), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := Load(dir)
	if err == nil {
		t.Fatal("Load on a directory with no botlevels.toml succeeded")
	}
	if !strings.Contains(err.Error(), "botlevels.toml") {
		t.Fatalf("error %q does not name the missing file", err)
	}
}
