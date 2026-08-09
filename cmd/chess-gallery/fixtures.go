package main

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Fixtures are built by hand, as literals.
//
// This file must not import internal/sim, internal/match, internal/store or
// internal/bot — three of which do not exist yet, which is exactly the point.
// The gallery proves the view layer stands on its own; a fixture that needed
// the engine to produce it would quietly undo that.
//
// Content is chosen to expose layout bugs rather than to look tidy: handles
// long enough to truncate, a move list long enough to elide, capture trays on
// both sides, and clocks in every state the formatter distinguishes.

type fixtureSet struct {
	name  string
	desc  string
	board func() view.BoardView

	// headline and detail drive the result screen for this position.
	headline string
	detail   string
}

func fixtures() []fixtureSet {
	return []fixtureSet{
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
	}
}

func fixtureByName(name string) (fixtureSet, bool) {
	for _, f := range fixtures() {
		if f.name == name {
			return f, true
		}
	}
	return fixtureSet{}, false
}

func fixtureNames() []string {
	out := make([]string, 0, 5)
	for _, f := range fixtures() {
		out = append(out, f.name)
	}
	return out
}

// viewFor pairs a screen with the right view struct for a fixture. The screens
// that do not depend on the position share one set of data across fixtures,
// because a fixture names a *position* — inventing five different profiles
// would be noise, not coverage.
func viewFor(s view.Screen, f fixtureSet) any {
	switch s {
	case view.ScreenTitle:
		return titleView()
	case view.ScreenLobby:
		return lobbyView()
	case view.ScreenBoard:
		return f.board()
	case view.ScreenResult:
		return resultView(f)
	case view.ScreenArchive:
		return archiveView()
	case view.ScreenProfile:
		return profileView()
	}
	return nil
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

func titleView() view.TitleView {
	return view.TitleView{
		Version: "1.0.0",
		Channel: "alpha",
		Tagline: "Bots or humans. Real clocks.",
		Handle:  "IRON BISHOP #7fq3",
		Menu: []view.MenuItem{
			{Label: "PLAY", Hint: "pick an opponent"},
			{Label: "ARCHIVE", Hint: "your finished games"},
			{Label: "PROFILE", Hint: "handle and record"},
			{Label: "QUIT", Hint: "disconnect"},
		},
	}
}

func lobbyView() view.LobbyView {
	return view.LobbyView{
		Handle: "IRON BISHOP #7fq3",
		Modes: []view.MenuItem{
			{Label: "PLAY A BOT", Hint: "six levels, PAWN to KING"},
			{Label: "MULTIPLAYER", Locked: true, LockNote: "arrives in beta"},
			{Label: "ARCHIVE", Hint: "your finished games"},
			{Label: "PROFILE", Hint: "handle and record"},
		},
		Resume: &view.ResumeCard{
			Opponent: "ROOK", TimeControl: "3+2", Move: 14,
			ClockMs: 131000, YourMove: true,
		},
		Watchable: []view.WatchRow{
			{White: "STONE ROOK #2kp8", Black: "SWIFT PAWN #b41c", TimeControl: "3+2", Move: 21, Spectators: 2},
			{White: "GRIM KNIGHT #77aa", Black: "PALE QUEEN #0c3d", TimeControl: "10+0", Move: 8, Spectators: 1},
		},
	}
}

func resultView(f fixtureSet) view.ResultView {
	b := f.board()
	b.Status = ""
	b.Keybar = ""
	return view.ResultView{
		Board:    b,
		Headline: f.headline,
		Detail:   f.detail,
		Record:   view.RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Actions: []view.MenuItem{
			{Label: "REMATCH", Hint: "same opponent, same clock"},
			{Label: "ARCHIVE", Hint: "review the game"},
			{Label: "LOBBY", Hint: "back to the menu"},
		},
	}
}

func archiveView() view.ArchiveView {
	return view.ArchiveView{
		Rows: []view.ArchiveRow{
			{ID: "#0142", Opponent: "BISHOP", TimeControl: "3+2", Result: "1-0", Termination: "checkmate", Moves: 31, Age: "2d ago"},
			{ID: "#0141", Opponent: "ROOK", TimeControl: "1+0", Result: "0-1", Termination: "time", Moves: 44, Age: "2d ago"},
			{ID: "#0140", Opponent: "KNIGHT", TimeControl: "10+0", Result: "1/2-1/2", Termination: "stalemate", Moves: 88, Age: "5d ago"},
			{ID: "#0139", Opponent: "PALE QUEEN #0c3d", TimeControl: "5+3", Result: "*", Termination: "abandoned", Moves: 12, Age: "1w ago"},
			{ID: "#0138", Opponent: "PAWN", TimeControl: "3+2", Result: "1-0", Termination: "resignation", Moves: 19, Age: "1w ago"},
		},
		Page:  1,
		Pages: 4,
		PGN: fmt.Sprintf(`[Event "GAMBIT"]
[Site "play.ssharcade.dev"]
[Date "2026.08.06"]
[White %q]
[Black %q]
[Result "1-0"]
[TimeControl "180+2"]

1. e4 e5 2. Nf3 Nc6 3. Bb5 a6 4. Ba4 Nf6 5. O-O Be7 6. Re1 b5 7. Bb3 d6
8. c3 O-O 9. h3 Nb8 10. d4 Nbd7 11. c4 c6 12. cxb5 axb5 13. Nc3 Bb7 1-0`,
			"IRON BISHOP #7fq3", "BISHOP"),
	}
}

func profileView() view.ProfileView {
	return view.ProfileView{
		Handle: "IRON BISHOP #7fq3",
		Record: view.RecordLine{Wins: 12, Losses: 8, Draws: 3},
		Since:  "2026-06-14",
		Stats: []view.StatLine{
			{Label: "GAMES", Value: "23"},
			{Label: "FAVOURITE TIME CONTROL", Value: "3+2 BLITZ"},
			{Label: "LONGEST GAME", Value: "88 moves"},
			{Label: "FASTEST MATE", Value: "11 moves"},
			{Label: "TOTAL MOVES", Value: "1,204"},
		},
	}
}
