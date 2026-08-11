package view

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

var update = flag.Bool("update", false, "rewrite golden files")

// TestViewLayerIsIndependent is the seam's only real enforcement.
//
// internal/tui/view importing bubbletea is a build-breaking mistake rather
// than a style one: it is precisely what would make cmd/chess-gallery need a
// running program to draw a picture. The check is transitive (go list -deps,
// not a parse of the import block), because a dependency two hops away breaks
// the seam exactly as thoroughly as a direct one.
func TestViewLayerIsIndependent(t *testing.T) {
	banned := []string{
		"charm.land/bubbletea/v2",
		"charm.land/wish/v2",
		"github.com/mynameis-nigel/ssh-chess/internal/sim",
		"github.com/mynameis-nigel/ssh-chess/internal/match",
		"github.com/mynameis-nigel/ssh-chess/internal/store",
		"github.com/mynameis-nigel/ssh-chess/internal/bot",
		"github.com/mynameis-nigel/ssh-chess/internal/server",
	}

	for _, pkg := range []string{
		"github.com/mynameis-nigel/ssh-chess/internal/tui/view",
		"github.com/mynameis-nigel/ssh-chess/internal/tui/theme",
		"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox",
		"github.com/mynameis-nigel/ssh-chess/internal/tui/component",
		"github.com/mynameis-nigel/ssh-chess/internal/tui/focus",
	} {
		out, err := exec.Command("go", "list", "-deps", pkg).CombinedOutput()
		if err != nil {
			t.Fatalf("go list -deps %s: %v\n%s", pkg, err, out)
		}
		deps := make(map[string]bool)
		for _, line := range strings.Split(string(out), "\n") {
			deps[strings.TrimSpace(line)] = true
		}
		for _, b := range banned {
			if deps[b] {
				t.Errorf("%s depends on %s — the view layer must render without a running game", pkg, b)
			}
		}
	}
}

// TestRendersEveryScreenInEveryTheme sweeps all thirty combinations at the
// 80x24 floor. Nothing may panic, nothing may come back empty, and no line
// may exceed the width it was given — a single over-wide row wraps and shears
// every row below it.
func TestRendersEveryScreenInEveryTheme(t *testing.T) {
	for _, th := range theme.All() {
		for _, s := range Screens() {
			t.Run(string(s)+"/"+th.Name, func(t *testing.T) {
				out, err := Render(s, fixtureFor(s), th, MinWidth, MinHeight)
				if err != nil {
					t.Fatal(err)
				}
				if strings.TrimSpace(out) == "" {
					t.Fatal("render is empty")
				}
				assertMaxWidth(t, out, MinWidth)
				assertRowCount(t, out, MinHeight)
			})
		}
	}
}

// TestRendersZeroValuedViews is the totality requirement: every renderer must
// produce sane output for a zero-valued struct. A renderer that needs
// well-formed input is a renderer that crashes a player's session the first
// time some state is briefly missing.
func TestRendersZeroValuedViews(t *testing.T) {
	for _, th := range theme.All() {
		for _, s := range Screens() {
			t.Run(string(s)+"/"+th.Name, func(t *testing.T) {
				out, err := Render(s, zeroFor(s), th, MinWidth, MinHeight)
				if err != nil {
					t.Fatal(err)
				}
				if strings.TrimSpace(out) == "" {
					t.Fatal("render is empty")
				}
				assertMaxWidth(t, out, MinWidth)
				assertRowCount(t, out, MinHeight)
			})
		}
	}
}

// TestWideTerminalRespectsContentCap checks the 120-column cap: an ultrawide
// terminal should get a longer move list, not a stretched board.
func TestWideTerminalRespectsContentCap(t *testing.T) {
	const w, h = 200, 60
	for _, th := range theme.All() {
		for _, s := range Screens() {
			t.Run(string(s)+"/"+th.Name, func(t *testing.T) {
				out, err := Render(s, fixtureFor(s), th, w, h)
				if err != nil {
					t.Fatal(err)
				}
				for i, line := range strings.Split(out, "\n") {
					// Strip the centring pad on both sides; what is measured is the
					// content. The margin is now canvas-coloured rather than blank
					// (centreBlock), so the ANSI has to come off before trimming can
					// find the plain spaces to strip.
					content := strings.TrimSpace(ansi.Strip(line))
					if got := lipgloss.Width(content); got > MaxContentWidth {
						t.Fatalf("line %d is %d columns of content, cap is %d:\n%s",
							i+1, got, MaxContentWidth, ansi.Strip(content))
					}
				}
				assertRowCount(t, out, h)
			})
		}
	}
}

// TestBelowMinimumSizeShowsResizePrompt covers both axes, one column and one
// row short.
func TestBelowMinimumSizeShowsResizePrompt(t *testing.T) {
	sizes := []struct{ w, h int }{
		{MinWidth - 1, MinHeight},
		{MinWidth, MinHeight - 1},
		{40, 10},
		{0, 0},
	}
	for _, th := range theme.All() {
		for _, s := range Screens() {
			for _, sz := range sizes {
				out, err := Render(s, fixtureFor(s), th, sz.w, sz.h)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(ansi.Strip(out), "RESIZE TERMINAL") {
					t.Fatalf("%s/%s at %dx%d did not return the resize prompt, got:\n%s",
						s, th.Name, sz.w, sz.h, ansi.Strip(out))
				}
			}
		}
	}
}

// TestBrutalistIsPlainText is the accessibility contract: the fallback theme
// must survive a terminal with no Unicode and no colour. The fixtures are the
// same ones every other theme gets, deliberately — they contain em dashes,
// middots and figurines, and the theme is required to cope rather than to be
// fed clean input.
func TestBrutalistIsPlainText(t *testing.T) {
	th, ok := theme.ByName("brutalist")
	if !ok {
		t.Fatal("brutalist theme is not registered")
	}

	// SGR parameters that are attributes rather than colours, plus the resets.
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true,
		"22": true, "27": true}
	sgr := regexp.MustCompile("\x1b\\[([0-9;]*)m")

	for _, s := range Screens() {
		t.Run(string(s), func(t *testing.T) {
			out, err := Render(s, fixtureFor(s), th, MinWidth, MinHeight)
			if err != nil {
				t.Fatal(err)
			}

			for i, r := range out {
				if r > unicode.MaxASCII {
					t.Fatalf("byte %d is %q (U+%04X) — brutalist output must be pure ASCII", i, r, r)
				}
			}

			for _, m := range sgr.FindAllStringSubmatch(out, -1) {
				for _, param := range strings.Split(m[1], ";") {
					if !allowed[param] {
						t.Fatalf("SGR parameter %q is a colour — brutalist may use only bold, dim and reverse", param)
					}
				}
			}
		})
	}
}

// TestGoldenBoard pins the flagship screen in every theme, so a palette edit
// arrives as a reviewable diff rather than as a surprise in production.
// Regenerate with: go test ./internal/tui/view -run TestGolden -update
func TestGoldenBoard(t *testing.T) {
	for _, th := range theme.All() {
		t.Run(th.Name, func(t *testing.T) {
			got := RenderBoard(midgameBoard(), th, 100, 30)
			compareGolden(t, "board."+th.Name+".txt", got)
		})
	}
}

func TestGoldenScreens(t *testing.T) {
	th := theme.Default()
	for _, s := range Screens() {
		if s == ScreenBoard {
			continue // TestGoldenBoard pins it in every theme already.
		}
		t.Run(string(s), func(t *testing.T) {
			got, err := Render(s, fixtureFor(s), th, 100, 30)
			if err != nil {
				t.Fatal(err)
			}
			compareGolden(t, string(s)+"."+th.Name+".txt", got)
		})
	}
}

// TestFlippedBoardKeepsSquareIdentity is the flip contract: Flipped changes
// where a square is drawn and nothing else. The same piece must be on the
// same named square either way.
func TestFlippedBoardKeepsSquareIdentity(t *testing.T) {
	th := theme.Default()
	v := startingBoard()

	normal := ansi.Strip(RenderBoard(v, th, MinWidth, MinHeight))
	v.Flipped = true
	flipped := ansi.Strip(RenderBoard(v, th, MinWidth, MinHeight))

	if normal == flipped {
		t.Fatal("flipping the board changed nothing")
	}

	normalRanks := boardRankOrder(normal)
	flippedRanks := boardRankOrder(flipped)
	if len(normalRanks) != 8 || len(flippedRanks) != 8 {
		t.Fatalf("expected 8 rank rows, got %d and %d", len(normalRanks), len(flippedRanks))
	}
	for i := range normalRanks {
		if normalRanks[i] != flippedRanks[7-i] {
			t.Fatalf("rank order is not mirrored: %v vs %v", normalRanks, flippedRanks)
		}
	}
	if normalRanks[0] != '8' || flippedRanks[0] != '1' {
		t.Fatalf("top rank is %q normally and %q flipped, want '8' and '1'",
			normalRanks[0], flippedRanks[0])
	}
}

// boardRankOrder pulls the rank labels off the rendered board, top to bottom.
//
// Indexing runes rather than bytes matters: the panel border is a multi-byte
// box-drawing rune in four of the five themes, so byte offset 1 lands in the
// middle of it.
func boardRankOrder(stripped string) []rune {
	var out []rune
	for _, line := range strings.Split(stripped, "\n") {
		// Board rows are the panel border, then the rank digit, then a space.
		r := []rune(strings.TrimLeft(line, " "))
		if len(r) < 3 {
			continue
		}
		if r[1] >= '1' && r[1] <= '8' && r[2] == ' ' {
			out = append(out, r[1])
		}
	}
	return out
}

func TestSquareNaming(t *testing.T) {
	cases := []struct {
		sq   int
		name string
	}{
		{0, "a1"}, {7, "h1"}, {12, "e2"}, {28, "e4"}, {56, "a8"}, {63, "h8"},
	}
	for _, c := range cases {
		if got := SquareName(c.sq); got != c.name {
			t.Errorf("SquareName(%d) = %q, want %q", c.sq, got, c.name)
		}
	}
	if got := SquareName(64); got != "??" {
		t.Errorf("SquareName(64) = %q, want ?? — out of range must not panic", got)
	}
	// a1 is dark, a8 is light: the classic orientation check.
	if squareIsLight(0) {
		t.Error("a1 should be a dark square")
	}
	if !squareIsLight(56) {
		t.Error("a8 should be a light square")
	}
}

func TestRenderRejectsMismatchedView(t *testing.T) {
	if _, err := Render(ScreenBoard, TitleView{}, theme.Default(), MinWidth, MinHeight); err == nil {
		t.Fatal("rendering a TitleView as a board succeeded")
	}
	if _, err := Render(Screen("nope"), TitleView{}, theme.Default(), MinWidth, MinHeight); err == nil {
		t.Fatal("rendering an unknown screen succeeded")
	}
}

func TestScreenDescriptions(t *testing.T) {
	for _, s := range Screens() {
		if s.Description() == "" {
			t.Errorf("screen %q has no description — it is the gallery's discovery surface", s)
		}
	}
	if Screen("nope").Description() != "" {
		t.Error("an unknown screen should have no description")
	}
}

func assertMaxWidth(t *testing.T, out string, w int) {
	t.Helper()
	for i, line := range strings.Split(out, "\n") {
		if got := lipgloss.Width(line); got > w {
			t.Fatalf("line %d is %d columns wide, max is %d:\n%s", i+1, got, w, ansi.Strip(line))
		}
	}
}

func assertRowCount(t *testing.T, out string, h int) {
	t.Helper()
	if got := len(strings.Split(out, "\n")); got != h {
		t.Fatalf("render is %d rows, want exactly %d", got, h)
	}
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
		t.Fatalf("%v\nregenerate with: go test ./internal/tui/view -run TestGolden -update", err)
	}
	if string(want) != got {
		t.Fatalf("%s differs from its golden file.\n--- got ---\n%s\n--- want ---\n%s\n"+
			"if the change is intended: go test ./internal/tui/view -run TestGolden -update",
			name, ansi.Strip(got), ansi.Strip(string(want)))
	}
}

// TestGoldenBoardVariants pins the four board states docs/phase1/04 calls for,
// in every theme: the start position, a selection showing its legal
// destinations, a position in check, and full capture trays.
func TestGoldenBoardVariants(t *testing.T) {
	for name, v := range boardVariants() {
		for _, th := range theme.All() {
			t.Run(name+"/"+th.Name, func(t *testing.T) {
				got := RenderBoard(v, th, 100, 30)
				compareGolden(t, "board-"+name+"."+th.Name+".txt", got)
			})
		}
	}
}

// TestGoldenPanelDegradation pins the documented drop order at each threshold:
// trays disappear below 92 columns, the spectator count below 88, and player
// cards, the move list and the status line never do.
func TestGoldenPanelDegradation(t *testing.T) {
	v := trayBoard()
	for _, w := range []int{80, 88, 92, 120} {
		t.Run(fmt.Sprintf("w%d", w), func(t *testing.T) {
			got := RenderBoard(v, theme.Default(), w, 30)
			compareGolden(t, fmt.Sprintf("board-degrade-%d.phosphor.txt", w), got)
		})
	}
}

// TestPanelDropOrder asserts the degradation rules directly, so a golden
// refresh cannot quietly bless a regression.
func TestPanelDropOrder(t *testing.T) {
	v := trayBoard()
	th := theme.Default()

	tray := ansi.Strip(capturedTray(th, v.White.Captured))
	if tray == "" {
		t.Fatal("the fixture has no capture tray to test with")
	}

	for _, c := range []struct {
		w         int
		wantTray  bool
		wantWatch bool
	}{
		{80, false, false},
		{87, false, false},
		{88, false, true},
		{91, false, true},
		{92, true, true},
		{120, true, true},
	} {
		out := ansi.Strip(RenderBoard(v, th, c.w, 30))
		if got := strings.Contains(out, tray); got != c.wantTray {
			t.Errorf("at %d columns, capture tray present = %v, want %v", c.w, got, c.wantTray)
		}
		if got := strings.Contains(out, "watching"); got != c.wantWatch {
			t.Errorf("at %d columns, spectator count present = %v, want %v", c.w, got, c.wantWatch)
		}

		// Never dropped, at any width.
		for _, must := range []string{"IRON BISHOP #7fq3", "THUNDEROUS KNIGHT #9dm1", "YOUR MOVE", "cxb5"} {
			if !strings.Contains(out, must) {
				t.Errorf("at %d columns, %q was dropped — player cards, the move list and the "+
					"status line are never dropped", c.w, must)
			}
		}
		assertMaxWidth(t, RenderBoard(v, th, c.w, 30), c.w)
	}
}
