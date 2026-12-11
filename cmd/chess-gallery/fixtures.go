package main

import (
	"fmt"
	"strconv"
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
			name: "as-black", desc: "The default position from the black seat: board flipped, your plate below",
			board: asBlackBoard,
		},
		{
			name: "spectating", desc: "Watching someone else's game: both names, neither of them you",
			board: spectatingBoard,
		},
		{
			name: "draw-offer", desc: "An incoming draw offer, as an inline strip rather than a modal",
			board: drawOfferBoard,
		},
		{
			name: "fresh", desc: "No active match, zero archive games",
			play: freshPlay, games: freshGames,
		},
		{
			name: "resume-your-move", desc: "Your move against BISHOP, the clock running",
			play: resumeYourMovePlay,
		},
		{
			name: "resume-low-clock", desc: "Under ten seconds, tenths showing, a long handle",
			play: resumeLowClockPlay,
		},
		{
			name: "resume-their-move", desc: "Waiting on QUEEN, you are Black, the board seen from your side",
			play: resumeTheirMovePlay,
		},
		{
			name: "resume-untimed", desc: "An untimed game: no clock to show",
			play: resumeUntimedPlay,
		},
		{
			name: "bot-focus", desc: "Focus on one of the bots on the Play a Bot card",
			play: botTokenPlay,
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
			name: "profile", desc: "Profile, focus on the chosen board",
			profile: baseProfile,
		},
		{
			name: "profile-pieces-focus", desc: "Profile, focus on the Figurine card, which is not the chosen one",
			profile: func() view.ProfileView { return profileFocus("profile.pieces.figurine") },
		},
		{
			name: "profile-labels-focus", desc: "Profile, focus on the Labels switch",
			profile: func() view.ProfileView { return profileFocus("profile.labels") },
		},
		{
			name: "profile-size-focus", desc: "Profile, focus on the Standard board size",
			profile: func() view.ProfileView { return profileFocus("profile.size.standard") },
		},
		{
			name: "profile-plain-focus", desc: "Profile, focus on the Plain switch",
			profile: func() view.ProfileView { return profileFocus("profile.plain") },
		},
		{
			name: "profile-big-record", desc: "A record too wide for big digits",
			profile: bigRecordProfile,
		},
		{
			name: "save-failed", desc: "Current appearance retained, a non-blocking warning",
			profile: saveFailedProfile,
		},
		{
			name: "setup-opponent-focus", desc: "Setup, focus on the opponent ladder",
			setup: func() view.SetupView { return setupScenario("setup.opponent.3") },
		},
		{
			name: "setup-time-focus", desc: "Setup, focus on the time controls",
			setup: func() view.SetupView { return setupScenario("setup.time.blitz-3-2") },
		},
		{
			name: "setup-colour-focus", desc: "Setup, focus on the side to play",
			setup: func() view.SetupView { return setupScenario("setup.colour.white") },
		},
		{
			name: "setup-start-focus", desc: "Setup, focus on START GAME",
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
			name: "result-draw", desc: "Result screen after a stalemate",
			result: func() view.ResultView { return resultScenario("draw") },
		},
		{
			name: "result-resigned", desc: "Result screen after resigning: a loss, in the bad colour",
			result: func() view.ResultView { return resultScenario("resigned") },
		},
		{
			name: "result-time", desc: "Result screen after the opponent's clock ran out",
			result: func() view.ResultView { return resultScenario("time") },
		},
		{
			name: "result-agreed", desc: "Result screen after an agreed draw in an untimed game",
			result: func() view.ResultView { return resultScenario("agreed") },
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

// liveHints is the footer of a live game, as the model builds it.
func liveHints() []component.KeyHint {
	return []component.KeyHint{
		{Key: "←↑↓→", Label: "move"}, {Key: "enter", Label: "pick up"}, {Key: "/", Label: "type a move"},
		{Key: "esc", Label: "dashboard"}, {Key: "?", Label: "help"},
		{Key: "f", Label: "flip"}, {Key: "d", Label: "draw"}, {Key: "r", Label: "resign"},
	}
}

// defaultBoard is a quiet middlegame with both clocks healthy and a knight
// picked up, so it shows every state a live board can: the last move, the
// selection, empty and capturing destinations, and the cursor.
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
	v.Selected = at("f3")
	v.LegalTo = []int{at("d2"), at("g1"), at("h2"), at("g5"), at("e5")}
	v.Cursor = at("g5")
	v.TimeControl = "3+2 BLITZ"
	v.Version = "1.0.0"
	v.Status, v.StatusTone = "YOUR MOVE", view.ToneAccent
	v.Detail = "Knight f3 selected · 5 moves, 1 capture"
	v.Hints = liveHints()
	v.Spectators = 2
	v.Moves = ruyLopez()
	v.White = view.PlayerCard{
		Handle: fixtureHandle, Role: "you · white", ClockMs: 298000, Active: true, Connected: true,
		Captured: []view.Piece{view.BlackPawn, view.BlackPawn},
	}
	v.Black = view.PlayerCard{
		Handle: "BISHOP", Role: "bot · level 3 · normal", ClockMs: 192000, Connected: true,
		Captured: []view.Piece{view.WhitePawn, view.WhitePawn, view.WhiteKnight},
	}
	return v
}

// asBlackBoard is the default position seen from the black seat: the board is
// flipped, black's plate is at the foot, and it is black who is to move.
func asBlackBoard() view.BoardView {
	v := defaultBoard()
	v.Flipped = true
	v.ToMove = view.Black
	v.Selected, v.LegalTo = at("f6"), []int{at("g4"), at("h5"), at("d5"), at("e4"), at("g8")}
	v.Cursor = at("e4")
	v.Detail = "Knight f6 selected · 5 moves, 1 capture"
	v.White.Active, v.Black.Active = false, true
	v.White.Role, v.Black.Role = "bot · level 3 · normal", "you · black"
	v.White.Handle, v.Black.Handle = "BISHOP", fixtureHandle
	v.White.ClockMs, v.Black.ClockMs = 192000, 298000
	return v
}

// spectatingBoard is the default position as a spectator sees it: neither
// plate is the viewer, nothing is selected, and the status says whose move it
// is rather than "your move".
func spectatingBoard() view.BoardView {
	v := defaultBoard()
	v.Selected, v.LegalTo, v.Cursor = -1, nil, -1
	v.Status, v.StatusTone = "WHITE TO MOVE", view.ToneNeutral
	v.Detail = "You are watching · moves appear as they are played"
	v.Hints = []component.KeyHint{{Key: "f", Label: "flip"}, {Key: "esc", Label: "dashboard"}, {Key: "?", Label: "help"}}
	v.White.Role, v.Black.Role = "white", "black"
	v.White.Handle, v.Black.Handle = "STONE ROOK #2kp8", "THUNDEROUS KNIGHT #9dm1"
	return v
}

// checkBoard has the side to move in check, with tenths showing on the clock.
func checkBoard() view.BoardView {
	v := defaultBoard()
	place(&v, map[string]view.Piece{"b4": view.BlackBishop})
	v.CheckAt = at("e1")
	v.Cursor = at("e1")
	v.Selected, v.LegalTo = -1, nil
	v.ToMove = view.White
	v.Status, v.StatusTone = "CHECK — YOUR MOVE", view.ToneDanger
	v.Detail = "King e1 is in check — move it, block, or capture the bishop"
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
	v.Version = "1.0.0"
	v.Status, v.StatusTone = "PROMOTING", view.ToneAccent
	v.Detail = "Pawn b7 reaches the last rank · choose a piece"
	v.Hints = []component.KeyHint{{Key: "q r b n", Label: "choose"}, {Key: "esc", Label: "cancel"}}
	v.Moves = ruyLopez()[:9]
	v.White = view.PlayerCard{
		Handle: fixtureHandle, Role: "you · white", ClockMs: 342000, Active: true, Connected: true,
		Captured: []view.Piece{view.BlackQueen, view.BlackKnight, view.BlackPawn},
	}
	v.Black = view.PlayerCard{
		Handle: "QUEEN", Role: "bot · level 4 · hard", ClockMs: 378000, Connected: true,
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
	v.Version = "1.0.0"
	v.Status, v.StatusTone = "WAITING FOR OPPONENT", view.ToneNeutral
	v.Detail = "Fifty-move counter at 47 · a draw can be claimed at 50"
	v.Hints = liveHints()[:5]
	v.Spectators = 1
	v.Moves = ruyLopez()
	v.White = view.PlayerCard{
		Handle: fixtureHandle, Role: "you · white", Untimed: true, Connected: true,
		Captured: []view.Piece{
			view.BlackQueen, view.BlackRook, view.BlackBishop, view.BlackBishop,
			view.BlackKnight, view.BlackKnight, view.BlackPawn, view.BlackPawn,
		},
	}
	v.Black = view.PlayerCard{
		Handle: "THUNDEROUS KNIGHT #9dm1", Role: "opponent · black", Untimed: true, Active: true, Connected: true,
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
	v.Version = "1.0.0"
	v.Status, v.StatusTone = "YOU WIN — CHECKMATE", view.ToneGood
	v.Detail = "Qxf7# on move 31"
	v.Hints = []component.KeyHint{{Key: "enter", Label: "continue"}, {Key: "esc", Label: "dashboard"}}
	v.Spectators = 4
	v.Moves = ruyLopez()
	v.White = view.PlayerCard{
		Handle: fixtureHandle, Role: "you · white", ClockMs: 74000, Connected: true,
		Captured: []view.Piece{view.BlackKnight, view.BlackKnight, view.BlackPawn, view.BlackPawn},
	}
	v.Black = view.PlayerCard{
		Handle: "BISHOP", Role: "bot · level 3 · normal", ClockMs: 0, Connected: false,
		Captured: []view.Piece{view.WhitePawn, view.WhiteKnight},
	}
	return v
}

// drawOfferBoard shows an opponent's incoming draw offer as the inline
// warning/action strip 00-ux-vision and redesign/05 require in place of the
// old modal draw-response overlay: it takes over the status line rather
// than stealing input, and board focus stays on the square/notation state
// (v.Cursor is unchanged from a normal live position).
func drawOfferBoard() view.BoardView {
	v := defaultBoard()
	v.Selected, v.LegalTo = -1, nil
	v.Status, v.StatusTone = "DRAW OFFERED", view.ToneWarn
	v.Detail = "Your opponent offers a draw · y accept, n decline"
	v.Hints = append([]component.KeyHint{{Key: "y", Label: "accept"}, {Key: "n", Label: "decline"}}, liveHints()...)
	return v
}

// longCopyHandle is the longest handle Phase 1's generator can produce:
// three long words plus the eight-character fingerprint suffix.
const longCopyHandle = "THUNDEROUS OBSIDIAN GRANDMASTER #9fd41a2c"

// The fictional player every fixture is about, so that no screen contradicts
// another: one handle, one record, and a game count that is that record's sum
// (which is what Profile's "games" and Games' archive count both state). Their
// opponent in a bot game is BISHOP, level 3.
const fixtureHandle = "IRON BISHOP #7fq3"

var fixtureRecord = view.RecordLine{Wins: 7, Losses: 2, Draws: 1}

// fixtureGames is how many finished games the player has.
func fixtureGames() int { return fixtureRecord.Wins + fixtureRecord.Losses + fixtureRecord.Draws }

// shell builds the dashboard chrome every Play/Games/Profile/Help fixture
// shares: the four numbered tabs with one active, the band's handle and record,
// and the keys at the foot.
func shell(active view.Screen, handle string, focused focus.State, hints []component.KeyHint) view.ShellView {
	tabs := []component.Tab{
		{ID: "tabs.play", Label: "PLAY", Key: "1", Active: active == view.ScreenPlay || active == view.ScreenSetup},
		{ID: "tabs.games", Label: "GAMES", Key: "2", Active: active == view.ScreenGames},
		{ID: "tabs.profile", Label: "PROFILE", Key: "3", Active: active == view.ScreenProfile},
		{ID: "tabs.help", Label: "HELP", Key: "?", Active: active == view.ScreenHelp},
	}
	return view.ShellView{
		Handle: handle, Version: "1.0.0", Record: fixtureRecord,
		Tabs: tabs, Focus: focused, Hints: hints,
	}
}

func dashboardHints() []component.KeyHint {
	return []component.KeyHint{
		{Key: "tab", Label: "next region"}, {Key: "enter", Label: "select"},
		{Key: "?", Label: "help"}, {Key: "q", Label: "leave"},
	}
}

// playHints are the keys of the Play tab as the model builds them, with enter
// named for what the focused card does.
func playHints(enter string) []component.KeyHint {
	return []component.KeyHint{
		{Key: "↑↓", Label: "move"}, {Key: "enter", Label: enter},
		{Key: "1-3", Label: "tabs"}, {Key: "?", Label: "help"}, {Key: "q", Label: "leave"},
	}
}

// --- Play -------------------------------------------------------------

// gameFEN is the position the Resume thumbnails show: a Ruy Lopez, move 15.
const gameFEN = "r2qrbk1/1bpn1p1p/p2p1np1/1p2p3/3PP3/2P2NNP/PPB2PP1/R1BQR1K1 w - - 0 15"

// fenBoard reads the piece placement of a FEN into a view board (a1 = 0). The
// gallery cannot import the engine, so this is the one tiny parser it needs.
func fenBoard(fen string) (b [64]view.Piece) {
	pieces := map[byte]view.Piece{
		'K': view.WhiteKing, 'Q': view.WhiteQueen, 'R': view.WhiteRook, 'B': view.WhiteBishop, 'N': view.WhiteKnight, 'P': view.WhitePawn,
		'k': view.BlackKing, 'q': view.BlackQueen, 'r': view.BlackRook, 'b': view.BlackBishop, 'n': view.BlackKnight, 'p': view.BlackPawn,
	}
	rank, file := 7, 0
	for i := 0; i < len(fen) && fen[i] != ' '; i++ {
		switch c := fen[i]; {
		case c == '/':
			rank, file = rank-1, 0
		case c >= '1' && c <= '8':
			file += int(c - '0')
		default:
			b[rank*8+file] = pieces[c]
			file++
		}
	}
	return b
}

func freshPlay() view.PlayView {
	tokens := make([]view.BotToken, len(botLevels))
	for i, lv := range botLevels {
		tokens[i] = view.BotToken{
			ID: focus.ID(fmt.Sprintf("content.bot.%d", lv.id)), Piece: lv.piece, Name: strings.ToUpper(lv.name),
			Persona: strings.ToUpper(lv.persona), Level: lv.id, LevelName: strings.ToLower(lv.name), Blurb: lv.blurb,
		}
	}
	return view.PlayView{
		Shell: shell(view.ScreenPlay, fixtureHandle,
			focus.State{Region: focus.RegionContent, Item: "content.playbot"}, playHints("new game")),
		PlayBot: component.Control{
			ID: "content.playbot", Title: "PLAY A BOT",
			Description: "Four bots, five time controls, a real clock.",
		},
		Bots: tokens,
		Multi: component.Control{
			ID: "content.multiplayer", Title: "MULTIPLAYER",
			Description: "Quick match, challenges and friend codes.",
			Locked:      true,
		},
	}
}

func resumeYourMovePlay() view.PlayView {
	v := freshPlay()
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.resume"}
	v.Shell.Hints = playHints("resume")
	v.Resume = &view.ResumeCard{
		Opponent: "BISHOP", Detail: "bot · level 3 · normal", TimeControl: "3+2 blitz",
		Move: 15, Colour: "white", ClockMs: 107200, YourMove: true, Board: fenBoard(gameFEN),
	}
	return v
}

func resumeLowClockPlay() view.PlayView {
	v := resumeYourMovePlay()
	v.Shell.Handle = longCopyHandle
	v.Resume.ClockMs = 9400
	v.Resume.Move = 27
	return v
}

func resumeTheirMovePlay() view.PlayView {
	v := resumeYourMovePlay()
	v.Resume.Opponent, v.Resume.Detail = "QUEEN", "bot · level 4 · hard"
	v.Resume.TimeControl, v.Resume.Move, v.Resume.ClockMs = "10+0 rapid", 14, 452000
	v.Resume.Colour, v.Resume.Flipped, v.Resume.YourMove = "black", true, false
	return v
}

func resumeUntimedPlay() view.PlayView {
	v := resumeYourMovePlay()
	v.Resume.TimeControl, v.Resume.Untimed = "untimed", true
	return v
}

func lockedPlay() view.PlayView {
	v := freshPlay()
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.multiplayer"}
	return v
}

func botTokenPlay() view.PlayView {
	v := freshPlay()
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.bot.3"}
	v.Shell.Hints = playHints("new game vs bishop")
	return v
}

func longCopyPlay() view.PlayView {
	v := resumeYourMovePlay()
	v.Shell.Handle = longCopyHandle
	v.Resume.Opponent = "THUNDEROUS KNIGHT #9dm1"
	v.Resume.Detail = "bot · level 3 · normal · a very long opponent description"
	v.Resume.TimeControl = "10+0 rapid with a very long label"
	v.Multi.Description = strings.Repeat("Quick match, create a challenge, or accept a friend code. ", 3)
	return v
}

// --- Games --------------------------------------------------------------

func freshGames() view.GamesView {
	// A player with no finished games has an empty record in the band too.
	sh := shell(view.ScreenGames, fixtureHandle,
		focus.State{Region: focus.RegionContent, Item: "content.archive"}, dashboardHints())
	sh.Record = view.RecordLine{}
	return view.GamesView{
		Shell: sh,
		Archive: component.Control{
			ID: "content.archive", Title: "ARCHIVE", Focused: true,
			Description: "Every game is kept move by move. Browsing them arrives in a future release.",
		},
		Watch: component.Control{
			ID: "content.watch", Title: "WATCH LIVE", Locked: true,
			Description: "Spectate other players' live games.",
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
	v.Shell.Record = fixtureRecord
	v.Finished = fixtureGames()
	return v
}

// --- Profile --------------------------------------------------------------

// profileChoices lists a group's options with ids shaped like the live model's.
// Which one is chosen is not the fixture's to say: renderScreen marks the ones
// the appearance being rendered with has chosen, so a scenario that renders the
// Tournament board shows Tournament chosen with no second place to keep right.
func profileChoices(group string, names []string) []view.AppearanceChoice {
	out := make([]view.AppearanceChoice, len(names))
	for i, name := range names {
		out[i] = view.AppearanceChoice{ID: focus.ID("profile." + group + "." + name), Name: name}
	}
	return out
}

// chosenFor marks what a has chosen in v's groups and switches.
func chosenFor(v view.ProfileView, a theme.Appearance) view.ProfileView {
	mark := func(in []view.AppearanceChoice, chosen string) []view.AppearanceChoice {
		out := make([]view.AppearanceChoice, len(in))
		for i, c := range in {
			c.Chosen = c.Name == chosen
			out[i] = c
		}
		return out
	}
	v.Boards = mark(v.Boards, a.Board.Name)
	v.Pieces = mark(v.Pieces, a.Pieces.String())
	v.Sizes = mark(v.Sizes, a.Size.String())
	v.Labels.On = a.Labels
	v.Plain.On = a.Plain()
	return v
}

// profileFocus is a Profile fixture with focus on one control.
func profileFocus(id string) view.ProfileView {
	v := baseProfile()
	region := focus.Region("profile.board")
	switch {
	case strings.HasPrefix(id, "profile.pieces."), id == "profile.labels":
		region = "profile.pieces"
	case strings.HasPrefix(id, "profile.size."):
		region = "profile.size"
	case id == "profile.plain":
		region = "profile.access"
	}
	v.Shell.Focus = focus.State{Region: region, Item: focus.ID(id)}
	return v
}

func baseProfile() view.ProfileView {
	v := view.ProfileView{
		Shell: shell(view.ScreenProfile, fixtureHandle,
			focus.State{Region: "profile.board", Item: "profile.board.walnut"}, profileHints()),
		Handle: fixtureHandle,
		Since:  "Nov 2026",
		Stats: []view.StatLine{
			{Label: "games", Value: strconv.Itoa(fixtureGames())},
			{Label: "favourite", Value: "3+2 blitz"},
			{Label: "longest game", Value: "31 moves"},
		},
		Boards: profileChoices("board", theme.PaletteNames()),
		Pieces: profileChoices("pieces", theme.PieceStyleNames()),
		Sizes:  profileChoices("size", theme.BoardSizeNames()),
		Labels: view.ProfileToggle{ID: "profile.labels"},
		Plain:  view.ProfileToggle{ID: "profile.plain"},
	}
	// The band and the page draw one record: the 10 games the facts count are the
	// 7, 2 and 1 here.
	v.Shell.Record = view.RecordLine{Wins: 7, Losses: 2, Draws: 1}
	return v
}

// profileHints is the footer of the Profile page.
func profileHints() []component.KeyHint {
	return []component.KeyHint{
		{Key: "tab", Label: "next section"}, {Key: "arrows", Label: "move"}, {Key: "enter", Label: "choose"},
		{Key: "1-3", Label: "tabs"}, {Key: "?", Label: "help"}, {Key: "q", Label: "leave"},
	}
}

func populatedProfile() view.ProfileView { return baseProfile() }

func longCopyProfile() view.ProfileView {
	v := baseProfile()
	v.Shell.Handle = longCopyHandle
	v.Handle = longCopyHandle
	v.Stats = []view.StatLine{
		{Label: "games", Value: strconv.Itoa(fixtureGames())},
		{Label: "favourite", Value: "30s+0 ultra-extremely-long-bullet"},
		{Label: "longest game", Value: "312 moves"},
	}
	return v
}

func saveFailedProfile() view.ProfileView {
	v := baseProfile()
	v.SaveFailed = true
	return v
}

// bigRecordProfile is a record of three counts too wide to draw as big digits
// side by side in the identity column.
func bigRecordProfile() view.ProfileView {
	v := baseProfile()
	v.Shell.Record = view.RecordLine{Wins: 128, Losses: 1204, Draws: 31}
	v.Stats[0].Value = "1363"
	return v
}

// --- Help --------------------------------------------------------------

func baseHelp() view.HelpView {
	return view.HelpView{
		Shell: shell(view.ScreenHelp, fixtureHandle,
			focus.State{Region: focus.RegionFooter, Item: "footer.disconnect"}, dashboardHints()),
		Groups: []view.HelpGroup{
			{Title: "DASHBOARD", Keys: []component.KeyHint{
				{Key: "1 2 3", Label: "Play, Games, Profile"},
				{Key: "?", Label: "Help; esc goes back"},
				{Key: "tab", Label: "next section"},
				{Key: "shift+tab", Label: "previous section"},
				{Key: "arrows", Label: "move; on tabs, change tab"},
				{Key: "enter", Label: "choose the focused card"},
				{Key: "mouse", Label: "click any card or tab"},
				{Key: "esc", Label: "close a dialog, go back"},
				{Key: "q", Label: "leave GAMBIT"},
			}},
			{Title: "GAMEPLAY", Keys: []component.KeyHint{
				{Key: "arrows", Label: "move the cursor"},
				{Key: "enter", Label: "pick up, then put down"},
				{Key: "mouse", Label: "click a piece, then where"},
				{Key: "/", Label: "type a move: e4, Nf3, O-O"},
				{Key: "f", Label: "flip the board"},
				{Key: "d", Label: "offer a draw"},
				{Key: "y n", Label: "answer a draw offer"},
				{Key: "r", Label: "resign"},
				{Key: "esc", Label: "back to Play (clock runs)"},
				{Key: "q", Label: "leave GAMBIT"},
			}},
		},
		Version: "1.0.0", Build: "RELEASE", RTT: "Terminal RTT: 14 ms",
		ReleaseNotes: "github.com/MyNameIs-Nigel/ssh-chess/releases",
		Disconnect: component.Control{
			ID: "footer.disconnect", Title: "DISCONNECT",
			Description: "end this session, back to the arcade lobby",
			Shortcut:    "q", Variant: component.Danger, Focused: true,
		},
	}
}

func longCopyHelp() view.HelpView {
	v := baseHelp()
	v.Shell.Handle = longCopyHandle
	v.Version, v.Build = "dev", "DEV BUILD"
	v.RTT = "Terminal RTT: unavailable"
	v.Groups[1].Keys[3].Label = strings.Repeat("a label that keeps going well past its column ", 3)
	return v
}

// --- Setup and Result: built directly by the scenario manifest ------------

// botLevels mirrors data/botlevels.toml, which main_test.go checks it against:
// level id (the stable content id, never a slice index), the level's name, the
// persona's name and piece, and the blurb under it.
var botLevels = []struct {
	id                   int
	name, persona, blurb string
	piece                view.PieceType
}{
	{1, "Low", "Pawn", "Blunders often. A gentle first game.", view.Pawn},
	{2, "Easy", "Knight", "Spots free material and takes it.", view.Knight},
	{3, "Normal", "Bishop", "Thinks a few moves ahead. A fair fight.", view.Bishop},
	{4, "Hard", "Queen", "Calculates deep and punishes loose pieces.", view.Queen},
}

// setupTimeControls mirrors data/timecontrols.toml: id, the clock as players
// write it and the word under it.
var setupTimeControls = []struct{ id, value, kind string }{
	{"bullet-1-0", "1+0", "bullet"},
	{"blitz-3-2", "3+2", "blitz"},
	{"blitz-5-3", "5+3", "blitz"},
	{"rapid-10-0", "10+0", "rapid"},
	{"untimed", "", "untimed"},
}

// setupHints are the keys of the setup page.
func setupHints() []component.KeyHint {
	return []component.KeyHint{
		{Key: "tab", Label: "next section"}, {Key: "↑↓←→", Label: "move"}, {Key: "enter", Label: "choose"},
		{Key: "esc", Label: "back"}, {Key: "?", Label: "help"},
	}
}

// setupScenario builds the new-game page with BISHOP, 3+2 and WHITE chosen and
// focus on focusedID: "setup.opponent.3", "setup.time.blitz-3-2",
// "setup.colour.white" or "setup.start".
func setupScenario(focusedID string) view.SetupView {
	opponents := make([]view.OpponentChoice, len(botLevels))
	for i, lv := range botLevels {
		opponents[i] = view.OpponentChoice{
			ID: focus.ID(fmt.Sprintf("setup.opponent.%d", lv.id)), Piece: lv.piece,
			Name: strings.ToUpper(lv.persona), Level: lv.id, LevelName: strings.ToLower(lv.name),
			Blurb: lv.blurb, Chosen: lv.id == 3,
		}
	}
	times := make([]view.TimeChoice, len(setupTimeControls))
	for i, tc := range setupTimeControls {
		times[i] = view.TimeChoice{ID: focus.ID("setup.time." + tc.id), Value: tc.value, Kind: tc.kind, Chosen: tc.id == "blitz-3-2"}
	}
	colours := []view.ColourChoice{
		{ID: "setup.colour.white", Label: "WHITE", Side: view.SideWhite, Chosen: true},
		{ID: "setup.colour.black", Label: "BLACK", Side: view.SideBlack},
		{ID: "setup.colour.random", Label: "RANDOM", Side: view.SideRandom},
	}
	f := focus.State{Region: focus.RegionContent, Item: focus.ID(focusedID)}
	return view.SetupView{
		Shell:     shell(view.ScreenSetup, fixtureHandle, f, setupHints()),
		Opponents: opponents, Times: times, Colours: colours,
		Summary: view.SetupSummary{
			Line:   "Normal bot · 3+2 blitz · you play white",
			Detail: "About 9 minutes. Unrated; nothing to lose.",
		},
		Start: component.Control{ID: "setup.start", Title: "START GAME"},
	}
}

// resultHints are the keys of the result screen, as the model builds them.
func resultHints() []component.KeyHint {
	return []component.KeyHint{
		{Key: "↑↓", Label: "choose"}, {Key: "enter", Label: "select"}, {Key: "r", Label: "rematch"},
		{Key: "n", Label: "new game"}, {Key: "esc", Label: "play"}, {Key: "?", Label: "help"},
	}
}

// resultActions are the three cards under a result, with REMATCH focused.
func resultActions() []component.Control {
	return []component.Control{
		{ID: "result.rematch", Title: "REMATCH", Description: "colours swapped, same bot and clock", Shortcut: "r", Variant: component.Primary, Focused: true},
		{ID: "result.new", Title: "NEW GAME", Description: "pick another bot, or another clock", Shortcut: "n"},
		{ID: "result.dashboard", Title: "BACK TO PLAY", Shortcut: "esc"},
	}
}

// resultScenario builds the game-over screen for how a game can end: "win" and
// "loss" by checkmate, "draw" by stalemate, "resigned" (a loss), "time" (a win
// on the clock) and "agreed" (an untimed draw). A result only needs a plausible
// finished board, not a position that is itself the fixture of record.
func resultScenario(kind string) view.ResultView {
	b := mateBoard()
	b.Status, b.Detail, b.Hints = "", "", nil
	v := view.ResultView{
		Board: b, Outcome: view.OutcomeWin, Headline: "CHECKMATE",
		Verdict: "You win with white in 31 moves.", Detail: "Qxf7# was checkmate.",
		Opponent: "Bishop · level 3", TimeControl: "3+2 blitz", YourMs: 42600, TheirMs: 118100,
		Record: fixtureRecord,
		Saved:  true, Actions: resultActions(), Hints: resultHints(),
	}
	switch kind {
	case "loss":
		v.Board.CheckAt, v.Board.LastFrom, v.Board.LastTo = at("e1"), at("c5"), at("b4")
		v.Board.White.ClockMs, v.Board.Black.ClockMs = 31200, 8400
		v.Outcome, v.Verdict, v.Detail = view.OutcomeLoss, "You lose with white in 40 moves.", "Bb4# was checkmate."
		v.YourMs, v.TheirMs = 31200, 8400
	case "draw":
		b := defaultBoard()
		b.Status, b.Detail, b.Hints = "", "", nil
		b.Selected, b.LegalTo, b.Cursor, b.CheckAt = -1, nil, -1, -1
		v.Board = b
		v.Outcome, v.Headline = view.OutcomeDraw, "STALEMATE"
		v.Verdict, v.Detail = "Drawn with white in 24 moves.", "No legal move, and no check."
		v.YourMs, v.TheirMs = 298000, 192000
	case "resigned":
		v.Board.CheckAt = -1
		v.Outcome, v.Headline = view.OutcomeLoss, "RESIGNED"
		v.Verdict, v.Detail = "You lose with white in 17 moves.", "You resigned."
	case "time":
		v.Board.CheckAt = -1
		v.Headline = "TIME"
		v.Verdict, v.Detail = "You win with white in 22 moves.", "Bishop's clock ran out."
		v.YourMs, v.TheirMs = 74000, 0
	case "agreed":
		v.Board.CheckAt = -1
		v.Outcome, v.Headline = view.OutcomeDraw, "DRAW"
		v.Verdict, v.Detail = "Drawn with white in 24 moves.", "Both sides agreed to a draw."
		v.TimeControl, v.Untimed = "untimed", true
	}
	return v
}

// --- Dialogs --------------------------------------------------------------

// dialogKinds is every -dialog value besides "none". "draw" is deliberately
// absent: redesign/05 replaces the old modal draw-response overlay with an
// inline warning/action strip on the board itself (see the "draw-offer"
// board fixture and the "board.draw.accept"/"board.draw.decline" hitboxes
// registerBoardHitboxes' caller adds), so there is no modal DialogView left
// to preview for it.
var dialogKinds = []string{
	"gameplay-help", "resign", "promotion", "locked", "archive", "error", "disconnect",
}

// dialogViewFor builds the DialogView for one -dialog kind, as the live model
// builds it.
func dialogViewFor(kind string) (view.DialogView, bool) {
	closeBtn := []component.Control{{ID: "dialog.close", Title: "CLOSE", Shortcut: "esc", Focused: true}}
	switch kind {
	case "gameplay-help":
		return view.DialogView{
			Title: "GAMEPLAY HELP", Variant: component.Ordinary,
			Body: "Terminal RTT: 14 ms",
			Keys: []component.KeyHint{
				{Key: "arrows", Label: "move the cursor"},
				{Key: "enter", Label: "pick up, then put down"},
				{Key: "mouse", Label: "click a piece, then where"},
				{Key: "/", Label: "type a move: e4, Nf3, O-O"},
				{Key: "f", Label: "flip the board"},
				{Key: "d", Label: "offer a draw"},
				{Key: "y n", Label: "answer a draw offer"},
				{Key: "r", Label: "resign"},
				{Key: "esc", Label: "back to Play (clock runs)"},
				{Key: "q", Label: "leave GAMBIT"},
			},
			Actions: closeBtn,
		}, true
	case "resign":
		return view.DialogView{
			Title: "RESIGN?", Variant: component.Danger,
			Body: "Your opponent will win. This cannot be undone.",
			Actions: []component.Control{
				{ID: "dialog.cancel", Title: "CANCEL", Shortcut: "esc", Focused: true},
				{ID: "dialog.resign", Title: "RESIGN", Shortcut: "y", Variant: component.Danger},
			},
		}, true
	case "promotion":
		return view.DialogView{
			Title: "PROMOTE PAWN", Variant: component.Ordinary,
			Body: "Choose a piece.",
			Actions: []component.Control{
				{ID: "dialog.queen", Title: "QUEEN", Shortcut: "q", Variant: component.Primary, Focused: true},
				{ID: "dialog.rook", Title: "ROOK", Shortcut: "r"},
				{ID: "dialog.bishop", Title: "BISHOP", Shortcut: "b"},
				{ID: "dialog.knight", Title: "KNIGHT", Shortcut: "n"},
			},
			Pieces: view.PromotionPieces(view.White), ActionHeight: view.PromotionActionHeight,
		}, true
	case "locked":
		return view.DialogView{
			Title: "MULTIPLAYER", Badge: "IN BETA", Variant: component.Warning,
			Body: "Multiplayer arrives in a future release: a quick match against the next player, " +
				"challenges, and friend codes. Today there are the bots.",
			Actions: closeBtn,
		}, true
	case "archive":
		return view.DialogView{
			Title: "ARCHIVE", Variant: component.Ordinary,
			Body:    "23 finished games, kept move by move. Browsing them and exporting PGN arrive in a future release.",
			Actions: closeBtn,
		}, true
	case "error":
		return view.DialogView{
			Title: "PROBLEM", Variant: component.Danger,
			Body:    "Something went wrong. Your game state has not changed.",
			Actions: closeBtn,
		}, true
	case "disconnect":
		return view.DialogView{
			Title: "DISCONNECT?", Variant: component.Danger,
			Body: "Disconnect? This game and its clock will continue. You can resume with the same SSH key.",
			Actions: []component.Control{
				{ID: "dialog.cancel", Title: "CANCEL", Shortcut: "esc", Focused: true},
				{ID: "dialog.disconnect", Title: "DISCONNECT", Shortcut: "y", Variant: component.Danger},
			},
		}, true
	}
	return view.DialogView{}, false
}
