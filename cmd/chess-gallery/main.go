// Command chess-gallery renders GAMBIT's screens from fixture data, with no
// SSH server, no database, no match actor and no game logic in the binary at
// all. Run it, look at thirty pictures, pick the look.
//
//	go run ./cmd/chess-gallery -list
//	go run ./cmd/chess-gallery -all | less -R
//	go run ./cmd/chess-gallery -screen board -theme neon -fixture check
//	go run ./cmd/chess-gallery -all -width 80 -height 24 -no-color
//
// It exists because deciding what GAMBIT looks like should not require GAMBIT
// to work. It keeps paying off after Phase 1 too: it is the fastest way to
// review a styling change, and its golden files turn "I tweaked a colour" into
// a reviewable diff.
//
// The binary deliberately depends on internal/tui/view and internal/tui/theme
// and nothing else from this repo. main_test.go asserts that with
// `go list -deps`, which is what keeps the view layer honest — a renderer that
// needed a running match could not be previewed here.
//
// It is not, and must never become, a Bubble Tea program. It renders and
// exits. Interactive preview belongs to the real game with CHESS_THEME set.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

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
	list    bool
	all     bool
	screen  string
	theme   string
	fixture string
	width   int
	height  int
	noColor bool
}

func run(args []string, stdout, stderr io.Writer) error {
	var o options
	fs := flag.NewFlagSet("chess-gallery", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.BoolVar(&o.list, "list", false, "list screens, themes and fixtures, then exit")
	fs.StringVar(&o.screen, "screen", string(view.ScreenBoard), "which screen to render")
	fs.StringVar(&o.theme, "theme", theme.DefaultChrome().Name, "which theme to render it in")
	fs.BoolVar(&o.all, "all", false, "render every screen in every theme")
	fs.IntVar(&o.width, "width", 100, "terminal width")
	fs.IntVar(&o.height, "height", 30, "terminal height")
	fs.StringVar(&o.fixture, "fixture", "default", "which fixture set to use")
	fs.BoolVar(&o.noColor, "no-color", false, "strip all ANSI before writing")
	if err := fs.Parse(args); err != nil {
		return err
	}

	if o.list {
		writeList(stdout)
		return nil
	}

	fix, ok := fixtureByName(o.fixture)
	if !ok {
		return fmt.Errorf("unknown fixture %q — valid fixtures are %s",
			o.fixture, strings.Join(fixtureNames(), ", "))
	}
	if o.width < 1 || o.height < 1 {
		return fmt.Errorf("width and height must both be positive, got %dx%d", o.width, o.height)
	}

	if o.all {
		return renderAll(stdout, fix, o)
	}

	screen, err := screenByName(o.screen)
	if err != nil {
		return err
	}
	a, ok := appearanceByName(o.theme)
	if !ok {
		return fmt.Errorf("unknown theme %q — valid themes are %s",
			o.theme, strings.Join(theme.ChromeNames(), ", "))
	}

	out, err := view.Render(screen, viewFor(screen, fix), a, o.width, o.height)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(stdout, finish(out, o.noColor))
	return err
}

// appearanceByName composes the chrome and board theme of the same name into
// one Appearance. The gallery keeps its single -theme flag in this
// transitional task — independent chrome/board selection in the gallery
// arrives with redesign/03's expanded matrices.
func appearanceByName(name string) (theme.Appearance, bool) {
	c, ok := theme.ChromeByName(name)
	if !ok {
		return theme.Appearance{}, false
	}
	b, ok := theme.BoardByName(name)
	if !ok {
		return theme.Appearance{}, false
	}
	return theme.Appearance{Chrome: c, Board: b, Size: theme.SizeAuto}, true
}

// renderAll writes every screen in every theme, separated by labelled rules so
// the output is scannable in a pager.
func renderAll(w io.Writer, fix fixtureSet, o options) error {
	for _, s := range view.Screens() {
		for _, name := range theme.ChromeNames() {
			a, _ := appearanceByName(name)
			out, err := view.Render(s, viewFor(s, fix), a, o.width, o.height)
			if err != nil {
				return err
			}
			label := fmt.Sprintf("──── %s · %s ", s, name)
			if o.noColor {
				label = fmt.Sprintf("---- %s . %s ", s, name)
			}
			if pad := o.width - lipgloss.Width(label); pad > 0 {
				label += strings.Repeat(string([]rune(label)[0]), pad)
			}
			if _, err := fmt.Fprintf(w, "%s\n%s\n\n", label, finish(out, o.noColor)); err != nil {
				return err
			}
		}
	}
	return nil
}

// finish strips ANSI on the way out when asked.
//
// Useful for piping to a file, for the golden tests, and for confirming a
// theme is still legible without colour — which is a real accessibility check,
// not just a convenience.
func finish(s string, noColor bool) string {
	if noColor {
		return ansi.Strip(s)
	}
	return s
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

// writeList is the discovery surface, so it is complete: everything you can
// pass to -screen, -theme or -fixture, with what each one is.
func writeList(w io.Writer) {
	fmt.Fprintln(w, "\nscreens:")
	for _, s := range view.Screens() {
		fmt.Fprintf(w, "  %-10s %s\n", s, s.Description())
	}
	fmt.Fprintln(w, "\nthemes:")
	for _, t := range theme.ChromeAll() {
		fmt.Fprintf(w, "  %-10s %s\n", t.Name, t.Description)
	}
	fmt.Fprintln(w, "\nfixtures:")
	for _, f := range fixtures() {
		fmt.Fprintf(w, "  %-10s %s\n", f.name, f.desc)
	}
}
