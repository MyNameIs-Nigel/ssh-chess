package view

import (
	"fmt"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Screen names one first-class redesigned screen. The string values are the
// gallery's -screen flag, so they are stable.
//
// This replaces the Phase 1/2 six-screen enum (title/lobby/board/result/
// archive/profile) that used to live here. Title and Lobby have no
// redesigned equivalent — direct entry lands on Play — and Archive is
// folded into Games alongside Watch. internal/tui (the live Bubble Tea
// model) never used this type or Render below; it calls the typed Render*
// functions directly, which is what lets this enum change shape freely.
// game.go built the old TitleView/LobbyView/LegacyProfileView by hand
// through phase2/05 and redesign/04; redesign/05 moved Setup and Result onto
// SetupView/ResultView, so only ArchiveView (Phase 3/04's still-unbuilt
// archive table) and TitleView remain unused by the live model today.
type Screen string

// The seven first-class screens, and the piece sheet.
const (
	ScreenPlay    Screen = "play"
	ScreenGames   Screen = "games"
	ScreenProfile Screen = "profile"
	ScreenHelp    Screen = "help"
	ScreenSetup   Screen = "setup"
	ScreenBoard   Screen = "board"
	ScreenResult  Screen = "result"
	// ScreenSprites is a reference sheet of every piece and square state, for
	// reviewing the pixel art rather than for playing.
	ScreenSprites Screen = "sprites"
)

// Screens lists every screen in display order.
func Screens() []Screen {
	return []Screen{ScreenPlay, ScreenGames, ScreenProfile, ScreenHelp, ScreenSetup, ScreenBoard, ScreenResult, ScreenSprites}
}

// Description is the one-line summary `chess-gallery -list` prints.
func (s Screen) Description() string {
	switch s {
	case ScreenPlay:
		return "Resume, Play a Bot and Multiplayer — the landing tab"
	case ScreenGames:
		return "Archive and Watch Live, with honest availability"
	case ScreenProfile:
		return "Identity, record and the Appearance controls"
	case ScreenHelp:
		return "Navigation, gameplay input, version and Disconnect"
	case ScreenSetup:
		return "Opponent, time control and colour, boxed and summarised"
	case ScreenBoard:
		return "The flagship: board, clocks, move list, status"
	case ScreenResult:
		return "Game over — headline, final position, boxed actions"
	case ScreenSprites:
		return "Every piece and every square state, as the board draws them"
	}
	return ""
}

// Render dispatches to the renderer for one first-class screen. It is the
// gallery's entry point; the live TUI calls the typed functions directly.
//
// A mismatched view struct is an error rather than a panic: the gallery is a
// developer tool and a clear message beats a stack trace.
func Render(screen Screen, v any, a theme.Appearance, w, h int, reg ...*hitbox.Registry) (string, error) {
	switch screen {
	case ScreenPlay:
		pv, ok := v.(PlayView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a PlayView, got %T", screen, v)
		}
		return RenderPlay(pv, a, w, h, reg...), nil
	case ScreenGames:
		gv, ok := v.(GamesView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a GamesView, got %T", screen, v)
		}
		return RenderGames(gv, a, w, h, reg...), nil
	case ScreenProfile:
		pv, ok := v.(ProfileView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a ProfileView, got %T", screen, v)
		}
		return RenderProfile(pv, a, w, h, reg...), nil
	case ScreenHelp:
		hv, ok := v.(HelpView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a HelpView, got %T", screen, v)
		}
		return RenderHelp(hv, a, w, h, reg...), nil
	case ScreenSetup:
		sv, ok := v.(SetupView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a SetupView, got %T", screen, v)
		}
		return RenderSetup(sv, a, w, h, reg...), nil
	case ScreenBoard:
		bv, ok := v.(BoardView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a BoardView, got %T", screen, v)
		}
		return RenderBoard(bv, a, w, h, reg...), nil
	case ScreenResult:
		rv, ok := v.(ResultView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a ResultView, got %T", screen, v)
		}
		return RenderResult(rv, a, w, h, reg...), nil
	case ScreenSprites:
		sv, ok := v.(SpriteSheetView)
		if !ok {
			return "", fmt.Errorf("screen %q needs a SpriteSheetView, got %T", screen, v)
		}
		return RenderSpriteSheet(sv, a, w, h, reg...), nil
	}
	return "", fmt.Errorf("unknown screen %q", screen)
}

// ShellView is the dashboard chrome shared by Play, Games, Profile and Help:
// the identity header, the tab strip and the context bar. Board and Result
// have no ShellView — 00-ux-vision "the board owns game time" — so those two
// screens' view structs do not embed one.
type ShellView struct {
	Handle  string
	Version string

	Tabs []component.Tab
	// Focus is the single focused item across the whole dashboard: which
	// region (tabs vs content vs footer) and which semantic id within it.
	// Tab.Active/Tab.Focused on each entry in Tabs already carries the
	// per-tab redundant markers redesign/01 requires; Focus is what the
	// page body consults to know whether one of ITS controls (not a tab)
	// currently has focus.
	Focus focus.State
	Hints []component.KeyHint
}

// PlayView is the landing tab: an optional Resume plus Play a Bot and
// Multiplayer.
type PlayView struct {
	Shell ShellView
	// Resume is nil when there is no unfinished game — the honest empty
	// state is simply not showing the card, per 00-ux-vision "Resume —
	// conditional, full-width and highest priority."
	Resume  *ResumeCard
	PlayBot component.Control
	Multi   component.Control
}

// GamesView is the Games tab: Archive and Watch Live, both honest about
// their current availability rather than fabricating counts.
type GamesView struct {
	Shell   ShellView
	Archive component.Control
	Watch   component.Control
}

// AppearanceChoice is one selectable option within an Appearance group
// (a chrome theme, a board theme or a size) on the Profile page.
type AppearanceChoice struct {
	ID      focus.ID
	Label   string
	Chosen  bool
	Focused bool
}

// ProfileView is the Profile tab: identity, record/stats and the three
// independent Appearance groups, each reporting requested vs. effective
// value — redesign/06 owns the real fit formula that can make Size's two
// differ, but the Profile screen must already be able to show that state.
type ProfileView struct {
	Shell  ShellView
	Handle string
	Since  string
	Record RecordLine
	Stats  []StatLine

	Chrome []AppearanceChoice
	Board  []AppearanceChoice
	Size   []AppearanceChoice

	RequestedSize string
	EffectiveSize string
	// SizeNote explains a downshift, e.g. "stepped down — terminal too
	// narrow for LARGE". Empty when the effective size matches the request.
	SizeNote string
}

// HelpSection is one block of Help prose: a heading and its body lines,
// already wrapped by the caller's fixture data (the renderer only pads and
// truncates, it does not reflow prose across a heading boundary).
type HelpSection struct {
	Title string
	Lines []string
}

// HelpView is the Help tab: navigation and gameplay summaries, version/
// support data and a boxed Disconnect action.
type HelpView struct {
	Shell    ShellView
	Sections []HelpSection
	Version  string

	// Support is "" when no canonical support destination exists yet — the
	// renderer says so rather than inventing an address (00-ux-vision "no
	// support address is invented").
	Support    string
	Disconnect component.Control
	// Offset is how many lines of the combined section body have already
	// scrolled past the top of the viewport, for content too long to fit.
	// The renderer shows a position indicator whenever the content does not
	// fit in one draw regardless of Offset — this only shifts which lines
	// are visible.
	Offset int
}

// SetupView is the match setup flow: four boxed summary fields — Opponent,
// Time, Colour and Start — each showing its current value and a
// plain-language description, per redesign/05. It has no ShellView — like
// Board and Result, Setup is a focused flow rather than a dashboard tab, so
// it carries no tab strip (00-ux-vision, "Gameplay surfaces").
//
// Opponent, TimeControl and Colour are the field boxes on the summary
// itself, not the full choice lists — Enter on one opens a chooser modal
// (view.DialogView, built from the same content by internal/tui) with every
// configured value as its own boxed choice. Redesign/03's earlier SetupView
// showed every choice directly on the summary; that shape is superseded by
// this one, which the doc's "four boxed fields... Enter always opens the
// chooser except on Start" requires.
type SetupView struct {
	Opponent    component.Control
	TimeControl component.Control
	Colour      component.Control
	Start       component.Control
}

// ResultView is the redesigned game-over screen: the final board, the
// outcome, the player's record and semantic boxed actions —
// result.rematch, result.archive and result.dashboard, per 00-ux-vision.
// redesign/05 rewired the live Bubble Tea model onto this type in place of
// the old menu-item-based one.
type ResultView struct {
	Board    BoardView
	Headline string
	Detail   string
	Record   RecordLine
	Actions  []component.Control
}

// DialogView is a modal — help, confirmation, promotion, a locked
// explanation, an error, or a setup chooser — composited over any suitable
// base screen. It is a thin, orthogonal wrapper around component.Dialog: the
// gallery's -dialog flag picks one of these and renders it on top of
// whatever -screen chose, rather than every base screen owning its own
// dialog fields.
//
// Columns is component.Dialog.Columns passed straight through: greater than
// 1 (and less than len(Actions)) lays Actions out as a grid — the setup
// choosers need this since six opponent levels do not read well as one row.
type DialogView struct {
	Title   string
	Body    string
	Variant component.Variant
	Actions []component.Control
	Columns int

	// Pieces gives an action a picture: Pieces[i] is the man drawn on
	// Actions[i], and Empty is none. ActionHeight is how tall the actions are
	// drawn, which must leave room for it (PromotionActionHeight does). Both are
	// for the promotion chooser; a dialog that sets neither is unchanged.
	Pieces       []Piece
	ActionHeight int
}

// PromotionActionHeight is the height of a promotion choice: its border, the
// title row, and the three rows of a sprite.
const PromotionActionHeight = 6

// PromotionPieces are the men a pawn may become, in the order the chooser lists
// them and in the promoting side's colour.
func PromotionPieces(side Color) []Piece {
	return []Piece{NewPiece(Queen, side), NewPiece(Rook, side), NewPiece(Bishop, side), NewPiece(Knight, side)}
}
