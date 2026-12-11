package theme

// The identities, each registered once into the chrome registry and once
// into the board registry. Clubhouse (chrome) and Walnut (board) are the
// finished GAMBIT look and the defaults; the five older identities stay
// selectable until docs/redesign-v2 retires them. Each is a complete visual
// identity rather than a hue rotation — a player picking between them should
// feel like they picked a different program.
//
// Palettes are unexported <name>C consts grouped per theme, so retuning one
// is a one-line diff and no colour is ever spelled out at a use site. Chrome
// and board fields draw from the same const block because the two
// registries start with identical visual ingredients per name — but they are
// independent slices from here on, and selecting one never writes the other.

// solidPieces is the Unicode alphabet shared by every non-ASCII board theme,
// in K Q R B N P order. Both colours use it; the tint distinguishes them.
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

// letterPieces is the FEN alphabet: uppercase for White, lowercased for Black
// by Appearance.Piece.
var letterPieces = [6]string{"K", "Q", "R", "B", "N", "P"}

// ── clubhouse ───────────────────────────────────────────────────────────────
// A chess club after dark: billiard-green ground, ivory ink, brass for focus
// and for the player's own clock. The default chrome. The values are the
// Clubhouse token table in docs/redesign-v2/README.md; change one there and
// here together.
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
// pieces. State colours are tint targets (TintStates): a selected square is
// its own colour mixed 55% toward brass, the last move 38%, check 75% toward
// red. The sprite board (docs/redesign-v2 PR 2) adds corner notches on top.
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

// ── phosphor ────────────────────────────────────────────────────────────────
// The fleet house style. Continuous with MOON MINER and IDLE FARMER, so a
// player arriving through the arcade bridge feels no seam if they pick it —
// ivory, not phosphor, is the default GAMBIT boots with.
const (
	phosphorBgC      = "#04101f"
	phosphorPanelC   = "#0a2033"
	phosphorInkC     = "#bfe2ff"
	phosphorDimC     = "#5e87aa"
	phosphorAccentC  = "#3fe0ff"
	phosphorWarnC    = "#ffae3f"
	phosphorDangerC  = "#ff5a6a"
	phosphorGoodC    = "#5eff8a"
	phosphorLightSqC = "#2d6a92"
	phosphorDarkSqC  = "#15405e"
	phosphorLightPC  = "#f2fbff"
	phosphorDarkPC   = "#041420"
	phosphorSelC     = "#ffcf5e"
	phosphorLegalC   = "#5eff8a"
	phosphorLastC    = "#3f7fa8"
	phosphorCheckC   = "#ff5a6a"
)

// ── ivory ───────────────────────────────────────────────────────────────────
// Light ground, thin rules, notation-forward. Reads like a tournament
// bulletin. The default.
//
// Dim, Accent, Warn, Good and Selected are tuned to at least 4.5:1 against
// ivoryBgC (WCAG AA for body text) — the original values were picked for
// hue, not measured, and came in as low as 2.3:1, which reads as washed-out
// even before a terminal's own background used to show through the gaps
// (see FillCanvas). Ink and Danger were already comfortably above that bar.
// Selected also colours the selected-square background under a dark piece
// glyph (see board.go's stateColor), so it is tuned to a midpoint that
// clears AA against the page ground without dropping below 3:1 (WCAG's
// non-text threshold) against ivoryDarkPC.
const (
	ivoryBgC      = "#f4efe6"
	ivoryPanelC   = "#eae3d6"
	ivoryInkC     = "#3b2f26"
	ivoryDimC     = "#6b5d4b"
	ivoryAccentC  = "#7a5a30"
	ivoryWarnC    = "#96540a"
	ivoryDangerC  = "#a3312a"
	ivoryGoodC    = "#3f6a2f"
	ivoryLightSqC = "#e8dcc4"
	ivoryDarkSqC  = "#b99a70"
	ivoryLightPC  = "#fffdf7"
	ivoryDarkPC   = "#2a211a"
	ivorySelC     = "#a97a15"
	ivoryLegalC   = "#3f6a2f"
	ivoryLastC    = "#d8c7a4"
	ivoryCheckC   = "#c0503f"
)

// ── neon ────────────────────────────────────────────────────────────────────
// Arcade cabinet. High saturation, double-struck borders, a strong light/dark
// square delta. Loud on purpose.
const (
	neonBgC      = "#08050f"
	neonPanelC   = "#140a24"
	neonInkC     = "#f0e6ff"
	neonDimC     = "#7a5a9a"
	neonAccentC  = "#ff2fd0"
	neonWarnC    = "#ffd42f"
	neonDangerC  = "#ff2f5a"
	neonGoodC    = "#2fffa0"
	neonLightSqC = "#4a2f6e"
	neonDarkSqC  = "#1e0d33"
	neonLightPC  = "#ffffff"
	neonDarkPC   = "#0a0410"
	neonSelC     = "#2ff0ff"
	neonLegalC   = "#2fffa0"
	neonLastC    = "#6a2f9a"
	neonCheckC   = "#ff2f5a"
)

// ── parchment ───────────────────────────────────────────────────────────────
// Aged manuscript. Muted square contrast, ornamental corners, warm and low
// saturation. The quiet one — and the only tinted-ground theme that draws its
// board without square backgrounds at all.
const (
	parchmentBgC      = "#1c1409"
	parchmentPanelC   = "#2a2012"
	parchmentInkC     = "#e8d5a8"
	parchmentDimC     = "#9a8460"
	parchmentAccentC  = "#c8992e"
	parchmentWarnC    = "#d9a441"
	parchmentDangerC  = "#b04a2a"
	parchmentGoodC    = "#8a9a4a"
	parchmentLightSqC = "#5a4626"
	parchmentDarkSqC  = "#3a2c16"
	parchmentLightPC  = "#f4e6c4"
	parchmentDarkPC   = "#8a6a3a"
	parchmentSelC     = "#c8992e"
	parchmentLegalC   = "#8a9a4a"
	parchmentLastC    = "#6a5430"
	parchmentCheckC   = "#b04a2a"
)

func init() {
	registerChrome(ChromeTheme{
		Name:        "clubhouse",
		Description: "The GAMBIT look — billiard-green ground, ivory ink, brass focus",
		Bg:          clubhouseGroundC,
		Panel:       clubhouseGroundC,
		Band:        clubhouseBandC,
		Lift:        clubhouseLiftC,
		Line:        clubhouseLineC,
		Ink:         clubhouseInkC,
		Subtle:      clubhouseSubtleC,
		Dim:         clubhouseMutedC,
		Faint:       clubhouseFaintC,
		Accent:      clubhouseBrassC,
		AccentDim:   clubhouseBrassDimC,
		Warn:        clubhouseWarnC,
		Danger:      clubhouseBadC,
		Good:        clubhouseGoodC,
		Selected:    clubhouseBrassC,
		Border: BorderSet{
			TL: "┌", TR: "┐", BL: "└", BR: "┘", H: "─", V: "│",
			TitleOpen: " ", TitleClose: " ",
		},
	})
	registerBoard(BoardTheme{
		Name:        "walnut",
		Description: "Walnut squares, ivory and espresso pieces — the default board",
		LightSquare: walnutLightSqC,
		DarkSquare:  walnutDarkSqC,
		LightPiece:  walnutLightPC,
		DarkPiece:   walnutDarkPC,
		Selected:    walnutSelC,
		LegalMove:   walnutLegalC,
		LastMove:    walnutLastC,
		CheckSquare: walnutCheckC,
		Pieces:      PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: " "},
		Squares:     SquareTinted,
		TintStates:  true,
	})

	registerChrome(ChromeTheme{
		Name:        "phosphor",
		Description: "Fleet house style — navy ground, cyan phosphor glow",
		Bg:          phosphorBgC,
		Panel:       phosphorPanelC,
		Ink:         phosphorInkC,
		Dim:         phosphorDimC,
		Accent:      phosphorAccentC,
		Warn:        phosphorWarnC,
		Danger:      phosphorDangerC,
		Good:        phosphorGoodC,
		Selected:    phosphorSelC,
		Border: BorderSet{
			TL: "┏", TR: "┓", BL: "┗", BR: "┛", H: "━", V: "┃",
			TitleOpen: "◆ ", TitleClose: " ",
		},
	})
	registerBoard(BoardTheme{
		Name:        "phosphor",
		Description: "Fleet house style — navy ground, cyan phosphor glow",
		LightSquare: phosphorLightSqC,
		DarkSquare:  phosphorDarkSqC,
		LightPiece:  phosphorLightPC,
		DarkPiece:   phosphorDarkPC,
		Selected:    phosphorSelC,
		LegalMove:   phosphorLegalC,
		LastMove:    phosphorLastC,
		CheckSquare: phosphorCheckC,
		Pieces:      PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: "·"},
		Squares:     SquareTinted,
	})

	registerChrome(ChromeTheme{
		Name:        "ivory",
		Description: "Light ground, walnut ink, notation-forward tournament look",
		Bg:          ivoryBgC,
		Panel:       ivoryPanelC,
		Ink:         ivoryInkC,
		Dim:         ivoryDimC,
		Accent:      ivoryAccentC,
		Warn:        ivoryWarnC,
		Danger:      ivoryDangerC,
		Good:        ivoryGoodC,
		Selected:    ivorySelC,
		Border: BorderSet{
			TL: "┌", TR: "┐", BL: "└", BR: "┘", H: "─", V: "│",
			TitleOpen: " ", TitleClose: " ",
		},
	})
	registerBoard(BoardTheme{
		Name:        "ivory",
		Description: "Light ground, walnut ink, notation-forward tournament look",
		LightSquare: ivoryLightSqC,
		DarkSquare:  ivoryDarkSqC,
		LightPiece:  ivoryLightPC,
		DarkPiece:   ivoryDarkPC,
		Selected:    ivorySelC,
		LegalMove:   ivoryLegalC,
		LastMove:    ivoryLastC,
		CheckSquare: ivoryCheckC,
		Pieces:      PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: " "},
		Squares:     SquareTinted,
	})

	registerChrome(ChromeTheme{
		Name:        "brutalist",
		Description: "ASCII only, no colour beyond bold/dim/reverse",
		ASCIIOnly:   true,
		// Every colour token is deliberately unset. ChromeTheme.Fg
		// short-circuits on ASCIIOnly anyway, so these are belt and braces:
		// even a renderer that reached past Fg into lipgloss could not tint
		// this theme.
		Border: BorderSet{
			TL: "+", TR: "+", BL: "+", BR: "+", H: "-", V: "|",
			TitleOpen: "[ ", TitleClose: " ]",
		},
	})
	registerBoard(BoardTheme{
		Name:        "brutalist",
		Description: "ASCII only, no colour beyond bold/dim/reverse",
		// Every colour token is deliberately unset, and Pieces carries no
		// Solid alphabet, so Appearance.Piece falls back to letters for this
		// board even under a non-ASCII chrome (redesign/02: "Brutalist also
		// remains a selectable board theme ... under a different chrome
		// theme").
		Pieces:  PieceSet{Letter: letterPieces, Empty: "."},
		Squares: SquareBracketed,
	})

	registerChrome(ChromeTheme{
		Name:        "neon",
		Description: "Arcade cabinet — magenta and cyan on near-black",
		Bg:          neonBgC,
		Panel:       neonPanelC,
		Ink:         neonInkC,
		Dim:         neonDimC,
		Accent:      neonAccentC,
		Warn:        neonWarnC,
		Danger:      neonDangerC,
		Good:        neonGoodC,
		Selected:    neonSelC,
		Border: BorderSet{
			TL: "╔", TR: "╗", BL: "╚", BR: "╝", H: "═", V: "║",
			TitleOpen: "« ", TitleClose: " »",
		},
		SpacedHeadings: true,
	})
	registerBoard(BoardTheme{
		Name:        "neon",
		Description: "Arcade cabinet — magenta and cyan on near-black",
		LightSquare: neonLightSqC,
		DarkSquare:  neonDarkSqC,
		LightPiece:  neonLightPC,
		DarkPiece:   neonDarkPC,
		Selected:    neonSelC,
		LegalMove:   neonLegalC,
		LastMove:    neonLastC,
		CheckSquare: neonCheckC,
		Pieces:      PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: "·"},
		Squares:     SquareTinted,
	})

	registerChrome(ChromeTheme{
		Name:        "parchment",
		Description: "Aged manuscript — sepia on brown, ornamental corners",
		Bg:          parchmentBgC,
		Panel:       parchmentPanelC,
		Ink:         parchmentInkC,
		Dim:         parchmentDimC,
		Accent:      parchmentAccentC,
		Warn:        parchmentWarnC,
		Danger:      parchmentDangerC,
		Good:        parchmentGoodC,
		Selected:    parchmentSelC,
		Border: BorderSet{
			TL: "╭", TR: "╮", BL: "╰", BR: "╯", H: "─", V: "│",
			TitleOpen: "❧ ", TitleClose: " ",
		},
	})
	registerBoard(BoardTheme{
		Name:        "parchment",
		Description: "Aged manuscript — sepia on brown, ornamental corners",
		LightSquare: parchmentLightSqC,
		DarkSquare:  parchmentDarkSqC,
		LightPiece:  parchmentLightPC,
		DarkPiece:   parchmentDarkPC,
		Selected:    parchmentSelC,
		LegalMove:   parchmentLegalC,
		LastMove:    parchmentLastC,
		CheckSquare: parchmentCheckC,
		Pieces:      PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: "·"},
		Squares:     SquareDotted,
	})
}
