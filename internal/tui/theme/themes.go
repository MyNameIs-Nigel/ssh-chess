package theme

// The five themes. Each is a complete visual identity rather than a hue
// rotation — a player picking between them should feel like they picked a
// different program.
//
// Palettes are unexported <name>C consts grouped per theme, so retuning one
// is a one-line diff and no colour is ever spelled out at a use site.

// solidPieces is the Unicode alphabet shared by every non-ASCII theme, in
// K Q R B N P order. Both colours use it; the tint distinguishes them.
var solidPieces = [6]string{"♚", "♛", "♜", "♝", "♞", "♟"}

// letterPieces is the FEN alphabet: uppercase for White, lowercased for Black
// by Theme.Piece.
var letterPieces = [6]string{"K", "Q", "R", "B", "N", "P"}

// ── phosphor ────────────────────────────────────────────────────────────────
// The fleet house style. Continuous with MOON MINER and IDLE FARMER, so a
// player arriving through the arcade bridge feels no seam. The default.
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
// bulletin.
const (
	ivoryBgC      = "#f4efe6"
	ivoryPanelC   = "#eae3d6"
	ivoryInkC     = "#3b2f26"
	ivoryDimC     = "#8b7d6b"
	ivoryAccentC  = "#8a6a3f"
	ivoryWarnC    = "#b07d1a"
	ivoryDangerC  = "#a3312a"
	ivoryGoodC    = "#4a7a3a"
	ivoryLightSqC = "#e8dcc4"
	ivoryDarkSqC  = "#b99a70"
	ivoryLightPC  = "#fffdf7"
	ivoryDarkPC   = "#2a211a"
	ivorySelC     = "#c8992e"
	ivoryLegalC   = "#4a7a3a"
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
	register(Theme{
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
		LightSquare: phosphorLightSqC,
		DarkSquare:  phosphorDarkSqC,
		LightPiece:  phosphorLightPC,
		DarkPiece:   phosphorDarkPC,
		Selected:    phosphorSelC,
		LegalMove:   phosphorLegalC,
		LastMove:    phosphorLastC,
		CheckSquare: phosphorCheckC,
		Border: BorderSet{
			TL: "┏", TR: "┓", BL: "┗", BR: "┛", H: "━", V: "┃",
			TitleOpen: "◆ ", TitleClose: " ",
		},
		Pieces:  PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: "·"},
		Squares: SquareTinted,
	})

	register(Theme{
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
		LightSquare: ivoryLightSqC,
		DarkSquare:  ivoryDarkSqC,
		LightPiece:  ivoryLightPC,
		DarkPiece:   ivoryDarkPC,
		Selected:    ivorySelC,
		LegalMove:   ivoryLegalC,
		LastMove:    ivoryLastC,
		CheckSquare: ivoryCheckC,
		Border: BorderSet{
			TL: "┌", TR: "┐", BL: "└", BR: "┘", H: "─", V: "│",
			TitleOpen: " ", TitleClose: " ",
		},
		Pieces:  PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: " "},
		Squares: SquareTinted,
	})

	register(Theme{
		Name:        "brutalist",
		Description: "ASCII only, no colour beyond bold/dim/reverse",
		ASCIIOnly:   true,
		// Every colour token is deliberately unset. Theme.Fg short-circuits on
		// ASCIIOnly anyway, so these are belt and braces: even a renderer that
		// reached past Fg into lipgloss could not tint this theme.
		Border: BorderSet{
			TL: "+", TR: "+", BL: "+", BR: "+", H: "-", V: "|",
			TitleOpen: "[ ", TitleClose: " ]",
		},
		Pieces:  PieceSet{Letter: letterPieces, Empty: "."},
		Squares: SquareBracketed,
	})

	register(Theme{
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
		LightSquare: neonLightSqC,
		DarkSquare:  neonDarkSqC,
		LightPiece:  neonLightPC,
		DarkPiece:   neonDarkPC,
		Selected:    neonSelC,
		LegalMove:   neonLegalC,
		LastMove:    neonLastC,
		CheckSquare: neonCheckC,
		Border: BorderSet{
			TL: "╔", TR: "╗", BL: "╚", BR: "╝", H: "═", V: "║",
			TitleOpen: "« ", TitleClose: " »",
		},
		Pieces:         PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: "·"},
		Squares:        SquareTinted,
		SpacedHeadings: true,
	})

	register(Theme{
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
		LightSquare: parchmentLightSqC,
		DarkSquare:  parchmentDarkSqC,
		LightPiece:  parchmentLightPC,
		DarkPiece:   parchmentDarkPC,
		Selected:    parchmentSelC,
		LegalMove:   parchmentLegalC,
		LastMove:    parchmentLastC,
		CheckSquare: parchmentCheckC,
		Border: BorderSet{
			TL: "╭", TR: "╮", BL: "╰", BR: "╯", H: "─", V: "│",
			TitleOpen: "❧ ", TitleClose: " ",
		},
		Pieces:  PieceSet{Solid: solidPieces, Letter: letterPieces, Empty: "·"},
		Squares: SquareDotted,
	})
}
