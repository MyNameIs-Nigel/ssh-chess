package main

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// The look every scenario renders in unless it is specifically about another:
// the same defaults a new player gets.
const (
	lookChrome = "clubhouse"
	lookBoard  = "walnut"
)

// scenario is one named, reviewable combination out of the much larger
// Cartesian product independent chrome/board/size/width/fixture/dialog
// choices would otherwise produce. -list documents every one; -all renders
// the whole manifest in declaration order.
type scenario struct {
	Name    string
	Desc    string
	Screen  view.Screen
	Fixture string
	Chrome  string
	Board   string
	Size    string
	Width   int
	Height  int
	Dialog  string
	// Mode is the GameplayView.Mode a board-screen scenario renders through
	// — "" resolves to live, the wired production default. Every other
	// screen ignores it.
	Mode string
}

// scenarios is the reviewed manifest redesign/03 requires at minimum. Every
// entry's Fixture/Chrome/Board/Size/Dialog value is asserted to resolve by
// TestScenarioReferencesResolve.
func scenarios() []scenario {
	var out []scenario

	// Play fresh and Play resume at the four sizes the page is judged at: the
	// 80x24 floor, 100x30, the approved 120x32 and a 200x60 ultrawide.
	for _, sz := range []struct {
		label string
		w, h  int
	}{{"80x24", 80, 24}, {"100x30", 100, 30}, {"120x32", 120, 32}, {"200x60", 200, 60}} {
		out = append(out,
			scenario{
				Name: "play-fresh-" + sz.label, Desc: "Play, no active match, at " + sz.label,
				Screen: view.ScreenPlay, Fixture: "fresh", Chrome: lookChrome, Board: lookBoard, Size: "auto",
				Width: sz.w, Height: sz.h,
			},
			scenario{
				Name: "play-resume-" + sz.label, Desc: "Play, resuming with the clock running, at " + sz.label,
				Screen: view.ScreenPlay, Fixture: "resume-your-move", Chrome: lookChrome, Board: lookBoard, Size: "auto",
				Width: sz.w, Height: sz.h,
			},
		)
	}
	out = append(out,
		scenario{
			Name: "play-resume-their-move-120x32", Desc: "Play, waiting on QUEEN: a muted chip and the board from Black's side",
			Screen: view.ScreenPlay, Fixture: "resume-their-move", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "play-resume-low-clock-100x30", Desc: "Play, under ten seconds: tenths in the danger colour",
			Screen: view.ScreenPlay, Fixture: "resume-low-clock", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 100, Height: 30,
		},
		scenario{
			Name: "play-resume-untimed-80x24", Desc: "Play, an untimed game: no digits to draw",
			Screen: view.ScreenPlay, Fixture: "resume-untimed", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "play-bot-focus-120x32", Desc: "Play, focus on one bot's piece: it opens setup with that opponent",
			Screen: view.ScreenPlay, Fixture: "bot-focus", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "play-multiplayer-focus-120x32", Desc: "Play, focus on the locked Multiplayer card",
			Screen: view.ScreenPlay, Fixture: "locked", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "play-plain-80x24", Desc: "Play in plain mode: letters in boxes, brackets for chips, no colour",
			Screen: view.ScreenPlay, Fixture: "resume-your-move", Chrome: "brutalist", Board: "brutalist", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "play-plain-120x32", Desc: "Play in plain mode at 120x32, with the hero reduced to its name",
			Screen: view.ScreenPlay, Fixture: "resume-your-move", Chrome: "brutalist", Board: "brutalist", Size: "auto",
			Width: 120, Height: 32,
		},
	)

	// Games, Profile and Help at compact and comfortable widths.
	for _, page := range []struct {
		screen view.Screen
		name   string
	}{
		{view.ScreenGames, "games"}, {view.ScreenProfile, "profile"}, {view.ScreenHelp, "help"},
	} {
		out = append(out,
			scenario{
				Name: page.name + "-compact", Desc: page.name + " tab, one-column compact band",
				Screen: page.screen, Fixture: "populated", Chrome: lookChrome, Board: lookBoard, Size: "auto",
				Width: 86, Height: 26,
			},
			scenario{
				Name: page.name + "-comfortable", Desc: page.name + " tab, two-column comfortable band",
				Screen: page.screen, Fixture: "populated", Chrome: lookChrome, Board: lookBoard, Size: "auto",
				Width: 104, Height: 30,
			},
		)
	}

	// Setup with focus in each section and on START, at the approved 120x32.
	for _, f := range []string{"setup-opponent-focus", "setup-time-focus", "setup-colour-focus", "setup-start-focus"} {
		out = append(out, scenario{
			Name: f + "-120x32", Desc: "Setup, " + f,
			Screen: view.ScreenSetup, Fixture: f, Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 120, Height: 32,
		})
	}
	out = append(out,
		scenario{
			Name: "setup-100x30", Desc: "Setup at 100x30: the two columns, narrower",
			Screen: view.ScreenSetup, Fixture: "setup-opponent-focus", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 100, Height: 30,
		},
		scenario{
			Name: "setup-80x24", Desc: "Setup at the 80x24 floor: every choice on one line",
			Screen: view.ScreenSetup, Fixture: "setup-opponent-focus", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "setup-200x60", Desc: "Setup on an ultrawide terminal: the same page, centred",
			Screen: view.ScreenSetup, Fixture: "setup-start-focus", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 200, Height: 60,
		},
		scenario{
			Name: "setup-plain-80x24", Desc: "Setup in plain mode at 80x24",
			Screen: view.ScreenSetup, Fixture: "setup-time-focus", Chrome: "brutalist", Board: "brutalist", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "setup-plain-120x32", Desc: "Setup in plain mode at 120x32",
			Screen: view.ScreenSetup, Fixture: "setup-colour-focus", Chrome: "brutalist", Board: "brutalist", Size: "auto",
			Width: 120, Height: 32,
		},
	)

	// The incoming draw offer, as the inline board strip rather than a modal.
	out = append(out, scenario{
		Name: "board-draw-offer", Desc: "An incoming draw offer over the live board — an inline strip, not a modal",
		Screen: view.ScreenBoard, Fixture: "draw-offer", Chrome: lookChrome, Board: lookBoard, Size: "auto",
		Width: 100, Height: 30,
	})

	// Every dialog over a realistic base.
	for _, d := range []struct {
		kind, screen, fixture string
	}{
		{"gameplay-help", "board", "default"},
		{"resign", "board", "default"},
		{"promotion", "board", "promotion"},
		{"locked", "play", "fresh"},
		{"error", "board", "default"},
		{"disconnect", "help", "default"},
	} {
		out = append(out, scenario{
			Name: "dialog-" + d.kind, Desc: "The " + d.kind + " dialog over " + d.screen,
			Screen: view.Screen(d.screen), Fixture: d.fixture, Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 100, Height: 30, Dialog: d.kind,
		})
	}

	// Result win, loss and draw.
	for _, kind := range []string{"win", "loss", "draw"} {
		out = append(out, scenario{
			Name: "result-" + kind, Desc: "Result screen after a " + kind,
			Screen: view.ScreenResult, Fixture: "result-" + kind, Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 100, Height: 30,
		})
	}

	// Compact, Standard and Large boards with selection/legal/check/last-move
	// states — every position fixture below carries at least one of those,
	// and boardFor already varies which is which.
	for _, size := range []string{"compact", "standard", "large"} {
		for _, fix := range []string{"default", "check", "promotion"} {
			out = append(out, scenario{
				Name: "board-" + size + "-" + fix, Desc: size + " board geometry, " + fix + " position",
				Screen: view.ScreenBoard, Fixture: fix, Chrome: lookChrome, Board: lookBoard, Size: size,
				Width: 100, Height: 30,
			})
		}
	}

	// The board at the size the redesign is judged at, in every position the
	// gallery has: the approved 120x32 Large frame.
	for _, fix := range []string{"default", "check", "promotion", "endgame", "mate", "as-black"} {
		out = append(out, scenario{
			Name: "board-120x32-" + fix, Desc: "The Large board at 120x32, " + fix + " position",
			Screen: view.ScreenBoard, Fixture: fix, Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 120, Height: 32,
		})
	}
	out = append(out,
		scenario{
			Name: "board-spectator-120x32", Desc: "A spectator's board at 120x32: both names, no hitboxes",
			Screen: view.ScreenBoard, Fixture: "spectating", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 120, Height: 32, Mode: "spectator",
		},
		scenario{
			Name: "board-result-120x32", Desc: "The final position in result mode at 120x32",
			Screen: view.ScreenBoard, Fixture: "mate", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 120, Height: 32, Mode: "result",
		},
		scenario{
			Name: "board-80x24", Desc: "The board at the 80x24 floor: Standard squares, medium plates",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "board-stacked-80x40", Desc: "The stacked plan: a Large board in a terminal too narrow for a side column",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 40,
		},
		scenario{
			Name: "board-plain-80x24", Desc: "The board in plain mode: letters on bracketed squares, no colour",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: "brutalist", Board: "brutalist", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "board-plain-120x32", Desc: "The Large board in plain mode at 120x32",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: "brutalist", Board: "brutalist", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "sprite-sheet", Desc: "Every piece on both squares and every square state, as the board draws them",
			Screen: view.ScreenSprites, Fixture: "default", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 100, Height: 30,
		},
	)

	// Every GameplayView.Mode over the same position, proving redesign/06's
	// live/spectator/playback/result composition shares one renderer even
	// though only live and result are wired to production behavior.
	for _, m := range []string{"live", "spectator", "playback", "result"} {
		out = append(out, scenario{
			Name: "gameplay-mode-" + m, Desc: "GameplayView.Mode " + m + " over the same position",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 100, Height: 30, Mode: m,
		})
	}

	// The largest-fit downshift itself: an explicit Large preference on a
	// terminal too short for it, so the manifest carries a reviewable
	// example of BoardFit.Reason rather than only unit-test coverage of it.
	out = append(out, scenario{
		Name: "board-large-downshifts-at-80x24", Desc: "Large requested at 80x24 safely downshifts to Standard",
		Screen: view.ScreenBoard, Fixture: "default", Chrome: lookChrome, Board: lookBoard, Size: "large",
		Width: 80, Height: 24,
	})

	// Parchment chrome + Ivory board and Ivory chrome + Parchment board.
	out = append(out,
		scenario{
			Name: "mixed-parchment-chrome-ivory-board", Desc: "Parchment chrome combined with the Ivory board",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: "parchment", Board: "ivory", Size: "auto",
			Width: 100, Height: 30,
		},
		scenario{
			Name: "mixed-ivory-chrome-parchment-board", Desc: "Ivory chrome combined with the Parchment board",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: "ivory", Board: "parchment", Size: "auto",
			Width: 100, Height: 30,
		},
	)

	// Brutalist chrome over every board theme.
	for _, board := range []string{"walnut", "phosphor", "ivory", "brutalist", "neon", "parchment"} {
		out = append(out, scenario{
			Name: "brutalist-chrome-" + board + "-board", Desc: "Brutalist chrome over the " + board + " board",
			Screen: view.ScreenBoard, Fixture: "default", Chrome: "brutalist", Board: board, Size: "auto",
			Width: 100, Height: 30,
		})
	}

	// Long-copy and empty states.
	out = append(out,
		scenario{
			Name: "long-copy-play", Desc: "Play with the longest handle and every label overflowing",
			Screen: view.ScreenPlay, Fixture: "long-copy", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "long-copy-profile", Desc: "Profile with the longest handle and a stepped-down size note",
			Screen: view.ScreenProfile, Fixture: "long-copy", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "long-copy-help", Desc: "Help with overflowing content and a viewport position",
			Screen: view.ScreenHelp, Fixture: "long-copy", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "fresh-play-empty", Desc: "Play with no resume card — the honest empty state",
			Screen: view.ScreenPlay, Fixture: "fresh", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "fresh-games-empty", Desc: "Games with zero archive games — the honest empty state",
			Screen: view.ScreenGames, Fixture: "fresh", Chrome: lookChrome, Board: lookBoard, Size: "auto",
			Width: 80, Height: 24,
		},
	)

	return out
}

func scenarioByName(name string) (scenario, bool) {
	for _, sc := range scenarios() {
		if sc.Name == name {
			return sc, true
		}
	}
	return scenario{}, false
}

func scenarioNames() []string {
	out := make([]string, 0, len(scenarios()))
	for _, sc := range scenarios() {
		out = append(out, sc.Name)
	}
	return out
}

// renderScenario renders one manifest entry end to end: resolve its
// fixture and appearance, render its screen, composite its dialog if any.
func renderScenario(sc scenario) (string, error) {
	f, ok := fixtureByName(sc.Fixture)
	if !ok {
		return "", fmt.Errorf("scenario %q references unknown fixture %q", sc.Name, sc.Fixture)
	}
	a, err := appearanceFor(sc.Chrome, sc.Board, sc.Size)
	if err != nil {
		return "", fmt.Errorf("scenario %q: %w", sc.Name, err)
	}
	w, h := sc.Width, sc.Height
	if w <= 0 {
		w = 100
	}
	if h <= 0 {
		h = 30
	}
	dialog := sc.Dialog
	if dialog == "" {
		dialog = "none"
	}
	mode, err := modeByName(sc.Mode)
	if err != nil {
		return "", fmt.Errorf("scenario %q: %w", sc.Name, err)
	}
	out, err := renderScreen(sc.Screen, f, a, w, h, dialog, mode)
	if err != nil {
		return "", fmt.Errorf("scenario %q: %w", sc.Name, err)
	}
	return out, nil
}
