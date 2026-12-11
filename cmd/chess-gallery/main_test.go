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
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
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
	for _, b := range theme.Palettes() {
		if !strings.Contains(out, b.Name) {
			t.Errorf("-list omits board %q", b.Name)
		}
		if !strings.Contains(out, b.Description) {
			t.Errorf("-list omits the description of board %q", b.Name)
		}
	}
	for _, name := range theme.BoardChoiceNames() {
		if !strings.Contains(out, name) {
			t.Errorf("-list omits the accepted name %q", name)
		}
	}
	for _, name := range theme.PieceStyleNames() {
		if !strings.Contains(out, name) {
			t.Errorf("-list omits piece style %q", name)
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
			if _, err := appearanceFor(look{board: sc.Board, pieces: sc.Pieces, noLabels: sc.NoLabels, plain: sc.Plain, size: sc.Size}); err != nil {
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
		{"chrome", []string{"-chrome", "solarized"}, []string{"clubhouse", "phosphor", "brutalist", "parchment"}},
		{"board-theme", []string{"-board-theme", "solarized"}, []string{"walnut", "tournament", "slate", "phosphor", "brutalist", "parchment"}},
		{"pieces", []string{"-pieces", "emoji"}, []string{"pixel", "figurine", "letters"}},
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

// TestRetiredNamesStillWork is the deprecation contract: every -chrome,
// -board-theme and -theme value that was valid before four themes were retired
// still is, and means the same thing the server and the migration read it as.
// There is one look, so a chrome name decides only plain mode: brutalist is plain
// and every other name is Clubhouse.
func TestRetiredNamesStillWork(t *testing.T) {
	render := func(args ...string) string {
		return mustRun(t, append([]string{"-screen", "board", "-no-color", "-width", "100", "-height", "30"}, args...)...)
	}
	plain := render("-plain")
	clubhouse := render()

	for _, chrome := range []string{"clubhouse", "phosphor", "ivory", "neon", "parchment"} {
		if got := render("-chrome", chrome); got != clubhouse {
			t.Errorf("-chrome %s is not Clubhouse", chrome)
		}
	}
	if got := render("-chrome", "brutalist"); got != plain {
		t.Error("-chrome brutalist is not -plain")
	}
	if got := render("-board-theme", "brutalist"); got != plain {
		t.Error("-board-theme brutalist is not -plain")
	}
	if plain == clubhouse {
		t.Fatal("setup: plain and Clubhouse render the same text")
	}

	// Retired boards render as the palette they became, colour and all.
	colourOf := func(args ...string) string {
		return mustRun(t, append([]string{"-screen", "board", "-width", "100", "-height", "30"}, args...)...)
	}
	for retired, became := range map[string]string{"ivory": "walnut", "parchment": "walnut", "phosphor": "slate", "neon": "slate"} {
		if colourOf("-board-theme", retired) != colourOf("-board-theme", became) {
			t.Errorf("-board-theme %s is not %s", retired, became)
		}
	}
}

// TestThemeShorthandSetsBothAndRejectsCombination: -theme sets both -chrome and
// -board-theme, and errors when combined with either explicit flag.
func TestThemeShorthandSetsBothAndRejectsCombination(t *testing.T) {
	args := []string{"-screen", "board", "-width", "100", "-height", "30"}
	rendered := func(extra ...string) string { return mustRun(t, append(append([]string{}, args...), extra...)...) }

	// A retired name that was both a chrome and a board is both, as before: neon
	// is the slate board.
	if rendered("-theme", "neon") != rendered("-chrome", "neon", "-board-theme", "neon") {
		t.Error("-theme neon did not produce the same output as -chrome neon -board-theme neon")
	}
	if rendered("-theme", "neon") != rendered("-board-theme", "slate") {
		t.Error("-theme neon is not the slate board")
	}
	// A chrome with no same-named board gets the default board.
	if rendered("-theme", "clubhouse") != rendered("-chrome", "clubhouse", "-board-theme", "walnut") {
		t.Error("-theme clubhouse did not produce Clubhouse with the walnut board")
	}
	if !strings.Contains(rendered("-theme", "clubhouse"), "48;2;201;167;116") { // walnut's light square, #c9a774
		t.Error("-theme clubhouse did not render the walnut board's colours")
	}
	// Brutalist is both a chrome and a board, and means plain.
	if rendered("-theme", "brutalist") != rendered("-plain") {
		t.Error("-theme brutalist is not plain mode")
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

// TestPiecesLabelsAndPlainFlags: the new flags change the board, and each is a
// real choice rather than a name that is accepted and ignored.
func TestPiecesLabelsAndPlainFlags(t *testing.T) {
	board := func(extra ...string) string {
		return mustRun(t, append([]string{"-screen", "board", "-no-color", "-width", "120", "-height", "32", "-fixture", "check"}, extra...)...)
	}
	base := board()
	pixel, figurine, letters := board("-pieces", "pixel"), board("-pieces", "figurine"), board("-pieces", "letters")
	if pixel != base {
		t.Error("pixel is not the default piece style")
	}
	if figurine == pixel || letters == pixel || figurine == letters {
		t.Error("-pieces does not change the board")
	}
	if !strings.Contains(figurine, "♞") && !strings.Contains(figurine, "♚") {
		t.Error("-pieces figurine drew no figurines")
	}
	if board("-labels=false") == base {
		t.Error("-labels=false changes nothing on the pixel board")
	}
	// Labels is about the letter on a pixel piece: the figurine squares of the board
	// do not change with it (the king beside a clock is a pixel piece still).
	squares := func(frame string) string {
		var rows []string
		for _, line := range strings.Split(frame, "\n")[2:27] {
			rows = append(rows, string([]rune(line)[:50]))
		}
		return strings.Join(rows, "\n")
	}
	if squares(board("-labels=false", "-pieces", "figurine")) != squares(figurine) {
		t.Error("-labels changes the squares of a piece style that has no labels")
	}
	if board("-plain") == base {
		t.Error("-plain changes nothing")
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

// TestDialogsRenderASCIIInPlainMode is the fixture coverage
// redesign/03 calls for by name: "Dialog fixtures cover every dialog
// kind, zero/one/two actions, long body copy and ASCII rendering." The
// other four are exercised by dialogViewFor's own content design
// (TestScenarioReferencesResolve/-list cover every kind); this is the
// ASCII one, checked the same way component's own plain tests do.
func TestDialogsRenderASCIIInPlainMode(t *testing.T) {
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true, "22": true, "27": true}
	sgr := regexp.MustCompile("\x1b\\[([0-9;]*)m")

	for _, kind := range dialogKinds {
		t.Run(kind, func(t *testing.T) {
			out := mustRun(t, "-screen", "board", "-plain", "-dialog", kind, "-width", "100", "-height", "30")
			for i, r := range out {
				if r > unicode.MaxASCII {
					t.Fatalf("byte %d is %q (U+%04X) — plain output must be pure ASCII", i, r, r)
				}
			}
			for _, m := range sgr.FindAllStringSubmatch(out, -1) {
				for _, param := range strings.Split(m[1], ";") {
					if !allowed[param] {
						t.Fatalf("SGR parameter %q is a colour — plain may use only bold, dim and reverse", param)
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
	for _, want := range []string{"WALNUT", "PIXEL", "AUTO", "Plain ASCII"} {
		if !strings.Contains(profile, want) {
			t.Errorf("the long-copy Profile fixture lost its %s choice", want)
		}
	}
}

// TestZeroValueScreensRenderBounded exercises every first-class screen with
// a zero-valued view struct directly through the dispatcher, independent of
// any fixture — the totality requirement.
func TestZeroValueScreensRenderBounded(t *testing.T) {
	a, err := appearanceFor(look{})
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
			f, err := view.Paint(s, zero[s], a, view.MinWidth, view.MinHeight)
			out := f.String()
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
// Every scenario is rendered under every board in every piece style, with and
// without labels, since a hole usually hides in one combination. Plain mode is
// deliberately colourless, so it is excluded.
func TestEveryCellHasAnExplicitBackground(t *testing.T) {
	for _, sc := range scenarios() {
		if sc.Plain {
			continue
		}
		for _, board := range theme.PaletteNames() {
			for _, pieces := range theme.PieceStyleNames() {
				for _, noLabels := range []bool{false, true} {
					sc := sc
					sc.Board, sc.Pieces, sc.NoLabels = board, pieces, noLabels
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
					cv := canvastest.FromANSI(out, w, h)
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
						t.Errorf("%s on the %s board with %s pieces (no labels %v): %d of %d cells have no background, first at %s\n%s",
							sc.Name, board, pieces, noLabels, len(holes), w*h, strings.Join(first, " "), ansi.Strip(out))
					}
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
		// Plain mode and letter pieces draw letters and dots on the board's own
		// grid, which has air between them by design.
		if sc.Plain || sc.Pieces == "letters" {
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

// playBudget is the byte ceiling on a Play, setup or Profile frame up to 120x32 in
// truecolor, and playBudgetWide on a larger terminal's (whose hero knight has
// four times the pixels). The hero's half-block cells each carry their own
// colour, which is most of it; the redesign's hard ceiling for any frame is 40 KB.
const (
	playBudget     = 26 << 10
	playBudgetWide = 40 << 10
)

// TestPlayFramesStayUnderBudget renders the Play, setup and Profile frames at the sizes
// they are judged at and logs their bytes in both colour depths, so a creeping
// change shows in the log long before it reaches the budget.
func TestPlayFramesStayUnderBudget(t *testing.T) {
	for _, sc := range scenarios() {
		if (sc.Screen != view.ScreenPlay && sc.Screen != view.ScreenSetup && sc.Screen != view.ScreenProfile) || sc.Plain {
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
	cv := canvastest.FromANSI(out, 120, 32)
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

// sweepSizes and sweepLooks are what every screen in the manifest must hold at.
var sweepSizes = []struct{ w, h int }{{80, 24}, {120, 32}}

// sweepable lists the manifest's distinct screens (a screen, a fixture, a dialog
// and a mode), each once: the sweep supplies the size and the look itself.
func sweepable() []scenario {
	seen := map[string]bool{}
	var out []scenario
	for _, sc := range scenarios() {
		key := strings.Join([]string{string(sc.Screen), sc.Fixture, sc.Dialog, sc.Mode}, "|")
		if !seen[key] {
			seen[key] = true
			out = append(out, sc)
		}
	}
	return out
}

// hitboxRects reads each id's bounding rectangle and cell count back out of a
// registry, topmost box first at every cell, the way a click resolves.
func hitboxRects(reg *hitbox.Registry, w, h int) map[string]struct {
	r canvas.Rect
	n int
} {
	type box = struct {
		r canvas.Rect
		n int
	}
	out := map[string]box{}
	for y := 0; y < h; y++ {
		for x := 0; x < w; x++ {
			b, ok := reg.At(x, y)
			if !ok {
				continue
			}
			cur, seen := out[b.ID]
			if !seen {
				cur.r = canvas.Rect{X: x, Y: y, W: 1, H: 1}
			} else {
				x0, y0 := min(cur.r.X, x), min(cur.r.Y, y)
				x1, y1 := max(cur.r.X+cur.r.W, x+1), max(cur.r.Y+cur.r.H, y+1)
				cur.r = canvas.Rect{X: x0, Y: y0, W: x1 - x0, H: y1 - y0}
			}
			cur.n++
			out[b.ID] = cur
		}
	}
	return out
}

const borderGlyphs = "┌┐└┘+"

// TestEveryScreenFitsCompactAndComfortableInBothLooks is the 80x24 and 120x32
// pass: every screen in the manifest, in Clubhouse and in Plain, draws at exactly
// the terminal's size, and nothing is clipped in the middle of a control. A
// hitbox is a rectangle inside the screen; one whose corner is a border has all
// four corners as borders, so a card cut by the page (or by a dialog's edge) is
// caught the moment its hitbox and its drawing disagree. In plain mode no two
// ASCII borders sit side by side, which is a doubled rule.
func TestEveryScreenFitsCompactAndComfortableInBothLooks(t *testing.T) {
	for _, base := range sweepable() {
		for _, sz := range sweepSizes {
			for _, plain := range []bool{false, true} {
				sc := base
				sc.Width, sc.Height, sc.Plain, sc.Size = sz.w, sz.h, plain, "auto"
				name := fmt.Sprintf("%s/%dx%d/plain=%v", sc.Name, sz.w, sz.h, plain)
				t.Run(name, func(t *testing.T) {
					reg := hitbox.New()
					out, err := renderScenarioWith(sc, reg)
					if err != nil {
						t.Fatal(err)
					}
					rows := strings.Split(ansi.Strip(out), "\n")
					if len(rows) != sz.h {
						t.Fatalf("%d rows, want %d", len(rows), sz.h)
					}
					for i, r := range rows {
						if w := lipgloss.Width(r); w != sz.w {
							t.Fatalf("row %d is %d columns, want %d", i, w, sz.w)
						}
					}
					cv := canvastest.FromANSI(out, sz.w, sz.h)
					for id, b := range hitboxRects(reg, sz.w, sz.h) {
						if b.r.X < 0 || b.r.Y < 0 || b.r.X+b.r.W > sz.w || b.r.Y+b.r.H > sz.h {
							t.Errorf("hitbox %s %+v is outside the screen", id, b.r)
						}
						// Under a dialog the screen's own boxes are partly covered by it; the
						// dialog's are the ones to read.
						if sc.Dialog != "" && !strings.HasPrefix(id, "dialog.") {
							continue
						}
						// A square and a bot's token are hit on more than their drawn box
						// (the label beside it), and every other control is its box.
						if strings.HasPrefix(id, "square:") || strings.HasPrefix(id, "content.bot.") || b.r.W < 4 || b.r.H < 3 {
							continue
						}
						corners := []canvas.Cell{
							cv.At(b.r.X, b.r.Y), cv.At(b.r.X+b.r.W-1, b.r.Y),
							cv.At(b.r.X, b.r.Y+b.r.H-1), cv.At(b.r.X+b.r.W-1, b.r.Y+b.r.H-1),
						}
						isBorder := func(c canvas.Cell) bool { return strings.Contains(borderGlyphs, c.Glyph) }
						n := 0
						for _, c := range corners {
							if isBorder(c) {
								n++
							}
						}
						if n != 0 && n != 4 {
							t.Errorf("hitbox %s %+v has %d of 4 corners as borders: a control clipped mid-way\n%s", id, b.r, n, ansi.Strip(out))
						}
					}
					if plain && sc.Dialog == "" {
						assertNoDoubledBorders(t, cv, ansi.Strip(out))
					}
				})
			}
		}
	}
}

// assertNoDoubledBorders fails when two ASCII borders touch: a vertical rule
// beside another, or a run of three or more horizontal rule cells with another
// directly under it.
func assertNoDoubledBorders(t *testing.T, cv *canvas.Canvas, text string) {
	t.Helper()
	w, h := cv.W(), cv.H()
	for y := 0; y < h; y++ {
		for x := 0; x+1 < w; x++ {
			if cv.At(x, y).Glyph == "|" && cv.At(x+1, y).Glyph == "|" {
				t.Fatalf("doubled vertical border at %d,%d\n%s", x, y, text)
			}
		}
	}
	rule := func(x, y int) bool { return cv.At(x, y).Glyph == "-" }
	for y := 0; y+1 < h; y++ {
		run := 0
		for x := 0; x < w; x++ {
			if rule(x, y) && rule(x, y+1) {
				run++
				if run >= 3 {
					t.Fatalf("doubled horizontal border at %d,%d\n%s", x, y, text)
				}
				continue
			}
			run = 0
		}
	}
}

// TestTheFixturePlayerIsTheSameEverywhere: the gallery's player has one handle,
// one record and one game count, so no screen contradicts another (these frames
// become the README's images). The record's sum is the number Profile and the
// Archive state, and in a bot game the band, the plates and the facts all name
// the same opponent.
func TestTheFixturePlayerIsTheSameEverywhere(t *testing.T) {
	total := fixtureRecord.Wins + fixtureRecord.Losses + fixtureRecord.Draws
	if total != fixtureGames() || total == 0 {
		t.Fatalf("fixtureGames = %d, record sums to %d", fixtureGames(), total)
	}

	games := populatedGames()
	if games.Finished != total || games.Shell.Record != fixtureRecord || games.Shell.Handle != fixtureHandle {
		t.Errorf("Games: %d finished, band %+v %q; want %d and %+v %q",
			games.Finished, games.Shell.Record, games.Shell.Handle, total, fixtureRecord, fixtureHandle)
	}
	if empty := freshGames(); empty.Finished != 0 || empty.Shell.Record != (view.RecordLine{}) {
		t.Errorf("a new player's Games says %d finished with a band of %+v", empty.Finished, empty.Shell.Record)
	}

	profile := baseProfile()
	if profile.Shell.Record != fixtureRecord || profile.Handle != fixtureHandle || profile.Stats[0].Value != fmt.Sprint(total) {
		t.Errorf("Profile: record %+v handle %q games %q", profile.Shell.Record, profile.Handle, profile.Stats[0].Value)
	}
	for name, sh := range map[string]view.ShellView{
		"Play": resumeYourMovePlay().Shell, "Setup": setupScenario("setup.start").Shell, "Help": baseHelp().Shell,
	} {
		if sh.Record != fixtureRecord || sh.Handle != fixtureHandle {
			t.Errorf("%s band is %q %+v, want %q %+v", name, sh.Handle, sh.Record, fixtureHandle, fixtureRecord)
		}
	}

	for _, kind := range []string{"win", "loss", "draw", "resigned", "time", "agreed"} {
		r := resultScenario(kind)
		if r.Record != fixtureRecord {
			t.Errorf("result %s record %+v, want %+v", kind, r.Record, fixtureRecord)
		}
		// The band names the bot (the side that is not the player), and the facts
		// name the same one.
		bot := r.Board.Black
		if !strings.HasPrefix(bot.Role, "bot") {
			bot = r.Board.White
		}
		frame := view.PaintResult(r, theme.Default(), 120, 32)
		band := ansi.Strip(frame.String())
		if !strings.Contains(band, "vs "+bot.Handle) {
			t.Errorf("result %s: the band does not say 'vs %s'", kind, bot.Handle)
		}
		if !strings.EqualFold(strings.Fields(r.Opponent)[0], bot.Handle) {
			t.Errorf("result %s: the band's opponent is %q, the facts' %q", kind, bot.Handle, r.Opponent)
		}
		if !strings.Contains(bot.Role, "level 3") || !strings.Contains(r.Opponent, "level 3") {
			t.Errorf("result %s: the bot's level differs between %q and %q", kind, bot.Role, r.Opponent)
		}
	}
}
