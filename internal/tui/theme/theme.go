// Package theme holds GAMBIT's visual tokens: colours, glyphs and the border
// set, bundled into one look (Clubhouse) and three independent choices layered
// on it.
//
// The package imports lipgloss and nothing else from this repo. It knows
// nothing about chess rules, matches, or Bubble Tea — a look is a bag of
// tokens plus the style constructors that apply them, which is what lets
// cmd/chess-gallery render every screen without a running game.
//
// A player's appearance is five independent choices, composed for a render
// call into an Appearance:
//
//	Look    Clubhouse, the one look, or its plain form (no colour, ASCII only)
//	Board   which palette the squares are: Walnut, Tournament or Slate
//	Pieces  how the men are drawn: Pixel, Figurine or Letters
//	Labels  whether pixel pieces carry their SAN letter
//	Size    the board geometry the player prefers
//
// Plain is an accessibility switch, not a fourth board: it overrides all of
// the others without forgetting them.
package theme

import (
	"strings"

	"charm.land/lipgloss/v2"
)

// Color is one palette entry: a hex string like "#3fe0ff", an ANSI index, or
// the empty string for "leave the terminal's own colour alone".
//
// The empty string is load-bearing rather than a fallback: lipgloss renders
// an unset colour as no SGR sequence at all, which is how the plain look stays
// genuinely colourless instead of merely low-contrast.
type Color string

// BorderSet is the box-drawing alphabet of a look.
type BorderSet struct {
	TL, TR, BL, BR, H, V string
	// TitleOpen and TitleClose decorate a panel title, e.g. " " and " ".
	TitleOpen, TitleClose string
}

// Look is the application chrome: ground, panel, border, control and semantic
// text presentation. There is one coloured look, Clubhouse, and its plain
// form, which owns the whole-frame ASCII-only compatibility promise.
type Look struct {
	// Plain is plain mode: no colour beyond bold, faint and reverse, and every
	// glyph folds to ASCII.
	Plain bool

	Bg, Panel, Ink, Dim, Accent, Warn, Danger, Good Color

	// The Clubhouse token ladder.
	//
	//	Band       a header strip a step off the ground
	//	Lift       the fill of the focused card — a step above the panel
	//	Line       an idle card's border and every rule
	//	Subtle     secondary body text, between Ink and Dim
	//	Faint      locked and disabled text, below Dim
	//	AccentDim  the accent at rest: an unfocused primary card's border
	Band, Lift, Line, Subtle, Faint, AccentDim Color
	// Selected is the current menu row / focused-and-chosen control. It is a
	// chrome concern distinct from BoardPalette.Selected, the board's picked-up
	// piece highlight.
	Selected Color

	Border BorderSet
}

// BoardPalette is the colours of a chessboard: its squares, its two sets of
// men and the targets the square-state tints are mixed toward. Which glyphs or
// sprites draw the men is the PieceStyle's business, not the palette's.
type BoardPalette struct {
	Name        string
	Description string

	LightSquare, DarkSquare Color
	LightPiece, DarkPiece   Color

	// Selected, LastMove and CheckSquare are the colours a square is mixed
	// toward (55%, 38% and 75%), so a highlight keeps the light/dark checker
	// underneath it. LegalMove washes an occupied legal destination (30%) on
	// the figurine and letter boards; an empty one carries a dot instead.
	Selected, LegalMove   Color
	LastMove, CheckSquare Color
}

// PieceStyle is how the men are drawn.
type PieceStyle uint8

const (
	// PiecePixel draws lettered quadrant sprites that fill their square. It
	// needs the Large geometry; on a smaller board it falls back to figurines.
	PiecePixel PieceStyle = iota
	// PieceFigurine draws the Unicode chess glyphs, one cell wide.
	PieceFigurine
	// PieceLetters draws the SAN letter in bold, the two sides told apart by
	// ink colour.
	PieceLetters
)

// String names the style, lowercase, matching ParsePieceStyle's input.
func (p PieceStyle) String() string {
	switch p {
	case PieceFigurine:
		return "figurine"
	case PieceLetters:
		return "letters"
	}
	return "pixel"
}

// PieceStyleNames lists every piece style in display order.
func PieceStyleNames() []string { return []string{"pixel", "figurine", "letters"} }

// ParsePieceStyle reads a style name. The bool is false for anything else.
func ParsePieceStyle(s string) (PieceStyle, bool) {
	switch s {
	case "pixel":
		return PiecePixel, true
	case "figurine":
		return PieceFigurine, true
	case "letters":
		return PieceLetters, true
	}
	return PiecePixel, false
}

// BoardSize is a preferred maximum square geometry. It is preference data;
// the geometry itself lives in internal/tui/view.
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

// Appearance composes the player's choices into one value safe to pass into
// every pure Render* entry point.
type Appearance struct {
	// Look is Clubhouse, or its plain form: use WithPlain to switch rather than
	// assigning, so the two cannot disagree.
	Look   Look
	Board  BoardPalette
	Pieces PieceStyle
	// Labels is whether a pixel piece carries its SAN letter.
	Labels bool
	Size   BoardSize
}

// Default is the appearance a new player gets: Clubhouse on a Walnut board with
// lettered pixel pieces, and the board size chosen to fit.
func Default() Appearance {
	return Appearance{Look: Clubhouse(), Board: Walnut(), Pieces: PiecePixel, Labels: true, Size: SizeAuto}
}

// Plain reports plain mode. It dominates board and piece presentation whatever
// else was chosen: nothing is coloured and every glyph is ASCII.
func (a Appearance) Plain() bool { return a.Look.Plain }

// WithPlain switches plain mode on or off, keeping every other choice, so
// turning it off again gives the player back the look they chose.
func (a Appearance) WithPlain(on bool) Appearance {
	if on {
		a.Look = PlainLook()
	} else {
		a.Look = Clubhouse()
	}
	return a
}

// Fold applies the current total ASCII fold to a completed frame. Callers
// apply it exactly once, to the finished string, so nothing that entered
// from outside this package can smuggle a non-ASCII rune into plain mode.
func (a Appearance) Fold(s string) string { return a.Look.Fold(s) }

// Piece returns the glyph for a piece type (0..5 = K Q R B N P) in a colour:
// the figurine, or the SAN letter in Letters style and in plain mode. A
// figurine is the same solid glyph for both sides and the tint tells them
// apart; a letter is upper case for both unless there is no colour to carry the
// difference, when Black is lower case, as in a FEN. Out-of-range types render
// as a space rather than panicking.
func (a Appearance) Piece(pieceType int, white bool) string {
	if pieceType < 0 || pieceType > 5 {
		return " "
	}
	if a.Plain() || a.Pieces == PieceLetters {
		g := letterPieces[pieceType]
		if a.Plain() && !white {
			g = strings.ToLower(g)
		}
		return g
	}
	return solidPieces[pieceType]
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
	'✓': '*', '✕': 'x', '⚿': '#', '❧': '*', '■': '#', '□': '-',
	'“': '"', '”': '"', '‘': '\'', '’': '\'',
	'│': '|', '┃': '|', '║': '|', '─': '-', '━': '-', '═': '-',
}

// Fold rewrites a finished frame to pure ASCII in plain mode, and returns it
// unchanged otherwise.
//
// It exists because plain mode's promise is that it works on a
// terminal with no Unicode and no colour — over a serial console, through a
// legacy client — and a promise that depends on every caller remembering to
// pass ASCII strings is not a promise. Applying it once to the composed frame
// covers player handles, status text, SAN and anything else that arrives from
// outside this package. Unmapped runes become '?' rather than being dropped,
// so a hole in the map shows up as visible damage instead of a silent
// one-column layout shift.
func (t Look) Fold(s string) string {
	if !t.Plain {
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

// Fg returns a style painting the foreground, or a bare style when the look
// is plain or the token is unset. Every renderer goes through here (or
// FgBg) rather than touching lipgloss directly, which is what makes
// Plain a structural guarantee rather than a palette convention.
func (t Look) Fg(c Color) lipgloss.Style {
	s := lipgloss.NewStyle()
	if t.Plain || c == "" {
		return s
	}
	return s.Foreground(lipgloss.Color(string(c)))
}

// FgBg returns a style painting foreground and background.
func (t Look) FgBg(fg, bg Color) lipgloss.Style {
	s := t.Fg(fg)
	if t.Plain || bg == "" {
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
// per square.
func (t Look) chrome(fg Color) lipgloss.Style {
	s := t.Fg(fg)
	if !t.Plain && t.Panel != "" {
		s = s.Background(lipgloss.Color(string(t.Panel)))
	}
	return s
}

// InkStyle is body text.
func (t Look) InkStyle() lipgloss.Style { return t.chrome(t.Ink) }

// DimStyle is de-emphasised text. A coloured look dims by colour alone: the
// faint attribute on top of an already-muted hue halves it again on terminals
// that implement faint as alpha, and drops legibility below usable. With no
// colour to carry the difference (plain mode, or a look that left Dim
// unset) it falls back to the faint attribute, so it still reads as secondary.
func (t Look) DimStyle() lipgloss.Style {
	s := t.chrome(t.Dim)
	if t.Plain || t.Dim == "" {
		s = s.Faint(true)
	}
	return s
}

// AccentStyle is the theme's signature colour, bolded.
func (t Look) AccentStyle() lipgloss.Style { return t.chrome(t.Accent).Bold(true) }

// WarnStyle marks something the player should notice.
func (t Look) WarnStyle() lipgloss.Style { return t.chrome(t.Warn) }

// DangerStyle marks a low clock, a check, or a loss.
func (t Look) DangerStyle() lipgloss.Style { return t.chrome(t.Danger).Bold(true) }

// GoodStyle marks a win or an available move.
func (t Look) GoodStyle() lipgloss.Style { return t.chrome(t.Good) }

// HeadingStyle is a section or screen heading.
func (t Look) HeadingStyle() lipgloss.Style { return t.chrome(t.Accent).Bold(true) }

// SelectedStyle is the current menu row.
func (t Look) SelectedStyle() lipgloss.Style {
	if t.Plain {
		return lipgloss.NewStyle().Reverse(true)
	}
	return t.chrome(t.Selected).Bold(true)
}

// Fill returns n columns painted with the theme's panel ground colour — the
// shared primitive every layout gap in internal/tui/view routes through (via
// PadRow, or directly for a gap between two already-rendered fragments) so a
// player's own terminal background never shows through the space between
// styled text. Plain mode and any look with no Panel token fall back
// to plain spaces, the same "leave the terminal alone" contract Fg keeps.
func (t Look) Fill(n int) string { return t.fill(n, t.Panel) }

// CanvasFill is Fill for the screen ground colour rather than the panel
// colour. It exists for exactly one place: the margin outside the outermost
// panel on a terminal wider than MaxContentWidth.
func (t Look) CanvasFill(n int) string { return t.fill(n, t.Bg) }

func (t Look) fill(n int, c Color) string {
	if n <= 0 {
		return ""
	}
	if t.Plain || c == "" {
		return strings.Repeat(" ", n)
	}
	return lipgloss.NewStyle().Background(lipgloss.Color(string(c))).Render(strings.Repeat(" ", n))
}

// Glyph returns a named symbol, falling back to ASCII in plain mode.
//
// Every glyph here is one display column wide. That is a hard requirement,
// not an aesthetic one: the board's cell arithmetic and every padded panel
// row assume it, and a double-width rune silently shears a whole frame. It
// is why the lock is ⚿ and not 🔒 — the emoji is two columns, and terminals
// disagree about it besides.
func (t Look) Glyph(name string) string {
	if t.Plain {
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
			return "*"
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
