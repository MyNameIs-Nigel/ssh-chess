package component

import (
	"regexp"
	"strings"
	"testing"
	"unicode"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func assertExact(t *testing.T, out string, w, h int) {
	t.Helper()
	lines := strings.Split(out, "\n")
	if len(lines) != h {
		t.Fatalf("render is %d rows, want exactly %d:\n%s", len(lines), h, ansi.Strip(out))
	}
	for i, line := range lines {
		if got := lipgloss.Width(line); got != w {
			t.Fatalf("row %d is %d columns, want exactly %d: %q", i, got, w, ansi.Strip(line))
		}
	}
}

// TestControlSizesAreExact covers the minimum (3), and both normal dashboard
// heights (4 and 5), at a narrow and a wide width, in every theme.
func TestControlSizesAreExact(t *testing.T) {
	c := Control{
		ID:          "play.bot",
		Title:       "PLAY A BOT",
		Description: "Four bots and five time controls to choose from before you start.",
		Meta:        "READY",
	}
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		for _, size := range []struct{ w, h int }{{20, 3}, {30, 4}, {40, 5}, {80, 5}} {
			t.Run(lookName(th), func(t *testing.T) {
				out := RenderControl(th, c, size.w, size.h)
				assertExact(t, out, size.w, size.h)
			})
		}
	}
}

// TestControlLongCopyNeverOverflows feeds every field far more text than
// fits, in every theme, and checks the rectangle stays exact regardless.
func TestControlLongCopyNeverOverflows(t *testing.T) {
	c := Control{
		ID:          "x",
		Title:       strings.Repeat("A very long title indeed ", 10),
		Description: strings.Repeat("An extremely long description that will not fit on two lines. ", 10),
		Meta:        strings.Repeat("STATUS ", 20),
		Shortcut:    "ctrl+shift+alt+z",
	}
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		out := RenderControl(th, c, 24, 5)
		assertExact(t, out, 24, 5)
	}
}

// TestControlZeroValueRendersSafely is the totality requirement: an
// unpopulated Control must never panic.
func TestControlZeroValueRendersSafely(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		out := RenderControl(th, Control{}, 20, 4)
		assertExact(t, out, 20, 4)
	}
}

// TestControlStatesAreDistinctAfterStrip is the accessibility contract: with
// colour stripped, every named state — and both documented combinations,
// Focused+Chosen and Focused+Locked — must still read as different text.
func TestControlStatesAreDistinctAfterStrip(t *testing.T) {
	// Variant (Ordinary/Primary/Warning/Danger) is a separate, colour-led
	// dimension from focus state and is not required to differ after strip
	// on its own — only the focus-state dimension redesign/01 names
	// (idle/focused/chosen/locked/disabled, including the two documented
	// combinations) must survive stripping unambiguous.
	base := Control{ID: "c", Title: "MULTIPLAYER", Description: "Queue or challenge a friend.", Meta: "status"}
	states := map[string]Control{
		"idle":           base,
		"focused":        withState(base, func(c *Control) { c.Focused = true }),
		"chosen":         withState(base, func(c *Control) { c.Chosen = true }),
		"locked":         withState(base, func(c *Control) { c.Locked = true }),
		"disabled":       withState(base, func(c *Control) { c.Disabled = true }),
		"focused+chosen": withState(base, func(c *Control) { c.Focused, c.Chosen = true, true }),
		"focused+locked": withState(base, func(c *Control) { c.Focused, c.Locked = true, true }),
	}
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		t.Run(lookName(th), func(t *testing.T) {
			seen := make(map[string]string)
			for name, c := range states {
				out := RenderControl(th, c, 40, 5)
				assertExact(t, out, 40, 5)
				stripped := ansi.Strip(out)
				for otherName, otherStripped := range seen {
					if otherStripped == stripped {
						t.Errorf("%s and %s render identically after stripping colour:\n%s", name, otherName, stripped)
					}
				}
				seen[name] = stripped
			}
		})
	}
}

func withState(c Control, mutate func(*Control)) Control {
	mutate(&c)
	return c
}

// TestBrutalistControlEmitsNoColour mirrors view.TestBrutalistIsPlainText:
// the fallback theme must never emit anything beyond bold, dim and reverse.
func TestBrutalistControlEmitsNoColour(t *testing.T) {
	th := theme.PlainLook()
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true, "22": true, "27": true}
	sgr := regexp.MustCompile("\x1b\\[([0-9;]*)m")

	c := Control{
		ID: "c", Title: "MULTIPLAYER \u2014 beta", Description: "Queue \u00b7 challenge \u00b7 friend code",
		Meta: "status", Focused: true, Chosen: true,
	}
	out := RenderControl(th, c, 40, 5)
	for i, r := range out {
		if r > unicode.MaxASCII {
			t.Fatalf("byte %d is %q (U+%04X) — brutalist output must be pure ASCII", i, r, r)
		}
	}
	for _, m := range sgr.FindAllStringSubmatch(out, -1) {
		for _, param := range strings.Split(m[1], ";") {
			if !allowed[param] {
				t.Fatalf("SGR parameter %q is a colour — brutalist may use only bold, dim and reverse", param)
			}
		}
	}
}

// TestBrutalistEmitsNoColourAcrossRenderers extends the Control-specific
// check to every other renderer this package owns: the ASCII-only,
// colour-independent promise is a property of the package, not of one type.
func TestBrutalistEmitsNoColourAcrossRenderers(t *testing.T) {
	th := theme.PlainLook()
	allowed := map[string]bool{"": true, "0": true, "1": true, "2": true, "7": true, "22": true, "27": true}
	sgr := regexp.MustCompile("\x1b\\[([0-9;]*)m")

	tabsCv := canvas.NewFor(th, 80, 1)
	DrawTabs(tabsCv, th, fourTabs(), canvas.Rect{W: 80, H: 1})
	tabs := tabsCv.String()
	badge := RenderBadge(th, "3 LIVE", Warning, 20)
	keyCv := canvas.NewFor(th, 80, 2)
	DrawKeybar(keyCv, th, []KeyHint{{Key: "ENTER", Label: "select"}, {Key: "esc", Label: "back"}}, canvas.Rect{W: 80, H: 2})
	keybar := keyCv.String()
	dialog, _ := RenderDialog(th, Dialog{
		Title: "CONFIRM — resign?", Body: "Your opponent will win · this cannot be undone.",
		Actions: []Control{{ID: "ok", Title: "RESIGN", Variant: Danger}, {ID: "cancel", Title: "CANCEL"}},
	}, 50, 10)

	for name, out := range map[string]string{"tabs": tabs, "badge": badge, "keybar": keybar, "dialog": dialog} {
		for i, r := range out {
			if r > unicode.MaxASCII {
				t.Fatalf("%s byte %d is %q (U+%04X) — brutalist output must be pure ASCII", name, i, r, r)
			}
		}
		for _, m := range sgr.FindAllStringSubmatch(out, -1) {
			for _, param := range strings.Split(m[1], ";") {
				if !allowed[param] {
					t.Fatalf("%s emitted SGR parameter %q — brutalist may use only bold, dim and reverse", name, param)
				}
			}
		}
	}
}

func TestBadgeTruncatesAndOmits(t *testing.T) {
	th := theme.Clubhouse()
	if got := RenderBadge(th, "", Ordinary, 20); got != "" {
		t.Fatalf("RenderBadge with no text = %q, want empty", got)
	}
	if got := RenderBadge(th, "LOCKED", Ordinary, 2); got != "" {
		t.Fatalf("RenderBadge with no room = %q, want empty", got)
	}
	full := RenderBadge(th, "3 LIVE", Ordinary, 20)
	if !strings.Contains(ansi.Strip(full), "3 LIVE") {
		t.Fatalf("RenderBadge with room = %q, want the full text", ansi.Strip(full))
	}
	long := RenderBadge(th, "A VERY LONG STATUS LABEL", Ordinary, 10)
	if got := lipgloss.Width(long); got > 10 {
		t.Fatalf("RenderBadge over-wide result is %d columns, want <=10", got)
	}
}

// TestDialogActionCounts covers zero, one and two actions, including the
// error-dialog-with-no-actions case the spec calls out by name.
func TestDialogActionCounts(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		for n, actions := range map[string][]Control{
			"zero": nil,
			"one":  {{ID: "ok", Title: "OK"}},
			"two":  {{ID: "ok", Title: "OK", Variant: Primary}, {ID: "cancel", Title: "CANCEL"}},
		} {
			d := Dialog{Title: "CONFIRM", Body: "Are you sure you want to resign?", Variant: Ordinary, Actions: actions}
			out, rects := RenderDialog(th, d, 40, 10)
			assertExact(t, out, 40, 10)
			if len(rects) != len(actions) {
				t.Fatalf("%s: got %d dialog action rects, want %d", lookName(th), len(rects), len(actions))
			}
			if n == "zero" && !strings.Contains(ansi.Strip(out), "resign") {
				t.Errorf("%s: a zero-action dialog dropped its body copy", lookName(th))
			}
		}
	}
}

func TestDialogZeroValueRendersSafely(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		out, rects := RenderDialog(th, Dialog{}, 30, 8)
		assertExact(t, out, 30, 8)
		if rects != nil {
			t.Fatalf("%s: a zero-value dialog produced %d rects, want none", lookName(th), len(rects))
		}
	}
}

// sgrParams returns every SGR parameter in s, so a test can ask whether a
// particular attribute was ever switched on.
func sgrParams(s string) map[string]bool {
	out := map[string]bool{}
	for _, m := range regexp.MustCompile("\x1b\\[([0-9;]*)m").FindAllStringSubmatch(s, -1) {
		for _, p := range strings.Split(m[1], ";") {
			out[p] = true
		}
	}
	return out
}

// TestNoControlIsEverReverseVideo is the focus contract's negative half:
// text is never inverted to show focus. Reverse video on a card's text is what
// produced the black highlight bars across descriptions, and it is wrong in a
// coloured theme and in the plain one alike.
func TestNoControlIsEverReverseVideo(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		for _, focused := range []bool{false, true} {
			for _, variant := range []Variant{Ordinary, Primary, Warning, Danger} {
				c := Control{
					ID: "c", Title: "OPPONENT", Description: "Bishop, level 3", Meta: "meta",
					Shortcut: "o", Variant: variant, Focused: focused, Chosen: focused,
				}
				if sgrParams(RenderControl(th, c, 40, 5))["7"] {
					t.Errorf("%s variant=%d focused=%v: control uses reverse video", lookName(th), variant, focused)
				}
			}
		}
	}
}

// TestFocusIsMoreThanColour checks the three cues independently, on the cells
// themselves: the marker glyph, the border, and the fill each change when a
// control takes focus. The first two survive a terminal with no colour (the
// border by weight), which is the point of having three.
func TestFocusIsMoreThanColour(t *testing.T) {
	th := theme.Clubhouse()
	idle := ControlCanvas(th, Control{ID: "c", Title: "PLAY A BOT", Description: "d"}, 30, 5)
	focused := ControlCanvas(th, Control{ID: "c", Title: "PLAY A BOT", Description: "d", Focused: true}, 30, 5)

	if got := focused.At(2, 1).Glyph; got != th.Glyph("arrow") {
		t.Errorf("focused marker cell = %q, want %q", got, th.Glyph("arrow"))
	}
	if got := idle.At(2, 1).Glyph; got != " " {
		t.Errorf("idle marker cell = %q, want blank", got)
	}
	// The title does not move when focus arrives.
	if idle.At(4, 1).Glyph != "P" || focused.At(4, 1).Glyph != "P" {
		t.Errorf("title moved on focus: idle %q focused %q", idle.At(4, 1).Glyph, focused.At(4, 1).Glyph)
	}

	if b := focused.At(0, 0); b.Fg != th.Accent || b.Attr&canvas.Bold == 0 {
		t.Errorf("focused border = %+v, want a bold accent border", b)
	}
	if b := idle.At(0, 0); b.Fg != th.Line || b.Attr != 0 {
		t.Errorf("idle border = %+v, want a quiet Line border", b)
	}
	if got := focused.At(10, 3).Bg; got != th.Lift {
		t.Errorf("focused fill = %s, want Lift %s", got, th.Lift)
	}
	if got := idle.At(10, 3).Bg; got != th.Panel {
		t.Errorf("idle fill = %s, want Panel %s", got, th.Panel)
	}
}

// TestMarkersNeverTruncateTheTitle is the bug that cut "IVORY" to "IVORY…":
// markers used to be spliced into a fixed-width title. Now a title that fits
// the card is drawn whole in every state, however many markers it carries.
func TestMarkersNeverTruncateTheTitle(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		for _, title := range []string{"IVORY", "PARCHMENT", "CLUBHOUSE", "BRUTALIST"} {
			for bits := 0; bits < 16; bits++ {
				c := Control{
					ID: "c", Title: title,
					Focused: bits&1 != 0, Chosen: bits&2 != 0, Locked: bits&4 != 0, Disabled: bits&8 != 0,
				}
				// A card needs its border, one cell of padding each side and a
				// two-cell marker slot, plus two cells for every state glyph
				// at the right edge (the glyph and a gap before it).
				w := len(title) + 6
				for _, on := range []bool{c.Chosen, c.Locked, c.Disabled} {
					if on {
						w += 2
					}
				}
				out := ansi.Strip(RenderControl(th, c, w, 3))
				if !strings.Contains(out, title) {
					t.Errorf("%s: state %04b cut the title %q at width %d:\n%s", lookName(th), bits, title, w, out)
				}
			}
		}
	}
}

// TestEveryStateComboIsDistinctWithoutColour widens the existing
// idle/focused/chosen/locked/disabled check to all sixteen combinations of the
// four flags: no two may read the same once colour is stripped.
func TestEveryStateComboIsDistinctWithoutColour(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		seen := map[string]int{}
		for bits := 0; bits < 16; bits++ {
			c := Control{
				ID: "c", Title: "TITLE", Description: "text",
				Focused: bits&1 != 0, Chosen: bits&2 != 0, Locked: bits&4 != 0, Disabled: bits&8 != 0,
			}
			out := ansi.Strip(RenderControl(th, c, 30, 4))
			if other, dup := seen[out]; dup {
				t.Errorf("%s: states %04b and %04b render identically without colour:\n%s", lookName(th), bits, other, out)
			}
			seen[out] = bits
		}
	}
}

// TestMetaSharesTheTitleRowAndYieldsToTheTitle: meta and the shortcut sit on
// the title row, and when there is not enough room for them they go first.
func TestMetaSharesTheTitleRowAndYieldsToTheTitle(t *testing.T) {
	th := theme.Clubhouse()
	c := Control{ID: "c", Title: "RESUME", Meta: "YOUR MOVE", Shortcut: "r", Description: "vs bishop"}
	rows := strings.Split(ansi.Strip(RenderControl(th, c, 40, 4)), "\n")
	if !strings.Contains(rows[1], "RESUME") || !strings.Contains(rows[1], "YOUR MOVE  r ") {
		t.Errorf("title row = %q, want the title and its meta together", rows[1])
	}
	if !strings.Contains(rows[2], "vs bishop") {
		t.Errorf("description row = %q", rows[2])
	}
	// Too narrow for both: the title survives, the meta is dropped.
	rows = strings.Split(ansi.Strip(RenderControl(th, c, 18, 4)), "\n")
	if !strings.Contains(rows[1], "RESUME") || strings.Contains(rows[1], "YOUR") {
		t.Errorf("narrow title row = %q, want the title kept and the meta dropped", rows[1])
	}
}

func TestPlainControlFocusIsBoldNotColour(t *testing.T) {
	br := theme.PlainLook()
	out := RenderControl(br, Control{ID: "c", Title: "OPPONENT", Focused: true}, 30, 3)
	params := sgrParams(out)
	if !params["1"] {
		t.Error("a focused plain control must be bold")
	}
	for p := range params {
		if p == "38" || p == "48" {
			t.Errorf("plain output carries a colour parameter %q", p)
		}
	}
	if !strings.Contains(ansi.Strip(out), ">") {
		t.Errorf("plain focus marker missing:\n%s", ansi.Strip(out))
	}
}

// TestControlDrawsOnlyInsideItsRectangle draws a card into the middle of a
// larger canvas and checks the cells around it are untouched.
func TestControlDrawsOnlyInsideItsRectangle(t *testing.T) {
	th := theme.Clubhouse()
	cv := canvas.NewFor(th, 30, 12)
	before := canvastest.FromANSI(cv.String(), 30, 12)
	r := canvas.Rect{X: 5, Y: 3, W: 20, H: 5}
	DrawControl(cv, th, Control{ID: "c", Title: "TITLE", Description: strings.Repeat("long text ", 20), Focused: true, Meta: strings.Repeat("m", 40)}, r)
	for y := 0; y < 12; y++ {
		for x := 0; x < 30; x++ {
			inside := x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H
			if !inside && cv.At(x, y) != before.At(x, y) {
				t.Fatalf("cell %d,%d outside the card changed: %+v", x, y, cv.At(x, y))
			}
		}
	}
}

func TestDialogBodyIsStyledAndInsetFromTheBorder(t *testing.T) {
	th := theme.Clubhouse()
	cv, _ := DialogCanvas(th, Dialog{Title: "CONFIRM", Body: "Resign this game?"}, 40, 8)
	// Body starts two columns in: border, then one cell of inset.
	if got := cv.At(2, 1); got.Glyph != "R" || got.Fg != th.Ink {
		t.Errorf("first body cell = %+v, want ink text at column 2", got)
	}
	if got := cv.At(1, 1); got.Glyph != " " {
		t.Errorf("body touches the border: %+v", got)
	}
	for y := 0; y < 8; y++ {
		for x := 0; x < 40; x++ {
			if cv.At(x, y).Bg == "" {
				t.Fatalf("dialog cell %d,%d has no background", x, y)
			}
		}
	}
}

// TestDialogRectsAreTheDrawnControls: a dialog action's hitbox rectangle is
// exactly where its card was drawn — its corners are border cells.
func TestDialogRectsAreTheDrawnControls(t *testing.T) {
	th := theme.Clubhouse()
	d := Dialog{Title: "CHOOSE", Actions: []Control{
		{ID: "a", Title: "A"}, {ID: "b", Title: "B"}, {ID: "c", Title: "C", Focused: true},
	}}
	cv, rects := DialogCanvas(th, d, 50, 14)
	for _, r := range rects {
		for _, p := range [][2]int{{r.X, r.Y}, {r.X + r.W - 1, r.Y}, {r.X, r.Y + r.H - 1}, {r.X + r.W - 1, r.Y + r.H - 1}} {
			if g := cv.At(p[0], p[1]).Glyph; !strings.ContainsAny(g, "┌┐└┘") {
				t.Errorf("rect %s corner %v holds %q, want a border corner", r.ID, p, g)
			}
		}
	}
}

// lookName names a look in a failure message.
func lookName(l theme.Look) string {
	if l.Plain {
		return "plain"
	}
	return "clubhouse"
}

// TestShortcutIsABadgeAtTheRightEndOfTheTitleRow: the key that does a control is
// drawn as a quiet badge, the same one a card carries, and in plain mode as
// brackets.
func TestShortcutIsABadgeAtTheRightEndOfTheTitleRow(t *testing.T) {
	th := theme.Clubhouse()
	cv := ControlCanvas(th, Control{ID: "c", Title: "BACK TO PLAY", Shortcut: "esc"}, 30, 3)
	if got := rowText(cv, 1); !strings.HasSuffix(got, " esc  │") {
		t.Errorf("title row = %q, want the badge at the right inset", got)
	}
	if c := cv.At(30-2-BadgeWidth("esc"), 1); c.Bg != th.Line || c.Fg != th.Dim {
		t.Errorf("badge = %+v, want muted on the line colour", c)
	}
	plain := ControlCanvas(theme.PlainLook(), Control{ID: "c", Title: "BACK TO PLAY", Shortcut: "esc"}, 30, 3)
	if got := rowText(plain, 1); !strings.Contains(got, "[esc]") {
		t.Errorf("plain title row = %q, want [esc]", got)
	}
	// With a state glyph, the badge sits to its left and neither is lost.
	both := ControlCanvas(th, Control{ID: "c", Title: "NORMAL", Shortcut: "n", Chosen: true}, 30, 3)
	if got := rowText(both, 1); !strings.Contains(got, " n  ✓") {
		t.Errorf("chosen row = %q, want the badge then the tick", got)
	}
	// A badge the title has no room for is dropped, not the title.
	tight := ControlCanvas(th, Control{ID: "c", Title: "A LONGISH TITLE", Shortcut: "esc"}, 24, 3)
	if got := rowText(tight, 1); !strings.Contains(got, "A LONGISH TITLE") || strings.Contains(got, "esc") {
		t.Errorf("narrow row = %q, want the title kept", got)
	}
}

// TestThreeRowControlPutsItsDescriptionAfterTheTitle: with no row for a
// description the card keeps it on the title row instead of dropping it, gives up
// its last clauses before it cuts one, and shows none when the first will not fit.
func TestThreeRowControlPutsItsDescriptionAfterTheTitle(t *testing.T) {
	th := theme.Clubhouse()
	c := Control{ID: "r", Title: "REMATCH", Description: "colours swapped, same bot and clock", Shortcut: "r"}
	for _, tc := range []struct {
		w    int
		want string
	}{
		{60, "REMATCH  colours swapped, same bot and clock"},
		{40, "REMATCH  colours swapped."},
		{24, "REMATCH"},
	} {
		got := rowText(ControlCanvas(th, c, tc.w, 3), 1)
		if !strings.Contains(got, tc.want) || (tc.w == 24 && strings.Contains(got, "colours")) {
			t.Errorf("%d wide: row %q, want %q", tc.w, got, tc.want)
		}
		if tc.w == 40 && strings.Contains(got, "same bot") {
			t.Errorf("40 wide: row %q kept a clause that does not fit", got)
		}
	}
	// A taller control keeps its description on its own rows, as before.
	tall := ControlCanvas(th, Control{ID: "r", Title: "REMATCH", Description: "colours swapped"}, 40, 4)
	if got := rowText(tall, 1); strings.Contains(got, "colours") {
		t.Errorf("a four-row control repeated its description on the title row: %q", got)
	}
	if got := rowText(tall, 2); !strings.Contains(got, "colours swapped") {
		t.Errorf("a four-row control lost its description row: %q", got)
	}
	// Locked copy stays in the faint ink.
	locked := ControlCanvas(th, Control{ID: "l", Title: "WATCH", Description: "spectate", Locked: true}, 40, 3)
	row := rowText(locked, 1)
	if c := locked.At(len([]rune(row[:strings.Index(row, "spectate")])), 1); c.Fg != th.Faint {
		t.Errorf("locked description is %s, want the faint ink %s", c.Fg, th.Faint)
	}
}

func TestFitClauses(t *testing.T) {
	for _, tc := range []struct {
		s    string
		w    int
		want string
	}{
		{"colours swapped, same bot and clock", 40, "colours swapped, same bot and clock"},
		{"colours swapped, same bot and clock", 20, "colours swapped."},
		{"colours swapped, same bot and clock", 10, ""},
		{"a, b, c", 5, "a, b."},
		{"", 3, ""},
	} {
		if got := fitClauses(tc.s, tc.w); got != tc.want {
			t.Errorf("fitClauses(%q, %d) = %q, want %q", tc.s, tc.w, got, tc.want)
		}
	}
}
