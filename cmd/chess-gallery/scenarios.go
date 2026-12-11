package main

import (
	"fmt"
	"strings"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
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
	// The look. Empty is what a new player gets: Walnut, pixel pieces with
	// their letters, Clubhouse; a scenario names only what it is about.
	Board    string // a palette
	Pieces   string // pixel, figurine or letters
	NoLabels bool   // pixel pieces without their SAN letter
	Plain    bool
	Size     string
	Width    int
	Height   int
	Dialog   string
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
				Screen: view.ScreenPlay, Fixture: "fresh", Size: "auto",
				Width: sz.w, Height: sz.h,
			},
			scenario{
				Name: "play-resume-" + sz.label, Desc: "Play, resuming with the clock running, at " + sz.label,
				Screen: view.ScreenPlay, Fixture: "resume-your-move", Size: "auto",
				Width: sz.w, Height: sz.h,
			},
		)
	}
	out = append(out,
		scenario{
			Name: "play-resume-their-move-120x32", Desc: "Play, waiting on QUEEN: a muted chip and the board from Black's side",
			Screen: view.ScreenPlay, Fixture: "resume-their-move", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "play-resume-low-clock-100x30", Desc: "Play, under ten seconds: tenths in the danger colour",
			Screen: view.ScreenPlay, Fixture: "resume-low-clock", Size: "auto",
			Width: 100, Height: 30,
		},
		scenario{
			Name: "play-resume-untimed-80x24", Desc: "Play, an untimed game: no digits to draw",
			Screen: view.ScreenPlay, Fixture: "resume-untimed", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "play-bot-focus-120x32", Desc: "Play, focus on one bot's piece: it opens setup with that opponent",
			Screen: view.ScreenPlay, Fixture: "bot-focus", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "play-multiplayer-focus-120x32", Desc: "Play, focus on the locked Multiplayer card",
			Screen: view.ScreenPlay, Fixture: "locked", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "play-plain-80x24", Desc: "Play in plain mode: letters in boxes, brackets for chips, no colour",
			Screen: view.ScreenPlay, Fixture: "resume-your-move", Plain: true, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "play-plain-120x32", Desc: "Play in plain mode at 120x32, with the hero reduced to its name",
			Screen: view.ScreenPlay, Fixture: "resume-your-move", Plain: true, Size: "auto",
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
				Screen: page.screen, Fixture: "populated", Size: "auto",
				Width: 86, Height: 26,
			},
			scenario{
				Name: page.name + "-comfortable", Desc: page.name + " tab, two-column comfortable band",
				Screen: page.screen, Fixture: "populated", Size: "auto",
				Width: 104, Height: 30,
			},
		)
	}

	// Setup with focus in each section and on START, at the approved 120x32.
	for _, f := range []string{"setup-opponent-focus", "setup-time-focus", "setup-colour-focus", "setup-start-focus"} {
		out = append(out, scenario{
			Name: f + "-120x32", Desc: "Setup, " + f,
			Screen: view.ScreenSetup, Fixture: f, Size: "auto",
			Width: 120, Height: 32,
		})
	}
	out = append(out,
		scenario{
			Name: "setup-100x30", Desc: "Setup at 100x30: the two columns, narrower",
			Screen: view.ScreenSetup, Fixture: "setup-opponent-focus", Size: "auto",
			Width: 100, Height: 30,
		},
		scenario{
			Name: "setup-80x24", Desc: "Setup at the 80x24 floor: every choice on one line",
			Screen: view.ScreenSetup, Fixture: "setup-opponent-focus", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "setup-200x60", Desc: "Setup on an ultrawide terminal: the same page, centred",
			Screen: view.ScreenSetup, Fixture: "setup-start-focus", Size: "auto",
			Width: 200, Height: 60,
		},
		scenario{
			Name: "setup-plain-80x24", Desc: "Setup in plain mode at 80x24",
			Screen: view.ScreenSetup, Fixture: "setup-time-focus", Plain: true, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "setup-plain-120x32", Desc: "Setup in plain mode at 120x32",
			Screen: view.ScreenSetup, Fixture: "setup-colour-focus", Plain: true, Size: "auto",
			Width: 120, Height: 32,
		},
	)

	// The incoming draw offer, as the inline board strip rather than a modal.
	out = append(out, scenario{
		Name: "board-draw-offer", Desc: "An incoming draw offer over the live board — an inline strip, not a modal",
		Screen: view.ScreenBoard, Fixture: "draw-offer", Size: "auto",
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
		{"archive", "games", "populated"},
		{"error", "board", "default"},
		{"disconnect", "help", "default"},
	} {
		out = append(out, scenario{
			Name: "dialog-" + d.kind, Desc: "The " + d.kind + " dialog over " + d.screen,
			Screen: view.Screen(d.screen), Fixture: d.fixture, Size: "auto",
			Width: 100, Height: 30, Dialog: d.kind,
		})
	}

	// Result win, loss and draw.
	for _, kind := range []string{"win", "loss", "draw"} {
		out = append(out, scenario{
			Name: "result-" + kind, Desc: "Result screen after a " + kind,
			Screen: view.ScreenResult, Fixture: "result-" + kind, Size: "auto",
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
				Screen: view.ScreenBoard, Fixture: fix, Size: size,
				Width: 100, Height: 30,
			})
		}
	}

	// The board at the size the redesign is judged at, in every position the
	// gallery has: the approved 120x32 Large frame.
	for _, fix := range []string{"default", "check", "promotion", "endgame", "mate", "as-black"} {
		out = append(out, scenario{
			Name: "board-120x32-" + fix, Desc: "The Large board at 120x32, " + fix + " position",
			Screen: view.ScreenBoard, Fixture: fix, Size: "auto",
			Width: 120, Height: 32,
		})
	}
	out = append(out,
		scenario{
			Name: "board-spectator-120x32", Desc: "A spectator's board at 120x32: both names, no hitboxes",
			Screen: view.ScreenBoard, Fixture: "spectating", Size: "auto",
			Width: 120, Height: 32, Mode: "spectator",
		},
		scenario{
			Name: "board-result-120x32", Desc: "The final position in result mode at 120x32",
			Screen: view.ScreenBoard, Fixture: "mate", Size: "auto",
			Width: 120, Height: 32, Mode: "result",
		},
		scenario{
			Name: "board-80x24", Desc: "The board at the 80x24 floor: Standard squares, medium plates",
			Screen: view.ScreenBoard, Fixture: "default", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "board-stacked-80x40", Desc: "The stacked plan: a Large board in a terminal too narrow for a side column",
			Screen: view.ScreenBoard, Fixture: "default", Size: "auto",
			Width: 80, Height: 40,
		},
		scenario{
			Name: "board-plain-80x24", Desc: "The board in plain mode: letters on bracketed squares, no colour",
			Screen: view.ScreenBoard, Fixture: "default", Plain: true, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "board-plain-120x32", Desc: "The Large board in plain mode at 120x32",
			Screen: view.ScreenBoard, Fixture: "default", Plain: true, Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "sprite-sheet", Desc: "Every piece on both squares and every square state, as the board draws them",
			Screen: view.ScreenSprites, Fixture: "default", Size: "auto",
			Width: 100, Height: 30,
		},
	)

	// Every GameplayView.Mode over the same position, proving redesign/06's
	// live/spectator/playback/result composition shares one renderer even
	// though only live and result are wired to production behavior.
	for _, m := range []string{"live", "spectator", "playback", "result"} {
		out = append(out, scenario{
			Name: "gameplay-mode-" + m, Desc: "GameplayView.Mode " + m + " over the same position",
			Screen: view.ScreenBoard, Fixture: "default", Size: "auto",
			Width: 100, Height: 30, Mode: m,
		})
	}

	// The largest-fit downshift itself: an explicit Large preference on a
	// terminal too short for it, so the manifest carries a reviewable
	// example of BoardFit.Reason rather than only unit-test coverage of it.
	out = append(out, scenario{
		Name: "board-large-downshifts-at-80x24", Desc: "Large requested at 80x24 safely downshifts to Standard",
		Screen: view.ScreenBoard, Fixture: "default", Size: "large",
		Width: 80, Height: 24,
	})

	// Profile at the four sizes the page is judged at: the 80x24 floor, where
	// every choice is a one-row chip, 100x30, the approved 120x32 and a 200x60
	// ultrawide.
	for _, sz := range []struct {
		label string
		w, h  int
	}{{"80x24", 80, 24}, {"100x30", 100, 30}, {"120x32", 120, 32}, {"200x60", 200, 60}} {
		out = append(out, scenario{
			Name: "profile-" + sz.label, Desc: "Profile at " + sz.label + ", focus on the chosen board",
			Screen: view.ScreenProfile, Fixture: "profile", Size: "auto",
			Width: sz.w, Height: sz.h,
		})
	}
	for _, f := range []struct{ fixture, what string }{
		{"profile-pieces-focus", "an unchosen piece style focused: focus is not choice"},
		{"profile-labels-focus", "the Labels switch focused"},
		{"profile-size-focus", "a board size focused"},
		{"profile-plain-focus", "the Plain switch focused"},
	} {
		out = append(out, scenario{
			Name: "profile-120x32-" + strings.TrimPrefix(f.fixture, "profile-"), Desc: "Profile at 120x32, " + f.what,
			Screen: view.ScreenProfile, Fixture: f.fixture, Size: "auto",
			Width: 120, Height: 32,
		})
	}
	out = append(out,
		scenario{
			Name: "profile-80x24-labels-focus", Desc: "Profile at 80x24 with the Labels switch focused: chips, one column",
			Screen: view.ScreenProfile, Fixture: "profile-labels-focus", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "profile-tournament-letters-120x32", Desc: "Profile showing the Tournament board with letter pieces chosen",
			Screen: view.ScreenProfile, Fixture: "profile", Board: "tournament", Pieces: "letters", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "profile-slate-figurine-120x32", Desc: "Profile showing the Slate board with figurines chosen",
			Screen: view.ScreenProfile, Fixture: "profile", Board: "slate", Pieces: "figurine", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "profile-slate-80x24", Desc: "Profile at 80x24 on the Slate board, a large size asked for and stepped down",
			Screen: view.ScreenProfile, Fixture: "profile-size-focus", Board: "slate", Size: "large",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "profile-save-failed-120x32", Desc: "Profile with a non-blocking note that the last choice was not saved",
			Screen: view.ScreenProfile, Fixture: "save-failed", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "profile-big-record-120x32", Desc: "Profile with a record too wide for big digits: it falls back to words",
			Screen: view.ScreenProfile, Fixture: "profile-big-record", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "profile-plain-80x24", Desc: "Profile in plain mode at 80x24: no colour, ASCII only",
			Screen: view.ScreenProfile, Fixture: "profile-plain-focus", Plain: true, Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "profile-plain-120x32", Desc: "Profile in plain mode at 120x32: the same single column",
			Screen: view.ScreenProfile, Fixture: "profile-plain-focus", Plain: true, Size: "auto",
			Width: 120, Height: 32,
		},
	)

	// Every board palette in every piece style on the 120x32 Large board, and the
	// SAN letters off.
	for _, board := range []string{"walnut", "tournament", "slate"} {
		for _, pieces := range []string{"pixel", "figurine", "letters"} {
			out = append(out, scenario{
				Name: "board-120x32-" + board + "-" + pieces, Desc: "The " + board + " board with " + pieces + " pieces at 120x32",
				Screen: view.ScreenBoard, Fixture: "default", Board: board, Pieces: pieces, Size: "auto",
				Width: 120, Height: 32,
			})
		}
	}
	for _, board := range []string{"walnut", "tournament", "slate"} {
		out = append(out, scenario{
			Name: "board-120x32-" + board + "-no-labels", Desc: "The " + board + " board, pixel pieces without their letters",
			Screen: view.ScreenBoard, Fixture: "check", Board: board, NoLabels: true, Size: "auto",
			Width: 120, Height: 32,
		})
	}
	out = append(out,
		scenario{
			Name: "board-standard-letters", Desc: "The Standard board with letter pieces",
			Screen: view.ScreenBoard, Fixture: "check", Pieces: "letters", Size: "standard",
			Width: 100, Height: 30,
		},
		scenario{
			Name: "board-compact-letters", Desc: "The Compact board with letter pieces",
			Screen: view.ScreenBoard, Fixture: "check", Pieces: "letters", Size: "compact",
			Width: 100, Height: 30,
		},
		scenario{
			Name: "board-80x24-tournament", Desc: "The Tournament board at the 80x24 floor, with figurines",
			Screen: view.ScreenBoard, Fixture: "check", Board: "tournament", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "play-slate-120x32", Desc: "Play on the Slate board: the persona tokens and the Resume thumbnail follow the palette",
			Screen: view.ScreenPlay, Fixture: "resume-your-move", Board: "slate", Size: "auto",
			Width: 120, Height: 32,
		},
		scenario{
			Name: "setup-tournament-120x32", Desc: "Setup on the Tournament board: its tokens follow the palette",
			Screen: view.ScreenSetup, Fixture: "setup-colour-focus", Board: "tournament", Size: "auto",
			Width: 120, Height: 32,
		},
	)
	// Long-copy and empty states.
	out = append(out,
		scenario{
			Name: "long-copy-play", Desc: "Play with the longest handle and every label overflowing",
			Screen: view.ScreenPlay, Fixture: "long-copy", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "long-copy-profile", Desc: "Profile with the longest handle and a stepped-down size note",
			Screen: view.ScreenProfile, Fixture: "long-copy", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "long-copy-help", Desc: "Help with overflowing content and a viewport position",
			Screen: view.ScreenHelp, Fixture: "long-copy", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "fresh-play-empty", Desc: "Play with no resume card — the honest empty state",
			Screen: view.ScreenPlay, Fixture: "fresh", Size: "auto",
			Width: 80, Height: 24,
		},
		scenario{
			Name: "fresh-games-empty", Desc: "Games with zero archive games — the honest empty state",
			Screen: view.ScreenGames, Fixture: "fresh", Size: "auto",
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
	return renderScenarioWith(sc, nil)
}

// renderScenarioWith is renderScenario that also registers the screen's
// hitboxes, for the tests that read them.
func renderScenarioWith(sc scenario, reg *hitbox.Registry) (string, error) {
	f, ok := fixtureByName(sc.Fixture)
	if !ok {
		return "", fmt.Errorf("scenario %q references unknown fixture %q", sc.Name, sc.Fixture)
	}
	a, err := appearanceFor(look{board: sc.Board, pieces: sc.Pieces, noLabels: sc.NoLabels, plain: sc.Plain, size: sc.Size})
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
	out, err := renderScreen(sc.Screen, f, a, w, h, dialog, mode, reg)
	if err != nil {
		return "", fmt.Errorf("scenario %q: %w", sc.Name, err)
	}
	return out, nil
}
