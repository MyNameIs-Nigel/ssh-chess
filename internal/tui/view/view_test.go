package view

import (
	"flag"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"regexp"
	"strings"
	"testing"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

var update = flag.Bool("update", false, "rewrite golden files")

// testAppearance builds an appearance from the parts a test varies.
func testAppearance(board, pieces string, labels bool) theme.Appearance {
	a := theme.Default()
	a.Board, _ = theme.PaletteByName(board)
	a.Pieces, _ = theme.ParsePieceStyle(pieces)
	a.Labels = labels
	return a
}

// plainAppearance is plain mode over everything else at its default.
func plainAppearance() theme.Appearance { return theme.Default().WithPlain(true) }

// appName names an appearance in a failure message and a golden file:
// "walnut-pixel", "slate-letters", "walnut-pixel-nolabels" or "plain".
func appName(a theme.Appearance) string {
	if a.Plain() {
		return "plain"
	}
	n := a.Board.Name + "-" + a.Pieces.String()
	if a.Pieces == theme.PiecePixel && !a.Labels {
		n += "-nolabels"
	}
	return n
}

// testAppearances is the handful of appearances the sweeping tests exercise: the
// default, every palette, every piece style, pixel pieces without their labels,
// and plain mode.
func testAppearances() []theme.Appearance {
	return []theme.Appearance{
		testAppearance("walnut", "pixel", true),
		testAppearance("tournament", "figurine", true),
		testAppearance("slate", "letters", true),
		testAppearance("tournament", "pixel", true),
		testAppearance("slate", "pixel", false),
		plainAppearance(),
	}
}

// defaultAppearance is Clubhouse/Walnut/Pixel/Auto, the fresh-account default.
func defaultAppearance() theme.Appearance { return theme.Default() }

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
	for _, a := range testAppearances() {
		for _, s := range Screens() {
			t.Run(string(s)+"/"+appName(a), func(t *testing.T) {
				out, err := Render(s, fixtureFor(s), a, MinWidth, MinHeight)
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
	for _, a := range testAppearances() {
		for _, s := range Screens() {
			t.Run(string(s)+"/"+appName(a), func(t *testing.T) {
				out, err := Render(s, zeroFor(s), a, MinWidth, MinHeight)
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

// TestWideTerminalRespectsContentCap checks the content cap: an ultrawide
// terminal should get a longer move list, not a stretched board. The cap is 120
// columns on the board and dashboardMaxWidth on the dashboard pages; the
// dashboard's band strip and its two rules are the one thing that spans the
// terminal, so rows made of nothing but rule are not counted.
func TestWideTerminalRespectsContentCap(t *testing.T) {
	const w, h = 200, 60
	for _, a := range testAppearances() {
		for _, s := range Screens() {
			t.Run(string(s)+"/"+appName(a), func(t *testing.T) {
				out, err := Render(s, fixtureFor(s), a, w, h)
				if err != nil {
					t.Fatal(err)
				}
				for i, line := range strings.Split(out, "\n") {
					// Strip the centring pad on both sides; what is measured is the
					// content. The margin is now canvas-coloured rather than blank
					// (centreBlock), so the ANSI has to come off before trimming can
					// find the plain spaces to strip.
					content := strings.TrimSpace(ansi.Strip(line))
					limit := MaxContentWidth
					switch s {
					case ScreenPlay, ScreenGames, ScreenProfile, ScreenHelp, ScreenSetup:
						limit = dashboardMaxWidth
						if strings.Trim(content, a.Look.Border.H) == "" {
							continue // a rule
						}
					}
					if got := lipgloss.Width(content); got > limit {
						t.Fatalf("line %d is %d columns of content, cap is %d:\n%s",
							i+1, got, limit, ansi.Strip(content))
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
	for _, a := range testAppearances() {
		for _, s := range Screens() {
			for _, sz := range sizes {
				out, err := Render(s, fixtureFor(s), a, sz.w, sz.h)
				if err != nil {
					t.Fatal(err)
				}
				if !strings.Contains(ansi.Strip(out), "RESIZE TERMINAL") {
					t.Fatalf("%s/%s at %dx%d did not return the resize prompt, got:\n%s",
						s, appName(a), sz.w, sz.h, ansi.Strip(out))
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
	a := plainAppearance()

	// SGR parameters that are attributes rather than colours, plus the resets.
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true,
		"22": true, "27": true}
	sgr := regexp.MustCompile("\x1b\\[([0-9;]*)m")

	for _, s := range Screens() {
		t.Run(string(s), func(t *testing.T) {
			out, err := Render(s, fixtureFor(s), a, MinWidth, MinHeight)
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

// allAppearances is every combination of palette, piece style and labels, and
// plain mode, each at SizeAuto.
func allAppearances() []theme.Appearance {
	var out []theme.Appearance
	for _, board := range theme.PaletteNames() {
		for _, pieces := range theme.PieceStyleNames() {
			for _, labels := range []bool{true, false} {
				out = append(out, testAppearance(board, pieces, labels))
			}
		}
	}
	return append(out, plainAppearance())
}

// TestEveryAppearanceRendersEveryScreen sweeps every combination of board, piece
// style and labels, and plain mode, at the 80x24 floor, across every screen. The
// choices are independent, so a Slate board with letters and no labels must
// render exactly as safely as the default.
func TestEveryAppearanceRendersEveryScreen(t *testing.T) {
	for _, a := range allAppearances() {
		for _, s := range Screens() {
			name := appName(a) + "/" + string(s)
			t.Run(name, func(t *testing.T) {
				out, err := Render(s, fixtureFor(s), a, MinWidth, MinHeight)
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

// TestPlainIsPlainTextWhateverWasChosen is the compatibility dominance contract:
// plain mode forces the whole frame to ASCII with no colour for every board and
// every piece style, not only the default, and keeps what was chosen so that
// leaving plain mode shows it again.
func TestPlainIsPlainTextWhateverWasChosen(t *testing.T) {
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true,
		"22": true, "27": true}
	sgr := regexp.MustCompile("\x1b\\[([0-9;]*)m")

	for _, board := range theme.Palettes() {
		for _, style := range theme.PieceStyleNames() {
			pieces, _ := theme.ParsePieceStyle(style)
			a := testAppearance(board.Name, style, true).WithPlain(true)
			t.Run(board.Name+"/"+style, func(t *testing.T) {
				for _, s := range Screens() {
					out, err := Render(s, fixtureFor(s), a, MinWidth, MinHeight)
					if err != nil {
						t.Fatal(err)
					}
					for i, r := range out {
						if r > unicode.MaxASCII {
							t.Fatalf("%s: byte %d is %q (U+%04X) — plain mode must be pure ASCII whatever was chosen", s, i, r, r)
						}
					}
					for _, m := range sgr.FindAllStringSubmatch(out, -1) {
						for _, param := range strings.Split(m[1], ";") {
							if !allowed[param] {
								t.Fatalf("%s: SGR parameter %q is a colour — plain mode must have none whatever was chosen", s, param)
							}
						}
					}
				}
				if a.Board.Name != board.Name || a.Pieces != pieces {
					t.Errorf("plain lost the choice: %s/%s, want %s/%s", a.Board.Name, a.Pieces, board.Name, style)
				}
			})
		}
	}
}

// TestThePaletteChangesTheBoardAndNothingElse: the chrome is Clubhouse whatever
// the board is. Two boards differ in their squares and not in the band, the rules
// or the borders.
func TestThePaletteChangesTheBoardAndNothingElse(t *testing.T) {
	walnut := testAppearance("walnut", "pixel", true)
	slate := testAppearance("slate", "pixel", true)

	walnutOut, err := Render(ScreenBoard, midgameBoard(), walnut, 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	slateOut, err := Render(ScreenBoard, midgameBoard(), slate, 100, 30)
	if err != nil {
		t.Fatal(err)
	}
	firstLine := func(s string) string { return strings.SplitN(s, "\n", 2)[0] }
	if firstLine(walnutOut) != firstLine(slateOut) {
		t.Errorf("the header band changed with the board:\n walnut: %q\n slate: %q",
			ansi.Strip(firstLine(walnutOut)), ansi.Strip(firstLine(slateOut)))
	}
	if ansi.Strip(walnutOut) != ansi.Strip(slateOut) {
		t.Error("the text of the frame changed with the board: only colour may")
	}

	// A piece's colour is entirely board-owned, so placing one on a square
	// isolates the board from the chrome-derived ink an empty square's glyph uses.
	const sq = 28 // e4
	v := NewBoardView()
	v.Board[sq].Piece = WhiteKnight
	g := LargeBoardGeometry()
	cell := func(a theme.Appearance) [][]canvas.Cell { return squareCells(boardCanvas(v, a, g), v, g, sq) }
	if reflect.DeepEqual(cell(walnut), cell(slate)) {
		t.Error("a Walnut square renders identically to a Slate one — the palette did not change the board")
	}
}

// TestGoldenBoard pins the flagship screen in every appearance, so a palette edit
// arrives as a reviewable diff rather than as a surprise in production.
// Regenerate with: go test ./internal/tui/view -run TestGolden -update
func TestGoldenBoard(t *testing.T) {
	for _, a := range testAppearances() {
		t.Run(appName(a), func(t *testing.T) {
			got := RenderBoard(midgameBoard(), a, 100, 30)
			compareGolden(t, "board."+appName(a)+".txt", got)
		})
	}
}

func TestGoldenScreens(t *testing.T) {
	a := defaultAppearance()
	for _, s := range Screens() {
		if s == ScreenBoard {
			continue // TestGoldenBoard pins it in every theme already.
		}
		t.Run(string(s), func(t *testing.T) {
			got, err := Render(s, fixtureFor(s), a, 100, 30)
			if err != nil {
				t.Fatal(err)
			}
			compareGolden(t, string(s)+"."+appName(a)+".txt", got)
		})
	}
}

// TestFlippedBoardKeepsSquareIdentity is the flip contract: Flipped changes
// where a square is drawn and nothing else. The same piece must be on the
// same named square either way.
func TestFlippedBoardKeepsSquareIdentity(t *testing.T) {
	a := defaultAppearance()
	v := startingBoard()

	normal := ansi.Strip(RenderBoard(v, a, MinWidth, MinHeight))
	v.Flipped = true
	flipped := ansi.Strip(RenderBoard(v, a, MinWidth, MinHeight))

	if normal == flipped {
		t.Fatal("flipping the board changed nothing")
	}

	normalRanks := boardRankOrder(t, a, startingBoard(), MinWidth, MinHeight)
	v.Flipped = true
	flippedRanks := boardRankOrder(t, a, v, MinWidth, MinHeight)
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

// boardRankOrder reads the rank labels back off a rendered frame, top to
// bottom, from the column the layout put them in.
func boardRankOrder(t *testing.T, a theme.Appearance, v BoardView, w, h int) []rune {
	t.Helper()
	bx, by, g := boardOriginOf(t, a, v, w, h)
	cv := canvas.FromANSI(RenderBoard(v, a, w, h), w, h)
	var out []rune
	for dr := 0; dr < 8; dr++ {
		out = append(out, []rune(cv.At(bx, by+dr*g.CellHeight+g.CellHeight/2).Glyph)...)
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
	if _, err := Render(ScreenBoard, TitleView{}, defaultAppearance(), MinWidth, MinHeight); err == nil {
		t.Fatal("rendering a TitleView as a board succeeded")
	}
	if _, err := Render(Screen("nope"), TitleView{}, defaultAppearance(), MinWidth, MinHeight); err == nil {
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
		for _, a := range testAppearances() {
			t.Run(name+"/"+appName(a), func(t *testing.T) {
				got := RenderBoard(v, a, 100, 30)
				compareGolden(t, "board-"+name+"."+appName(a)+".txt", got)
			})
		}
	}
}

// TestGoldenPanelDegradation pins how the frame gives way as the terminal
// narrows, one golden per width: the plates step down from the big clock to a
// one-line one, the move list's quiet column and the band's meta line shorten.
func TestGoldenPanelDegradation(t *testing.T) {
	v := trayBoard()
	for _, w := range []int{80, 88, 92, 120} {
		t.Run(fmt.Sprintf("w%d", w), func(t *testing.T) {
			got := RenderBoard(v, defaultAppearance(), w, 30)
			compareGolden(t, fmt.Sprintf("board-degrade-%d.txt", w), got)
		})
	}
}

// TestRequiredInformationIsNeverDropped asserts the degradation rules
// directly, so a golden refresh cannot quietly bless a regression: at every
// supported size both players, the status chip and, whenever the layout has a
// side column, the latest move are on screen, and nothing is wider than the
// terminal. The stacked plan is the one layout with no move list.
func TestRequiredInformationIsNeverDropped(t *testing.T) {
	v := trayBoard()
	a := defaultAppearance()

	for _, w := range []int{80, 88, 92, 100, 120, 160} {
		for _, h := range []int{24, 30, 32, 40} {
			out := ansi.Strip(RenderBoard(v, a, w, h))
			musts := []string{"IRON BISHOP #7fq3", "THUNDEROUS KNIGHT #9dm1", "YOUR MOVE"}
			if ComputeBoardFit(a.Size, w, h).Layout.ShowMoves {
				musts = append(musts, "axb5")
			}
			for _, must := range musts {
				if !strings.Contains(out, must) {
					t.Errorf("at %dx%d, %q was dropped\n%s", w, h, must, out)
				}
			}
			assertMaxWidth(t, RenderBoard(v, a, w, h), w)
			assertRowCount(t, RenderBoard(v, a, w, h), h)
		}
	}
}

// TestLegacyRenderersSurviveZeroValue keeps the Phase 1/2 renderers —
// RenderTitle, RenderLobby and RenderArchive — to the same totality bar as every
// redesigned renderer, even though none has a production caller left in
// internal/tui and none participates in Screens()/Render() or this package's
// per-screen golden sweep. They go in PR 5; until then they stay total.
func TestLegacyRenderersSurviveZeroValue(t *testing.T) {
	for _, a := range testAppearances() {
		t.Run(appName(a), func(t *testing.T) {
			for name, out := range map[string]string{
				"title":   RenderTitle(TitleView{}, a, MinWidth, MinHeight),
				"lobby":   RenderLobby(LobbyView{}, a, MinWidth, MinHeight),
				"archive": RenderArchive(ArchiveView{}, a, MinWidth, MinHeight),
			} {
				if strings.TrimSpace(out) == "" {
					t.Fatalf("%s: render is empty", name)
				}
				assertMaxWidth(t, out, MinWidth)
				assertRowCount(t, out, MinHeight)
			}
		})
	}
}
