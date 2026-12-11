// Package theme holds GAMBIT's visual tokens: colours, glyphs and the border
// set, bundled into one look (Clubhouse) and three independent choices layered
// on it.
//
// The package imports nothing from this repo. It knows nothing about chess
// rules, matches, or Bubble Tea — a look is a bag of tokens, which is what lets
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

import "strings"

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

// Ellipsis is the truncation marker, kept inside the theme so ASCII-only
// output never smuggles a U+2026 through.
func (t Look) Ellipsis() string {
	if t.Plain {
		return "~"
	}
	return "…"
}
