package component

import (
	"strings"
	"testing"
	"unicode"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func resignDialog() Dialog {
	return Dialog{
		Title: "RESIGN?", Variant: Danger, Body: "Your opponent will win. This cannot be undone.",
		Actions: []Control{
			{ID: "dialog.cancel", Title: "CANCEL", Shortcut: "esc", Focused: true},
			{ID: "dialog.resign", Title: "RESIGN", Shortcut: "y", Variant: Danger},
		},
	}
}

func dialogAt(t *testing.T, th theme.Look, d Dialog, w, h int) (*canvas.Canvas, []DialogActionRect, int, int) {
	t.Helper()
	dw, dh := DialogSize(th, d, w, h)
	cv, rects := DialogCanvas(th, d, dw, dh)
	return cv, rects, dw, dh
}

// TestDialogHugsItsContent: a dialog is as tall as its parts need and no taller,
// so a short sentence has its buttons under it and not a screenful of nothing.
func TestDialogHugsItsContent(t *testing.T) {
	th := theme.Clubhouse()
	// border, title, air, one body line, air, the actions, border
	if _, _, w, h := dialogAt(t, th, resignDialog(), 100, 30); w != DialogWidth || h != 2+1+1+1+1+3 {
		t.Errorf("resign dialog is %dx%d, want %dx%d", w, h, DialogWidth, 9)
	}
	long := resignDialog()
	long.Body = strings.Repeat("A sentence that wraps over several lines. ", 6)
	_, _, _, hLong := dialogAt(t, th, long, 100, 30)
	_, _, _, hShort := dialogAt(t, th, resignDialog(), 100, 30)
	if hLong <= hShort {
		t.Errorf("a longer body gave a %d-row dialog, no taller than the short one's %d", hLong, hShort)
	}
	keys := resignDialog()
	keys.Keys = make([]KeyHint, 10)
	if _, _, _, h := dialogAt(t, th, keys, 80, 24); h != 2+1+1+1+1+10+1+3 {
		t.Errorf("a dialog with ten keys is %d rows, want 19", h)
	}
	// A terminal too small for it gets what it has, whole.
	if w, h := DialogSize(th, resignDialog(), 20, 5); w != 20 || h != 5 {
		t.Errorf("a 20x5 terminal gets a %dx%d dialog, want all of it", w, h)
	}
}

// TestDialogActionsStandInsideTheBorderAndApart: two borders never touch, so a
// plain dialog has no doubled rules, and every action is a whole card.
func TestDialogActionsStandInsideTheBorderAndApart(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		cv, rects, dw, _ := dialogAt(t, th, resignDialog(), 100, 30)
		if len(rects) != 2 {
			t.Fatalf("%d action rects", len(rects))
		}
		a, b := rects[0], rects[1]
		if a.X != 2 || a.X+a.W+1 != b.X || b.X+b.W != dw-2 {
			t.Errorf("actions at %+v and %+v in a %d-wide panel: want one cell of air from the border and between them", a, b, dw)
		}
		if a.H != 3 || b.H != 3 || a.Y != b.Y {
			t.Errorf("actions are %+v and %+v", a, b)
		}
		for _, r := range rects {
			for _, p := range [][2]int{{r.X, r.Y}, {r.X + r.W - 1, r.Y}, {r.X, r.Y + r.H - 1}, {r.X + r.W - 1, r.Y + r.H - 1}} {
				g := cv.At(p[0], p[1]).Glyph
				if !strings.ContainsAny(g, "┌┐└┘+") {
					t.Errorf("%s: %s corner %v is %q, not a border corner", lookName(th), r.ID, p, g)
				}
			}
			if cv.At(r.X-1, r.Y+1).Glyph != " " && cv.At(r.X-1, r.Y+1).Glyph != "│" && cv.At(r.X-1, r.Y+1).Glyph != "|" {
				t.Errorf("unexpected cell left of %s", r.ID)
			}
		}
		// The panel's own border is never adjacent to a card's: column 1 is air.
		for y := a.Y; y < a.Y+a.H; y++ {
			if g := cv.At(1, y).Glyph; g != " " {
				t.Errorf("%s: row %d column 1 is %q, want air between the border and the card", lookName(th), y, g)
			}
		}
	}
}

// TestDialogTitleAndBorderAreTheVariantsColour: brass, amber for a locked
// feature, red for what cannot be undone; the title is bold.
func TestDialogTitleAndBorderAreTheVariantsColour(t *testing.T) {
	th := theme.Clubhouse()
	for v, want := range map[Variant]theme.Color{Ordinary: th.Accent, Warning: th.Warn, Danger: th.Danger} {
		d := resignDialog()
		d.Variant = v
		cv, _, _, _ := dialogAt(t, th, d, 100, 30)
		if c := cv.At(0, 0); c.Fg != want {
			t.Errorf("variant %d border is %s, want %s", v, c.Fg, want)
		}
		if c := cv.At(2, 1); c.Fg != want || c.Attr&canvas.Bold == 0 || c.Glyph != "R" {
			t.Errorf("variant %d title cell = %+v, want bold %s", v, c, want)
		}
	}
}

// TestDialogBadgeSitsAtTheRightOfTheTitleRow: IN BETA says what the lock on the
// card said, and gives way to a title that needs the room.
func TestDialogBadgeSitsAtTheRightOfTheTitleRow(t *testing.T) {
	th := theme.Clubhouse()
	d := Dialog{Title: "MULTIPLAYER", Badge: "IN BETA", Variant: Warning, Body: "later", Actions: []Control{{ID: "dialog.close", Title: "CLOSE", Focused: true}}}
	cv, _, dw, _ := dialogAt(t, th, d, 100, 30)
	if got := rowText(cv, 1); !strings.Contains(got, "MULTIPLAYER") || !strings.HasSuffix(got, " IN BETA  │") {
		t.Errorf("title row = %q", got)
	}
	if c := cv.At(dw-2-BadgeWidth("IN BETA"), 1); c.Bg != th.Line {
		t.Errorf("badge = %+v, want the quiet badge colour", c)
	}
	d.Title = strings.Repeat("A VERY LONG TITLE ", 3)
	cv, _, _, _ = dialogAt(t, th, d, 100, 30)
	if strings.Contains(rowText(cv, 1), "IN BETA") {
		t.Error("the badge took room the title needed")
	}
	pl, _, _, _ := dialogAt(t, theme.PlainLook(), Dialog{Title: "X", Badge: "IN BETA", Body: "b"}, 100, 30)
	if !strings.Contains(rowText(pl, 1), "[IN BETA]") {
		t.Errorf("plain title row = %q", rowText(pl, 1))
	}
}

// TestDialogKeysAreBrassInAColumn: the gameplay help lists a key and what it
// does, the keys in bold brass in one column.
func TestDialogKeysAreBrassInAColumn(t *testing.T) {
	th := theme.Clubhouse()
	d := Dialog{
		Title: "GAMEPLAY HELP", Body: "Terminal RTT: 14 ms",
		Keys:    []KeyHint{{Key: "arrows", Label: "move the cursor"}, {Key: "shift+tab", Label: "previous section"}, {Key: "f", Label: "flip"}},
		Actions: []Control{{ID: "dialog.close", Title: "CLOSE", Shortcut: "esc", Focused: true}},
	}
	cv, _, _, _ := dialogAt(t, th, d, 100, 30)
	y := 5 // border, title, air, body, air
	for i, want := range []string{"arrows", "shift+tab", "f"} {
		row := rowText(cv, y+i)
		if !strings.Contains(row, want) {
			t.Fatalf("row %d = %q, want key %q", y+i, row, want)
		}
		if c := cv.At(2, y+i); c.Fg != th.Accent || c.Attr&canvas.Bold == 0 {
			t.Errorf("key %q is %+v, want bold brass", want, c)
		}
	}
	if a, b := strings.Index(rowText(cv, y), "move"), strings.Index(rowText(cv, y+1), "previous"); a != b || a < 0 {
		t.Errorf("labels start at columns %d and %d, want one column", a, b)
	}
}

// TestDialogDropsKeysThenBodyBeforeAnAction: a panel too short for everything
// keeps its title and its buttons.
func TestDialogDropsKeysThenBodyBeforeAnAction(t *testing.T) {
	th := theme.Clubhouse()
	d := Dialog{
		Title: "HELP", Body: "body", Keys: []KeyHint{{Key: "a", Label: "one"}, {Key: "b", Label: "two"}, {Key: "c", Label: "three"}},
		Actions: []Control{{ID: "dialog.close", Title: "CLOSE", Focused: true}},
	}
	for h := 8; h <= 15; h++ {
		cv, rects := DialogCanvas(th, d, 60, h)
		if len(rects) != 1 || rects[0].Y+rects[0].H != h-1 {
			t.Errorf("h=%d: action %+v is not the whole card above the border", h, rects)
		}
		if !strings.Contains(rowText(cv, 1), "HELP") {
			t.Errorf("h=%d: the title is gone: %q", h, rowText(cv, 1))
		}
	}
	cv, _ := DialogCanvas(th, d, 60, 9)
	if strings.Contains(rowText(cv, 3), "one") || !strings.Contains(rowText(cv, 3), "body") {
		t.Errorf("a short panel's first content row = %q, want the body to outrank the keys", rowText(cv, 3))
	}
}

// TestDialogPlainIsASCIIWithNoColour.
func TestDialogPlainIsASCIIWithNoColour(t *testing.T) {
	th := theme.PlainLook()
	d := resignDialog()
	d.Badge = "IN BETA"
	d.Keys = []KeyHint{{Key: "arrows", Label: "move the cursor"}}
	cv, _, _, _ := dialogAt(t, th, d, 100, 30)
	out := th.Fold(cv.String())
	if strings.Contains(out, "38;") || strings.Contains(out, "48;") {
		t.Error("plain dialog carries colour")
	}
	for _, r := range out {
		if r > unicode.MaxASCII {
			t.Fatalf("plain dialog has %q", r)
		}
	}
}

func TestDialogZeroValueDrawsAndHasNoActions(t *testing.T) {
	for _, th := range []theme.Look{theme.Clubhouse(), theme.PlainLook()} {
		cv, rects := DialogCanvas(th, Dialog{}, 30, 8)
		if rects != nil || cv.W() != 30 || cv.H() != 8 {
			t.Errorf("%s: rects %v size %dx%d", lookName(th), rects, cv.W(), cv.H())
		}
		_, rects = DialogCanvas(th, Dialog{Title: "T", Body: "b"}, 4, 2)
		if rects != nil {
			t.Error("a 4x2 dialog has actions")
		}
	}
}
