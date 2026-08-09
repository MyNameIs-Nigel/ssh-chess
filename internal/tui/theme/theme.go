// Package theme holds GAMBIT's visual tokens: colours, glyphs, border sets
// and the piece alphabet, bundled into five complete visual identities.
//
// The package imports lipgloss and nothing else from this repo. It knows
// nothing about chess rules, matches, or Bubble Tea — a Theme is a bag of
// tokens plus the style constructors that apply them, which is what lets
// cmd/chess-gallery render every screen without a running game.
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

// BorderSet is the box-drawing alphabet for one theme.
type BorderSet struct {
	TL, TR, BL, BR, H, V string
	// TitleOpen and TitleClose decorate a panel title, e.g. "◆ " and "".
	TitleOpen, TitleClose string
}

// PieceSet is a theme's piece alphabet, indexed K Q R B N P to match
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

// Theme is one complete visual identity.
type Theme struct {
	Name        string
	Description string // one line, shown by `chess-gallery -list`
	ASCIIOnly   bool   // no box drawing, no figurines, no colour beyond bold/dim/reverse

	// Ground
	Bg, Panel, Ink, Dim, Accent, Warn, Danger, Good Color

	// Board
	LightSquare, DarkSquare Color
	LightPiece, DarkPiece   Color
	Selected, LegalMove     Color
	LastMove, CheckSquare   Color

	Border  BorderSet
	Pieces  PieceSet
	Squares SquareStyle

	// SpacedHeadings letter-spaces headings ("G A M B I T"). The arcade
	// cabinet look wants it; nothing else does.
	SpacedHeadings bool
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
	'✓': 'y', '✕': 'x', '⚿': '#', '❧': '*',
	'“': '"', '”': '"', '‘': '\'', '’': '\'',
	'│': '|', '┃': '|', '║': '|', '─': '-', '━': '-', '═': '-',
}

// Fold rewrites a finished frame to pure ASCII for ASCII-only themes, and
// returns it unchanged for every other theme.
//
// It exists because the brutalist theme's promise is that it works on a
// terminal with no Unicode and no colour — over a serial console, through a
// legacy client — and a promise that depends on every caller remembering to
// pass ASCII strings is not a promise. Applying it once to the composed frame
// covers player handles, status text, SAN and anything else that arrives from
// outside this package. Unmapped runes become '?' rather than being dropped,
// so a hole in the map shows up as visible damage instead of a silent
// one-column layout shift.
func (t Theme) Fold(s string) string {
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

// Headline transforms a heading according to the theme.
func (t Theme) Headline(s string) string {
	if !t.SpacedHeadings || s == "" {
		return s
	}
	return strings.Join(strings.Split(s, ""), " ")
}

// Fg returns a style painting the foreground, or a bare style when the theme
// is ASCII-only or the token is unset. Every renderer goes through here (or
// FgBg) rather than touching lipgloss directly, which is what makes
// ASCIIOnly a structural guarantee rather than a palette convention.
func (t Theme) Fg(c Color) lipgloss.Style {
	s := lipgloss.NewStyle()
	if t.ASCIIOnly || c == "" {
		return s
	}
	return s.Foreground(lipgloss.Color(string(c)))
}

// FgBg returns a style painting foreground and background.
func (t Theme) FgBg(fg, bg Color) lipgloss.Style {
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
// per square (FgBg, driven by renderCell's state precedence), and
// parchment's SquareDotted board deliberately paints no square background at
// all. That is why this lives beside Fg/FgBg as a distinct method instead of
// folding into either of them — renderCell calls Fg and FgBg directly and
// must keep doing so.
func (t Theme) chrome(fg Color) lipgloss.Style {
	s := t.Fg(fg)
	if !t.ASCIIOnly && t.Panel != "" {
		s = s.Background(lipgloss.Color(string(t.Panel)))
	}
	return s
}

// InkStyle is body text.
func (t Theme) InkStyle() lipgloss.Style { return t.chrome(t.Ink) }

// DimStyle is de-emphasised text. It stays legible with colour off because
// it also sets the faint attribute.
func (t Theme) DimStyle() lipgloss.Style { return t.chrome(t.Dim).Faint(true) }

// AccentStyle is the theme's signature colour, bolded.
func (t Theme) AccentStyle() lipgloss.Style { return t.chrome(t.Accent).Bold(true) }

// WarnStyle marks something the player should notice.
func (t Theme) WarnStyle() lipgloss.Style { return t.chrome(t.Warn) }

// DangerStyle marks a low clock, a check, or a loss.
func (t Theme) DangerStyle() lipgloss.Style { return t.chrome(t.Danger).Bold(true) }

// GoodStyle marks a win or an available move.
func (t Theme) GoodStyle() lipgloss.Style { return t.chrome(t.Good) }

// HeadingStyle is a section or screen heading.
func (t Theme) HeadingStyle() lipgloss.Style { return t.chrome(t.Accent).Bold(true) }

// SelectedStyle is the current menu row.
func (t Theme) SelectedStyle() lipgloss.Style {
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
func (t Theme) Fill(n int) string { return t.fill(n, t.Panel) }

// CanvasFill is Fill for the screen ground colour rather than the panel
// colour. It exists for exactly one place: the margin outside the outermost
// panel on a terminal wider than MaxContentWidth.
func (t Theme) CanvasFill(n int) string { return t.fill(n, t.Bg) }

func (t Theme) fill(n int, c Color) string {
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
func (t Theme) Glyph(name string) string {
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
		case "star":
			return "*"
		case "dash":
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
	case "star":
		return "★"
	case "dash":
		return "—"
	}
	return "•"
}

// Piece returns the glyph for a piece type (0..5 = K Q R B N P) in a colour,
// already styled. Out-of-range types render as the empty glyph rather than
// panicking, because a renderer is never the right place to die.
func (t Theme) Piece(pieceType int, white bool) string {
	if pieceType < 0 || pieceType > 5 {
		return t.Pieces.Empty
	}
	if t.ASCIIOnly || t.Pieces.Solid[pieceType] == "" {
		g := t.Pieces.Letter[pieceType]
		if !white {
			g = strings.ToLower(g)
		}
		return g
	}
	return t.Pieces.Solid[pieceType]
}

// PieceColor is the tint for a piece of the given colour.
func (t Theme) PieceColor(white bool) Color {
	if white {
		return t.LightPiece
	}
	return t.DarkPiece
}

var registry []Theme

func register(t Theme) { registry = append(registry, t) }

// All returns every theme in registration order, which is display order.
func All() []Theme {
	out := make([]Theme, len(registry))
	copy(out, registry)
	return out
}

// Names returns every theme name in display order.
func Names() []string {
	out := make([]string, 0, len(registry))
	for _, t := range registry {
		out = append(out, t.Name)
	}
	return out
}

// SortedNames returns every theme name alphabetically, for error messages.
func SortedNames() []string {
	out := Names()
	sort.Strings(out)
	return out
}

// ByName looks a theme up. The bool is false for an unknown name — callers
// validating configuration should report SortedNames() rather than falling
// back, so a typo in CHESS_THEME fails at boot instead of silently changing
// how the game looks.
func ByName(name string) (Theme, bool) {
	for _, t := range registry {
		if t.Name == name {
			return t, true
		}
	}
	return Theme{}, false
}

// Default is the theme a player gets without asking: ivory, a light,
// high-contrast tournament look, chosen over the fleet house style
// (phosphor) because it is the one every player can read regardless of the
// colour scheme their own terminal already brings with it.
func Default() Theme {
	t, ok := ByName("ivory")
	if !ok {
		return Theme{}
	}
	return t
}
