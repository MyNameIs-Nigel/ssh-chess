package main

import (
	"bytes"
	"flag"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

var update = flag.Bool("update", false, "rewrite golden files")

// TestGalleryDependsOnNothingButTheViewLayer is the acceptance criterion that
// keeps the seam honest.
//
// The gallery's whole reason to exist is that the view layer renders without a
// running game. If this binary could reach the engine, the match actor or the
// SSH server, that claim would be untested marketing — and the fixtures could
// quietly start being *derived* rather than written by hand.
func TestGalleryDependsOnNothingButTheViewLayer(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	deps := string(out)

	for _, banned := range []string{
		"github.com/mynameis-nigel/ssh-chess/internal/sim",
		"github.com/mynameis-nigel/ssh-chess/internal/match",
		"github.com/mynameis-nigel/ssh-chess/internal/store",
		"github.com/mynameis-nigel/ssh-chess/internal/bot",
		"github.com/mynameis-nigel/ssh-chess/internal/server",
		"charm.land/wish/v2",
		"charm.land/bubbletea/v2",
	} {
		for _, line := range strings.Split(deps, "\n") {
			if strings.TrimSpace(line) == banned {
				t.Errorf("cmd/chess-gallery depends on %s — it must render with no game running", banned)
			}
		}
	}
}

func TestListIsComplete(t *testing.T) {
	out := mustRun(t, "-list")

	for _, s := range view.Screens() {
		if !strings.Contains(out, string(s)) {
			t.Errorf("-list omits screen %q", s)
		}
		if !strings.Contains(out, s.Description()) {
			t.Errorf("-list omits the description of screen %q", s)
		}
	}
	for _, th := range theme.ChromeAll() {
		if !strings.Contains(out, th.Name) {
			t.Errorf("-list omits theme %q", th.Name)
		}
		if !strings.Contains(out, th.Description) {
			t.Errorf("-list omits the description of theme %q", th.Name)
		}
	}
	for _, f := range fixtures() {
		if !strings.Contains(out, f.name) {
			t.Errorf("-list omits fixture %q", f.name)
		}
		if !strings.Contains(out, f.desc) {
			t.Errorf("-list omits the description of fixture %q", f.name)
		}
	}
}

// TestAllRendersEveryCombination checks -all at the default size and at the
// 80x24 floor, in every fixture. Nothing may exceed the requested width: one
// over-wide row wraps and shears every row below it.
func TestAllRendersEveryCombination(t *testing.T) {
	sizes := []struct{ w, h int }{{100, 30}, {80, 24}, {200, 60}}

	for _, f := range fixtures() {
		for _, size := range sizes {
			t.Run(f.name+"/"+strconv.Itoa(size.w)+"x"+strconv.Itoa(size.h), func(t *testing.T) {
				out := mustRun(t, "-all",
					"-fixture", f.name,
					"-width", strconv.Itoa(size.w),
					"-height", strconv.Itoa(size.h))

				// Six screens times five themes, each with a labelled rule.
				if got := strings.Count(out, "──── "); got != 30 {
					t.Fatalf("got %d labelled renders, want 30", got)
				}
				for _, s := range view.Screens() {
					for _, th := range theme.ChromeAll() {
						want := "──── " + string(s) + " · " + th.Name + " "
						if !strings.Contains(out, want) {
							t.Errorf("missing render %q", want)
						}
					}
				}
				for i, line := range strings.Split(out, "\n") {
					if got := lipgloss.Width(line); got > size.w {
						t.Fatalf("line %d is %d columns, requested width is %d:\n%s",
							i+1, got, size.w, ansi.Strip(line))
					}
				}
			})
		}
	}
}

func TestUnknownValuesAreRejected(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		lists []string
	}{
		{"screen", []string{"-screen", "chessboard"}, []string{"board", "title", "profile"}},
		{"theme", []string{"-theme", "solarized"}, []string{"phosphor", "brutalist", "parchment"}},
		{"fixture", []string{"-fixture", "opening"}, []string{"default", "check", "mate"}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			var stdout, stderr bytes.Buffer
			err := run(c.args, &stdout, &stderr)
			if err == nil {
				t.Fatalf("run(%v) succeeded, want an error", c.args)
			}
			for _, want := range c.lists {
				if !strings.Contains(err.Error(), want) {
					t.Errorf("error %q does not list the valid value %q", err, want)
				}
			}
		})
	}
}

func TestBadSizeIsRejected(t *testing.T) {
	for _, args := range [][]string{{"-width", "0"}, {"-height", "-3"}} {
		var stdout, stderr bytes.Buffer
		if err := run(args, &stdout, &stderr); err == nil {
			t.Errorf("run(%v) succeeded, want an error", args)
		}
	}
}

func TestNoColorStripsEverything(t *testing.T) {
	out := mustRun(t, "-screen", "board", "-theme", "neon", "-no-color")
	if strings.Contains(out, "\x1b[") {
		t.Fatal("-no-color left ANSI in the output")
	}
	coloured := mustRun(t, "-screen", "board", "-theme", "neon")
	if !strings.Contains(coloured, "\x1b[") {
		t.Fatal("the coloured render has no ANSI at all")
	}
}

// TestCheckFixtureHighlightsTheKing is asserted on the *coloured* output, not
// on the golden files.
//
// The goldens are -no-color, which is right for reviewing layout in a diff but
// blind to the tinted themes' highlights — those are expressed purely as a
// background colour, and stripping ANSI erases them. So this checks the thing
// the goldens cannot: that the checked king's square renders differently from
// the same square when it is not in check, in all five themes.
func TestCheckFixtureHighlightsTheKing(t *testing.T) {
	fix, _ := fixtureByName("check")
	board := fix.board()
	plain := board
	plain.CheckAt = -1
	plain.Cursor = -1

	for _, name := range theme.ChromeNames() {
		a, _ := appearanceByName(name)
		t.Run(name, func(t *testing.T) {
			withCheck, err := view.Render(view.ScreenBoard, board, a, 100, 30)
			if err != nil {
				t.Fatal(err)
			}
			without, err := view.Render(view.ScreenBoard, plain, a, 100, 30)
			if err != nil {
				t.Fatal(err)
			}
			if withCheck == without {
				t.Fatal("the check fixture renders identically to the same position not in check")
			}
			if !strings.Contains(ansi.Strip(withCheck), "CHECK") {
				t.Error("the status line does not say the king is in check")
			}
		})
	}
}

// TestMateFixtureShowsTheResult expects each theme's *own* rendering of the
// banner rather than the raw string: neon letter-spaces headings
// ("C H E C K M A T E"), and brutalist folds the em dash to ASCII. Asserting
// on the literal would either fail on those two or force them to stop being
// distinct, which is the opposite of the point of having five themes.
func TestMateFixtureShowsTheResult(t *testing.T) {
	fix, _ := fixtureByName("mate")
	for _, name := range theme.ChromeNames() {
		a, _ := appearanceByName(name)
		t.Run(name, func(t *testing.T) {
			out, err := view.Render(view.ScreenResult, viewFor(view.ScreenResult, fix), a, 100, 30)
			if err != nil {
				t.Fatal(err)
			}
			stripped := ansi.Strip(out)

			banner := a.Fold(a.Chrome.Headline(fix.headline))
			if !strings.Contains(stripped, banner) {
				t.Errorf("the mate result screen has no result banner (%q)", banner)
			}
			detail := a.Fold(fix.detail)
			if !strings.Contains(stripped, detail) {
				t.Errorf("the mate result screen has no detail line (%q)", detail)
			}
		})
	}
}

// TestFixturesCoverEveryClockFormat: the fixtures exist to expose layout bugs,
// and a clock that only ever renders as mm:ss has not been tested.
func TestFixturesCoverEveryClockFormat(t *testing.T) {
	want := map[string]string{
		"over an hour":      "1:04:58",
		"healthy":           "04:58",
		"under ten seconds": "0:09.4",
		"flagged":           "0:00",
		"untimed":           "—:—",
	}

	seen := map[string]bool{}
	for _, f := range fixtures() {
		out := ansi.Strip(mustRun(t, "-screen", "board", "-fixture", f.name, "-no-color"))
		for name, text := range want {
			if strings.Contains(out, text) {
				seen[name] = true
			}
		}
	}
	for name := range want {
		if !seen[name] {
			t.Errorf("no fixture renders a %s clock (%q)", name, want[name])
		}
	}
}

// TestFixturesExerciseTheLayout guards the specific content the fixtures exist
// to provide, so a well-meaning tidy-up cannot quietly remove the coverage.
func TestFixturesExerciseTheLayout(t *testing.T) {
	board := ansi.Strip(mustRun(t, "-screen", "board", "-no-color"))
	if !strings.Contains(board, "THUNDEROUS KNIGHT #9dm1") {
		t.Error("no long handle to test truncation with")
	}
	if len(defaultBoard().Moves) < 15 {
		t.Errorf("the move list is %d rows — too short to force elision", len(defaultBoard().Moves))
	}
	if len(defaultBoard().White.Captured) == 0 || len(defaultBoard().Black.Captured) == 0 {
		t.Error("the capture trays are not populated on both sides")
	}

	lobby := ansi.Strip(mustRun(t, "-screen", "lobby", "-no-color"))
	for _, want := range []string{"MULTIPLAYER", "arrives in beta", "RESUME", "vs ROOK"} {
		if !strings.Contains(lobby, want) {
			t.Errorf("the lobby fixture is missing %q", want)
		}
	}
	if got := len(lobbyView().Watchable); got != 2 {
		t.Errorf("the lobby fixture has %d watchable rows, want 2", got)
	}
	locked := 0
	for _, m := range lobbyView().Modes {
		if m.Locked {
			locked++
		}
	}
	if locked != 1 {
		t.Errorf("the lobby fixture has %d locked items, want exactly 1 — the Phase 2 "+
			"multiplayer lock must be visible from day one", locked)
	}
}

// TestGolden pins all thirty combinations. Regenerate with:
//
//	go test ./cmd/chess-gallery -update
func TestGolden(t *testing.T) {
	for _, s := range view.Screens() {
		for _, th := range theme.ChromeAll() {
			t.Run(string(s)+"/"+th.Name, func(t *testing.T) {
				got := mustRun(t, "-screen", string(s), "-theme", th.Name,
					"-width", "100", "-height", "30", "-no-color")
				compareGolden(t, string(s)+"."+th.Name+".txt", got)
			})
		}
	}
}

func mustRun(t *testing.T, args ...string) string {
	t.Helper()
	var stdout, stderr bytes.Buffer
	if err := run(args, &stdout, &stderr); err != nil {
		t.Fatalf("run(%v): %v\n%s", args, err, stderr.String())
	}
	return stdout.String()
}

func compareGolden(t *testing.T, name, got string) {
	t.Helper()
	path := filepath.Join("testdata", "golden", name)

	if *update {
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(got), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}

	want, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("%v\nregenerate with: go test ./cmd/chess-gallery -update", err)
	}
	if string(want) != got {
		t.Fatalf("%s differs from its golden file.\n--- got ---\n%s\n--- want ---\n%s\n"+
			"if the change is intended: go test ./cmd/chess-gallery -update", name, got, string(want))
	}
}
