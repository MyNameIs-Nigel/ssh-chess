// Package theme holds GAMBIT's visual tokens: colours, glyphs, border sets
// and the piece alphabet, bundled into five complete visual identities.
//
// The package imports lipgloss and nothing else from this repo. It knows
// nothing about chess rules, matches, or Bubble Tea — a theme is a bag of
// tokens plus the style constructors that apply them, which is what lets
// cmd/chess-gallery render every screen without a running game.
//
// redesign/02 splits the old monolithic Theme into two independent
// identities — ChromeTheme (application ground, panels, borders, semantic
// text) and BoardTheme (squares, pieces, board highlights) — composed for a
// render call into an Appearance. A player can combine, say, Parchment
// chrome with the Ivory board; the two registries share names but are
// otherwise unrelated, and selecting one never writes the other.
package theme

import (
	"sort"
	"strings"

	"charm.land/lipgloss/v2"
)

// Color is one palette entry: a hex string like "#3fe0ff", an ANSI index, or
// the empty string for "leave the terminal's own colour alone".
//
// The empty string is load-bearing rather than a fallback: lipgloss renders
// an unset colour as no SGR sequence at all, which is how the brutalist theme
// stays genuinely colourless instead of merely low-contrast.
type Color string

// SquareStyle selects how a board cell distinguishes light from dark.
type SquareStyle uint8

const (
	// SquareTinted gives every square a background colour. The default, and
	// the only one that looks like a chessboard at a glance.
	SquareTinted SquareStyle = iota
	// SquareDotted uses no backgrounds; a dot glyph marks empty dark squares.
	SquareDotted
	// SquareBracketed wraps dark squares in brackets, so light and dark stay
	// distinguishable with colour switched off entirely.
	SquareBracketed
)

// BorderSet is the box-drawing alphabet for one chrome theme.
type BorderSet struct {
	TL, TR, BL, BR, H, V string
	// TitleOpen and TitleClose decorate a panel title, e.g. "◆ " and "".
	TitleOpen, TitleClose string
}

// PieceSet is a board theme's piece alphabet, indexed K Q R B N P to match
// sim.PieceType (phase2/01).
//
// Solid glyphs are used for BOTH colours and distinguished by tint. The
// Unicode outline set (♔♕♖♗♘♙) and the solid set (♚♛♜♝♞♟) render at wildly
// different weights across terminal fonts, and on a dark ground the "white"
// outline pieces routinely read as the darker ones. Colour is the only cue
// that survives an arbitrary user's font.
type PieceSet struct {
	Solid  [6]string // "♚","♛","♜","♝","♞","♟"
	Letter [6]string // "K","Q","R","B","N","P" — ASCII themes; Black renders lowercase
	Empty  string    // "·" or "."
}

// ChromeTheme is application chrome: ground, panel, border, control and
// semantic text presentation. It owns the whole-frame ASCII-only
// compatibility promise.
type ChromeTheme struct {
	Name        string
	Description string // one line, shown by `chess-gallery -list`
	ASCIIOnly   bool   // no box drawing, no figurines, no colour beyond bold/dim/reverse

	Bg, Panel, Ink, Dim, Accent, Warn, Danger, Good Color

	// The Clubhouse token ladder. Every coloured theme carries all of them:
	// registerChrome derives any a theme leaves unset, so a renderer may rely
	// on them being non-empty without a per-theme fallback of its own.
	//
	//	Band       a header strip a step off the ground
	//	Lift       the fill of the focused card — a step above the panel
	//	Line       an idle card's border and every rule
	//	Subtle     secondary body text, between Ink and Dim
	//	Faint      locked and disabled text, below Dim
	//	AccentDim  the accent at rest: an unfocused primary card's border
	Band, Lift, Line, Subtle, Faint, AccentDim Color
	// Selected is the current menu row / focused-and-chosen control. It is a
	// chrome concern distinct from BoardTheme.Selected, the board's picked-up
	// piece highlight — the two happened to share a value in the old
	// monolithic Theme, but they are independent tokens now.
	Selected Color

	Border BorderSet

	// SpacedHeadings letter-spaces headings ("G A M B I T"). The arcade
	// cabinet look wants it; nothing else does.
	SpacedHeadings bool
}

// BoardTheme is the chessboard: square, piece and board-highlight
// presentation. Board check, selection and legal-move colours are board
// semantics and live here rather than duplicating Chrome's warning/danger/
// good tokens.
type BoardTheme struct {
	Name        string
	Description string

	LightSquare, DarkSquare Color
	LightPiece, DarkPiece   Color
	Selected, LegalMove     Color
	LastMove, CheckSquare   Color

	Pieces  PieceSet
	Squares SquareStyle

	// TintStates makes every square state a tint of the square itself rather
	// than a flat colour: Selected, LastMove and CheckSquare become the colour
	// each square is mixed toward (55%, 38% and 75%), so a highlight keeps the
	// light/dark checker underneath it. A legal destination is not tinted; an
	// empty one carries a dot, an occupied one (a capture) a light LegalMove
	// wash.
	TintStates bool
}

// BoardSize is a preferred maximum square geometry. It is preference data;
// the geometry itself lives in internal/tui/view and is implemented in
// redesign/06 — this task only carries and persists the choice.
type BoardSize uint8

const (
	// SizeAuto chooses the largest geometry that fits all required gameplay
	// regions. The default.
	SizeAuto BoardSize = iota
	// SizeCompact is 3 columns x 1 row per square.
	SizeCompact
	// SizeStandard is 4 columns x 2 rows per square.
	SizeStandard
	// SizeLarge is 6 columns x 3 rows per square.
	SizeLarge
)

// String names the size, lowercase, matching ParseBoardSize's input.
func (s BoardSize) String() string {
	switch s {
	case SizeCompact:
		return "compact"
	case SizeStandard:
		return "standard"
	case SizeLarge:
		return "large"
	}
	return "auto"
}

// BoardSizeNames lists every valid CHESS_BOARD_SIZE value, in display order.
func BoardSizeNames() []string {
	return []string{"auto", "compact", "standard", "large"}
}

// ParseBoardSize reads a size name. The bool is false for anything else,
// including a stored literal a future release retired.
func ParseBoardSize(s string) (BoardSize, bool) {
	switch s {
	case "auto":
		return SizeAuto, true
	case "compact":
		return SizeCompact, true
	case "standard":
		return SizeStandard, true
	case "large":
		return SizeLarge, true
	}
	return SizeAuto, false
}

// Appearance composes the three independent preferences into one value safe
// to pass into every pure Render* entry point.
type Appearance struct {
	Chrome ChromeTheme
	Board  BoardTheme
	Size   BoardSize
}

// ASCIIOnly reports the resolved chrome's whole-frame compatibility promise.
// It dominates board presentation regardless of the stored board name — see
// BoardFg, BoardFgBg, SquareStyle and Piece below.
func (a Appearance) ASCIIOnly() bool { return a.Chrome.ASCIIOnly }

// Fold applies the current total ASCII fold to a completed frame. Callers
// apply it exactly once, to the finished string, so nothing that entered
// from outside this package can smuggle a non-ASCII rune into an ASCII-only
// chrome.
func (a Appearance) Fold(s string) string { return a.Chrome.Fold(s) }

// BoardFg is the board's foreground style constructor. It suppresses colour
// whenever the resolved chrome is ASCII-only, regardless of the stored board
// theme's own palette — the compatibility override the composed Appearance
// exists to carry.
func (a Appearance) BoardFg(c Color) lipgloss.Style {
	s := lipgloss.NewStyle()
	if a.ASCIIOnly() || c == "" {
		return s
	}
	return s.Foreground(lipgloss.Color(string(c)))
}

// BoardFgBg is BoardFg plus a background, suppressed the same way.
func (a Appearance) BoardFgBg(fg, bg Color) lipgloss.Style {
	s := a.BoardFg(fg)
	if a.ASCIIOnly() || bg == "" {
		return s
	}
	return s.Background(lipgloss.Color(string(bg)))
}

// SquareStyle is the resolved square treatment: the stored board's own
// choice, forced to SquareBracketed whenever the chrome is ASCII-only so
// board state stays distinguishable by markers and reverse video with no
// colour and no background at all.
func (a Appearance) SquareStyle() SquareStyle {
	if a.ASCIIOnly() {
		return SquareBracketed
	}
	return a.Board.Squares
}

// Piece returns the glyph for a piece type (0..5 = K Q R B N P) in a colour.
// It falls back to the board's letter alphabet whenever the chrome is
// ASCII-only or the board has no solid glyph for this piece, so a Unicode
// figurine never escapes a compatibility session regardless of which board
// theme is stored. Out-of-range types render as the board's empty glyph
// rather than panicking.
func (a Appearance) Piece(pieceType int, white bool) string {
	if pieceType < 0 || pieceType > 5 {
		return a.Board.Pieces.Empty
	}
	if a.ASCIIOnly() || a.Board.Pieces.Solid[pieceType] == "" {
		g := a.Board.Pieces.Letter[pieceType]
		if !white {
			g = strings.ToLower(g)
		}
		return g
	}
	return a.Board.Pieces.Solid[pieceType]
}

// PieceColor is the tint for a piece of the given colour.
func (a Appearance) PieceColor(white bool) Color {
	if white {
		return a.Board.LightPiece
	}
	return a.Board.DarkPiece
}

// asciiFolds maps the non-ASCII runes GAMBIT emits to ASCII stand-ins.
//
// Every replacement is exactly one display column, which is the property that
// makes folding safe to apply to a finished frame: padding computed before
// the fold is still correct after it. Adding a multi-column replacement here
// would shear every panel in the ASCII theme.
var asciiFolds = map[rune]rune{
	'—': '-', '–': '-', '·': '.', '•': '.', '…': '~',
	'→': '>', '▸': '>', '←': '<', '↑': '^', '↓': 'v',
	'●': '*', '○': 'o', '★': '*', '◆': '*', '◇': '*',
	'✓': 'y', '✕': 'x', '⚿': '#', '❧': '*', '■': '#', '□': '-',
	'“': '"', '”': '"', '‘': '\'', '’': '\'',
	'│': '|', '┃': '|', '║': '|', '─': '-', '━': '-', '═': '-',
}

// Fold rewrites a finished frame to pure ASCII for ASCII-only chrome themes,
// and returns it unchanged for every other theme.
//
// It exists because the brutalist theme's promise is that it works on a
// terminal with no Unicode and no colour — over a serial console, through a
// legacy client — and a promise that depends on every caller remembering to
// pass ASCII strings is not a promise. Applying it once to the composed frame
// covers player handles, status text, SAN and anything else that arrives from
// outside this package. Unmapped runes become '?' rather than being dropped,
// so a hole in the map shows up as visible damage instead of a silent
// one-column layout shift.
func (t ChromeTheme) Fold(s string) string {
	if !t.ASCIIOnly {
		return s
	}
	var b strings.Builder
	b.Grow(len(s))
	for _, r := range s {
		switch {
		case r < 0x80:
			b.WriteRune(r)
		default:
			if repl, ok := asciiFolds[r]; ok {
				b.WriteRune(repl)
			} else {
				b.WriteRune('?')
			}
		}
	}
	return b.String()
}

// Headline transforms a heading according to the chrome theme.
func (t ChromeTheme) Headline(s string) string {
	if !t.SpacedHeadings || s == "" {
		return s
	}
	return strings.Join(strings.Split(s, ""), " ")
}

// Fg returns a style painting the foreground, or a bare style when the theme
// is ASCII-only or the token is unset. Every renderer goes through here (or
// FgBg) rather than touching lipgloss directly, which is what makes
// ASCIIOnly a structural guarantee rather than a palette convention.
func (t ChromeTheme) Fg(c Color) lipgloss.Style {
	s := lipgloss.NewStyle()
	if t.ASCIIOnly || c == "" {
		return s
	}
	return s.Foreground(lipgloss.Color(string(c)))
}

// FgBg returns a style painting foreground and background.
func (t ChromeTheme) FgBg(fg, bg Color) lipgloss.Style {
	s := t.Fg(fg)
	if t.ASCIIOnly || bg == "" {
		return s
	}
	return s.Background(lipgloss.Color(string(bg)))
}

// chrome is Fg plus the panel ground as background. Every "page chrome"
// style below goes through here rather than through Fg alone: each Render
// call is its own independently-reset ANSI span, so without an explicit
// background every styled fragment would still sit on whatever colour the
// player's own terminal happens to default to, rather than the theme's.
// Fill (below) paints the gaps between fragments the same way.
//
// Board squares must NOT go through here: they paint their own background
// per square via Appearance.BoardFgBg, and parchment's SquareDotted board
// deliberately paints no square background at all.
func (t ChromeTheme) chrome(fg Color) lipgloss.Style {
	s := t.Fg(fg)
	if !t.ASCIIOnly && t.Panel != "" {
		s = s.Background(lipgloss.Color(string(t.Panel)))
	}
	return s
}

// InkStyle is body text.
func (t ChromeTheme) InkStyle() lipgloss.Style { return t.chrome(t.Ink) }

// DimStyle is de-emphasised text. A coloured theme dims by colour alone: the
// faint attribute on top of an already-muted hue halves it again on terminals
// that implement faint as alpha, and drops legibility below usable. With no
// colour to carry the difference (ASCII-only themes, or a theme that left Dim
// unset) it falls back to the faint attribute, so it still reads as secondary.
func (t ChromeTheme) DimStyle() lipgloss.Style {
	s := t.chrome(t.Dim)
	if t.ASCIIOnly || t.Dim == "" {
		s = s.Faint(true)
	}
	return s
}

// AccentStyle is the theme's signature colour, bolded.
func (t ChromeTheme) AccentStyle() lipgloss.Style { return t.chrome(t.Accent).Bold(true) }

// WarnStyle marks something the player should notice.
func (t ChromeTheme) WarnStyle() lipgloss.Style { return t.chrome(t.Warn) }

// DangerStyle marks a low clock, a check, or a loss.
func (t ChromeTheme) DangerStyle() lipgloss.Style { return t.chrome(t.Danger).Bold(true) }

// GoodStyle marks a win or an available move.
func (t ChromeTheme) GoodStyle() lipgloss.Style { return t.chrome(t.Good) }

// HeadingStyle is a section or screen heading.
func (t ChromeTheme) HeadingStyle() lipgloss.Style { return t.chrome(t.Accent).Bold(true) }

// SelectedStyle is the current menu row.
func (t ChromeTheme) SelectedStyle() lipgloss.Style {
	if t.ASCIIOnly {
		return lipgloss.NewStyle().Reverse(true)
	}
	return t.chrome(t.Selected).Bold(true)
}

// Fill returns n columns painted with the theme's panel ground colour — the
// shared primitive every layout gap in internal/tui/view routes through (via
// PadRow, or directly for a gap between two already-rendered fragments) so a
// player's own terminal background never shows through the space between
// styled text. ASCII-only themes and any theme with no Panel token fall back
// to plain spaces, the same "leave the terminal alone" contract Fg keeps.
func (t ChromeTheme) Fill(n int) string { return t.fill(n, t.Panel) }

// CanvasFill is Fill for the screen ground colour rather than the panel
// colour. It exists for exactly one place: the margin outside the outermost
// panel on a terminal wider than MaxContentWidth.
func (t ChromeTheme) CanvasFill(n int) string { return t.fill(n, t.Bg) }

func (t ChromeTheme) fill(n int, c Color) string {
	if n <= 0 {
		return ""
	}
	if t.ASCIIOnly || c == "" {
		return strings.Repeat(" ", n)
	}
	return lipgloss.NewStyle().Background(lipgloss.Color(string(c))).Render(strings.Repeat(" ", n))
}

// Glyph returns a named symbol, falling back to ASCII for ASCII-only themes.
//
// Every glyph here is one display column wide. That is a hard requirement,
// not an aesthetic one: the board's cell arithmetic and every padded panel
// row assume it, and a double-width rune silently shears a whole frame. It
// is why the lock is ⚿ and not 🔒 — the emoji is two columns, and terminals
// disagree about it besides.
func (t ChromeTheme) Glyph(name string) string {
	if t.ASCIIOnly {
		switch name {
		case "lock":
			return "#"
		case "on":
			return "*"
		case "off":
			return "o"
		case "dot":
			return "."
		case "check":
			return "y"
		case "cross":
			return "x"
		case "arrow":
			return ">"
		case "down":
			return "v"
		case "up":
			return "^"
		case "star":
			return "*"
		case "dash":
			return "-"
		case "pip":
			return "#"
		case "pipoff":
			return "-"
		}
		return "*"
	}
	switch name {
	case "lock":
		return "⚿"
	case "on":
		return "●"
	case "off":
		return "○"
	case "dot":
		return "·"
	case "check":
		return "✓"
	case "cross":
		return "✕"
	case "arrow":
		return "▸"
	case "down":
		return "↓"
	case "up":
		return "↑"
	case "star":
		return "★"
	case "dash":
		return "—"
	case "pip":
		return "■"
	case "pipoff":
		return "□"
	}
	return "•"
}

var chromeRegistry []ChromeTheme
var boardRegistry []BoardTheme

func registerChrome(t ChromeTheme) {
	chromeRegistry = append(chromeRegistry, t.withDerivedTokens())
}
func registerBoard(b BoardTheme) { boardRegistry = append(boardRegistry, b) }

// ChromeAll returns every chrome theme in registration order, which is
// display order.
func ChromeAll() []ChromeTheme {
	out := make([]ChromeTheme, len(chromeRegistry))
	copy(out, chromeRegistry)
	return out
}

// ChromeNames returns every chrome theme name in display order.
func ChromeNames() []string {
	out := make([]string, 0, len(chromeRegistry))
	for _, t := range chromeRegistry {
		out = append(out, t.Name)
	}
	return out
}

// ChromeSortedNames returns every chrome theme name alphabetically, for error
// messages.
func ChromeSortedNames() []string {
	out := ChromeNames()
	sort.Strings(out)
	return out
}

// ChromeByName looks a chrome theme up. The bool is false for an unknown
// name — callers validating configuration should report ChromeSortedNames()
// rather than falling back, so a typo in CHESS_THEME fails at boot instead of
// silently changing how the game looks.
func ChromeByName(name string) (ChromeTheme, bool) {
	for _, t := range chromeRegistry {
		if t.Name == name {
			return t, true
		}
	}
	return ChromeTheme{}, false
}

// DefaultChrome is the chrome a player gets without asking: clubhouse, the
// finished GAMBIT look — billiard-green ground, ivory ink, brass focus. It
// paints every cell itself, so it reads the same whatever colour scheme the
// player's terminal brings.
func DefaultChrome() ChromeTheme {
	t, ok := ChromeByName("clubhouse")
	if !ok {
		return ChromeTheme{}
	}
	return t
}

// BoardAll returns every board theme in registration order.
func BoardAll() []BoardTheme {
	out := make([]BoardTheme, len(boardRegistry))
	copy(out, boardRegistry)
	return out
}

// BoardNames returns every board theme name in display order.
func BoardNames() []string {
	out := make([]string, 0, len(boardRegistry))
	for _, b := range boardRegistry {
		out = append(out, b.Name)
	}
	return out
}

// BoardSortedNames returns every board theme name alphabetically, for error
// messages.
func BoardSortedNames() []string {
	out := BoardNames()
	sort.Strings(out)
	return out
}

// BoardByName looks a board theme up. The bool is false for an unknown name.
func BoardByName(name string) (BoardTheme, bool) {
	for _, b := range boardRegistry {
		if b.Name == name {
			return b, true
		}
	}
	return BoardTheme{}, false
}

// DefaultBoard is the board a player gets without asking: walnut, the
// board that sits in the clubhouse.
func DefaultBoard() BoardTheme {
	b, ok := BoardByName("walnut")
	if !ok {
		return BoardTheme{}
	}
	return b
}

// withDerivedTokens fills the Clubhouse ladder a theme left unset, so the
// four themes that predate it keep their own look. Each fallback is chosen to
// leave an existing theme's rendering as it was, except Lift (focused cards
// had no fill before) and AccentDim (a primary card's border now rests one
// step below a focused one).
//
// ASCII-only themes carry no colour tokens at all and are returned as they
// are.
func (t ChromeTheme) withDerivedTokens() ChromeTheme {
	if t.ASCIIOnly {
		return t
	}
	fill := func(dst *Color, v Color) {
		if *dst == "" {
			*dst = v
		}
	}
	fill(&t.Band, t.Panel)
	fill(&t.Lift, Mix(t.Panel, t.Ink, 0.08))
	fill(&t.Line, t.Dim)
	fill(&t.Subtle, t.Ink)
	fill(&t.Faint, t.Dim)
	fill(&t.AccentDim, Mix(t.Panel, t.Accent, 0.6))
	return t
}
