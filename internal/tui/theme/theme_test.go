package theme

import (
	"strings"
	"testing"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func defaultAppearance() Appearance { return Default() }

// appearances is every combination the tests below must hold for: the plain
// switch off and on, over each palette and each piece style.
func appearances() []Appearance {
	var out []Appearance
	for _, p := range Palettes() {
		for _, style := range []PieceStyle{PiecePixel, PieceFigurine, PieceLetters} {
			for _, plain := range []bool{false, true} {
				a := Default().WithPlain(plain)
				a.Board, a.Pieces = p, style
				out = append(out, a)
			}
		}
	}
	return out
}

func TestPalettes(t *testing.T) {
	if got := strings.Join(PaletteNames(), ","); got != "walnut,tournament,slate" {
		t.Fatalf("PaletteNames() = %s, want walnut,tournament,slate (registration order is display order)", got)
	}
	if got := Walnut().Name; got != "walnut" {
		t.Fatalf("Walnut().Name = %q", got)
	}
	if got := Default().Board.Name; got != "walnut" {
		t.Fatalf("the default board is %q, want walnut", got)
	}
	for _, p := range Palettes() {
		got, ok := PaletteByName(p.Name)
		if !ok || got != p {
			t.Errorf("PaletteByName(%q) = %v, %v", p.Name, got, ok)
		}
		if p.Description == "" {
			t.Errorf("palette %s has no description — it is the gallery's discovery surface", p.Name)
		}
		for what, c := range map[string]Color{
			"light square": p.LightSquare, "dark square": p.DarkSquare, "white piece": p.LightPiece,
			"black piece": p.DarkPiece, "selected": p.Selected, "legal": p.LegalMove, "last move": p.LastMove, "check": p.CheckSquare,
		} {
			if _, _, _, ok := c.RGB(); !ok {
				t.Errorf("palette %s has no usable %s colour (%q)", p.Name, what, c)
			}
		}
	}
	for _, retired := range []string{"phosphor", "ivory", "neon", "parchment", "brutalist", "nope", ""} {
		if _, ok := PaletteByName(retired); ok {
			t.Errorf("PaletteByName(%q) found a palette; retired names are Legacy's business", retired)
		}
	}
	// A caller may not edit the registry through what it was handed.
	all := Palettes()
	all[0].Name = "changed"
	if Palettes()[0].Name != "walnut" {
		t.Error("Palettes() hands out the registry itself")
	}
}

func TestParsePieceStyle(t *testing.T) {
	for i, name := range PieceStyleNames() {
		got, ok := ParsePieceStyle(name)
		if !ok || got != PieceStyle(i) || got.String() != name {
			t.Errorf("ParsePieceStyle(%q) = %v, %v; String() = %q", name, got, ok, got.String())
		}
	}
	if _, ok := ParsePieceStyle("emoji"); ok {
		t.Error("an unknown piece style parsed")
	}
	if PieceStyle(99).String() != "pixel" {
		t.Error("an unknown style does not name the default")
	}
	if Default().Pieces != PiecePixel || !Default().Labels {
		t.Error("the default is lettered pixel pieces")
	}
}

// TestAllGlyphsAreOneColumn is the invariant the entire layout rests on: the
// board's cell arithmetic and every padded panel row assume single-column
// glyphs, and a double-width rune silently shears a whole frame.
func TestAllGlyphsAreOneColumn(t *testing.T) {
	names := []string{"lock", "on", "off", "dot", "check", "cross", "arrow", "down", "star", "dash", "pip", "pipoff", "unknown"}
	for _, a := range appearances() {
		for _, n := range names {
			g := a.Look.Glyph(n)
			if w := lipgloss.Width(g); w != 1 {
				t.Errorf("plain=%v Glyph(%q) = %q is %d columns, want 1", a.Plain(), n, g, w)
			}
		}
		for i := 0; i < 6; i++ {
			for _, white := range []bool{true, false} {
				p := a.Piece(i, white)
				if w := lipgloss.Width(p); w != 1 {
					t.Errorf("%s %s plain=%v Piece(%d, %v) = %q is %d columns, want 1", a.Board.Name, a.Pieces, a.Plain(), i, white, p, w)
				}
			}
		}
		b := a.Look.Border
		for _, part := range []string{b.TL, b.TR, b.BL, b.BR, b.H, b.V} {
			if w := lipgloss.Width(part); w != 1 {
				t.Errorf("plain=%v border part %q is %d columns, want 1", a.Plain(), part, w)
			}
		}
	}
}

func TestPieceOutOfRangeDoesNotPanic(t *testing.T) {
	a := defaultAppearance()
	for _, i := range []int{-1, 6, 99} {
		if got := a.Piece(i, true); got != " " {
			t.Errorf("Piece(%d) = %q, want a space", i, got)
		}
	}
}

// TestPieceGlyphsFollowTheStyle: the figurine is one solid glyph for both sides,
// Letters is the SAN letter for both, and plain mode is a FEN letter whatever
// the style says — with no colour, case is the only thing that tells the sides
// apart.
func TestPieceGlyphsFollowTheStyle(t *testing.T) {
	a := Default()
	a.Pieces = PieceFigurine
	if got := a.Piece(4, true); got != solidPieces[4] || got != a.Piece(4, false) {
		t.Errorf("figurine knight = %q / %q, want one solid glyph %q", got, a.Piece(4, false), solidPieces[4])
	}
	// Pixel is drawn by the sprites at Large and is a figurine below it.
	a.Pieces = PiecePixel
	if got := a.Piece(4, true); got != solidPieces[4] {
		t.Errorf("pixel's fallback glyph = %q, want the figurine", got)
	}
	a.Pieces = PieceLetters
	if w, b := a.Piece(0, true), a.Piece(0, false); w != "K" || b != "K" {
		t.Errorf("letters king = %q / %q, want K for both sides (ink tells them apart)", w, b)
	}
	for _, style := range []PieceStyle{PiecePixel, PieceFigurine, PieceLetters} {
		p := Default().WithPlain(true)
		p.Pieces = style
		if w, b := p.Piece(0, true), p.Piece(0, false); w != "K" || b != "k" {
			t.Errorf("plain %s king = %q / %q, want K / k", style, w, b)
		}
		if got := p.Piece(5, true); got != "P" {
			t.Errorf("plain %s white pawn = %q, want P", style, got)
		}
	}
}

// TestPlainEmitsNoColour: the plain look is genuinely colourless — no token,
// and nothing built through a style constructor, carries an SGR colour.
func TestPlainEmitsNoColour(t *testing.T) {
	th := PlainLook()
	for _, s := range []string{
		th.Fg("#ff0000").Render("x"),
		th.FgBg("#ff0000", "#00ff00").Render("x"),
		th.InkStyle().Render("x"),
		th.AccentStyle().Render("x"),
		th.DangerStyle().Render("x"),
	} {
		if strings.Contains(s, "38;2") || strings.Contains(s, "48;2") {
			t.Errorf("plain emitted a colour sequence: %q", s)
		}
	}
	for name, c := range map[string]Color{
		"Bg": th.Bg, "Panel": th.Panel, "Ink": th.Ink, "Dim": th.Dim, "Accent": th.Accent, "Warn": th.Warn,
		"Danger": th.Danger, "Good": th.Good, "Band": th.Band, "Lift": th.Lift, "Line": th.Line,
		"Subtle": th.Subtle, "Faint": th.Faint, "AccentDim": th.AccentDim, "Selected": th.Selected,
	} {
		if c != "" {
			t.Errorf("the plain look has a %s token %q; it must stay colourless", name, c)
		}
	}
}

// TestWithPlainKeepsEveryOtherChoice: plain is an overlay. Turning it on and off
// again gives back exactly the appearance the player chose, not a default.
func TestWithPlainKeepsEveryOtherChoice(t *testing.T) {
	slate, _ := PaletteByName("slate")
	a := Default()
	a.Board, a.Pieces, a.Labels, a.Size = slate, PieceLetters, false, SizeStandard

	on := a.WithPlain(true)
	if !on.Plain() || !on.Look.Plain || on.Look.Border.H != "-" {
		t.Fatalf("WithPlain(true) is not the plain look: %+v", on.Look)
	}
	if on.Board != slate || on.Pieces != PieceLetters || on.Labels || on.Size != SizeStandard {
		t.Errorf("turning plain on lost a choice: %+v", on)
	}
	if off := on.WithPlain(false); off != a {
		t.Errorf("plain on then off = %+v, want %+v", off, a)
	}
	if a.Plain() || Default().Plain() {
		t.Error("an appearance is not plain until it is asked to be")
	}
}

func TestFold(t *testing.T) {
	ascii := PlainLook()
	unicodeChrome := Clubhouse()

	in := "a — b · c … d → e ↑ ↓ ● ○ ★ ✓ ✕ ⚿ “q” ‘r’"
	if got := unicodeChrome.Fold(in); got != in {
		t.Fatalf("a non-ASCII theme must not fold: %q", got)
	}

	got := ascii.Fold(in)
	for i, r := range got {
		if r > unicode.MaxASCII {
			t.Fatalf("Fold left %q (U+%04X) at %d", r, r, i)
		}
	}
	// The fold must be width-preserving, or padding computed before it is
	// wrong afterwards.
	if lipgloss.Width(got) != lipgloss.Width(in) {
		t.Fatalf("Fold changed the display width: %d -> %d (%q)",
			lipgloss.Width(in), lipgloss.Width(got), got)
	}
	// An unmapped rune becomes visible damage, not a silent shift.
	if got := ascii.Fold("日"); got != "?" {
		t.Fatalf("Fold(unmapped) = %q, want ?", got)
	}
}

func TestPadRow(t *testing.T) {
	th := Clubhouse()
	// The fill is now an SGR background span for a colour theme (see Fill),
	// not plain spaces — strip it to check the text, and check separately
	// that it really did paint something.
	if got := ansi.Strip(th.PadRow("abc", 6)); got != "abc   " {
		t.Fatalf("PadRow short, stripped = %q", got)
	}
	if got := th.PadRow("abc", 6); !strings.Contains(got, "\x1b[48;") {
		t.Fatalf("PadRow short = %q, want the padding painted with the panel background", got)
	}
	if got := lipgloss.Width(th.PadRow("abcdefghij", 5)); got != 5 {
		t.Fatalf("PadRow long is %d columns, want 5", got)
	}
	if got := th.PadRow("abcdefghij", 5); !strings.HasSuffix(got, "…") {
		t.Fatalf("PadRow long = %q, want an ellipsis", got)
	}
	if got := th.PadRow("abc", 0); got != "" {
		t.Fatalf("PadRow to zero = %q", got)
	}
	ascii := PlainLook()
	if got := ascii.PadRow("abcdefghij", 5); strings.Contains(got, "…") {
		t.Fatalf("ASCII PadRow used a Unicode ellipsis: %q", got)
	}
	if got := ascii.PadRow("abc", 6); got != "abc   " {
		t.Fatalf("ASCII PadRow short = %q, want plain spaces — plain paints nothing", got)
	}
}

// TestPanelIsExactlyTheSizeAsked: every layout in internal/tui/view depends on
// Panel returning the rectangle it was asked for, whatever the body was.
func TestPanelIsExactlyTheSizeAsked(t *testing.T) {
	for _, th := range []Look{Clubhouse(), PlainLook()} {
		for _, body := range []string{
			"",
			"one line",
			strings.Repeat("a very long row that will not fit ", 8),
			strings.Join([]string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j"}, "\n"),
		} {
			for _, size := range []struct{ w, h int }{{20, 5}, {80, 24}, {120, 30}, {4, 3}} {
				got := Panel(th, "TITLE", size.w, size.h, body, "")
				lines := strings.Split(got, "\n")
				if len(lines) != size.h {
					t.Fatalf("plain=%v Panel(%d,%d) has %d rows, want %d",
						th.Plain, size.w, size.h, len(lines), size.h)
				}
				for i, line := range lines {
					if w := lipgloss.Width(line); w != size.w {
						t.Fatalf("plain=%v Panel(%d,%d) row %d is %d columns, want %d: %q",
							th.Plain, size.w, size.h, i, w, size.w, ansi.Strip(line))
					}
				}
			}
		}
	}
}

func TestPanelTruncatesLongBodyRows(t *testing.T) {
	th := Clubhouse()
	got := Panel(th, "T", 20, 3, strings.Repeat("x", 100), "")
	if !strings.Contains(got, "…") {
		t.Fatalf("an over-long body row was not truncated with an ellipsis:\n%s", got)
	}
}

func TestPanelTruncatesLongTitles(t *testing.T) {
	th := Clubhouse()
	got := Panel(th, strings.Repeat("TITLE ", 40), 20, 3, "", "")
	for i, line := range strings.Split(got, "\n") {
		if w := lipgloss.Width(line); w != 20 {
			t.Fatalf("row %d is %d columns, want 20: %q", i, w, ansi.Strip(line))
		}
	}
}

func TestPanelDegradesBelowMinimumSize(t *testing.T) {
	th := Clubhouse()
	if got := Panel(th, "T", 3, 3, "body", ""); got != "body" {
		t.Fatalf("Panel too narrow = %q, want the body back unchanged", got)
	}
	if got := Panel(th, "T", 20, 2, "body", ""); got != "body" {
		t.Fatalf("Panel too short = %q, want the body back unchanged", got)
	}
}

func TestRule(t *testing.T) {
	th := Clubhouse()
	if got := lipgloss.Width(th.Rule(10, "")); got != 10 {
		t.Fatalf("Rule(10) is %d columns", got)
	}
	if got := th.Rule(0, ""); got != "" {
		t.Fatalf("Rule(0) = %q", got)
	}
}

func TestParseBoardSize(t *testing.T) {
	cases := []struct {
		in   string
		want BoardSize
		ok   bool
	}{
		{"auto", SizeAuto, true},
		{"compact", SizeCompact, true},
		{"standard", SizeStandard, true},
		{"large", SizeLarge, true},
		{"huge", SizeAuto, false},
		{"", SizeAuto, false},
	}
	for _, c := range cases {
		got, ok := ParseBoardSize(c.in)
		if got != c.want || ok != c.ok {
			t.Errorf("ParseBoardSize(%q) = (%v, %v), want (%v, %v)", c.in, got, ok, c.want, c.ok)
		}
	}
	if got := SizeCompact.String(); got != "compact" {
		t.Errorf("SizeCompact.String() = %q", got)
	}
	if got := BoardSize(99).String(); got != "auto" {
		t.Errorf("an unknown size stringifies to %q, want the auto fallback", got)
	}
}

// TestClubhouseIsTheDocumentedPalette pins every hex value to the token table
// in docs/redesign-v2/README.md. Changing one is a design decision, so it
// should take a change to this test and that table together.
func TestClubhouseIsTheDocumentedPalette(t *testing.T) {
	c := Clubhouse()
	for name, pair := range map[string][2]Color{
		"Ground (Bg)":    {c.Bg, "#0d1512"},
		"Ground (Panel)": {c.Panel, "#0d1512"},
		"Band":           {c.Band, "#111c18"},
		"Lift":           {c.Lift, "#1b2b24"},
		"Line":           {c.Line, "#323d36"},
		"Ink":            {c.Ink, "#eee6d2"},
		"Subtle":         {c.Subtle, "#bdb6a2"},
		"Muted (Dim)":    {c.Dim, "#87958c"},
		"Faint":          {c.Faint, "#55655c"},
		"Brass (Accent)": {c.Accent, "#e8b860"},
		"BrassDim":       {c.AccentDim, "#8f6f2a"},
		"Good":           {c.Good, "#8fdc96"},
		"Warn":           {c.Warn, "#f4a64a"},
		"Bad (Danger)":   {c.Danger, "#ff6b5e"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("clubhouse %s = %q, want %q", name, pair[0], pair[1])
		}
	}
	if c.Border.TL != "┌" || c.Border.H != "─" || c.Border.V != "│" {
		t.Errorf("clubhouse borders must be the light single line, got %+v", c.Border)
	}

	w := Walnut()
	for name, pair := range map[string][2]Color{
		"light square": {w.LightSquare, "#c9a774"},
		"dark square":  {w.DarkSquare, "#86582c"},
		"white piece":  {w.LightPiece, "#fff9ec"},
		"black piece":  {w.DarkPiece, "#231c17"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("walnut %s = %q, want %q", name, pair[0], pair[1])
		}
	}
}

// TestClubhouseTextIsLegible holds every text token to a WCAG ratio on the
// ground it is drawn on. Body text and anything a player must read to act
// (ink, subtle, muted, the semantic colours) clears AA; Faint is the one
// deliberately quiet token — locked and disabled text — and is held to 3:1.
func TestClubhouseTextIsLegible(t *testing.T) {
	c := Clubhouse()
	for _, tc := range []struct {
		name string
		fg   Color
		min  float64
	}{
		{"Ink", c.Ink, 7}, {"Subtle", c.Subtle, 7}, {"Dim", c.Dim, 4.5},
		{"Accent", c.Accent, 7}, {"Good", c.Good, 4.5}, {"Warn", c.Warn, 4.5}, {"Danger", c.Danger, 4.5},
		{"Faint", c.Faint, 3},
	} {
		if got := ContrastRatio(tc.fg, c.Panel); got < tc.min {
			t.Errorf("%s on the ground is %.2f:1, want >= %.1f:1", tc.name, got, tc.min)
		}
	}
	// A focused card sits on Lift: what is read there must still clear AA.
	for name, fg := range map[string]Color{"Ink": c.Ink, "Subtle": c.Subtle, "Accent": c.Accent, "Dim": c.Dim} {
		if got := ContrastRatio(fg, c.Lift); got < 4.5 {
			t.Errorf("%s on Lift is %.2f:1, want >= 4.5:1", name, got)
		}
	}
}

// TestClubhouseCarriesTheWholeTokenLadder: renderers rely on the ladder being
// complete, and a focused card is told from an idle one by its fill.
func TestClubhouseCarriesTheWholeTokenLadder(t *testing.T) {
	c := Clubhouse()
	for name, v := range map[string]Color{
		"Band": c.Band, "Lift": c.Lift, "Line": c.Line, "Subtle": c.Subtle, "Faint": c.Faint, "AccentDim": c.AccentDim,
	} {
		if v == "" {
			t.Errorf("clubhouse has no %s token", name)
		}
	}
	if c.Lift == c.Panel {
		t.Error("Lift equals Panel, so a focused card would have no fill")
	}
}

func TestDimStyleUsesFaintOnlyWhereThereIsNoColour(t *testing.T) {
	club := Clubhouse()
	if s := club.DimStyle().Render("x"); strings.Contains(s, "\x1b[2;") || strings.Contains(s, "\x1b[2m") {
		t.Errorf("a coloured theme must dim by colour alone, got %q", s)
	}
	br := PlainLook()
	if s := br.DimStyle().Render("x"); !strings.Contains(s, "\x1b[2m") {
		t.Errorf("the plain theme has no colour, so dim text must be faint, got %q", s)
	}
}

// TestRetiredNamesStillParse is the compatibility contract for CHESS_THEME,
// CHESS_BOARD_THEME and the gallery flags: every name that was valid before the
// retirement still parses, and means the nearest thing that exists.
func TestRetiredNamesStillParse(t *testing.T) {
	boards := map[string]Choice{
		"walnut": {Palette: "walnut"}, "tournament": {Palette: "tournament"}, "slate": {Palette: "slate"},
		"ivory": {Palette: "walnut"}, "parchment": {Palette: "walnut"},
		"phosphor": {Palette: "slate"}, "neon": {Palette: "slate"},
		"brutalist": {Palette: "walnut", Plain: true},
	}
	for name, want := range boards {
		if got, ok := ParseBoardChoice(name); !ok || got != want {
			t.Errorf("ParseBoardChoice(%q) = %+v, %v; want %+v", name, got, ok, want)
		}
	}
	for _, bad := range []string{"", "solarized", "Walnut", "match", "clubhouse"} {
		if _, ok := ParseBoardChoice(bad); ok {
			t.Errorf("ParseBoardChoice(%q) parsed", bad)
		}
	}

	chromes := map[string]Choice{
		"clubhouse": {Palette: "walnut"},
		"ivory":     {Palette: "walnut"}, "parchment": {Palette: "walnut"},
		"phosphor": {Palette: "slate"}, "neon": {Palette: "slate"},
		"brutalist": {Palette: "walnut", Plain: true},
	}
	for name, want := range chromes {
		if got, ok := ParseChromeChoice(name); !ok || got != want {
			t.Errorf("ParseChromeChoice(%q) = %+v, %v; want %+v", name, got, ok, want)
		}
	}
	for _, bad := range []string{"", "solarized", "walnut", "tournament", "slate", "match"} {
		if _, ok := ParseChromeChoice(bad); ok {
			t.Errorf("ParseChromeChoice(%q) parsed: a palette is not a chrome", bad)
		}
	}
}

// TestChoiceNamesAreSortedAndComplete: the names an error message lists are the
// ones that parse, in a stable order.
func TestChoiceNamesAreSortedAndComplete(t *testing.T) {
	if got, want := strings.Join(ChromeChoiceNames(), ","), "brutalist,clubhouse,ivory,neon,parchment,phosphor"; got != want {
		t.Errorf("ChromeChoiceNames() = %s, want %s", got, want)
	}
	if got, want := strings.Join(BoardChoiceNames(), ","), "brutalist,ivory,neon,parchment,phosphor,slate,tournament,walnut"; got != want {
		t.Errorf("BoardChoiceNames() = %s, want %s", got, want)
	}
	for _, n := range BoardChoiceNames() {
		if _, ok := ParseBoardChoice(n); !ok {
			t.Errorf("%q is listed but does not parse", n)
		}
	}
	for _, n := range ChromeChoiceNames() {
		if _, ok := ParseChromeChoice(n); !ok {
			t.Errorf("%q is listed but does not parse", n)
		}
	}
}

// TestTheASCIIFoldTable pins every stand-in plain mode uses, so none is an
// arbitrary letter: a chosen tick is an asterisk (it was a "y", which read as a
// typo after every chosen option), a cross is an x, a lock a hash, a marker an
// arrow, a pip a hash or a dash. Each is one column, which is what keeps padding
// computed before the fold correct after it.
func TestTheASCIIFoldTable(t *testing.T) {
	want := map[rune]rune{
		'—': '-', '–': '-', '·': '.', '•': '.', '…': '~',
		'→': '>', '▸': '>', '←': '<', '↑': '^', '↓': 'v',
		'●': '*', '○': 'o', '★': '*', '◆': '*', '◇': '*',
		'✓': '*', '✕': 'x', '⚿': '#', '❧': '*', '■': '#', '□': '-',
		'“': '"', '”': '"', '‘': '\'', '’': '\'',
		'│': '|', '┃': '|', '║': '|', '─': '-', '━': '-', '═': '-',
	}
	if len(asciiFolds) != len(want) {
		t.Errorf("the fold has %d entries, this test pins %d: add the new one here with its reason", len(asciiFolds), len(want))
	}
	for r, w := range want {
		if got, ok := asciiFolds[r]; !ok || got != w {
			t.Errorf("%q folds to %q (present %v), want %q", r, got, ok, w)
		}
	}
	for r, f := range asciiFolds {
		if f >= unicode.MaxASCII || unicode.IsLetter(f) && f != 'x' && f != 'o' && f != 'v' {
			t.Errorf("%q folds to the letter %q, which reads as text rather than as a mark", r, f)
		}
	}
	// The named glyphs of a plain look are the same stand-ins the fold gives their
	// Unicode forms.
	plain, colour := PlainLook(), Clubhouse()
	for _, name := range []string{"lock", "on", "off", "dot", "check", "cross", "arrow", "down", "up", "star", "dash", "pip", "pipoff"} {
		u := []rune(colour.Glyph(name))[0]
		if got := plain.Glyph(name); got != string(asciiFolds[u]) {
			t.Errorf("Glyph(%q) is %q in plain mode, but its Unicode form %q folds to %q", name, got, u, asciiFolds[u])
		}
	}
	if got := plain.Glyph("check"); got != "*" {
		t.Errorf("the chosen tick is %q in plain mode, want *", got)
	}
}
