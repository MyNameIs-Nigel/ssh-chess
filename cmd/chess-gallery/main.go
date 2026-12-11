// Command chess-gallery renders GAMBIT's redesigned screens from fixture
// data, with no SSH server, no database, no match actor and no game logic
// in the binary at all. Run it, look at the pictures, review the redesign.
//
//	go run ./cmd/chess-gallery -list
//	go run ./cmd/chess-gallery -all | less -R
//	go run ./cmd/chess-gallery -scenario play-fresh-100x30
//	go run ./cmd/chess-gallery -screen profile -board-theme slate -pieces letters
//	go run ./cmd/chess-gallery -screen board -board-theme tournament -labels=false
//	go run ./cmd/chess-gallery -screen board -plain
//	go run ./cmd/chess-gallery -screen board -board-size large -fixture check
//	go run ./cmd/chess-gallery -screen board -dialog resign
//	go run ./cmd/chess-gallery -screen board -colors 256   # what an xterm-256color client sees
//
// It exists because deciding what GAMBIT looks like should not require
// GAMBIT to work — and, since redesign/03, it is the review gate for the
// redesigned dashboard, setup, dialogs, board sizes and responsive states
// before the live Bubble Tea model adopts any of it.
//
// The binary deliberately depends on internal/tui/view, internal/tui/theme,
// internal/tui/component and internal/tui/focus, and nothing else from this
// repo. main_test.go asserts that with `go list -deps`, which is what keeps
// the view layer honest — a renderer that needed a running match could not
// be previewed here.
//
// It is not, and must never become, a Bubble Tea program. It renders and
// exits. Interactive preview belongs to the real game.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/colorprofile"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

func main() {
	if err := run(os.Args[1:], os.Stdout, os.Stderr); err != nil {
		fmt.Fprintf(os.Stderr, "chess-gallery: %v\n", err)
		os.Exit(1)
	}
}

type options struct {
	list       bool
	all        bool
	scenario   string
	screen     string
	fixture    string
	chrome     string
	boardTheme string
	pieces     string
	labels     bool
	plain      bool
	boardSize  string
	mode       string
	dialog     string
	theme      string
	width      int
	height     int
	noColor    bool
	colors     string
}

// overrideFlagNames are every flag -scenario cannot be combined with — a
// named scenario carries its own screen, fixture, look, size, mode, width,
// height and dialog, so any of these being set explicitly alongside -scenario is
// a contradiction rather than a refinement.
var overrideFlagNames = []string{"screen", "fixture", "chrome", "board-theme", "theme", "pieces", "labels", "plain", "board-size", "mode", "dialog", "width", "height"}

// modeNames lists every valid -mode value, in display order.
func modeNames() []string { return []string{"live", "spectator", "playback", "result"} }

// modeByName resolves a GameplayMode. "" (the flag's own unset state, and
// every scenario that doesn't play the board through GameplayView at all)
// resolves to live — the wired production default.
func modeByName(name string) (view.GameplayMode, error) {
	switch name {
	case "", "live":
		return view.ModeLive, nil
	case "spectator":
		return view.ModeSpectator, nil
	case "playback":
		return view.ModePlayback, nil
	case "result":
		return view.ModeResult, nil
	}
	return view.ModeLive, fmt.Errorf("unknown mode %q — valid modes are %s", name, strings.Join(modeNames(), ", "))
}

func run(args []string, stdout, stderr io.Writer) error {
	var o options
	fs := flag.NewFlagSet("chess-gallery", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&o.list, "list", false, "list screens, fixtures, themes, sizes, dialogs and named scenarios, then exit")
	fs.BoolVar(&o.all, "all", false, "render the reviewed scenario manifest, in declaration order")
	fs.StringVar(&o.scenario, "scenario", "", "render one named scenario from the manifest")
	fs.StringVar(&o.screen, "screen", string(view.ScreenPlay), "which screen to render")
	fs.StringVar(&o.fixture, "fixture", "default", "which fixture to use")
	fs.StringVar(&o.chrome, "chrome", "clubhouse", "deprecated: a retired chrome name; brutalist is -plain, every other name is Clubhouse")
	fs.StringVar(&o.boardTheme, "board-theme", theme.Walnut().Name, "which board to render with: "+strings.Join(theme.BoardChoiceNames(), ", "))
	fs.StringVar(&o.pieces, "pieces", theme.PiecePixel.String(), "how the men are drawn: "+strings.Join(theme.PieceStyleNames(), ", "))
	fs.BoolVar(&o.labels, "labels", true, "pixel pieces carry their SAN letter (-labels=false hides it)")
	fs.BoolVar(&o.plain, "plain", false, "plain mode: no colour, ASCII only")
	fs.StringVar(&o.boardSize, "board-size", "auto", "preferred board size: "+strings.Join(theme.BoardSizeNames(), ", "))
	fs.StringVar(&o.mode, "mode", "live", "gameplay presentation mode (board screen only): "+strings.Join(modeNames(), ", "))
	fs.StringVar(&o.dialog, "dialog", "none", "composite a dialog over the base screen: none, "+strings.Join(dialogKinds, ", "))
	fs.StringVar(&o.theme, "theme", "", "deprecated: shorthand for -chrome and the board of the same name (the default board where there is none, as for clubhouse)")
	fs.IntVar(&o.width, "width", 100, "terminal width")
	fs.IntVar(&o.height, "height", 30, "terminal height")
	fs.BoolVar(&o.noColor, "no-color", false, "strip all ANSI before writing")
	fs.StringVar(&o.colors, "colors", "truecolor", "colour depth to write, down-sampled the way Bubble Tea does for a terminal of that depth: "+strings.Join(colorDepths(), ", "))
	if err := fs.Parse(args); err != nil {
		return err
	}

	set := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { set[f.Name] = true })

	if o.list {
		writeList(stdout)
		return nil
	}
	profile, err := profileByName(o.colors)
	if err != nil {
		return err
	}

	if set["theme"] {
		if set["chrome"] || set["board-theme"] {
			return fmt.Errorf("-theme cannot be combined with -chrome or -board-theme")
		}
		o.chrome = o.theme
		o.boardTheme = shorthandBoard(o.theme)
	}

	if o.all {
		return renderManifest(stdout, o.width, o.height, o.noColor, profile)
	}

	if o.scenario != "" {
		for _, name := range overrideFlagNames {
			if set[name] {
				return fmt.Errorf("-scenario cannot be combined with -%s", name)
			}
		}
		sc, ok := scenarioByName(o.scenario)
		if !ok {
			return fmt.Errorf("unknown scenario %q — valid scenarios are %s",
				o.scenario, strings.Join(scenarioNames(), ", "))
		}
		out, err := renderScenario(sc)
		if err != nil {
			return err
		}
		_, err = fmt.Fprintln(stdout, finish(out, o.noColor, profile))
		return err
	}

	if o.width < 1 || o.height < 1 {
		return fmt.Errorf("width and height must both be positive, got %dx%d", o.width, o.height)
	}
	screen, err := screenByName(o.screen)
	if err != nil {
		return err
	}
	f, ok := fixtureByName(o.fixture)
	if !ok {
		return fmt.Errorf("unknown fixture %q — valid fixtures are %s", o.fixture, strings.Join(fixtureNames(), ", "))
	}
	a, err := appearanceFor(look{
		chrome: o.chrome, board: o.boardTheme, pieces: o.pieces,
		noLabels: !o.labels, plain: o.plain, size: o.boardSize,
	})
	if err != nil {
		return err
	}
	mode, err := modeByName(o.mode)
	if err != nil {
		return err
	}
	out, err := renderScreen(screen, f, a, o.width, o.height, o.dialog, mode, nil)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, finish(out, o.noColor, profile))
	return err
}

// shorthandBoard is the board -theme NAME selects: the board of that name, or
// the default board when NAME is a chrome with no board of its own (clubhouse's
// board is walnut). An unknown name passes through so the usual error names it.
func shorthandBoard(name string) string {
	if _, ok := theme.ParseBoardChoice(name); ok {
		return name
	}
	if _, ok := theme.ParseChromeChoice(name); ok {
		return theme.Walnut().Name
	}
	return name
}

// look is one choice of each part of an appearance, as the gallery's flags and
// scenarios name them. Empty is the default, so a scenario names only what it
// is about.
type look struct {
	chrome   string // a retired chrome name; "" and "clubhouse" are Clubhouse
	board    string // a palette, or a retired board name
	pieces   string // pixel, figurine or letters
	noLabels bool   // pixel pieces without their SAN letter
	plain    bool
	size     string
}

// appearanceFor composes a look into one Appearance, validating each part
// independently so an error names exactly which value was bad.
//
// Every name that was valid before four themes were retired still is. There is
// one look now, so a chrome name only decides plain mode: brutalist is plain and
// every other name is Clubhouse. A board name that is retired maps to the palette
// it became, and brutalist as a board means plain too.
func appearanceFor(l look) (theme.Appearance, error) {
	a := theme.Default()

	plain := l.plain
	if l.chrome != "" {
		c, ok := theme.ParseChromeChoice(l.chrome)
		if !ok {
			return theme.Appearance{}, fmt.Errorf("unknown chrome %q — valid chrome names are %s",
				l.chrome, strings.Join(theme.ChromeChoiceNames(), ", "))
		}
		plain = plain || c.Plain
	}
	if l.board != "" {
		b, ok := theme.ParseBoardChoice(l.board)
		if !ok {
			return theme.Appearance{}, fmt.Errorf("unknown board theme %q — valid board themes are %s",
				l.board, strings.Join(theme.BoardChoiceNames(), ", "))
		}
		a.Board, _ = theme.PaletteByName(b.Palette)
		plain = plain || b.Plain
	}
	if l.pieces != "" {
		p, ok := theme.ParsePieceStyle(l.pieces)
		if !ok {
			return theme.Appearance{}, fmt.Errorf("unknown piece style %q — valid piece styles are %s",
				l.pieces, strings.Join(theme.PieceStyleNames(), ", "))
		}
		a.Pieces = p
	}
	a.Labels = !l.noLabels
	if l.size != "" {
		sz, ok := theme.ParseBoardSize(l.size)
		if !ok {
			return theme.Appearance{}, fmt.Errorf("unknown board size %q — valid sizes are %s",
				l.size, strings.Join(theme.BoardSizeNames(), ", "))
		}
		a.Size = sz
	}
	return a.WithPlain(plain), nil
}

// viewFor pairs a screen with the right view struct for a fixture, falling
// back to a baseline builder for anything the fixture left nil.
func viewFor(screen view.Screen, f fixture) any {
	switch screen {
	case view.ScreenPlay:
		if f.play != nil {
			return f.play()
		}
		return freshPlay()
	case view.ScreenGames:
		if f.games != nil {
			return f.games()
		}
		return freshGames()
	case view.ScreenProfile:
		if f.profile != nil {
			return f.profile()
		}
		return baseProfile()
	case view.ScreenHelp:
		if f.help != nil {
			return f.help()
		}
		return baseHelp()
	case view.ScreenSetup:
		if f.setup != nil {
			return f.setup()
		}
		return setupScenario("")
	case view.ScreenBoard:
		return boardFor(f)
	case view.ScreenResult:
		if f.result != nil {
			return f.result()
		}
		return resultScenario("win")
	case view.ScreenSprites:
		return view.SpriteSheetView{}
	}
	return nil
}

func boardFor(f fixture) view.BoardView {
	if f.board != nil {
		return f.board()
	}
	return defaultBoard()
}

// renderScreen renders one screen for one fixture and appearance, with an
// optional dialog composited on top.
//
// The board screen always renders through the production gameplay
// composition — RenderBoard for the wired ModeLive default, RenderGameplay
// directly for the other three GameplayView.Mode values redesign/06 proves
// only in the gallery. -board-size selects the fit's requested geometry the
// same way it always has; it no longer switches to a separate unframed
// prototype, so a dialog composites over any board size exactly as it does
// over every other screen.
func renderScreen(screen view.Screen, f fixture, a theme.Appearance, w, h int, dialogKind string, mode view.GameplayMode, reg *hitbox.Registry) (string, error) {
	var frame view.Frame
	switch {
	case screen == view.ScreenBoard && mode != view.ModeLive:
		frame = view.PaintGameplay(view.GameplayView{Board: boardFor(f), Mode: mode}, a, w, h, reg)
	default:
		v := viewFor(screen, f)
		if pv, ok := v.(view.ProfileView); ok {
			v = chosenFor(pv, a)
		}
		var err error
		if frame, err = view.Paint(screen, v, a, w, h, reg); err != nil {
			return "", err
		}
	}
	if dialogKind == "" || dialogKind == "none" {
		return frame.String(), nil
	}
	dv, ok := dialogViewFor(dialogKind)
	if !ok {
		return "", fmt.Errorf("unknown dialog %q — valid dialogs are none, %s", dialogKind, strings.Join(dialogKinds, ", "))
	}
	frame.ShowDialog(dv, reg)
	return frame.String(), nil
}

// colorDepths lists every valid -colors value, richest first.
func colorDepths() []string { return []string{"truecolor", "256", "16"} }

// profileByName resolves a -colors value to the colour profile a terminal of
// that depth gets.
func profileByName(name string) (colorprofile.Profile, error) {
	switch name {
	case "", "truecolor":
		return colorprofile.TrueColor, nil
	case "256":
		return colorprofile.ANSI256, nil
	case "16":
		return colorprofile.ANSI, nil
	}
	return colorprofile.TrueColor, fmt.Errorf("unknown colour depth %q — valid depths are %s", name, strings.Join(colorDepths(), ", "))
}

// finish strips ANSI on the way out when asked, and otherwise reduces every
// colour to what a terminal of the given depth would show.
//
// Over SSH a client forwards TERM=xterm-256color and almost never COLORTERM, so
// Bubble Tea settles on ANSI256 and quantises every hex token; "-colors 256"
// is that, through the same colorprofile conversion, so the gallery can show
// what those players see.
func finish(s string, noColor bool, p colorprofile.Profile) string {
	if noColor {
		return ansi.Strip(s)
	}
	if p == colorprofile.TrueColor {
		return s
	}
	var b strings.Builder
	w := &colorprofile.Writer{Forward: &b, Profile: p}
	_, _ = w.WriteString(s)
	return b.String()
}

func screenByName(name string) (view.Screen, error) {
	for _, s := range view.Screens() {
		if string(s) == name {
			return s, nil
		}
	}
	names := make([]string, 0, len(view.Screens()))
	for _, s := range view.Screens() {
		names = append(names, string(s))
	}
	return "", fmt.Errorf("unknown screen %q — valid screens are %s", name, strings.Join(names, ", "))
}

// renderManifest writes every scenario in the reviewed manifest, in
// declaration order, separated by labelled rules so the output is scannable
// in a pager.
func renderManifest(w io.Writer, defaultWidth, defaultHeight int, noColor bool, p colorprofile.Profile) error {
	for _, sc := range scenarios() {
		out, err := renderScenario(sc)
		if err != nil {
			return err
		}
		width := sc.Width
		if width <= 0 {
			width = defaultWidth
		}
		label := fmt.Sprintf("──── %s — %s ", sc.Name, sc.Desc)
		if noColor {
			label = fmt.Sprintf("---- %s - %s ", sc.Name, sc.Desc)
		}
		if pad := width - lipgloss.Width(label); pad > 0 {
			label += strings.Repeat(string([]rune(label)[0]), pad)
		}
		if _, err := fmt.Fprintf(w, "%s\n%s\n\n", label, finish(out, noColor, p)); err != nil {
			return err
		}
	}
	return nil
}

// writeList is the discovery surface: every screen, fixture, board, piece
// style, size, dialog and named scenario, with what each one is.
func writeList(w io.Writer) {
	fmt.Fprintln(w, "\nscreens:")
	for _, s := range view.Screens() {
		fmt.Fprintf(w, "  %-12s %s\n", s, s.Description())
	}
	fmt.Fprintln(w, "\nboards (-board-theme):")
	for _, b := range theme.Palettes() {
		fmt.Fprintf(w, "  %-12s %s\n", b.Name, b.Description)
	}
	fmt.Fprintln(w, "\nretired names, still accepted by -chrome, -board-theme and -theme:")
	fmt.Fprintf(w, "  %s\n", strings.Join(theme.ChromeChoiceNames(), ", "))
	fmt.Fprintln(w, "  (brutalist means -plain; every other retired chrome means Clubhouse; ivory and parchment boards are walnut, phosphor and neon are slate)")
	fmt.Fprintln(w, "\npiece styles (-pieces):")
	for _, p := range theme.PieceStyleNames() {
		fmt.Fprintf(w, "  %s\n", p)
	}
	fmt.Fprintln(w, "\nswitches: -labels=false hides the SAN letters on pixel pieces; -plain is no colour, ASCII only")
	fmt.Fprintln(w, "\nboard sizes:")
	for _, s := range theme.BoardSizeNames() {
		fmt.Fprintf(w, "  %s\n", s)
	}
	fmt.Fprintln(w, "\ngameplay modes (board screen only):")
	for _, m := range modeNames() {
		fmt.Fprintf(w, "  %s\n", m)
	}
	fmt.Fprintln(w, "\ndialogs:")
	fmt.Fprintln(w, "  none")
	for _, d := range dialogKinds {
		fmt.Fprintf(w, "  %s\n", d)
	}
	fmt.Fprintln(w, "\nfixtures:")
	for _, f := range fixtures() {
		fmt.Fprintf(w, "  %-22s %s\n", f.name, f.desc)
	}
	fmt.Fprintln(w, "\nscenarios:")
	for _, sc := range scenarios() {
		fmt.Fprintf(w, "  %-28s %s\n", sc.Name, sc.Desc)
	}
}
