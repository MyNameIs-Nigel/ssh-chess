package component

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func drawCard(th theme.ChromeTheme, c Card, w, h int) (*canvas.Canvas, canvas.Rect) {
	cv := canvas.NewFor(th, w, h)
	body := DrawCard(cv, th, c, canvas.Rect{W: w, H: h})
	return cv, body
}

// TestCardBodyStartsUnderTheTitleOnTheTitlesColumn: the body is the room inside
// the border, the marker slot and the air, so text drawn into it lines up with
// the title.
func TestCardBodyStartsUnderTheTitleOnTheTitlesColumn(t *testing.T) {
	th := clubhouse(t)
	cv, body := drawCard(th, Card{Title: "RESUME"}, 40, 6)
	if body != (canvas.Rect{X: CardInsetX, Y: 2, W: 40 - CardInsetX - CardInsetRight, H: 3}) {
		t.Errorf("body = %+v", body)
	}
	if got := rowText(cv, 1); !strings.HasPrefix(got, "│   RESUME") {
		t.Errorf("title row = %q, want the title at column %d", got, CardInsetX)
	}
	if small := canvas.NewFor(th, 5, 3); !DrawCard(small, th, Card{Title: "X"}, canvas.Rect{W: 5, H: 3}).Empty() {
		t.Error("a card with no room for a body returned one")
	}
	if !DrawCard(cv, th, Card{}, canvas.Rect{}).Empty() {
		t.Error("an empty rect has a body")
	}
}

// TestCardFocusIsBorderFillAndMarker: three cues, none of them colour alone, and
// the title does not move.
func TestCardFocusIsBorderFillAndMarker(t *testing.T) {
	th := clubhouse(t)
	idle, _ := drawCard(th, Card{Title: "PLAY A BOT"}, 40, 5)
	focused, _ := drawCard(th, Card{Title: "PLAY A BOT", Focused: true}, 40, 5)
	if focused.At(0, 0).Fg != th.Accent || focused.At(0, 0).Attr&canvas.Bold == 0 || idle.At(0, 0).Fg != th.Line {
		t.Errorf("borders: idle %+v focused %+v", idle.At(0, 0), focused.At(0, 0))
	}
	if focused.At(10, 2).Bg != th.Lift || idle.At(10, 2).Bg == th.Lift {
		t.Error("only the focused card is lifted")
	}
	if focused.At(2, 1).Glyph != "▸" || idle.At(2, 1).Glyph != " " {
		t.Errorf("marker: idle %q focused %q", idle.At(2, 1).Glyph, focused.At(2, 1).Glyph)
	}
	if string([]rune(rowText(idle, 1))[CardInsetX:]) != string([]rune(rowText(focused, 1))[CardInsetX:]) {
		t.Error("focusing the card moved its title")
	}
	if strings.Contains(focused.String(), "\x1b[7") {
		t.Error("a focused card is reverse video")
	}
}

// TestCardChosenIsBrassDimAndATickNotFocus.
func TestCardChosenIsBrassDimAndATickNotFocus(t *testing.T) {
	th := clubhouse(t)
	chosen, _ := drawCard(th, Card{Title: "NORMAL", Chosen: true}, 40, 5)
	if chosen.At(0, 0).Fg != th.AccentDim || chosen.At(5, 2).Bg == th.Lift {
		t.Errorf("a chosen card: border %s, interior %s", chosen.At(0, 0).Fg, chosen.At(5, 2).Bg)
	}
	if !strings.Contains(rowText(chosen, 1), "✓") || chosen.At(2, 1).Glyph != " " {
		t.Errorf("chosen row = %q", rowText(chosen, 1))
	}
	both, _ := drawCard(th, Card{Title: "NORMAL", Chosen: true, Focused: true}, 40, 5)
	if both.At(0, 0).Fg != th.Accent || !strings.Contains(rowText(both, 1), "✓") || both.At(2, 1).Glyph != "▸" {
		t.Errorf("chosen and focused must show both: %q", rowText(both, 1))
	}
}

// TestCardChipAndBadgeSitAtTheRightOfTheTitleRow.
func TestCardChipAndBadgeSitAtTheRightOfTheTitleRow(t *testing.T) {
	th := clubhouse(t)
	cv, _ := drawCard(th, Card{Title: "RESUME", Chip: "YOUR MOVE", ChipVariant: Warning}, 40, 5)
	end := 40 - CardInsetRight
	if c := cv.At(end-1, 1); c.Bg != th.Warn || c.Glyph != " " {
		t.Errorf("chip's last cell = %+v, want a padded warn cell ending at the right inset", c)
	}
	if c := cv.At(end-ChipWidth("YOUR MOVE"), 1); c.Bg != th.Warn {
		t.Errorf("chip's first cell = %+v", c)
	}
	badge, _ := drawCard(th, Card{Title: "MULTIPLAYER", Locked: true, Badge: "IN BETA"}, 40, 4)
	if c := badge.At(end-BadgeWidth("IN BETA"), 1); c.Bg != th.Line || c.Fg != th.Dim {
		t.Errorf("badge = %+v, want muted on the line colour", c)
	}
	if strings.Contains(rowText(badge, 1), "⚿") {
		t.Error("a badge already says why the card is locked; the lock glyph is for a card with none")
	}
	bare, _ := drawCard(th, Card{Title: "MULTIPLAYER", Locked: true}, 40, 4)
	if !strings.Contains(rowText(bare, 1), "⚿") {
		t.Error("a locked card with no badge shows no lock")
	}
}

// TestCardTitleYieldsToTheChip: a narrow card keeps its chip whole and cuts the
// title, never the other way.
func TestCardTitleYieldsToTheChip(t *testing.T) {
	th := clubhouse(t)
	cv, _ := drawCard(th, Card{Title: "A VERY LONG TITLE THAT WILL NOT FIT", Chip: "YOUR MOVE"}, 30, 4)
	row := rowText(cv, 1)
	if !strings.Contains(row, " YOUR MOVE ") || !strings.Contains(row, "…") {
		t.Errorf("row = %q, want the whole chip and a cut title", row)
	}
}

func TestPlainCardAndBadgeUseBrackets(t *testing.T) {
	th := brutalist(t)
	cv, _ := drawCard(th, Card{Title: "RESUME", Chip: "YOUR MOVE", Focused: true}, 40, 5)
	row := rowText(cv, 1)
	if !strings.Contains(row, "[YOUR MOVE]") || !strings.Contains(row, "> RESUME") {
		t.Errorf("plain card row = %q", row)
	}
	if strings.Contains(cv.String(), "38;") || strings.Contains(cv.String(), "48;") {
		t.Error("a plain card carries colour")
	}
	b := canvas.NewFor(th, 12, 1)
	if end := DrawBadge(b, th, 0, 0, "IN BETA"); end != BadgeWidth("IN BETA") || rowText(b, 0)[:end] != "[IN BETA]" {
		t.Errorf("plain badge = %q", rowText(b, 0))
	}
}
