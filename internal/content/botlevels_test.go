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

// TestShippedPersonasAreThePiecesOfTheLadder pins the owner's decision: the
// four levels are a pawn, a knight, a bishop and a queen, in that order, each
// with a line about how it plays — read from the data, not from code.
func TestShippedPersonasAreThePiecesOfTheLadder(t *testing.T) {
	c, err := LoadWithHard("", true)
	if err != nil {
		t.Fatal(err)
	}
	want := []struct{ name, persona, display string }{
		{"Low", "Pawn", "PAWN"}, {"Easy", "Knight", "KNIGHT"},
		{"Normal", "Bishop", "BISHOP"}, {"Hard", "Queen", "QUEEN"},
	}
	for i, w := range want {
		lv := c.BotLevels[i]
		if lv.Name != w.name || lv.Persona != w.persona || lv.Display() != w.display {
			t.Errorf("level %d = %q/%q/%q, want %q/%q/%q", i+1, lv.Name, lv.Persona, lv.Display(), w.name, w.persona, w.display)
		}
		if lv.Blurb == "" {
			t.Errorf("level %d has no blurb: the copy lives in botlevels.toml", i+1)
		}
		if len(lv.Blurb) > 44 {
			t.Errorf("level %d blurb is %d characters; setup's ladder shows it on one line at 120 columns", i+1, len(lv.Blurb))
		}
	}
}

// TestAnOlderOverrideWithoutPersonasStillLoads: CHESS_DATA_DIR replaces the
// whole embedded data set, so an operator's botlevels.toml written before
// personas existed must keep working, shown by level name.
func TestAnOlderOverrideWithoutPersonasStillLoads(t *testing.T) {
	c, err := Load(writeBotLevels(t, validBotLevelsTOML))
	if err != nil {
		t.Fatalf("a botlevels.toml with no persona failed to load: %v", err)
	}
	lv := c.BotLevels[0]
	if lv.Display() != "ONE" || lv.PersonaPiece() != "pawn" || lv.Blurb != "" {
		t.Fatalf("level with no persona = display %q piece %q blurb %q, want ONE/pawn/empty", lv.Display(), lv.PersonaPiece(), lv.Blurb)
	}
}

func TestLoadRejectsBadPersonas(t *testing.T) {
	with := func(old, with string) string {
		out := strings.Replace(validBotLevelsTOML, old, with, 1)
		if out == validBotLevelsTOML {
			t.Fatalf("fixture replace of %q changed nothing", old)
		}
		return out
	}
	_, err := Load(writeBotLevels(t, with(`name = "ONE"`, "name = \"ONE\"\npersona = \"Dragon\"")))
	if err == nil || !strings.Contains(err.Error(), `persona "Dragon" must be a chess piece`) {
		t.Fatalf("a persona that is not a piece: error = %v", err)
	}

	twice := with(`name = "ONE"`, "name = \"ONE\"\npersona = \"Pawn\"")
	twice = strings.Replace(twice, `name = "TWO"`, "name = \"TWO\"\npersona = \"pawn\"", 1)
	if _, err := Load(writeBotLevels(t, twice)); err == nil || !strings.Contains(err.Error(), "must be unique") {
		t.Fatalf("two levels sharing a persona: error = %v, want a uniqueness error", err)
	}
}

func TestTimeControlValueAndKind(t *testing.T) {
	c, err := Load("")
	if err != nil {
		t.Fatal(err)
	}
	want := map[string][2]string{
		"bullet-1-0": {"1+0", "bullet"}, "blitz-3-2": {"3+2", "blitz"}, "blitz-5-3": {"5+3", "blitz"},
		"rapid-10-0": {"10+0", "rapid"}, "untimed": {"", "untimed"},
	}
	for _, tc := range c.TimeControls {
		w, ok := want[tc.ID]
		if !ok {
			t.Errorf("unexpected shipped time control %q", tc.ID)
			continue
		}
		if tc.Value() != w[0] || tc.Kind != w[1] {
			t.Errorf("%s: value %q kind %q, want %q %q", tc.ID, tc.Value(), tc.Kind, w[0], w[1])
		}
	}
	if got := (TimeControl{InitialMs: 30000, IncrementMs: 0}).Value(); got != "30s+0" {
		t.Errorf("a 30-second game reads %q, want 30s+0", got)
	}
}
