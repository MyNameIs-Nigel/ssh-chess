// Package view is the seam between game state and pixels.
//
// Every screen is described by a plain struct of already-decided values, and
// every renderer is a pure function from one of those structs to a string.
// The package imports theme, hitbox and lipgloss — never bubbletea, never
// match, store, sim or server. That boundary is what lets cmd/chess-gallery
// render all thirty screen/theme combinations with no game running, and it is
// enforced by a test rather than by good intentions (see view_test.go).
//
// The structs are not scaffolding for the gallery: the live game fills the
// same ones from a real match (phase2/05). There is one renderer, used twice.
package view

import "github.com/mynameis-nigel/ssh-chess/internal/tui/component"

// Color is a side. It mirrors sim.Color (phase2/01) so no translation layer
// ever exists between the engine and the renderer.
type Color uint8

const (
	// White moves first.
	White Color = iota
	// Black moves second.
	Black
)

// String names the side for status lines and PGN tags.
func (c Color) String() string {
	if c == Black {
		return "BLACK"
	}
	return "WHITE"
}

// Opposite is the other side.
func (c Color) Opposite() Color {
	if c == Black {
		return White
	}
	return Black
}

// PieceType indexes theme.PieceSet: K Q R B N P.
type PieceType uint8

// Piece types, in theme.PieceSet order.
const (
	King PieceType = iota
	Queen
	Rook
	Bishop
	Knight
	Pawn
)

// Piece is one man on the board. The zero value is Empty, which is why this
// is an enum rather than a struct of type+colour — a zero-valued [64]Square
// is an empty board, not sixty-four white kings.
type Piece uint8

// The twelve men plus the empty square.
const (
	Empty Piece = iota
	WhiteKing
	WhiteQueen
	WhiteRook
	WhiteBishop
	WhiteKnight
	WhitePawn
	BlackKing
	BlackQueen
	BlackRook
	BlackBishop
	BlackKnight
	BlackPawn
)

// NewPiece builds a piece from a type and a colour.
func NewPiece(t PieceType, c Color) Piece {
	p := Piece(uint8(t) + 1)
	if c == Black {
		p += 6
	}
	return p
}

// IsEmpty reports whether the square holds nothing.
func (p Piece) IsEmpty() bool { return p == Empty }

// Color is the side owning the piece. Meaningless for Empty.
func (p Piece) Color() Color {
	if p >= BlackKing {
		return Black
	}
	return White
}

// Type indexes theme.PieceSet. Meaningless for Empty.
func (p Piece) Type() PieceType {
	if p == Empty {
		return King
	}
	return PieceType((uint8(p) - 1) % 6)
}

// Square is one cell of the board as the renderer sees it: what stands on it,
// and nothing else. Highlighting is derived from BoardView's index fields, so
// a square can never disagree with the state that caused it to light up.
type Square struct {
	Piece Piece
}

// MovePair is one numbered row of the move list. Black is empty when the
// game ended on White's move.
type MovePair struct {
	Number int
	White  string // SAN
	Black  string // SAN, "" when the game ended on White's move
}

// PlayerCard is one side's identity, clock and capture tray.
type PlayerCard struct {
	Handle    string // "IRON BISHOP #7fq3", or "ROOK · LEVEL 4"
	Role      string // the line under the handle: "you · white", "bot · black"
	ClockMs   int64
	Untimed   bool
	Active    bool // their clock is the one running
	Connected bool
	Captured  []Piece
}

// Tone is how loudly a status speaks. It is chosen by whoever knows what the
// status means; the renderer only knows how each tone looks, so it never has
// to read the words to decide a colour.
type Tone uint8

const (
	// ToneNeutral is a state that asks nothing of the player: waiting.
	ToneNeutral Tone = iota
	// ToneAccent is the player's own turn, the one thing to act on.
	ToneAccent
	// ToneGood is a win.
	ToneGood
	// ToneWarn is something to notice: a draw offer on the table.
	ToneWarn
	// ToneDanger is check, or a loss.
	ToneDanger
)

// MenuItem is one selectable row.
//
// Locked exists from Phase 1 because phase2/05 renders MULTIPLAYER as locked
// until the multiplayer rollout, and the gallery should show that state from day
// one rather than having it appear as a surprise later.
type MenuItem struct {
	Label    string
	Hint     string
	Locked   bool
	LockNote string
}

// BoardView is the flagship screen: the board itself plus everything around
// it. Square indices are a1 = 0 … h8 = 63 throughout; Flipped is presentation
// only and never changes what an index means.
type BoardView struct {
	Board       [64]Square
	Flipped     bool // Black at the bottom
	ToMove      Color
	Cursor      int   // -1 when the cursor is hidden
	Selected    int   // -1 when nothing is picked up
	LegalTo     []int // destinations for the selected piece
	LastFrom    int   // -1 when there is no previous move
	LastTo      int   // -1 when there is no previous move
	CheckAt     int   // king square in check, else -1
	Moves       []MovePair
	White       PlayerCard
	Black       PlayerCard
	TimeControl string
	Version     string // the build, "1.4.0", for the header band
	Spectators  int

	// Status is the chip under the board: "YOUR MOVE", "THINKING…", "DRAW
	// OFFERED". StatusTone says how it is drawn; Detail is the plain sentence
	// beside it ("Knight f3 selected · 4 moves, 1 capture"), and when it is
	// empty the board says what is under the cursor instead.
	Status     string
	StatusTone Tone
	Detail     string
	// Hints is the footer, most important first; the renderer keeps as many
	// as fit.
	Hints []component.KeyHint
}

// NewBoardView returns a BoardView with the "nothing here" sentinels already
// set to -1. Constructing one by hand with a bare literal leaves every index
// at 0, which means a cursor, a selection, a last move and a check all
// pointing at a1.
func NewBoardView() BoardView {
	return BoardView{
		Cursor:   -1,
		Selected: -1,
		LastFrom: -1,
		LastTo:   -1,
		CheckAt:  -1,
	}
}

// GameplayMode is the flagship board screen's presentation mode.
//
// Only Live and Result are wired to production behavior in redesign/06;
// Spectator and Playback exist as enum values Phase 3 wires to a real feed
// and archive replay respectively — 00-ux-vision "Gameplay surfaces" and
// this task's "Modes beyond live bot play". Gallery fixtures compose all
// four through the same RenderGameplay this package's production RenderBoard
// also calls, so nothing about the shared layout has to be reproduced when
// Phase 3 lands the other two.
type GameplayMode uint8

const (
	// ModeLive is an active player's own game: full square hitboxes,
	// running derived clocks, move/status actions.
	ModeLive GameplayMode = iota
	// ModeSpectator is read-only: no move input, both player cards, a
	// perspective indicator.
	ModeSpectator
	// ModePlayback is a read-only historical position with static recorded
	// times and no running clock.
	ModePlayback
	// ModeResult is the final position: no running clocks; result actions
	// (Rematch/Review/Dashboard) live outside this package.
	ModeResult
)

// String names the mode, lowercase.
func (m GameplayMode) String() string {
	switch m {
	case ModeSpectator:
		return "spectator"
	case ModePlayback:
		return "playback"
	case ModeResult:
		return "result"
	}
	return "live"
}

// interactive reports whether the mode accepts move input and registers
// square hitboxes for it. 00-ux-vision: "a spectator board must omit
// move-submit activation even if hover/future inspect boxes exist" — every
// non-live mode is read-only for this task, including Result, which has its
// own boxed actions (redesign/05) rather than board clicks.
func (m GameplayMode) interactive() bool { return m == ModeLive }

// GameplayView is the flagship board screen's complete view model: the
// board's own state plus the presentation mode the gameplay layout composes
// it under. BoardView alone remains sufficient for RenderBoard, the wired
// Live production entry point — GameplayView is what lets every mode share
// exactly that same composition (RenderGameplay) rather than each needing
// its own renderer.
type GameplayView struct {
	Board BoardView
	Mode  GameplayMode
}

// RecordLine is a win/loss/draw tally.
type RecordLine struct {
	Wins, Losses, Draws int
}

// ResumeCard advertises an unfinished game: on the Play page, and on the legacy
// lobby.
type ResumeCard struct {
	// Opponent is who the game is against, as a name ("BISHOP"), and Detail
	// the line that says what kind of opponent that is ("bot · level 3 ·
	// normal"). Detail is a chain of parts separated by " · ", and a narrow card
	// drops them from the end.
	Opponent, Detail string
	TimeControl      string
	Move             int
	// Colour is the side the player has, "white" or "black".
	Colour  string
	ClockMs int64
	Untimed bool
	// YourMove is whether the clock being shown is the one running.
	YourMove bool
	// Board is the position, a1 = 0, drawn as a thumbnail from the player's
	// side: Flipped when they are Black.
	Board   [64]Piece
	Flipped bool
	// Loading is a game the session has but whose position has not arrived: the
	// card says so and shows nothing it does not know.
	Loading bool
}

// WatchRow is one live game a player could spectate.
type WatchRow struct {
	White, Black string
	TimeControl  string
	Move         int
	Spectators   int
}

// ArchiveRow is one finished game.
type ArchiveRow struct {
	ID          string
	Opponent    string
	TimeControl string
	Result      string // "1-0", "0-1", "1/2-1/2", "*"
	Termination string // "checkmate", "resignation", "time", "abandoned"
	Moves       int
	Age         string // "2d ago"
}

// StatLine is one label/value pair on the profile screen.
type StatLine struct {
	Label, Value string
}

// TitleView is the splash a player lands on straight off the arcade bridge.
type TitleView struct {
	Version string

	Tagline string
	// Handle is who the arcade says you are. It is rendered from Phase 1
	// because seeing your own identity on the first screen is how a player
	// (and phase1/05's acceptance test) knows the bridge resolved it.
	Handle   string
	Menu     []MenuItem
	Selected int
}

// LobbyView is mode select, plus the resume card and what is watchable.
type LobbyView struct {
	Handle    string
	Modes     []MenuItem
	Selected  int
	Resume    *ResumeCard
	Watchable []WatchRow
}

// ArchiveView is the list of finished games with the selected row's PGN.
type ArchiveView struct {
	Rows        []ArchiveRow
	Selected    int
	Page, Pages int
	PGN         string
}

// LegacyProfileView is the Phase 1/2 profile screen: handle, record and
// stats, with no Appearance section. internal/tui still builds one of these
// directly, so it stays exactly as it was — redesign/03's Appearance-aware
// replacement is the new ProfileView in dashboard.go.
//
// Deliberately thin: GAMBIT is unrated (00-concept-and-scope.md), so there is
// no rating to show and inventing one would be filler.
type LegacyProfileView struct {
	Handle string
	Record RecordLine
	Stats  []StatLine
	Since  string
}
