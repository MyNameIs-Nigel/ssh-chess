package main

import (
	"fmt"
	"strings"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Fixtures are built by hand, as literals.
//
// This file must not import internal/sim, internal/match, internal/store,
// internal/bot, internal/queue or internal/pgn — none of which the gallery
// may depend on. The gallery proves the view layer stands on its own; a
// fixture that needed the engine to produce it would quietly undo that.
//
// Two kinds of fixture live here. The five position fixtures
// (default/check/promotion/endgame/mate) are unchanged from phase1/03: a
// board position plus the headline/detail it drives on Result. The seven
// shell-state fixtures are new for redesign/03: they describe Play/Games/
// Profile/Help content states rather than a position, and a fixture only
// ever sets the hooks meaningful for it — viewFor falls back to a baseline
// builder for anything it left nil, so every (screen, fixture) pair still
// renders something coherent.

type fixture struct {
	name, desc string

	board            func() view.BoardView
	headline, detail string

	play    func() view.PlayView
	games   func() view.GamesView
	profile func() view.ProfileView
	help    func() view.HelpView
	setup   func() view.SetupView
	result  func() view.ResultView
}

func fixtures() []fixture {
	return []fixture{
		{
			name: "default", desc: "A quiet middlegame, both clocks healthy",
			board:    defaultBoard,
			headline: "DRAW — AGREED", detail: "by agreement on move 24",
		},
		{
			name: "check", desc: "The king in check, low clock, tenths showing",
			board:    checkBoard,
			headline: "CHECK", detail: "White must answer it",
		},
		{
			name: "promotion", desc: "Pawn on the seventh, capture available",
			board:    promotionBoard,
			headline: "PROMOTION", detail: "choose a piece",
		},
		{
			name: "endgame", desc: "K+R vs K, untimed, 50-move counter climbing",
			board:    endgameBoard,
			headline: "DRAW — FIFTY MOVES", detail: "claimed on move 78",
		},
		{
			name: "mate", desc: "Final position of a game that ended in mate",
			board:    mateBoard,
			headline: "CHECKMATE — YOU WIN", detail: "by checkmate on move 31",
		},
		{
			name: "fresh", desc: "No active match, zero archive games",
			play: freshPlay, games: freshGames,
		},
		{
			name: "resume-your-move", desc: "Low running clock, long opponent handle",
			play: resumeYourMovePlay,
		},
		{
			name: "resume-their-move", desc: "Healthy clock, waiting on the opponent",
			play: resumeTheirMovePlay,
		},
		{
			name: "locked", desc: "Phase 3 cards visible and explanatory",
			play: lockedPlay, games: lockedGames,
		},
		{
			name: "populated", desc: "Archive/live counts as clearly fixture-only data",
			games: populatedGames, profile: populatedProfile,
		},
		{
			name: "long-copy", desc: "Longest allowed handle, labels and error text",
			play: longCopyPlay, profile: longCopyProfile, help: longCopyHelp,
		},
		{
			name: "save-failed", desc: "Current appearance retained, a non-blocking warning",
			profile: saveFailedProfile,
		},
		{
			name: "setup-opponent-focus", desc: "Setup, focus on an opponent-level choice",
			setup: func() view.SetupView { return setupScenario("setup.opponent.2") },
		},
		{
			name: "setup-time-focus", desc: "Setup, focus on a time-control choice",
			setup: func() view.SetupView { return setupScenario("setup.time.blitz") },
		},
		{
			name: "setup-colour-focus", desc: "Setup, focus on a colour choice",
			setup: func() view.SetupView { return setupScenario("setup.colour.white") },
		},
		{
			name: "setup-start-focus", desc: "Setup, focus on Start with the full summary",
			setup: func() view.SetupView { return setupScenario("setup.start") },
		},
		{
			name: "result-win", desc: "Result screen after a win",
			result: func() view.ResultView { return resultScenario("win") },
		},
		{
			name: "result-loss", desc: "Result screen after a loss",
			result: func() view.ResultView { return resultScenario("loss") },
		},
		{
			name: "result-draw", desc: "Result screen after a draw",
			result: func() view.ResultView { return resultScenario("draw") },
		},
	}
}

func fixtureByName(name string) (fixture, bool) {
	for _, f := range fixtures() {
		if f.name == name {
			return f, true
		}
	}
	return fixture{}, false
}

func fixtureNames() []string {
	out := make([]string, 0, len(fixtures()))
	for _, f := range fixtures() {
		out = append(out, f.name)
	}
	return out
}

func place(v *view.BoardView, squares map[string]view.Piece) {
	for name, p := range squares {
		sq, ok := view.ParseSquare(name)
		if !ok {
			panic("bad square in fixture: " + name)
		}
		v.Board[sq].Piece = p
	}
}

func at(name string) int {
	sq, ok := view.ParseSquare(name)
	if !ok {
		panic("bad square in fixture: " + name)
	}
	return sq
}

// ruyLopez is a real opening line, long enough that the move list has to elide.
func ruyLopez() []view.MovePair {
	sans := [][2]string{
		{"e4", "e5"}, {"Nf3", "Nc6"}, {"Bb5", "a6"}, {"Ba4", "Nf6"},
		{"O-O", "Be7"}, {"Re1", "b5"}, {"Bb3", "d6"}, {"c3", "O-O"},
		{"h3", "Nb8"}, {"d4", "Nbd7"}, {"c4", "c6"}, {"cxb5", "axb5"},
		{"Nc3", "Bb7"}, {"Bg5", "h6"}, {"Bh4", "Re8"}, {"Qd3", "Bf8"},
		{"Rad1", "Qc7"}, {"Bc2", "g6"},
	}
	out := make([]view.MovePair, 0, len(sans))
	for i, s := range sans {
		out = append(out, view.MovePair{Number: i + 1, White: s[0], Black: s[1]})
	}
	return out
}

// defaultBoard is a quiet middlegame with both clocks healthy.
func defaultBoard() view.BoardView {
	v := view.NewBoardView()
	place(&v, map[string]view.Piece{
		"a1": view.WhiteRook, "e1": view.WhiteKing, "d1": view.WhiteRook,
		"a2": view.WhitePawn, "b2": view.WhitePawn, "f2": view.WhitePawn,
		"g2": view.WhitePawn, "h3": view.WhitePawn, "c2": view.WhiteBishop,
		"c3": view.WhiteKnight, "f3": view.WhiteKnight, "e4": view.WhitePawn,
		"d4": view.WhitePawn, "h4": view.WhiteBishop, "d3": view.WhiteQueen,
		"a8": view.BlackRook, "e8": view.BlackRook, "g8": view.BlackKing,
		"f8": view.BlackBishop, "b7": view.BlackBishop, "c7": view.BlackQueen,
		"d7": view.BlackKnight, "f6": view.BlackKnight, "e5": view.BlackPawn,
		"d6": view.BlackPawn, "c6": view.BlackPawn, "b5": view.BlackPawn,
		"f7": view.BlackPawn, "g6": view.BlackPawn, "h6": view.BlackPawn,
	})
	v.ToMove = view.White
	v.LastFrom, v.LastTo = at("b3"), at("c2")
	v.Cursor = at("e4")
	v.TimeControl = "3+2 BLITZ"
	v.Status = "YOUR MOVE"
	v.Keybar = "arrows move · enter select · / type a move · ? help"
	v.Spectators = 2
	v.Moves = ruyLopez()
	v.White = view.PlayerCard{
		Handle: "IRON BISHOP #7fq3", ClockMs: 298000, Active: true, Connected: true,
		Captured: []view.Piece{view.BlackPawn, view.BlackPawn},
	}
	v.Black = view.PlayerCard{
		Handle: "THUNDEROUS KNIGHT #9dm1", ClockMs: 192000, Connected: true,
		Captured: []view.Piece{view.WhitePawn, view.WhitePawn, view.WhiteKnight},
	}
	return v
}

// checkBoard has the side to move in check, with tenths showing on the clock.
func checkBoard() view.BoardView {
	v := defaultBoard()
	place(&v, map[string]view.Piece{"b4": view.BlackBishop})
	v.CheckAt = at("e1")
	v.Cursor = at("e1")
	v.ToMove = view.White
	v.Status = "CHECK — YOUR MOVE"
	v.White.ClockMs = 9400 // 0:09.4, tenths and danger colour
	v.White.Active = true
	v.Black.ClockMs = 192000
	return v
}

// promotionBoard has a pawn on the seventh with a capture available, held, so
// its legal destinations light up.
func promotionBoard() view.BoardView {
	v := view.NewBoardView()
	place(&v, map[string]view.Piece{
		"b7": view.WhitePawn, "e1": view.WhiteKing, "h2": view.WhitePawn,
		"g2": view.WhitePawn, "d4": view.WhiteRook,
		"a8": view.BlackRook, "c8": view.BlackBishop, "g8": view.BlackKing,
		"f7": view.BlackPawn, "g7": view.BlackPawn, "h7": view.BlackPawn,
	})
	v.ToMove = view.White
	v.Selected = at("b7")
	v.Cursor = at("b8")
	v.LegalTo = []int{at("b8"), at("a8"), at("c8")}
	v.LastFrom, v.LastTo = at("b6"), at("b7")
	v.TimeControl = "10+0 RAPID"
	v.Status = "PROMOTING — [Q]UEEN  [R]OOK  [B]ISHOP  [N]IGHT"
	v.Keybar = "q r b n choose · esc cancel"
	v.Moves = ruyLopez()[:9]
	v.White = view.PlayerCard{
		Handle: "IRON BISHOP #7fq3", ClockMs: 3898000, Active: true, Connected: true,
		Captured: []view.Piece{view.BlackQueen, view.BlackKnight, view.BlackPawn},
	}
	v.Black = view.PlayerCard{
		Handle: "ROOK  ·  LEVEL 4", ClockMs: 1204000, Connected: true,
		Captured: []view.Piece{view.WhiteRook, view.WhitePawn},
	}
	return v
}

// endgameBoard is K+R vs K, untimed, with the fifty-move counter climbing.
func endgameBoard() view.BoardView {
	v := view.NewBoardView()
	place(&v, map[string]view.Piece{
		"e4": view.WhiteKing, "d7": view.WhiteRook, "e6": view.BlackKing,
	})
	v.ToMove = view.Black
	v.LastFrom, v.LastTo = at("d1"), at("d7")
	v.Cursor = at("e6")
	v.TimeControl = "UNTIMED"
	v.Status = "OPPONENT TO MOVE  ·  fifty-move counter 47"
	v.Keybar = "arrows move · / type a move · ? help"
	v.Spectators = 1
	v.Moves = ruyLopez()
	v.White = view.PlayerCard{
		Handle: "IRON BISHOP #7fq3", Untimed: true, Connected: true,
		Captured: []view.Piece{
			view.BlackQueen, view.BlackRook, view.BlackBishop, view.BlackBishop,
			view.BlackKnight, view.BlackKnight, view.BlackPawn, view.BlackPawn,
		},
	}
	v.Black = view.PlayerCard{
		Handle: "THUNDEROUS KNIGHT #9dm1", Untimed: true, Active: true, Connected: true,
		Captured: []view.Piece{
			view.WhiteQueen, view.WhiteRook, view.WhiteBishop, view.WhiteBishop,
			view.WhiteKnight, view.WhitePawn,
		},
	}
	return v
}

// mateBoard is the final position of a game that ended in mate, with the
// loser's clock flagged and their session gone.
func mateBoard() view.BoardView {
	v := view.NewBoardView()
	place(&v, map[string]view.Piece{
		"e1": view.WhiteKing, "h1": view.WhiteRook, "f7": view.WhiteQueen,
		"e4": view.WhitePawn, "d4": view.WhitePawn, "c4": view.WhiteBishop,
		"g8": view.BlackKing, "f8": view.BlackRook, "g7": view.BlackPawn,
		"h7": view.BlackPawn, "e5": view.BlackPawn,
	})
	v.ToMove = view.Black
	v.CheckAt = at("g8")
	v.LastFrom, v.LastTo = at("f3"), at("f7")
	v.TimeControl = "3+2 BLITZ"
	v.Status = "CHECKMATE — YOU WIN"
	v.Keybar = "enter continue · a archive · q lobby"
	v.Spectators = 4
	v.Moves = ruyLopez()
	v.White = view.PlayerCard{
		Handle: "IRON BISHOP #7fq3", ClockMs: 74000, Connected: true,
		Captured: []view.Piece{view.BlackKnight, view.BlackKnight, view.BlackPawn, view.BlackPawn},
	}
	v.Black = view.PlayerCard{
		Handle: "THUNDEROUS KNIGHT #9dm1", ClockMs: 0, Active: true, Connected: false,
		Captured: []view.Piece{view.WhitePawn, view.WhiteKnight},
	}
	return v
}

// longCopyHandle is the longest handle Phase 1's generator can produce:
// three long words plus the eight-character fingerprint suffix.
const longCopyHandle = "THUNDEROUS OBSIDIAN GRANDMASTER #9fd41a2c"

// shell builds the dashboard chrome every Play/Games/Profile/Help fixture
// shares: the four-tab strip with one active, an identity header, and a
// context-appropriate key hint bar.
func shell(active view.Screen, handle string, focused focus.State, hints []component.KeyHint) view.ShellView {
	tabs := []component.Tab{
		{ID: "tabs.play", Label: "PLAY", Active: active == view.ScreenPlay},
		{ID: "tabs.games", Label: "GAMES", Active: active == view.ScreenGames},
		{ID: "tabs.profile", Label: "PROFILE", Active: active == view.ScreenProfile},
		{ID: "tabs.help", Label: "HELP", Active: active == view.ScreenHelp},
	}
	return view.ShellView{
		Handle: handle, Version: "1.0.0", Channel: "alpha",
		Tabs: tabs, Focus: focused, Hints: hints,
	}
}

func dashboardHints() []component.KeyHint {
	return []component.KeyHint{
		{Key: "tab", Label: "next region"}, {Key: "enter", Label: "select"},
		{Key: "?", Label: "help"}, {Key: "q", Label: "disconnect"},
	}
}

// --- Play -------------------------------------------------------------

func freshPlay() view.PlayView {
	return view.PlayView{
		Shell: shell(view.ScreenPlay, "IRON BISHOP #7fq3",
			focus.State{Region: focus.RegionContent, Item: "content.playbot"}, dashboardHints()),
		PlayBot: component.Control{
			ID: "content.playbot", Title: "PLAY A BOT",
			Description: "Six strengths and five time controls to choose from.",
			Variant:     component.Primary, Focused: true,
		},
		Multi: component.Control{
			ID: "content.multiplayer", Title: "MULTIPLAYER",
			Description: "Quick match, a challenge, or a friend code.",
			Locked:      true, Meta: "arrives in beta",
		},
	}
}

func resumeYourMovePlay() view.PlayView {
	v := freshPlay()
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.resume"}
	v.Shell.Handle = longCopyHandle
	v.Resume = &view.ResumeCard{
		Opponent: "THUNDEROUS KNIGHT #9dm1", TimeControl: "3+2 BLITZ",
		Move: 27, ClockMs: 9400, YourMove: true,
	}
	return v
}

func resumeTheirMovePlay() view.PlayView {
	v := freshPlay()
	v.Resume = &view.ResumeCard{
		Opponent: "ROOK  ·  LEVEL 4", TimeControl: "10+0 RAPID",
		Move: 14, ClockMs: 452000, YourMove: false,
	}
	return v
}

func lockedPlay() view.PlayView {
	v := freshPlay()
	v.PlayBot.Focused = false
	v.Multi.Focused = true
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.multiplayer"}
	return v
}

func longCopyPlay() view.PlayView {
	v := freshPlay()
	v.Shell.Handle = longCopyHandle
	v.Multi.Description = strings.Repeat("Quick match, create a challenge, or accept a friend code. ", 3)
	v.PlayBot.Meta = "error: could not reach the bot pool — try again"
	return v
}

// --- Games --------------------------------------------------------------

func freshGames() view.GamesView {
	return view.GamesView{
		Shell: shell(view.ScreenGames, "IRON BISHOP #7fq3",
			focus.State{Region: focus.RegionContent, Item: "content.archive"}, dashboardHints()),
		Archive: component.Control{
			ID: "content.archive", Title: "ARCHIVE",
			Description: "No finished games yet.", Focused: true,
		},
		Watch: component.Control{
			ID: "content.watch", Title: "WATCH LIVE",
			Description: "Spectate a live game.", Locked: true, Meta: "arrives in beta",
		},
	}
}

func lockedGames() view.GamesView {
	v := freshGames()
	v.Archive.Focused = false
	v.Watch.Focused = true
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.watch"}
	return v
}

func populatedGames() view.GamesView {
	v := freshGames()
	v.Archive.Description = "23 finished games."
	v.Archive.Meta = "FIXTURE DATA"
	v.Watch.Description = "3 live games right now."
	v.Watch.Meta = "FIXTURE DATA · arrives in beta"
	return v
}

// --- Profile --------------------------------------------------------------

func appearanceChoices(prefix string, names []string, chosen string, focusedName string) []view.AppearanceChoice {
	out := make([]view.AppearanceChoice, 0, len(names))
	for _, name := range names {
		id := focus.ID(prefix + "." + name)
		out = append(out, view.AppearanceChoice{
			ID: id, Label: strings.ToUpper(name),
			Chosen: name == chosen, Focused: name == focusedName,
		})
	}
	return out
}

func baseProfile() view.ProfileView {
	return view.ProfileView{
		Shell: shell(view.ScreenProfile, "IRON BISHOP #7fq3",
			focus.State{Region: focus.RegionContent, Item: "appearance.chrome.ivory"}, dashboardHints()),
		Since:  "2026-06-14",
		Record: view.RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Stats: []view.StatLine{
			{Label: "GAMES", Value: "23"},
			{Label: "FAVOURITE TIME CONTROL", Value: "3+2 BLITZ"},
			{Label: "LONGEST GAME", Value: "88 moves"},
		},
		Chrome:        appearanceChoices("appearance.chrome", theme.ChromeNames(), "ivory", "ivory"),
		Board:         appearanceChoices("appearance.board", theme.BoardNames(), "ivory", ""),
		Size:          appearanceChoices("appearance.size", theme.BoardSizeNames(), "auto", ""),
		RequestedSize: "AUTO", EffectiveSize: "STANDARD",
	}
}

func populatedProfile() view.ProfileView {
	v := baseProfile()
	v.Stats = append(v.Stats,
		view.StatLine{Label: "FASTEST MATE", Value: "11 moves"},
		view.StatLine{Label: "TOTAL MOVES", Value: "1,204"},
	)
	return v
}

func longCopyProfile() view.ProfileView {
	v := baseProfile()
	v.Shell.Handle = longCopyHandle
	v.RequestedSize = "LARGE"
	v.EffectiveSize = "STANDARD"
	v.SizeNote = "stepped down — terminal too narrow for LARGE"
	v.Chrome = appearanceChoices("appearance.chrome", theme.ChromeNames(), "parchment", "brutalist")
	v.Board = appearanceChoices("appearance.board", theme.BoardNames(), "ivory", "")
	return v
}

func saveFailedProfile() view.ProfileView {
	v := baseProfile()
	v.Stats = append(v.Stats, view.StatLine{
		Label: "APPEARANCE", Value: "preview only — save failed, retrying in the background",
	})
	return v
}

// --- Help --------------------------------------------------------------

func baseHelp() view.HelpView {
	return view.HelpView{
		Shell: shell(view.ScreenHelp, "IRON BISHOP #7fq3",
			focus.State{Region: focus.RegionFooter, Item: "footer.disconnect"}, dashboardHints()),
		Sections: []view.HelpSection{
			{Title: "DASHBOARD NAVIGATION", Lines: []string{
				"tab / shift+tab move between regions",
				"arrows move within a region",
				"enter or space activates the focused control",
				"? opens this page, esc returns to where you were",
			}},
			{Title: "GAMEPLAY", Lines: []string{
				"arrows move the cursor, enter picks a piece up and drops it",
				"type a move in algebraic notation and press enter",
				"f flips the board, d offers a draw, r resigns",
			}},
		},
		Version: "1.0.0", Channel: "alpha",
		Disconnect: component.Control{
			ID: "footer.disconnect", Title: "DISCONNECT",
			Description: "End this session and return to the arcade lobby.",
			Variant:     component.Danger, Focused: true,
		},
	}
}

func longCopyHelp() view.HelpView {
	v := baseHelp()
	v.Shell.Handle = longCopyHandle
	v.Sections = append(v.Sections, view.HelpSection{
		Title: "MORE", Lines: []string{strings.Repeat("Extra help copy that keeps going well past one page. ", 12)},
	})
	v.Offset = 4
	return v
}

// --- Setup and Result: built directly by the scenario manifest ------------

// botLevels mirrors the six bot strengths phase2/03 defines, for setup
// scenarios: name, one-line blurb.
var botLevels = []struct{ name, blurb string }{
	{"PAWN", "hangs pieces"},
	{"KNIGHT", "punishes free material"},
	{"BISHOP", "has a plan, occasionally a bad one"},
	{"ROOK", "solid club player"},
	{"QUEEN", "you will need to be good"},
	{"KING", "no"},
}

var setupTimeControls = []struct{ id, label string }{
	{"bullet", "1+0 BULLET"},
	{"blitz", "3+2 BLITZ"},
	{"rapid", "10+0 RAPID"},
	{"classical", "30+0 CLASSICAL"},
	{"untimed", "UNTIMED"},
}

var setupColours = []string{"WHITE", "BLACK", "RANDOM"}

// setupScenario builds the setup screen with every opponent level, time
// control and colour choice present, focusing whichever id matches
// focusedID — "setup.start" for the Start control, otherwise a choice id.
func setupScenario(focusedID string) view.SetupView {
	v := view.SetupView{
		Summary: "BISHOP · 3+2 BLITZ · WHITE — a six-level bot, a real clock.",
		Start:   component.Control{ID: "setup.start", Title: "START", Variant: component.Primary},
	}
	for i, lv := range botLevels {
		id := focus.ID(fmt.Sprintf("setup.opponent.%d", i))
		v.Opponent = append(v.Opponent, view.SetupChoice{
			ID: id, Title: lv.name, Detail: lv.blurb, Chosen: i == 2, Focused: string(id) == focusedID,
		})
	}
	for i, tc := range setupTimeControls {
		id := focus.ID("setup.time." + tc.id)
		v.TimeControl = append(v.TimeControl, view.SetupChoice{
			ID: id, Title: tc.label, Chosen: i == 1, Focused: string(id) == focusedID,
		})
	}
	for i, c := range setupColours {
		id := focus.ID("setup.colour." + strings.ToLower(c))
		v.Colour = append(v.Colour, view.SetupChoice{
			ID: id, Title: c, Chosen: i == 0, Focused: string(id) == focusedID,
		})
	}
	if focusedID == "setup.start" {
		v.Start.Focused = true
	}
	return v
}

// resultScenario builds the boxed-action Result screen for a win, a loss or
// a draw, reusing an existing position fixture's board for the final
// position — a result screen only needs a plausible finished-looking board,
// not a position that is itself the fixture of record.
func resultScenario(kind string) view.ResultView {
	baseName := "mate"
	if kind == "draw" {
		baseName = "default"
	}
	base, _ := fixtureByName(baseName)
	b := base.board()
	b.Status = ""
	b.Keybar = ""
	headline, detail := base.headline, base.detail
	switch kind {
	case "win":
		headline, detail = "CHECKMATE — YOU WIN", "by checkmate on move 31"
	case "loss":
		headline, detail = "CHECKMATE — YOU LOSE", "by checkmate on move 40"
		b.CheckAt = at("e1")
	case "draw":
		headline, detail = "DRAW — AGREED", "by agreement on move 24"
	}
	return view.ResultView{
		Board: b, Headline: headline, Detail: detail,
		Record: view.RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Actions: []component.Control{
			{ID: "content.rematch", Title: "REMATCH", Description: "Same opponent, same clock.",
				Variant: component.Primary, Focused: true},
			{ID: "content.review", Title: "REVIEW", Description: "Archive arrives in beta.", Locked: true},
			{ID: "content.dashboard", Title: "DASHBOARD", Description: "Back to Play."},
		},
	}
}

// --- Dialogs --------------------------------------------------------------

// dialogKinds is every -dialog value besides "none".
var dialogKinds = []string{"gameplay-help", "resign", "draw", "promotion", "locked", "error", "disconnect"}

// dialogViewFor builds the DialogView for one -dialog kind. The eight kinds
// together cover zero actions (error), one (gameplay-help, locked), two
// (resign, draw, disconnect) and four (promotion), plus long body copy
// (locked, error) — the coverage redesign/03 calls for.
func dialogViewFor(kind string) (view.DialogView, bool) {
	switch kind {
	case "gameplay-help":
		return view.DialogView{
			Title: "GAMEPLAY HELP", Variant: component.Ordinary,
			Body: "Arrows move the cursor. Enter picks a piece up and drops it. " +
				"Type a move in algebraic notation and press enter to submit it.",
			Actions: []component.Control{{ID: "dialog.close", Title: "CLOSE", Focused: true}},
		}, true
	case "resign":
		return view.DialogView{
			Title: "RESIGN?", Variant: component.Danger,
			Body: "Your opponent will win. This cannot be undone.",
			Actions: []component.Control{
				{ID: "dialog.resign", Title: "RESIGN", Variant: component.Danger, Focused: true},
				{ID: "dialog.cancel", Title: "CANCEL"},
			},
		}, true
	case "draw":
		return view.DialogView{
			Title: "DRAW OFFERED", Variant: component.Warning,
			Body: "THUNDEROUS KNIGHT #9dm1 has offered a draw.",
			Actions: []component.Control{
				{ID: "dialog.accept", Title: "ACCEPT", Variant: component.Primary, Focused: true},
				{ID: "dialog.decline", Title: "DECLINE"},
			},
		}, true
	case "promotion":
		return view.DialogView{
			Title: "PROMOTE PAWN", Variant: component.Ordinary,
			Body: "Choose a piece for b7-b8.",
			Actions: []component.Control{
				{ID: "dialog.queen", Title: "QUEEN", Variant: component.Primary, Focused: true},
				{ID: "dialog.rook", Title: "ROOK"},
				{ID: "dialog.bishop", Title: "BISHOP"},
				{ID: "dialog.knight", Title: "KNIGHT"},
			},
		}, true
	case "locked":
		return view.DialogView{
			Title: "MULTIPLAYER — LOCKED", Variant: component.Ordinary,
			Body: "Multiplayer arrives in beta. It will offer a quick match against the next " +
				"available player, a challenge you can send a specific opponent, and a friend " +
				"code you can share directly. None of that exists yet — this explains what is " +
				"coming rather than pretending the button does nothing.",
			Actions: []component.Control{{ID: "dialog.close", Title: "CLOSE", Focused: true}},
		}, true
	case "error":
		return view.DialogView{
			Title: "SOMETHING WENT WRONG", Variant: component.Danger,
			Body: "The connection to the match actor was lost while your move was in flight. " +
				"Nothing has been changed on the board — reconnect and the current position " +
				"will still be there.",
		}, true
	case "disconnect":
		return view.DialogView{
			Title: "DISCONNECT?", Variant: component.Danger,
			Body: "This ends your session and returns you to the arcade lobby.",
			Actions: []component.Control{
				{ID: "dialog.disconnect", Title: "DISCONNECT", Variant: component.Danger, Focused: true},
				{ID: "dialog.cancel", Title: "CANCEL"},
			},
		}, true
	}
	return view.DialogView{}, false
}
