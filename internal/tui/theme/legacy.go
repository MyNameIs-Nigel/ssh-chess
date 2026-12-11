package theme

import "sort"

// Names the game once offered and has retired. Operators still have them in
// CHESS_THEME and CHESS_BOARD_THEME, and a database may still hold them, so they
// stay readable: each maps to the nearest thing that still exists. There is one
// look now, so every retired chrome name means Clubhouse, except brutalist,
// which was the ASCII-only look and is now the Plain switch.
//
// The same mapping is written as SQL in internal/store's v3 migration, which
// rewrites stored rows once; a test in internal/server holds the two together.

// legacyBoards maps each retired board name to a palette. Brutalist has no
// palette of its own: it was plain mode, so it maps to Walnut and the caller
// turns Plain on (see Legacy).
var legacyBoards = map[string]string{
	"ivory":     "walnut",
	"parchment": "walnut",
	"phosphor":  "slate",
	"neon":      "slate",
	"brutalist": "walnut",
}

// LegacyChromes are the retired CHESS_THEME names, which are valid input still.
var legacyChromes = []string{"phosphor", "ivory", "brutalist", "neon", "parchment"}

// Choice is a board name read from outside — an environment variable, a flag, a
// stored row — resolved to the palette it means and whether it asks for plain
// mode.
type Choice struct {
	Palette string
	Plain   bool
}

// ParseBoardChoice resolves a board name: a current palette stands for itself,
// a retired one for the palette it became, and brutalist for Walnut with Plain
// on. ok is false for anything else.
func ParseBoardChoice(name string) (Choice, bool) {
	if _, ok := PaletteByName(name); ok {
		return Choice{Palette: name}, true
	}
	if p, ok := legacyBoards[name]; ok {
		return Choice{Palette: p, Plain: name == "brutalist"}, true
	}
	return Choice{}, false
}

// BoardChoiceNames is every name ParseBoardChoice accepts, sorted, for error
// messages.
func BoardChoiceNames() []string {
	out := PaletteNames()
	for n := range legacyBoards {
		out = append(out, n)
	}
	sort.Strings(out)
	return out
}

// ParseChromeChoice resolves a CHESS_THEME name. There is one look, so the only
// thing a name decides is plain mode: brutalist is plain, clubhouse and every
// retired name are not. The Choice's palette is the board that name came with
// ("match" in CHESS_BOARD_THEME follows it), so a deployment that set
// CHESS_THEME=phosphor keeps a blue board.
func ParseChromeChoice(name string) (Choice, bool) {
	if name == "clubhouse" {
		return Choice{Palette: Walnut().Name}, true
	}
	for _, n := range legacyChromes {
		if n == name {
			return ParseBoardChoice(name)
		}
	}
	return Choice{}, false
}

// ChromeChoiceNames is every name ParseChromeChoice accepts, sorted.
func ChromeChoiceNames() []string {
	out := append([]string{"clubhouse"}, legacyChromes...)
	sort.Strings(out)
	return out
}
