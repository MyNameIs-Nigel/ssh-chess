package theme

// The one look and the three boards. Clubhouse is the finished GAMBIT chrome;
// Walnut, Tournament and Slate are the palettes its board can be in. Each
// palette is a complete set of board colours rather than a hue rotation, tuned
// to keep its look when a terminal quantises it to 256 colours (see the tests
// in internal/tui/view).
//
// Palettes are unexported <name>C consts grouped per palette, so retuning one
// is a one-line diff and no colour is ever spelled out at a use site.

// solidPieces is the Unicode figurine alphabet in K Q R B N P order. Both sides
// use it; the tint distinguishes them.
//
// Every glyph carries a trailing U+FE0E (text presentation selector). Chess
// symbols are not emoji, but several terminal fonts fall back to a colour
// emoji glyph for U+265F (pawn) specifically when their primary font has no
// coverage for it — and a colour glyph ignores the foreground SGR entirely,
// which is what breaks the "one glyph, tinted by colour" scheme for exactly
// one piece. VS-15 asks for the text-style glyph explicitly rather than
// leaving the choice to whichever fallback font the terminal picked. It is
// zero-width in every width table lipgloss uses, so it does not disturb the
// one-column-per-glyph invariant (TestAllGlyphsAreOneColumn covers it).
var solidPieces = [6]string{"♚︎", "♛︎", "♜︎", "♝︎", "♞︎", "♟︎"}

// letterPieces is the SAN alphabet, K Q R B N P.
var letterPieces = [6]string{"K", "Q", "R", "B", "N", "P"}

// ── clubhouse ───────────────────────────────────────────────────────────────
// A chess club after dark: billiard-green ground, ivory ink, brass for focus
// and for the player's own clock. The values are the Clubhouse token table in
// docs/redesign-v2/README.md; change one there and here together.
//
// Ground and panel are the same colour — Clubhouse has no inner frame to set
// apart — and cards are told apart by Line (idle) and Lift (focused) instead.
const (
	clubhouseGroundC   = "#0d1512"
	clubhouseBandC     = "#111c18"
	clubhouseLiftC     = "#1b2b24"
	clubhouseLineC     = "#323d36"
	clubhouseInkC      = "#eee6d2"
	clubhouseSubtleC   = "#bdb6a2"
	clubhouseMutedC    = "#87958c"
	clubhouseFaintC    = "#55655c"
	clubhouseBrassC    = "#e8b860"
	clubhouseBrassDimC = "#8f6f2a"
	clubhouseGoodC     = "#8fdc96"
	clubhouseWarnC     = "#f4a64a"
	clubhouseBadC      = "#ff6b5e"
)

// ── walnut ──────────────────────────────────────────────────────────────────
// The default board: light and dark walnut squares, ivory and espresso
// pieces. State colours are tint targets: a selected square is its own colour
// mixed 55% toward brass, the last move 38%, check 75% toward red.
const (
	walnutLightSqC = "#c9a774"
	walnutDarkSqC  = "#86582c"
	walnutLightPC  = "#fff9ec"
	walnutDarkPC   = "#231c17"
	walnutSelC     = "#e8b860"
	walnutLegalC   = "#8a9a5b"
	walnutLastC    = "#e8b860"
	walnutCheckC   = "#d84232"
)

// ── tournament ──────────────────────────────────────────────────────────────
// Green and cream, the board of a club tournament: sage and felt-green squares,
// cream and forest-black pieces.
//
// The mockup's squares were #a9b98a and #5f7d4c. The light one is nudged to
// #a9c38a: a few units of green are what move it, in a 256-colour terminal, from
// the khaki cell #afaf87 to the green one #afd787. The dark square sat just inside
// the green cell already. The red of check is a little brighter than Walnut's for
// the same reason: on the dark square it landed on a dusty rose.
const (
	tournamentLightSqC = "#96b278"
	tournamentDarkSqC  = "#5f7d4c"
	tournamentLightPC  = "#fffbea"
	tournamentDarkPC   = "#17231a"
	tournamentSelC     = "#e8b860"
	tournamentLegalC   = "#8a9a5b"
	tournamentLastC    = "#e8b860"
	tournamentCheckC   = "#e44232"
)

// ── slate ───────────────────────────────────────────────────────────────────
// Blue: a cool grey-blue and a deep slate, with white and ink-navy pieces.
//
// The mockup's squares were #8aa6bc and #4a6a84, which a 256-colour terminal
// turns into a teal #87afaf and a violet #5f5f87: the cube has no cell between
// them that is blue. These are the nearest colours that land on the steel blues
// #87afd7 and #5f87af, and they keep the mockup's checker contrast. A brass wash
// mixed into a blue square goes grey, so the two tints are targets a little more
// saturated than Walnut's brass, which is what keeps them gold in 256 colours.
const (
	slateLightSqC = "#90b0cf"
	slateDarkSqC  = "#4a739c"
	slateLightPC  = "#f6fbff"
	slateDarkPC   = "#131d29"
	slateSelC     = "#ecb924"
	slateLegalC   = "#8a9a5b"
	slateLastC    = "#e8b82e"
	slateCheckC   = "#ec4232"
)

// Clubhouse is the one look: billiard-green ground, ivory ink, brass focus. It
// paints every cell itself, so it reads the same whatever colour scheme the
// player's terminal brings.
func Clubhouse() Look {
	return Look{
		Bg:        clubhouseGroundC,
		Panel:     clubhouseGroundC,
		Band:      clubhouseBandC,
		Lift:      clubhouseLiftC,
		Line:      clubhouseLineC,
		Ink:       clubhouseInkC,
		Subtle:    clubhouseSubtleC,
		Dim:       clubhouseMutedC,
		Faint:     clubhouseFaintC,
		Accent:    clubhouseBrassC,
		AccentDim: clubhouseBrassDimC,
		Warn:      clubhouseWarnC,
		Danger:    clubhouseBadC,
		Good:      clubhouseGoodC,
		Selected:  clubhouseBrassC,
		Border: BorderSet{
			TL: "┌", TR: "┐", BL: "└", BR: "┘", H: "─", V: "│",
			TitleOpen: " ", TitleClose: " ",
		},
	}
}

// PlainLook is Clubhouse with the colour taken out: ASCII borders and no colour
// token at all. Fg short-circuits on Plain anyway, so leaving every token unset
// is belt and braces: even a renderer that reached past Fg into lipgloss could
// not tint it.
func PlainLook() Look {
	return Look{
		Plain: true,
		Border: BorderSet{
			TL: "+", TR: "+", BL: "+", BR: "+", H: "-", V: "|",
			TitleOpen: "[ ", TitleClose: " ]",
		},
	}
}

var palettes = []BoardPalette{
	{
		Name:        "walnut",
		Description: "Walnut squares, ivory and espresso pieces",
		LightSquare: walnutLightSqC, DarkSquare: walnutDarkSqC,
		LightPiece: walnutLightPC, DarkPiece: walnutDarkPC,
		Selected: walnutSelC, LegalMove: walnutLegalC, LastMove: walnutLastC, CheckSquare: walnutCheckC,
	},
	{
		Name:        "tournament",
		Description: "Sage and felt green, cream and forest pieces",
		LightSquare: tournamentLightSqC, DarkSquare: tournamentDarkSqC,
		LightPiece: tournamentLightPC, DarkPiece: tournamentDarkPC,
		Selected: tournamentSelC, LegalMove: tournamentLegalC, LastMove: tournamentLastC, CheckSquare: tournamentCheckC,
	},
	{
		Name:        "slate",
		Description: "Cool blue squares, white and navy pieces",
		LightSquare: slateLightSqC, DarkSquare: slateDarkSqC,
		LightPiece: slateLightPC, DarkPiece: slateDarkPC,
		Selected: slateSelC, LegalMove: slateLegalC, LastMove: slateLastC, CheckSquare: slateCheckC,
	},
}

// Palettes returns every board palette in display order.
func Palettes() []BoardPalette {
	out := make([]BoardPalette, len(palettes))
	copy(out, palettes)
	return out
}

// PaletteNames returns every palette name in display order.
func PaletteNames() []string {
	out := make([]string, len(palettes))
	for i, p := range palettes {
		out[i] = p.Name
	}
	return out
}

// PaletteByName looks a palette up. The bool is false for an unknown name,
// including a retired one: Legacy below is what reads those.
func PaletteByName(name string) (BoardPalette, bool) {
	for _, p := range palettes {
		if p.Name == name {
			return p, true
		}
	}
	return BoardPalette{}, false
}

// Walnut is the board a player gets without asking: the one that sits in the
// clubhouse.
func Walnut() BoardPalette { return palettes[0] }
