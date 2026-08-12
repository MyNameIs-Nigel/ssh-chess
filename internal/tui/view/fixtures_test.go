package view

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
)

// Fixtures shared by the tests in this package. cmd/chess-gallery has its
// own, richer set — these exist to exercise the renderers, not to look good.

func startingBoard() BoardView {
	v := NewBoardView()
	back := []PieceType{Rook, Knight, Bishop, Queen, King, Bishop, Knight, Rook}
	for f, pt := range back {
		v.Board[SquareIndex(f, 0)].Piece = NewPiece(pt, White)
		v.Board[SquareIndex(f, 1)].Piece = NewPiece(Pawn, White)
		v.Board[SquareIndex(f, 6)].Piece = NewPiece(Pawn, Black)
		v.Board[SquareIndex(f, 7)].Piece = NewPiece(pt, Black)
	}
	return v
}

// midgameBoard is the fixed position the golden files pin. It is deliberately
// asymmetric so a flip bug cannot hide, and it has material off on both sides
// so the capture trays render.
func midgameBoard() BoardView {
	v := NewBoardView()
	place := map[int]Piece{
		0: WhiteRook, 4: WhiteKing, 7: WhiteRook,
		8: WhitePawn, 9: WhitePawn, 10: WhitePawn, 13: WhitePawn, 15: WhitePawn,
		20: WhiteBishop, 21: WhiteKnight, 26: WhiteKnight, 28: WhitePawn,
		56: BlackRook, 60: BlackKing, 63: BlackRook,
		48: BlackPawn, 49: BlackPawn, 50: BlackPawn, 53: BlackPawn, 55: BlackPawn,
		36: BlackPawn, 42: BlackKnight, 44: BlackKnight, 58: BlackBishop,
	}
	for sq, p := range place {
		v.Board[sq].Piece = p
	}
	v.ToMove = White
	v.LastFrom = 12
	v.LastTo = 28
	v.TimeControl = "3+2 BLITZ"
	v.Status = "YOUR MOVE"
	v.Keybar = "arrows move · enter select · / type · ? help"
	v.Spectators = 2
	v.White = PlayerCard{
		Handle: "IRON BISHOP #7fq3", ClockMs: 9400, Active: true, Connected: true,
		Captured: []Piece{BlackPawn, BlackBishop},
	}
	v.Black = PlayerCard{
		Handle: "THUNDEROUS KNIGHT #9dm1", ClockMs: 298000, Connected: true,
		Captured: []Piece{WhitePawn, WhitePawn, WhiteKnight},
	}
	sans := [][2]string{
		{"e4", "e5"}, {"Nf3", "Nc6"}, {"Bb5", "a6"}, {"Ba4", "Nf6"},
		{"O-O", "Be7"}, {"Re1", "b5"}, {"Bb3", "d6"}, {"c3", "O-O"},
		{"h3", "Nb8"}, {"d4", "Nbd7"}, {"c4", "c6"}, {"cxb5", "axb5"},
	}
	for i, s := range sans {
		v.Moves = append(v.Moves, MovePair{Number: i + 1, White: s[0], Black: s[1]})
	}
	return v
}

// selectionBoard is the midgame with a piece picked up: a selection, its legal
// destinations, a last move and the cursor, so one render exercises the whole
// highlight precedence at once.
func selectionBoard() BoardView {
	v := midgameBoard()
	v.Selected = 21                  // Nb3
	v.LegalTo = []int{38, 27, 11, 4} // quiet moves, a capture and an occupied square
	v.Cursor = 38
	v.Status = "HOLDING — enter to drop, esc to cancel"
	return v
}

// checkBoard puts the black king in check with the cursor sitting on it, so
// the golden proves check outranks the cursor rather than the reverse.
func checkBoard() BoardView {
	v := midgameBoard()
	v.CheckAt = 60
	v.Cursor = 60
	v.ToMove = Black
	v.Status = "CHECK"
	v.White.Active = false
	v.Black.Active = true
	return v
}

// trayBoard has heavy material off on both sides, for the capture trays.
func trayBoard() BoardView {
	v := midgameBoard()
	v.White.Captured = []Piece{BlackPawn, BlackPawn, BlackPawn, BlackKnight, BlackBishop, BlackRook, BlackQueen}
	v.Black.Captured = []Piece{WhitePawn, WhitePawn, WhitePawn, WhitePawn, WhiteKnight, WhiteRook}
	return v
}

// boardVariants are the four board states the golden files pin, per
// docs/phase1/04.
func boardVariants() map[string]BoardView {
	return map[string]BoardView{
		"start":     startingBoard(),
		"selection": selectionBoard(),
		"check":     checkBoard(),
		"tray":      trayBoard(),
	}
}

// --- Legacy fixtures: LegacyResultView/LegacyProfileView plus the Phase
// 1/2 Title/Lobby/Archive screens, still built directly by internal/tui. ---

func titleFixture() TitleView {
	return TitleView{
		Version: "1.0.0",
		Channel: "alpha",
		Tagline: "Bots or humans. Real clocks.",
		Handle:  "IRON BISHOP #7fq3",
		Menu: []MenuItem{
			{Label: "PLAY", Hint: "pick an opponent"},
			{Label: "ARCHIVE", Hint: "your finished games"},
			{Label: "PROFILE", Hint: "handle and record"},
			{Label: "QUIT", Hint: "disconnect"},
		},
		Selected: 0,
	}
}

func lobbyFixture() LobbyView {
	return LobbyView{
		Handle: "IRON BISHOP #7fq3",
		Modes: []MenuItem{
			{Label: "PLAY A BOT", Hint: "six levels"},
			{Label: "MULTIPLAYER", Locked: true, LockNote: "arrives in beta"},
			{Label: "ARCHIVE", Hint: "past games"},
			{Label: "PROFILE", Hint: "your record"},
		},
		Selected: 0,
		Resume: &ResumeCard{
			Opponent: "ROOK", TimeControl: "3+2", Move: 14,
			ClockMs: 131000, YourMove: true,
		},
		Watchable: []WatchRow{
			{White: "STONE ROOK #2kp8", Black: "SWIFT PAWN #b41c", TimeControl: "3+2", Move: 21, Spectators: 2},
			{White: "GRIM KNIGHT #77aa", Black: "PALE QUEEN #0c3d", TimeControl: "10+0", Move: 8, Spectators: 1},
		},
	}
}

func archiveFixture() ArchiveView {
	return ArchiveView{
		Rows: []ArchiveRow{
			{ID: "#0142", Opponent: "BISHOP", TimeControl: "3+2", Result: "1-0", Termination: "checkmate", Moves: 31, Age: "2d ago"},
			{ID: "#0141", Opponent: "ROOK", TimeControl: "1+0", Result: "0-1", Termination: "time", Moves: 44, Age: "2d ago"},
			{ID: "#0140", Opponent: "KNIGHT", TimeControl: "10+0", Result: "1/2-1/2", Termination: "stalemate", Moves: 88, Age: "5d ago"},
			{ID: "#0139", Opponent: "PALE QUEEN #0c3d", TimeControl: "5+3", Result: "*", Termination: "abandoned", Moves: 12, Age: "1w ago"},
		},
		Selected: 0,
		Page:     1,
		Pages:    4,
		PGN: `[Event "GAMBIT"]
[Site "play.ssharcade.dev"]
[Date "2026.08.06"]
[White "IRON BISHOP #7fq3"]
[Black "BISHOP"]
[Result "1-0"]
[TimeControl "180+2"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O Be7 6. Re1 b5 7. Bb3 d6
8. c3 O-O 9. h3 Nb8 10. d4 Nbd7 11. c4 c6 12. cxb5 axb5 1-0`,
	}
}

func legacyProfileFixture() LegacyProfileView {
	return LegacyProfileView{
		Handle: "IRON BISHOP #7fq3",
		Record: RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Since:  "2026-06-14",
		Stats: []StatLine{
			{Label: "GAMES", Value: "23"},
			{Label: "FAVOURITE TIME CONTROL", Value: "3+2 BLITZ"},
			{Label: "LONGEST GAME", Value: "88 moves"},
			{Label: "FASTEST MATE", Value: "11 moves"},
			{Label: "TOTAL MOVES", Value: "1,204"},
		},
	}
}

func legacyResultFixture() LegacyResultView {
	b := midgameBoard()
	b.Status = ""
	b.CheckAt = 60
	return LegacyResultView{
		Board:    b,
		Headline: "CHECKMATE — YOU WIN",
		Detail:   "by checkmate on move 31",
		Record:   RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Actions: []MenuItem{
			{Label: "REMATCH", Hint: "same level, same clock"},
			{Label: "ARCHIVE", Hint: "review the game"},
			{Label: "LOBBY", Hint: "back to the menu"},
		},
		Selected: 0,
	}
}

// --- redesign/03 fixtures: the first-class Play/Games/Profile/Help/Setup
// and boxed-action Result screens. ---

func testShell(active Screen, focused focus.State) ShellView {
	return ShellView{
		Handle: "IRON BISHOP #7fq3", Version: "1.0.0", Channel: "alpha",
		Tabs: []component.Tab{
			{ID: "tabs.play", Label: "PLAY", Active: active == ScreenPlay},
			{ID: "tabs.games", Label: "GAMES", Active: active == ScreenGames},
			{ID: "tabs.profile", Label: "PROFILE", Active: active == ScreenProfile},
			{ID: "tabs.help", Label: "HELP", Active: active == ScreenHelp},
		},
		Focus: focused,
		Hints: []component.KeyHint{
			{Key: "tab", Label: "next region"}, {Key: "enter", Label: "select"}, {Key: "?", Label: "help"},
		},
	}
}

func playFixture() PlayView {
	return PlayView{
		Shell: testShell(ScreenPlay, focus.State{Region: focus.RegionContent, Item: "content.resume"}),
		Resume: &ResumeCard{
			Opponent: "THUNDEROUS KNIGHT #9dm1", TimeControl: "3+2 BLITZ",
			Move: 27, ClockMs: 9400, YourMove: true,
		},
		PlayBot: component.Control{
			ID: "content.playbot", Title: "PLAY A BOT",
			Description: "Six strengths and five time controls.",
		},
		Multi: component.Control{
			ID: "content.multiplayer", Title: "MULTIPLAYER",
			Description: "Queue or challenge a friend.", Locked: true, Meta: "arrives in beta",
		},
	}
}

func gamesFixture() GamesView {
	return GamesView{
		Shell: testShell(ScreenGames, focus.State{Region: focus.RegionContent, Item: "content.archive"}),
		Archive: component.Control{
			ID: "content.archive", Title: "ARCHIVE", Description: "23 finished games.", Focused: true,
		},
		Watch: component.Control{
			ID: "content.watch", Title: "WATCH LIVE", Description: "Spectate a live game.",
			Locked: true, Meta: "arrives in beta",
		},
	}
}

func profileFixture() ProfileView {
	return ProfileView{
		Shell:  testShell(ScreenProfile, focus.State{Region: focus.RegionContent, Item: "appearance.chrome.ivory"}),
		Handle: "IRON BISHOP #7fq3",
		Since:  "2026-06-14",
		Record: RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Stats: []StatLine{
			{Label: "GAMES", Value: "23"},
			{Label: "FAVOURITE TIME CONTROL", Value: "3+2 BLITZ"},
		},
		Chrome: []AppearanceChoice{
			{ID: "appearance.chrome.phosphor", Label: "PHOSPHOR"},
			{ID: "appearance.chrome.ivory", Label: "IVORY", Chosen: true, Focused: true},
			{ID: "appearance.chrome.brutalist", Label: "BRUTALIST"},
		},
		Board: []AppearanceChoice{
			{ID: "appearance.board.ivory", Label: "IVORY", Chosen: true},
			{ID: "appearance.board.parchment", Label: "PARCHMENT"},
		},
		Size: []AppearanceChoice{
			{ID: "appearance.size.auto", Label: "AUTO", Chosen: true},
			{ID: "appearance.size.large", Label: "LARGE"},
		},
		RequestedSize: "AUTO", EffectiveSize: "STANDARD",
	}
}

func helpFixture() HelpView {
	return HelpView{
		Shell: testShell(ScreenHelp, focus.State{Region: focus.RegionFooter, Item: "footer.disconnect"}),
		Sections: []HelpSection{
			{Title: "DASHBOARD NAVIGATION", Lines: []string{"tab moves between regions", "enter activates"}},
			{Title: "GAMEPLAY", Lines: []string{"arrows move the cursor", "type a move and press enter"}},
		},
		Version: "1.0.0", Channel: "alpha",
		Disconnect: component.Control{
			ID: "footer.disconnect", Title: "DISCONNECT", Variant: component.Danger, Focused: true,
		},
	}
}

func setupFixture() SetupView {
	return SetupView{
		Opponent: []SetupChoice{
			{ID: "setup.opponent.0", Title: "PAWN", Detail: "hangs pieces"},
			{ID: "setup.opponent.2", Title: "BISHOP", Detail: "has a plan", Chosen: true, Focused: true},
		},
		TimeControl: []SetupChoice{
			{ID: "setup.time.blitz", Title: "3+2 BLITZ", Chosen: true},
			{ID: "setup.time.rapid", Title: "10+0 RAPID"},
		},
		Colour: []SetupChoice{
			{ID: "setup.colour.white", Title: "WHITE", Chosen: true},
			{ID: "setup.colour.black", Title: "BLACK"},
		},
		Summary: "BISHOP · 3+2 BLITZ · WHITE",
		Start:   component.Control{ID: "setup.start", Title: "START"},
	}
}

func resultFixture() ResultView {
	b := midgameBoard()
	b.Status = ""
	b.CheckAt = 60
	return ResultView{
		Board:    b,
		Headline: "CHECKMATE — YOU WIN",
		Detail:   "by checkmate on move 31",
		Record:   RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Actions: []component.Control{
			{ID: "content.rematch", Title: "REMATCH", Variant: component.Primary, Focused: true},
			{ID: "content.review", Title: "REVIEW", Locked: true},
			{ID: "content.dashboard", Title: "DASHBOARD"},
		},
	}
}

// fixtureFor pairs each first-class screen with a view struct, for the
// table-driven tests that sweep every screen against every appearance.
func fixtureFor(s Screen) any {
	switch s {
	case ScreenPlay:
		return playFixture()
	case ScreenGames:
		return gamesFixture()
	case ScreenProfile:
		return profileFixture()
	case ScreenHelp:
		return helpFixture()
	case ScreenSetup:
		return setupFixture()
	case ScreenBoard:
		return midgameBoard()
	case ScreenResult:
		return resultFixture()
	}
	return nil
}

// zeroFor pairs each screen with its zero-valued view struct. Every renderer
// must survive one.
func zeroFor(s Screen) any {
	switch s {
	case ScreenPlay:
		return PlayView{}
	case ScreenGames:
		return GamesView{}
	case ScreenProfile:
		return ProfileView{}
	case ScreenHelp:
		return HelpView{}
	case ScreenSetup:
		return SetupView{}
	case ScreenBoard:
		return BoardView{}
	case ScreenResult:
		return ResultView{}
	}
	return nil
}
