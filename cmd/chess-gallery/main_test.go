package main

import (
	"bytes"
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
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

var update = flag.Bool("update", false, "rewrite golden files")

// TestGalleryDependsOnOnlyTheViewSeam is the acceptance criterion verbatim:
// "Gallery dependencies contain only standard library, x/ansi, Lip Gloss,
// theme, component, focus, hitbox and view." It is stricter than a banned
// list — it asserts the exact set of this repo's own packages the binary
// may reach, and the exact set of charm.land packages, so a new accidental
// import fails here even if it happens not to be one of the historically
// banned ones.
func TestGalleryDependsOnOnlyTheViewSeam(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", ".").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}

	allowedRepo := map[string]bool{
		"github.com/mynameis-nigel/ssh-chess/internal/tui/view":      true,
		"github.com/mynameis-nigel/ssh-chess/internal/tui/theme":     true,
		"github.com/mynameis-nigel/ssh-chess/internal/tui/component": true,
		"github.com/mynameis-nigel/ssh-chess/internal/tui/focus":     true,
		"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox":    true,
		"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas":    true,
		"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite":    true,
	}
	allowedCharm := map[string]bool{
		"charm.land/lipgloss/v2": true,
	}

	for _, line := range strings.Split(string(out), "\n") {
		pkg := strings.TrimSpace(line)
		if pkg == "" || pkg == "github.com/mynameis-nigel/ssh-chess/cmd/chess-gallery" {
			continue
		}
		switch {
		case strings.HasPrefix(pkg, "github.com/mynameis-nigel/ssh-chess/"):
			if !allowedRepo[pkg] {
				t.Errorf("cmd/chess-gallery depends on %s — not one of the allowed view-seam packages", pkg)
			}
		case strings.HasPrefix(pkg, "charm.land/"):
			if !allowedCharm[pkg] {
				t.Errorf("cmd/chess-gallery depends on %s — only charm.land/lipgloss/v2 is allowed (no bubbletea, no wish)", pkg)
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
			t.Errorf("-list omits chrome theme %q", th.Name)
		}
		if !strings.Contains(out, th.Description) {
			t.Errorf("-list omits the description of chrome theme %q", th.Name)
		}
	}
	for _, b := range theme.BoardAll() {
		if !strings.Contains(out, b.Name) {
			t.Errorf("-list omits board theme %q", b.Name)
		}
	}
	for _, sz := range theme.BoardSizeNames() {
		if !strings.Contains(out, sz) {
			t.Errorf("-list omits board size %q", sz)
		}
	}
	for _, m := range modeNames() {
		if !strings.Contains(out, m) {
			t.Errorf("-list omits gameplay mode %q", m)
		}
	}
	for _, d := range dialogKinds {
		if !strings.Contains(out, d) {
			t.Errorf("-list omits dialog %q", d)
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
	for _, sc := range scenarios() {
		if !strings.Contains(out, sc.Name) {
			t.Errorf("-list omits scenario %q", sc.Name)
		}
	}
}

// TestScenarioNamesAreUnique is the manifest contract: "Every name is
// unique."
func TestScenarioNamesAreUnique(t *testing.T) {
	seen := map[string]bool{}
	for _, sc := range scenarios() {
		if seen[sc.Name] {
			t.Errorf("scenario name %q is declared more than once", sc.Name)
		}
		seen[sc.Name] = true
	}
}

// TestScenarioReferencesResolve is the manifest contract: "Tests assert
// every reference resolves."
func TestScenarioReferencesResolve(t *testing.T) {
	for _, sc := range scenarios() {
		t.Run(sc.Name, func(t *testing.T) {
			if _, err := screenByName(string(sc.Screen)); err != nil {
				t.Errorf("screen: %v", err)
			}
			if _, ok := fixtureByName(sc.Fixture); !ok {
				t.Errorf("fixture %q does not resolve", sc.Fixture)
			}
			if _, err := appearanceFor(sc.Chrome, sc.Board, sc.Size); err != nil {
				t.Errorf("appearance: %v", err)
			}
			if _, err := modeByName(sc.Mode); err != nil {
				t.Errorf("mode: %v", err)
			}
			if sc.Dialog != "" && sc.Dialog != "none" {
				if _, ok := dialogViewFor(sc.Dialog); !ok {
					t.Errorf("dialog %q does not resolve", sc.Dialog)
				}
			}
			if sc.Width < view.MinWidth {
				t.Errorf("width %d is below the supported floor %d", sc.Width, view.MinWidth)
			}
			if sc.Height < view.MinHeight {
				t.Errorf("height %d is below the supported floor %d", sc.Height, view.MinHeight)
			}
		})
	}
}

// TestScenarioSetCoversPlayAndTitleAreAbsent is the acceptance criterion
// "Play is the first/default screen; Title and Lobby are absent from the
// redesigned manifest."
func TestScenarioSetCoversPlayAndTitleAreAbsent(t *testing.T) {
	if view.Screens()[0] != view.ScreenPlay {
		t.Fatalf("Screens()[0] = %q, want play", view.Screens()[0])
	}
	for _, name := range []string{"title", "lobby"} {
		if _, err := screenByName(name); err == nil {
			t.Errorf("screen %q still resolves — it must be absent from the redesigned manifest", name)
		}
	}
}

// TestAllRendersManifestWithoutOverWideRows runs -all and checks no line
// exceeds its scenario's own requested width.
func TestAllRendersManifestWithoutOverWideRows(t *testing.T) {
	out := mustRun(t, "-all")
	// A label is a line that starts with the rule; a rule glyph inside a
	// rendered frame (a box's border) never starts a line.
	count := 0
	for _, line := range strings.Split(out, "\n") {
		if strings.HasPrefix(line, "──── ") {
			count++
		}
	}
	if want := len(scenarios()); count != want {
		t.Fatalf("got %d labelled scenario renders, want %d", count, want)
	}
	for _, sc := range scenarios() {
		if !strings.Contains(out, "──── "+sc.Name+" — ") {
			t.Errorf("missing scenario render %q", sc.Name)
		}
	}
}

// TestAllScenarioWidthsAreRespected re-renders each scenario individually
// and checks every row stays within its own declared width — bundled -all
// output shares one pass/fail per line, this isolates which scenario broke.
func TestAllScenarioWidthsAreRespected(t *testing.T) {
	for _, sc := range scenarios() {
		t.Run(sc.Name, func(t *testing.T) {
			out, err := renderScenario(sc)
			if err != nil {
				t.Fatal(err)
			}
			for i, line := range strings.Split(out, "\n") {
				if got := lipgloss.Width(line); got > sc.Width {
					t.Fatalf("line %d is %d columns, scenario width is %d:\n%s",
						i+1, got, sc.Width, ansi.Strip(line))
				}
			}
			if strings.TrimSpace(ansi.Strip(out)) == "" {
				t.Fatal("scenario render is empty")
			}
		})
	}
}

func TestUnknownValuesAreRejected(t *testing.T) {
	cases := []struct {
		name  string
		args  []string
		lists []string
	}{
		{"screen", []string{"-screen", "chessboard"}, []string{"board", "play", "profile"}},
		{"chrome", []string{"-chrome", "solarized"}, []string{"phosphor", "brutalist", "parchment"}},
		{"board-theme", []string{"-board-theme", "solarized"}, []string{"phosphor", "brutalist", "parchment"}},
		{"board-size", []string{"-board-size", "huge"}, []string{"auto", "compact", "standard", "large"}},
		{"mode", []string{"-mode", "ghost"}, []string{"live", "spectator", "playback", "result"}},
		{"dialog", []string{"-dialog", "confetti"}, []string{"resign", "promotion", "error"}},
		{"fixture", []string{"-fixture", "opening"}, []string{"default", "check", "mate"}},
		{"scenario", []string{"-scenario", "nope"}, []string{"play-fresh"}},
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

// TestThemeShorthandSetsBothAndRejectsCombination covers the deprecation
// contract: -theme sets both -chrome and -board-theme, and errors when
// combined with either explicit flag.
func TestThemeShorthandSetsBothAndRejectsCombination(t *testing.T) {
	out := mustRun(t, "-screen", "board", "-theme", "neon", "-no-color", "-width", "100", "-height", "30")
	viaChrome := mustRun(t, "-screen", "board", "-chrome", "neon", "-board-theme", "neon", "-no-color", "-width", "100", "-height", "30")
	if out != viaChrome {
		t.Fatal("-theme neon did not produce the same output as -chrome neon -board-theme neon")
	}

	// A chrome with no same-named board gets the default board.
	club := mustRun(t, "-screen", "board", "-theme", "clubhouse", "-no-color", "-width", "100", "-height", "30")
	explicit := mustRun(t, "-screen", "board", "-chrome", "clubhouse", "-board-theme", "walnut", "-no-color", "-width", "100", "-height", "30")
	if club != explicit {
		t.Fatal("-theme clubhouse did not produce clubhouse chrome with the walnut board")
	}
	coloured := mustRun(t, "-screen", "board", "-theme", "clubhouse", "-width", "100", "-height", "30")
	if !strings.Contains(coloured, "48;2;201;167;116") { // walnut's light square, #c9a774
		t.Error("-theme clubhouse did not render the walnut board's colours")
	}
	var stdout, stderr bytes.Buffer
	if err := run([]string{"-theme", "no-such-theme"}, &stdout, &stderr); err == nil {
		t.Error("-theme with an unknown name must still fail")
	}

	for _, args := range [][]string{
		{"-theme", "neon", "-chrome", "ivory"},
		{"-theme", "neon", "-board-theme", "ivory"},
	} {
		var stdout, stderr bytes.Buffer
		if err := run(args, &stdout, &stderr); err == nil {
			t.Errorf("run(%v) succeeded, want an error combining -theme with an explicit flag", args)
		}
	}
}

// TestScenarioRejectsOverrides is the manifest contract: "A named scenario
// cannot be combined with overrides."
func TestScenarioRejectsOverrides(t *testing.T) {
	for _, args := range [][]string{
		{"-scenario", "play-fresh-100x30", "-screen", "board"},
		{"-scenario", "play-fresh-100x30", "-fixture", "check"},
		{"-scenario", "play-fresh-100x30", "-chrome", "neon"},
		{"-scenario", "play-fresh-100x30", "-board-theme", "neon"},
		{"-scenario", "play-fresh-100x30", "-board-size", "large"},
		{"-scenario", "play-fresh-100x30", "-mode", "spectator"},
		{"-scenario", "play-fresh-100x30", "-dialog", "resign"},
		{"-scenario", "play-fresh-100x30", "-width", "90"},
		{"-scenario", "play-fresh-100x30", "-height", "26"},
	} {
		var stdout, stderr bytes.Buffer
		if err := run(args, &stdout, &stderr); err == nil {
			t.Errorf("run(%v) succeeded, want an error — a named scenario rejects overrides", args)
		}
	}
	// The scenario alone still works.
	mustRun(t, "-scenario", "play-fresh-100x30")
}

func TestNoColorStripsEverything(t *testing.T) {
	out := mustRun(t, "-screen", "board", "-chrome", "neon", "-board-theme", "neon", "-no-color")
	if strings.Contains(out, "\x1b[") {
		t.Fatal("-no-color left ANSI in the output")
	}
	coloured := mustRun(t, "-screen", "board", "-chrome", "neon", "-board-theme", "neon")
	if !strings.Contains(coloured, "\x1b[") {
		t.Fatal("the coloured render has no ANSI at all")
	}
}

// TestDefaultAdHocRenderIsPlayClubhouseAuto100x30 is the CLI contract: the
// default ad hoc render is the Play page in the look a new player gets —
// Clubhouse chrome, Walnut board, Auto size — at 100x30.
func TestDefaultAdHocRenderIsPlayClubhouseAuto100x30(t *testing.T) {
	def := mustRun(t, "-no-color")
	explicit := mustRun(t, "-screen", "play", "-chrome", "clubhouse", "-board-theme", "walnut",
		"-board-size", "auto", "-width", "100", "-height", "30", "-no-color")
	if def != explicit {
		t.Fatal("the no-flag default render does not match -screen play -chrome clubhouse -board-theme walnut -board-size auto -width 100 -height 30")
	}
}

// TestBoardSizeScalesTheFramedBoard checks that an explicit -board-size
// still renders the full gameplay screen (player plates, clocks, move list,
// the GAMBIT header band) at every size, and that a bigger geometry draws a
// different board — redesign/06 promotes the board into that same production
// composition rather than keeping it a separate, unframed prototype path.
func TestBoardSizeScalesTheFramedBoard(t *testing.T) {
	heights := map[string]int{}
	for _, sz := range []string{"compact", "standard", "large"} {
		out := mustRun(t, "-screen", "board", "-board-size", sz, "-no-color", "-width", "100", "-height", "30")
		if !strings.Contains(out, "GAMBIT") {
			t.Errorf("%s: -board-size should still render the framed board (with the GAMBIT panel title)", sz)
		}
		heights[sz] = strings.Count(out, "\n") + 1
	}
	// Every size renders at the full requested terminal height (30 rows) —
	// the board grows *inside* the frame, the frame does not grow with it —
	// so what actually differs between sizes is board content, not the
	// overall render's row count. Assert that content differs instead.
	compact := mustRun(t, "-screen", "board", "-board-size", "compact", "-no-color", "-width", "100", "-height", "30")
	large := mustRun(t, "-screen", "board", "-board-size", "large", "-no-color", "-width", "100", "-height", "30")
	if compact == large {
		t.Fatal("compact and large board-size renders are identical")
	}

	auto := mustRun(t, "-screen", "board", "-board-size", "auto", "-no-color", "-width", "100", "-height", "30")
	if !strings.Contains(auto, "GAMBIT") {
		t.Error("-board-size auto should still render the classic framed board (with the GAMBIT panel title)")
	}
}

// TestDialogCombinesWithExplicitBoardSize checks that a dialog composites
// fine over an explicit -board-size now that the board screen always
// renders through the full production frame — the old prototype-only grid
// path (which had no frame to composite a dialog over) is gone.
func TestDialogCombinesWithExplicitBoardSize(t *testing.T) {
	out := mustRun(t, "-screen", "board", "-board-size", "large", "-dialog", "resign", "-no-color", "-width", "100", "-height", "30")
	if !strings.Contains(out, "RESIGN") {
		t.Fatal("combining -board-size large with -dialog resign did not composite the dialog")
	}
}

// TestDialogCompositesOverBase checks the dialog's own title text appears
// in the composited output, and that "none" (or omitting -dialog) does not
// add one.
func TestDialogCompositesOverBase(t *testing.T) {
	withDialog := mustRun(t, "-screen", "board", "-dialog", "resign", "-no-color")
	if !strings.Contains(withDialog, "RESIGN") {
		t.Error("compositing the resign dialog did not add its title to the output")
	}
	without := mustRun(t, "-screen", "board", "-dialog", "none", "-no-color")
	if strings.Contains(without, "RESIGN?") {
		t.Error("-dialog none still shows dialog content")
	}
}

// TestDialogsRenderASCIIUnderBrutalist is the fixture coverage
// redesign/03 calls for by name: "Dialog fixtures cover every dialog
// kind, zero/one/two actions, long body copy and ASCII rendering." The
// other four are exercised by dialogViewFor's own content design
// (TestScenarioReferencesResolve/-list cover every kind); this is the
// ASCII one, checked the same way component's own brutalist tests do.
func TestDialogsRenderASCIIUnderBrutalist(t *testing.T) {
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true, "22": true, "27": true}
	sgr := regexp.MustCompile("\x1b\\[([0-9;]*)m")

	for _, kind := range dialogKinds {
		t.Run(kind, func(t *testing.T) {
			out := mustRun(t, "-screen", "board", "-chrome", "brutalist", "-board-theme", "brutalist",
				"-dialog", kind, "-width", "100", "-height", "30")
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

// TestLongCopyFixturesStayBoundedAndKeepPrimaryActions is the acceptance
// criterion "Long-copy and zero-value fixtures stay bounded and do not lose
// primary actions."
func TestLongCopyFixturesStayBoundedAndKeepPrimaryActions(t *testing.T) {
	out := mustRun(t, "-screen", "play", "-fixture", "long-copy", "-no-color", "-width", "80", "-height", "24")
	for i, line := range strings.Split(out, "\n") {
		if got := lipgloss.Width(line); got > 80 {
			t.Fatalf("line %d is %d columns, want <=80:\n%s", i+1, got, line)
		}
	}
	if !strings.Contains(out, "PLAY A BOT") {
		t.Error("the long-copy Play fixture lost its primary Play a Bot action")
	}

	profile := mustRun(t, "-screen", "profile", "-fixture", "long-copy", "-no-color", "-width", "80", "-height", "24")
	if !strings.Contains(profile, "CLUBHOUSE") && !strings.Contains(profile, "PARCHMENT") {
		t.Error("the long-copy Profile fixture lost its Appearance choices")
	}
}

// TestZeroValueScreensRenderBounded exercises every first-class screen with
// a zero-valued view struct directly through the dispatcher, independent of
// any fixture — the totality requirement.
func TestZeroValueScreensRenderBounded(t *testing.T) {
	a, err := appearanceFor(lookChrome, lookBoard, "auto")
	if err != nil {
		t.Fatal(err)
	}
	zero := map[view.Screen]any{
		view.ScreenPlay:    view.PlayView{},
		view.ScreenGames:   view.GamesView{},
		view.ScreenProfile: view.ProfileView{},
		view.ScreenHelp:    view.HelpView{},
		view.ScreenSetup:   view.SetupView{},
		view.ScreenBoard:   view.BoardView{},
		view.ScreenResult:  view.ResultView{},
		view.ScreenSprites: view.SpriteSheetView{},
	}
	for _, s := range view.Screens() {
		t.Run(string(s), func(t *testing.T) {
			out, err := view.Render(s, zero[s], a, view.MinWidth, view.MinHeight)
			if err != nil {
				t.Fatal(err)
			}
			if strings.TrimSpace(ansi.Strip(out)) == "" {
				t.Fatal("zero-value render is empty")
			}
			for i, line := range strings.Split(out, "\n") {
				if got := lipgloss.Width(line); got > view.MinWidth {
					t.Fatalf("line %d is %d columns, max is %d", i+1, got, view.MinWidth)
				}
			}
		})
	}
}

// TestGolden pins the manifest's layout output, no colour, once per
// scenario. Regenerate with:
//
//	go test ./cmd/chess-gallery -update
func TestGolden(t *testing.T) {
	for _, sc := range scenarios() {
		t.Run(sc.Name, func(t *testing.T) {
			out, err := renderScenario(sc)
			if err != nil {
				t.Fatal(err)
			}
			compareGolden(t, sc.Name+".txt", ansi.Strip(out))
		})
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

// TestEveryCellHasAnExplicitBackground is the no-unpainted-cells guarantee.
// A cell with no background of its own shows whatever colour the player's
// terminal happens to use — cream stripes between cards on a dark terminal,
// black bars on a light one — so every cell of every frame must say what
// colour it is. It reads the frame back out of the string the terminal would
// receive, not out of any intermediate, so a renderer that bypasses the canvas
// cannot pass by accident.
//
// Every scenario is rendered under every coloured chrome theme and every
// board theme, since a hole usually hides in one combination (the bracketed
// and dotted boards paint no square backgrounds of their own). ASCII-only
// chrome is the plain mode and is deliberately colourless, so it is excluded.
func TestEveryCellHasAnExplicitBackground(t *testing.T) {
	for _, sc := range scenarios() {
		if c, _ := theme.ChromeByName(sc.Chrome); c.ASCIIOnly {
			continue
		}
		for _, chrome := range theme.ChromeAll() {
			if chrome.ASCIIOnly {
				continue
			}
			for _, board := range theme.BoardNames() {
				sc := sc
				sc.Chrome, sc.Board = chrome.Name, board
				w, h := sc.Width, sc.Height
				if w <= 0 {
					w = 100
				}
				if h <= 0 {
					h = 30
				}
				out, err := renderScenario(sc)
				if err != nil {
					t.Fatal(err)
				}
				cv := canvas.FromANSI(out, w, h)
				var holes []string
				for y := 0; y < h; y++ {
					for x := 0; x < w; x++ {
						if cv.At(x, y).Bg == "" {
							holes = append(holes, fmt.Sprintf("(%d,%d)", x, y))
						}
					}
				}
				if len(holes) > 0 {
					first := holes
					if len(first) > 8 {
						first = first[:8]
					}
					t.Errorf("%s under %s chrome with the %s board: %d of %d cells have no background, first at %s\n%s",
						sc.Name, chrome.Name, board, len(holes), w*h, strings.Join(first, " "), ansi.Strip(out))
				}
			}
		}
	}
}

// TestScenarioCountIsSubstantial is a floor, not a ceiling: it just keeps a
// well-meaning trim from quietly gutting the reviewed set below what the
// doc's "Reviewed scenario set" enumerates.
func TestScenarioCountIsSubstantial(t *testing.T) {
	if n := len(scenarios()); n < 40 {
		t.Fatalf("only %d scenarios declared — the reviewed set requires substantially more", n)
	}
}

// largeFrameBudget is the byte ceiling on one Large gameplay frame at 120x32:
// the pixel board is eight times the styled cells of the figurine one, and a
// frame that grows past this is a frame a slow link feels on every clock tick
// the renderer cannot diff down.
const largeFrameBudget = 40 << 10

// TestLargeFramesStayUnderBudget renders every 120x32 board scenario and holds
// its serialised size to the budget, and reports the sizes so a creeping change
// is visible in the test log long before it reaches it.
func TestLargeFramesStayUnderBudget(t *testing.T) {
	for _, sc := range scenarios() {
		if sc.Screen != view.ScreenBoard || sc.Width < 120 || sc.Height < 32 {
			continue
		}
		t.Run(sc.Name, func(t *testing.T) {
			out, err := renderScenario(sc)
			if err != nil {
				t.Fatal(err)
			}
			t.Logf("%d bytes", len(out))
			if len(out) > largeFrameBudget {
				t.Errorf("%s is %d bytes, over the %d-byte budget", sc.Name, len(out), largeFrameBudget)
			}
		})
	}
}

// TestColorsFlagDownsamplesLikeBubbleTea: -colors 256 and 16 write only the
// colour forms a terminal of that depth takes, and truecolor is the default.
func TestColorsFlagDownsamplesLikeBubbleTea(t *testing.T) {
	args := []string{"-screen", "board", "-width", "100", "-height", "30"}
	full := mustRun(t, args...)
	if !strings.Contains(full, "48;2;") || strings.Contains(full, "48;5;") {
		t.Fatal("the default is not truecolor")
	}
	if got := mustRun(t, append(args, "-colors", "truecolor")...); got != full {
		t.Error("-colors truecolor differs from the default")
	}

	c256 := mustRun(t, append(args, "-colors", "256")...)
	if strings.Contains(c256, "38;2;") || strings.Contains(c256, "48;2;") || !strings.Contains(c256, "48;5;") {
		t.Error("-colors 256 still writes truecolor, or writes no 256-colour colour")
	}
	// walnut's dark square must be the brown cell 94, not the rose 95 it once was.
	if !strings.Contains(c256, "48;5;94m") || strings.Contains(c256, "48;5;95m") {
		t.Error("in 256 colours the walnut dark square is not cell 94")
	}

	c16 := mustRun(t, append(args, "-colors", "16")...)
	if strings.Contains(c16, "38;5;") || strings.Contains(c16, "48;5;") || strings.Contains(c16, ";2;") {
		t.Error("-colors 16 writes more than the 16 basic colours")
	}
	if ansi.Strip(c16) != ansi.Strip(full) {
		t.Error("down-sampling changed the text")
	}

	var stdout, stderr bytes.Buffer
	if err := run([]string{"-colors", "88"}, &stdout, &stderr); err == nil || !strings.Contains(err.Error(), "256") {
		t.Errorf("-colors 88 gave %v, want an error naming the valid depths", err)
	}
}

// TestSeparatorsAreSingleSpaced: a middle dot between two fields has one space
// either side, in every coloured scenario — the header's "vs ROOK · LEVEL 4 ·
// 10+0 RAPID" and a plate's name had two on each side when the fixture handle
// itself was spelled that way. A rendered "·" with extra air is a typo in data,
// not layout, so this reads the finished frames.
func TestSeparatorsAreSingleSpaced(t *testing.T) {
	doubled := regexp.MustCompile(`[A-Za-z] {2,}·|· {2,}[A-Za-z]`)
	for _, sc := range scenarios() {
		if sc.Chrome == "brutalist" {
			continue
		}
		out, err := renderScenario(sc)
		if err != nil {
			t.Fatal(err)
		}
		for i, line := range strings.Split(ansi.Strip(out), "\n") {
			if m := doubled.FindString(line); m != "" {
				t.Errorf("%s line %d has a doubled separator %q: %q", sc.Name, i+1, m, strings.TrimSpace(line))
			}
		}
	}
}

// TestGalleryBotsAreTheShippedBots: the fixtures cannot import the content
// package (the gallery stands on the view seam alone), so this is what keeps
// their four bots, personas and blurbs the ones data/botlevels.toml ships, and
// their time controls the ones in data/timecontrols.toml.
func TestGalleryBotsAreTheShippedBots(t *testing.T) {
	c, err := content.LoadWithHard("", true)
	if err != nil {
		t.Fatal(err)
	}
	if len(botLevels) != len(c.BotLevels) || len(botLevels) != 4 {
		t.Fatalf("the gallery has %d bots, the data %d; want four each", len(botLevels), len(c.BotLevels))
	}
	pieces := map[string]view.PieceType{"pawn": view.Pawn, "knight": view.Knight, "bishop": view.Bishop, "rook": view.Rook, "queen": view.Queen, "king": view.King}
	for i, lv := range c.BotLevels {
		g := botLevels[i]
		if g.id != lv.ID || g.name != lv.Name || g.persona != lv.Persona || g.blurb != lv.Blurb || g.piece != pieces[lv.PersonaPiece()] {
			t.Errorf("gallery bot %d = %+v, but the data says %+v", i+1, g, lv)
		}
	}
	if len(setupTimeControls) != len(c.TimeControls) {
		t.Fatalf("the gallery has %d time controls, the data %d", len(setupTimeControls), len(c.TimeControls))
	}
	for i, tc := range c.TimeControls {
		g := setupTimeControls[i]
		if g.id != tc.ID || g.value != tc.Value() || g.kind != tc.Kind {
			t.Errorf("gallery time control %d = %+v, but the data says %s %q %q", i, g, tc.ID, tc.Value(), tc.Kind)
		}
	}
}

// TestNoStaleSixInTheGallery: no fixture or scenario still talks of six bots.
func TestNoStaleSixInTheGallery(t *testing.T) {
	for _, sc := range scenarios() {
		out, err := renderScenario(sc)
		if err != nil {
			t.Fatal(err)
		}
		if s := strings.ToLower(ansi.Strip(out)); strings.Contains(s, "six strengths") || strings.Contains(s, "six-level") || strings.Contains(s, "king ·") {
			t.Errorf("%s still shows the six-level copy", sc.Name)
		}
	}
}

// playBudget is the byte ceiling on a Play or setup frame up to 120x32 in
// truecolor, and playBudgetWide on a larger terminal's (whose hero knight has
// four times the pixels). The hero's half-block cells each carry their own
// colour, which is most of it; the redesign's hard ceiling for any frame is 40 KB.
const (
	playBudget     = 26 << 10
	playBudgetWide = 40 << 10
)

// TestPlayFramesStayUnderBudget renders the Play and setup frames at the sizes
// they are judged at and logs their bytes in both colour depths, so a creeping
// change shows in the log long before it reaches the budget.
func TestPlayFramesStayUnderBudget(t *testing.T) {
	for _, sc := range scenarios() {
		if (sc.Screen != view.ScreenPlay && sc.Screen != view.ScreenSetup) || sc.Chrome != lookChrome {
			continue
		}
		t.Run(sc.Name, func(t *testing.T) {
			out, err := renderScenario(sc)
			if err != nil {
				t.Fatal(err)
			}
			c256 := finish(out, false, colorprofile.ANSI256)
			t.Logf("%d bytes truecolor, %d bytes in 256 colours", len(out), len(c256))
			budget := playBudget
			if sc.Width*sc.Height > 120*32 {
				budget = playBudgetWide
			}
			if len(out) > budget {
				t.Errorf("%s is %d bytes, over the %d-byte budget", sc.Name, len(out), budget)
			}
		})
	}
}

// TestPlayIn256ColoursKeepsItsLook is what an xterm-256color client sees: brass
// stays gold, the walnut tokens stay brown and the lifted fill stays a step above
// the ground, with every cell still carrying a background.
func TestPlayIn256ColoursKeepsItsLook(t *testing.T) {
	out := mustRun(t, "-scenario", "play-resume-120x32", "-colors", "256")
	if strings.Contains(out, "38;2;") || strings.Contains(out, "48;2;") {
		t.Fatal("-colors 256 still writes truecolor")
	}
	// Walnut's dark square under the bot tokens is cell 94, never the rose 95.
	if !strings.Contains(out, "48;5;94m") || strings.Contains(out, "48;5;95m") {
		t.Error("the walnut tokens are not the brown cell 94 in 256 colours")
	}
	cv := canvas.FromANSI(out, 120, 32)
	for y := 0; y < 32; y++ {
		for x := 0; x < 120; x++ {
			if cv.At(x, y).Bg == "" {
				t.Fatalf("cell %d,%d has no background in 256 colours", x, y)
			}
		}
	}
	if ansi.Strip(out) != ansi.Strip(mustRun(t, "-scenario", "play-resume-120x32")) {
		t.Error("down-sampling changed the text")
	}
}
