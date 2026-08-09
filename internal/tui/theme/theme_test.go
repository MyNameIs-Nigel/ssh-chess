package theme

import (
	"strings"
	"testing"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"
)

func TestRegistry(t *testing.T) {
	all := All()
	if len(all) != 5 {
		t.Fatalf("All() returned %d themes, want 5", len(all))
	}
	if got := Default().Name; got != "ivory" {
		t.Fatalf("Default().Name = %q, want ivory — the high-contrast tournament look every "+
			"player can read regardless of their own terminal's colour scheme", got)
	}

	want := []string{"phosphor", "ivory", "brutalist", "neon", "parchment"}
	if got := Names(); strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("Names() = %v, want %v (registration order is display order)", got, want)
	}

	for _, name := range want {
		th, ok := ByName(name)
		if !ok {
			t.Fatalf("ByName(%q) not found", name)
		}
		if th.Name != name {
			t.Errorf("ByName(%q).Name = %q", name, th.Name)
		}
		if th.Description == "" {
			t.Errorf("%s has no description — it is the gallery's discovery surface", name)
		}
		if th.Border.H == "" || th.Border.V == "" || th.Border.TL == "" {
			t.Errorf("%s has an incomplete border set", name)
		}
		if th.Pieces.Letter[0] == "" {
			t.Errorf("%s has no letter pieces — every theme needs the ASCII fallback", name)
		}
	}

	if _, ok := ByName("nope"); ok {
		t.Error("ByName found an unregistered theme")
	}
}

// TestAllGlyphsAreOneColumn is the invariant the entire layout rests on: the
// board's cell arithmetic and every padded panel row assume single-column
// glyphs, and a double-width rune silently shears a whole frame.
func TestAllGlyphsAreOneColumn(t *testing.T) {
	names := []string{"lock", "on", "off", "dot", "check", "cross", "arrow", "down", "star", "dash", "unknown"}
	for _, th := range All() {
		for _, n := range names {
			g := th.Glyph(n)
			if w := lipgloss.Width(g); w != 1 {
				t.Errorf("%s.Glyph(%q) = %q is %d columns, want 1", th.Name, n, g, w)
			}
		}
		for i := 0; i < 6; i++ {
			for _, white := range []bool{true, false} {
				p := th.Piece(i, white)
				if w := lipgloss.Width(p); w != 1 {
					t.Errorf("%s.Piece(%d, %v) = %q is %d columns, want 1", th.Name, i, white, p, w)
				}
			}
		}
		if w := lipgloss.Width(th.Pieces.Empty); w != 1 {
			t.Errorf("%s empty glyph %q is %d columns, want 1", th.Name, th.Pieces.Empty, w)
		}
		for _, part := range []string{th.Border.TL, th.Border.TR, th.Border.BL, th.Border.BR, th.Border.H, th.Border.V} {
			if w := lipgloss.Width(part); w != 1 {
				t.Errorf("%s border part %q is %d columns, want 1", th.Name, part, w)
			}
		}
	}
}

func TestPieceOutOfRangeDoesNotPanic(t *testing.T) {
	th := Default()
	if got := th.Piece(-1, true); got != th.Pieces.Empty {
		t.Errorf("Piece(-1) = %q, want the empty glyph", got)
	}
	if got := th.Piece(99, true); got != th.Pieces.Empty {
		t.Errorf("Piece(99) = %q, want the empty glyph", got)
	}
}

// TestASCIIThemeUsesFENCase: with no colour available, uppercase-vs-lowercase
// is the only thing left to tell the two sides apart.
func TestASCIIThemeUsesFENCase(t *testing.T) {
	th, _ := ByName("brutalist")
	if got := th.Piece(int(0), true); got != "K" {
		t.Errorf("white king = %q, want K", got)
	}
	if got := th.Piece(int(0), false); got != "k" {
		t.Errorf("black king = %q, want k", got)
	}
}

func TestASCIIThemeEmitsNoColour(t *testing.T) {
	th, _ := ByName("brutalist")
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

func TestFold(t *testing.T) {
	ascii, _ := ByName("brutalist")
	unicodeTheme := Default()

	in := "a — b · c … d → e ↑ ↓ ● ○ ★ ✓ ✕ ⚿ “q” ‘r’"
	if got := unicodeTheme.Fold(in); got != in {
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
	neon, _ := ByName("neon")
	if got := neon.Headline("GAMBIT"); got != "G A M B I T" {
		t.Fatalf("neon headline = %q", got)
	}
	if got := Default().Headline("GAMBIT"); got != "GAMBIT" {
		t.Fatalf("default theme headline = %q, want it left alone", got)
	}
	if got := neon.Headline(""); got != "" {
		t.Fatalf("empty headline = %q", got)
	}
}

func TestPadRow(t *testing.T) {
	th := Default()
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
	ascii, _ := ByName("brutalist")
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
	for _, th := range All() {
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
	th := Default()
	got := Panel(th, "T", 20, 3, strings.Repeat("x", 100), "")
	if !strings.Contains(got, "…") {
		t.Fatalf("an over-long body row was not truncated with an ellipsis:\n%s", got)
	}
}

func TestPanelTruncatesLongTitles(t *testing.T) {
	th := Default()
	got := Panel(th, strings.Repeat("TITLE ", 40), 20, 3, "", "")
	for i, line := range strings.Split(got, "\n") {
		if w := lipgloss.Width(line); w != 20 {
			t.Fatalf("row %d is %d columns, want 20: %q", i, w, ansi.Strip(line))
		}
	}
}

func TestPanelDegradesBelowMinimumSize(t *testing.T) {
	th := Default()
	if got := Panel(th, "T", 3, 3, "body", ""); got != "body" {
		t.Fatalf("Panel too narrow = %q, want the body back unchanged", got)
	}
	if got := Panel(th, "T", 20, 2, "body", ""); got != "body" {
		t.Fatalf("Panel too short = %q, want the body back unchanged", got)
	}
}

func TestRule(t *testing.T) {
	th := Default()
	if got := lipgloss.Width(th.Rule(10, "")); got != 10 {
		t.Fatalf("Rule(10) is %d columns", got)
	}
	if got := th.Rule(0, ""); got != "" {
		t.Fatalf("Rule(0) = %q", got)
	}
}

func TestSortedNamesIsStableForErrorMessages(t *testing.T) {
	got := SortedNames()
	want := []string{"brutalist", "ivory", "neon", "parchment", "phosphor"}
	if strings.Join(got, ",") != strings.Join(want, ",") {
		t.Fatalf("SortedNames() = %v, want %v", got, want)
	}
	// Names() must not be perturbed by SortedNames sorting a shared slice.
	if Names()[0] != "phosphor" {
		t.Fatal("SortedNames mutated the registry order")
	}
}
