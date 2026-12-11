package theme

import (
	"math"
	"strings"
	"testing"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

// appearances zips ChromeAll and BoardAll by index into the five combined
// identities used throughout this package's own tests — the two registries
// are independent, but they share the same five names in the same
// registration order.
func appearances() []Appearance {
	chromes, boards := ChromeAll(), BoardAll()
	out := make([]Appearance, len(chromes))
	for i := range chromes {
		out[i] = Appearance{Chrome: chromes[i], Board: boards[i], Size: SizeAuto}
	}
	return out
}

func appearanceByName(name string) (Appearance, bool) {
	c, ok := ChromeByName(name)
	if !ok {
		return Appearance{}, false
	}
	b, ok := BoardByName(name)
	if !ok {
		return Appearance{}, false
	}
	return Appearance{Chrome: c, Board: b, Size: SizeAuto}, true
}

func defaultAppearance() Appearance {
	return Appearance{Chrome: DefaultChrome(), Board: DefaultBoard(), Size: SizeAuto}
}

func TestRegistry(t *testing.T) {
	chromes, boards := ChromeAll(), BoardAll()
	if len(chromes) != 6 {
		t.Fatalf("ChromeAll() returned %d themes, want 6", len(chromes))
	}
	if len(boards) != 6 {
		t.Fatalf("BoardAll() returned %d themes, want 6", len(boards))
	}
	if got := DefaultChrome().Name; got != "clubhouse" {
		t.Fatalf("DefaultChrome().Name = %q, want clubhouse — the finished GAMBIT look", got)
	}
	if got := DefaultBoard().Name; got != "walnut" {
		t.Fatalf("DefaultBoard().Name = %q, want walnut", got)
	}

	// Registration order is display order. The two registries no longer share
	// names: the default pairing is clubhouse chrome with the walnut board.
	wantChrome := []string{"clubhouse", "phosphor", "ivory", "brutalist", "neon", "parchment"}
	wantBoard := []string{"walnut", "phosphor", "ivory", "brutalist", "neon", "parchment"}
	if got := ChromeNames(); strings.Join(got, ",") != strings.Join(wantChrome, ",") {
		t.Fatalf("ChromeNames() = %v, want %v (registration order is display order)", got, wantChrome)
	}
	if got := BoardNames(); strings.Join(got, ",") != strings.Join(wantBoard, ",") {
		t.Fatalf("BoardNames() = %v, want %v (registration order is display order)", got, wantBoard)
	}

	for _, name := range wantChrome {
		th, ok := ChromeByName(name)
		if !ok {
			t.Fatalf("ChromeByName(%q) not found", name)
		}
		if th.Name != name {
			t.Errorf("ChromeByName(%q).Name = %q", name, th.Name)
		}
		if th.Description == "" {
			t.Errorf("chrome %s has no description — it is the gallery's discovery surface", name)
		}
		if th.Border.H == "" || th.Border.V == "" || th.Border.TL == "" {
			t.Errorf("chrome %s has an incomplete border set", name)
		}
	}
	for _, name := range wantBoard {
		bd, ok := BoardByName(name)
		if !ok {
			t.Fatalf("BoardByName(%q) not found", name)
		}
		if bd.Name != name {
			t.Errorf("BoardByName(%q).Name = %q", name, bd.Name)
		}
		if bd.Description == "" {
			t.Errorf("board %s has no description", name)
		}
		if bd.Pieces.Letter[0] == "" {
			t.Errorf("board %s has no letter pieces — every board needs the ASCII fallback", name)
		}
	}

	if _, ok := ChromeByName("nope"); ok {
		t.Error("ChromeByName found an unregistered theme")
	}
	if _, ok := BoardByName("nope"); ok {
		t.Error("BoardByName found an unregistered theme")
	}
}

// TestAllGlyphsAreOneColumn is the invariant the entire layout rests on: the
// board's cell arithmetic and every padded panel row assume single-column
// glyphs, and a double-width rune silently shears a whole frame.
func TestAllGlyphsAreOneColumn(t *testing.T) {
	names := []string{"lock", "on", "off", "dot", "check", "cross", "arrow", "down", "star", "dash", "unknown"}
	for _, a := range appearances() {
		for _, n := range names {
			g := a.Chrome.Glyph(n)
			if w := lipgloss.Width(g); w != 1 {
				t.Errorf("%s.Glyph(%q) = %q is %d columns, want 1", a.Chrome.Name, n, g, w)
			}
		}
		for i := 0; i < 6; i++ {
			for _, white := range []bool{true, false} {
				p := a.Piece(i, white)
				if w := lipgloss.Width(p); w != 1 {
					t.Errorf("%s.Piece(%d, %v) = %q is %d columns, want 1", a.Board.Name, i, white, p, w)
				}
			}
		}
		if w := lipgloss.Width(a.Board.Pieces.Empty); w != 1 {
			t.Errorf("%s empty glyph %q is %d columns, want 1", a.Board.Name, a.Board.Pieces.Empty, w)
		}
		for _, part := range []string{a.Chrome.Border.TL, a.Chrome.Border.TR, a.Chrome.Border.BL, a.Chrome.Border.BR, a.Chrome.Border.H, a.Chrome.Border.V} {
			if w := lipgloss.Width(part); w != 1 {
				t.Errorf("%s border part %q is %d columns, want 1", a.Chrome.Name, part, w)
			}
		}
	}
}

func TestPieceOutOfRangeDoesNotPanic(t *testing.T) {
	a := defaultAppearance()
	if got := a.Piece(-1, true); got != a.Board.Pieces.Empty {
		t.Errorf("Piece(-1) = %q, want the empty glyph", got)
	}
	if got := a.Piece(99, true); got != a.Board.Pieces.Empty {
		t.Errorf("Piece(99) = %q, want the empty glyph", got)
	}
}

// TestASCIIThemeUsesFENCase: with no colour available, uppercase-vs-lowercase
// is the only thing left to tell the two sides apart.
func TestASCIIThemeUsesFENCase(t *testing.T) {
	a, _ := appearanceByName("brutalist")
	if got := a.Piece(0, true); got != "K" {
		t.Errorf("white king = %q, want K", got)
	}
	if got := a.Piece(0, false); got != "k" {
		t.Errorf("black king = %q, want k", got)
	}
}

func TestASCIIThemeEmitsNoColour(t *testing.T) {
	th, _ := ChromeByName("brutalist")
	for _, s := range []string{
		th.Fg("#ff0000").Render("x"),
		th.FgBg("#ff0000", "#00ff00").Render("x"),
		th.InkStyle().Render("x"),
		th.AccentStyle().Render("x"),
		th.DangerStyle().Render("x"),
	} {
		if strings.Contains(s, "38;2") || strings.Contains(s, "48;2") {
			t.Errorf("brutalist emitted a colour sequence: %q", s)
		}
	}
}

// TestBrutalistChromeForcesASCIIBoardRegardlessOfStoredBoard is the
// compatibility-dominance contract: a non-ASCII board theme combined with
// Brutalist chrome must still suppress board colour and Unicode glyphs.
func TestBrutalistChromeForcesASCIIBoardRegardlessOfStoredBoard(t *testing.T) {
	brutalistChrome, _ := ChromeByName("brutalist")
	ivoryBoard, _ := BoardByName("ivory")
	a := Appearance{Chrome: brutalistChrome, Board: ivoryBoard, Size: SizeAuto}

	if got := a.SquareStyle(); got != SquareBracketed {
		t.Fatalf("SquareStyle() = %v, want SquareBracketed under an ASCII-only chrome", got)
	}
	if got := a.Piece(0, true); got != "K" {
		t.Errorf("Piece(king, white) = %q, want the letter fallback K", got)
	}
	if s := a.BoardFg(ivoryBoard.LightPiece).Render("x"); strings.Contains(s, "38;2") {
		t.Errorf("BoardFg emitted colour under an ASCII-only chrome: %q", s)
	}
	if s := a.BoardFgBg(ivoryBoard.LightPiece, ivoryBoard.LightSquare).Render("x"); strings.Contains(s, "48;2") {
		t.Errorf("BoardFgBg emitted a background colour under an ASCII-only chrome: %q", s)
	}
	// The board's own name is retained, not overwritten — the whole point of
	// keeping Board and Chrome independent.
	if a.Board.Name != "ivory" {
		t.Errorf("Board.Name = %q, want ivory to be retained", a.Board.Name)
	}
}

// TestBrutalistBoardIsBracketedUnderAnyChrome: the Brutalist board choice
// keeps its bracketed presentation even paired with a non-ASCII chrome — only
// the board is plain, not the whole frame.
func TestBrutalistBoardIsBracketedUnderAnyChrome(t *testing.T) {
	ivoryChrome, _ := ChromeByName("ivory")
	brutalistBoard, _ := BoardByName("brutalist")
	a := Appearance{Chrome: ivoryChrome, Board: brutalistBoard, Size: SizeAuto}

	if a.ASCIIOnly() {
		t.Fatal("ivory chrome must not report ASCIIOnly")
	}
	if got := a.SquareStyle(); got != SquareBracketed {
		t.Fatalf("SquareStyle() = %v, want SquareBracketed from the stored board choice", got)
	}
}

func TestFold(t *testing.T) {
	ascii, _ := ChromeByName("brutalist")
	unicodeChrome := DefaultChrome()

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

func TestHeadline(t *testing.T) {
	neon, _ := ChromeByName("neon")
	if got := neon.Headline("GAMBIT"); got != "G A M B I T" {
		t.Fatalf("neon headline = %q", got)
	}
	if got := DefaultChrome().Headline("GAMBIT"); got != "GAMBIT" {
		t.Fatalf("default theme headline = %q, want it left alone", got)
	}
	if got := neon.Headline(""); got != "" {
		t.Fatalf("empty headline = %q", got)
	}
}

func TestPadRow(t *testing.T) {
	th := DefaultChrome()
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
	ascii, _ := ChromeByName("brutalist")
	if got := ascii.PadRow("abcdefghij", 5); strings.Contains(got, "…") {
		t.Fatalf("ASCII PadRow used a Unicode ellipsis: %q", got)
	}
	if got := ascii.PadRow("abc", 6); got != "abc   " {
		t.Fatalf("ASCII PadRow short = %q, want plain spaces — brutalist paints nothing", got)
	}
}

// TestPanelIsExactlyTheSizeAsked: every layout in internal/tui/view depends on
// Panel returning the rectangle it was asked for, whatever the body was.
func TestPanelIsExactlyTheSizeAsked(t *testing.T) {
	for _, th := range ChromeAll() {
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
					t.Fatalf("%s Panel(%d,%d) has %d rows, want %d",
						th.Name, size.w, size.h, len(lines), size.h)
				}
				for i, line := range lines {
					if w := lipgloss.Width(line); w != size.w {
						t.Fatalf("%s Panel(%d,%d) row %d is %d columns, want %d: %q",
							th.Name, size.w, size.h, i, w, size.w, ansi.Strip(line))
					}
				}
			}
		}
	}
}

func TestPanelTruncatesLongBodyRows(t *testing.T) {
	th := DefaultChrome()
	got := Panel(th, "T", 20, 3, strings.Repeat("x", 100), "")
	if !strings.Contains(got, "…") {
		t.Fatalf("an over-long body row was not truncated with an ellipsis:\n%s", got)
	}
}

func TestPanelTruncatesLongTitles(t *testing.T) {
	th := DefaultChrome()
	got := Panel(th, strings.Repeat("TITLE ", 40), 20, 3, "", "")
	for i, line := range strings.Split(got, "\n") {
		if w := lipgloss.Width(line); w != 20 {
			t.Fatalf("row %d is %d columns, want 20: %q", i, w, ansi.Strip(line))
		}
	}
}

func TestPanelDegradesBelowMinimumSize(t *testing.T) {
	th := DefaultChrome()
	if got := Panel(th, "T", 3, 3, "body", ""); got != "body" {
		t.Fatalf("Panel too narrow = %q, want the body back unchanged", got)
	}
	if got := Panel(th, "T", 20, 2, "body", ""); got != "body" {
		t.Fatalf("Panel too short = %q, want the body back unchanged", got)
	}
}

func TestRule(t *testing.T) {
	th := DefaultChrome()
	if got := lipgloss.Width(th.Rule(10, "")); got != 10 {
		t.Fatalf("Rule(10) is %d columns", got)
	}
	if got := th.Rule(0, ""); got != "" {
		t.Fatalf("Rule(0) = %q", got)
	}
}

func TestSortedNamesIsStableForErrorMessages(t *testing.T) {
	got := ChromeSortedNames()
	want := []string{"brutalist", "clubhouse", "ivory", "neon", "parchment", "phosphor"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("ChromeSortedNames() = %v, want %v", got, want)
	}
	// ChromeNames() must not be perturbed by ChromeSortedNames sorting a
	// shared slice.
	if ChromeNames()[0] != "clubhouse" {
		t.Fatal("ChromeSortedNames mutated the registry order")
	}

	gotBoard := BoardSortedNames()
	wantBoard := []string{"brutalist", "ivory", "neon", "parchment", "phosphor", "walnut"}
	if strings.Join(gotBoard, ",") != strings.Join(wantBoard, ",") {
		t.Fatalf("BoardSortedNames() = %v, want %v", gotBoard, wantBoard)
	}
	if BoardNames()[0] != "walnut" {
		t.Fatal("BoardSortedNames mutated the registry order")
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
	c, ok := ChromeByName("clubhouse")
	if !ok {
		t.Fatal("clubhouse is not registered")
	}
	for name, pair := range map[string][2]Color{
		"Ground (Bg)":    {c.Bg, "#0d1512"},
		"Ground (Panel)": {c.Panel, "#0d1512"},
		"Band":           {c.Band, "#111c18"},
		"Lift":           {c.Lift, "#1b2b24"},
		"Line":           {c.Line, "#2a3c34"},
		"Ink":            {c.Ink, "#eee6d2"},
		"Subtle":         {c.Subtle, "#bdb6a2"},
		"Muted (Dim)":    {c.Dim, "#87958c"},
		"Faint":          {c.Faint, "#55655c"},
		"Brass (Accent)": {c.Accent, "#e8b860"},
		"BrassDim":       {c.AccentDim, "#8f6f37"},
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

	w, ok := BoardByName("walnut")
	if !ok {
		t.Fatal("walnut is not registered")
	}
	for name, pair := range map[string][2]Color{
		"light square": {w.LightSquare, "#c9a774"},
		"dark square":  {w.DarkSquare, "#86583a"},
		"white piece":  {w.LightPiece, "#fff9ec"},
		"black piece":  {w.DarkPiece, "#231c17"},
	} {
		if pair[0] != pair[1] {
			t.Errorf("walnut %s = %q, want %q", name, pair[0], pair[1])
		}
	}
	if w.Squares != SquareTinted {
		t.Error("walnut must be a tinted board")
	}
}

func luminance(c Color) float64 {
	r, g, b, _ := c.RGB()
	ch := func(v uint8) float64 {
		f := float64(v) / 255
		if f <= 0.03928 {
			return f / 12.92
		}
		return math.Pow((f+0.055)/1.055, 2.4)
	}
	return 0.2126*ch(r) + 0.7152*ch(g) + 0.0722*ch(b)
}

func contrast(a, b Color) float64 {
	la, lb := luminance(a), luminance(b)
	if la < lb {
		la, lb = lb, la
	}
	return (la + 0.05) / (lb + 0.05)
}

// TestClubhouseTextIsLegible holds every text token to a WCAG ratio on the
// ground it is drawn on. Body text and anything a player must read to act
// (ink, subtle, muted, the semantic colours) clears AA; Faint is the one
// deliberately quiet token — locked and disabled text — and is held to 3:1.
func TestClubhouseTextIsLegible(t *testing.T) {
	c, _ := ChromeByName("clubhouse")
	for _, tc := range []struct {
		name string
		fg   Color
		min  float64
	}{
		{"Ink", c.Ink, 7}, {"Subtle", c.Subtle, 7}, {"Dim", c.Dim, 4.5},
		{"Accent", c.Accent, 7}, {"Good", c.Good, 4.5}, {"Warn", c.Warn, 4.5}, {"Danger", c.Danger, 4.5},
		{"Faint", c.Faint, 3},
	} {
		if got := contrast(tc.fg, c.Panel); got < tc.min {
			t.Errorf("%s on the ground is %.2f:1, want >= %.1f:1", tc.name, got, tc.min)
		}
	}
	// A focused card sits on Lift: what is read there must still clear AA.
	for name, fg := range map[string]Color{"Ink": c.Ink, "Subtle": c.Subtle, "Accent": c.Accent, "Dim": c.Dim} {
		if got := contrast(fg, c.Lift); got < 4.5 {
			t.Errorf("%s on Lift is %.2f:1, want >= 4.5:1", name, got)
		}
	}
}

// TestEveryColouredChromeCarriesTheWholeTokenLadder: renderers rely on the
// ladder being complete, so a theme that predates it must have it derived.
func TestEveryColouredChromeCarriesTheWholeTokenLadder(t *testing.T) {
	for _, c := range ChromeAll() {
		tokens := map[string]Color{
			"Band": c.Band, "Lift": c.Lift, "Line": c.Line, "Subtle": c.Subtle, "Faint": c.Faint, "AccentDim": c.AccentDim,
		}
		for name, v := range tokens {
			switch {
			case c.ASCIIOnly && v != "":
				t.Errorf("%s (ASCII-only) has a %s token %q; it must stay colourless", c.Name, name, v)
			case !c.ASCIIOnly && v == "":
				t.Errorf("%s has no %s token", c.Name, name)
			}
		}
		if !c.ASCIIOnly && c.Lift == c.Panel {
			t.Errorf("%s: Lift equals Panel, so a focused card would have no fill", c.Name)
		}
	}
}

func TestDimStyleUsesFaintOnlyWhereThereIsNoColour(t *testing.T) {
	club, _ := ChromeByName("clubhouse")
	if s := club.DimStyle().Render("x"); strings.Contains(s, "\x1b[2;") || strings.Contains(s, "\x1b[2m") {
		t.Errorf("a coloured theme must dim by colour alone, got %q", s)
	}
	br, _ := ChromeByName("brutalist")
	if s := br.DimStyle().Render("x"); !strings.Contains(s, "\x1b[2m") {
		t.Errorf("the plain theme has no colour, so dim text must be faint, got %q", s)
	}
}
