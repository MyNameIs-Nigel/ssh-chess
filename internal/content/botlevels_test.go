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

	if len(c.BotLevels) != 3 {
		t.Fatal(c.BotLevels)
	}
	c, err = LoadWithHard("", true)
	if err != nil || len(c.BotLevels) != 4 || c.BotLevels[3].NativeDepth != 8 {
		t.Fatal(c, err)
	}
	for i, name := range []string{"Low", "Easy", "Normal", "Hard"} {
		lv := c.BotLevels[i]
		if lv.Name != name || lv.NativeDepth != 1<<i {
			t.Fatalf("unexpected level %d: %+v", i+1, lv)
		}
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
		{"an id outside the range", replace("id = 3", "id = 7"), "botlevel id 7 must be 1-4"},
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
			"a level with no native_depth",
			replace("native_depth = 3", ""),
			"botlevel 3 native_depth 0 must be at least 1",
		},
		{"nothing at all", "# no levels here\n", "must define exactly 4 levels, got 0"},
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
