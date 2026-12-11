package view

import (
	"fmt"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// resultSizes are the terminal sizes the result screen is judged at.
var resultSizes = []struct{ w, h int }{{80, 24}, {100, 30}, {120, 32}, {200, 60}}

func renderedResult(t *testing.T, v ResultView, a theme.Appearance, w, h int) (*canvas.Canvas, *hitbox.Registry) {
	t.Helper()
	reg := hitbox.New()
	return canvastest.FromANSI(RenderResult(v, a, w, h, reg), w, h), reg
}

// squareBg is the background of square sq's top-left cell on a result screen
// drawn at w by h.
func squareBg(cv *canvas.Canvas, rc resultRects, sq int) theme.Color {
	g := rc.Geometry
	cw, ch := max(1, g.CellWidth), max(1, g.CellHeight)
	return cv.At(rc.Board.X+RankGutter+FileOf(sq)*cw, rc.Board.Y+(7-RankOf(sq))*ch).Bg
}

// TestResultBoardLightsTheLastMoveAndTheMatedKingAndNothingElse: the final
// position is the live board painter's, with the mated king's square in check
// and both ends of the mating move lit; a cursor, a selection and legal
// destinations left in the view are never drawn, since nothing is held on a
// finished game.
func TestResultBoardLightsTheLastMoveAndTheMatedKingAndNothingElse(t *testing.T) {
	a := defaultAppearance()
	v := resultFixture()
	v.Board.Cursor, v.Board.Selected = 21, 21
	v.Board.LegalTo = []int{38, 27}
	cv, _ := renderedResult(t, v, a, 120, 32)
	rc := layoutResult(v, a, 120, 32)

	check := stateColor(a, stateCheck, squareIsLight(v.Board.CheckAt), false)
	if got := squareBg(cv, rc, v.Board.CheckAt); got != check {
		t.Errorf("the mated king's square is %s, want the check tint %s", got, check)
	}
	for _, sq := range []int{v.Board.LastFrom, v.Board.LastTo} {
		want := stateColor(a, stateLastMove, squareIsLight(sq), false)
		if got := squareBg(cv, rc, sq); got != want {
			t.Errorf("last-move square %s is %s, want %s", SquareName(sq), got, want)
		}
	}
	for _, sq := range []int{21, 38, 27} {
		base := stateColor(a, stateBase, squareIsLight(sq), false)
		if got := squareBg(cv, rc, sq); got != base {
			t.Errorf("square %s is %s, want its plain colour %s: a finished game has no cursor, selection or destinations",
				SquareName(sq), got, base)
		}
	}
}

// TestResultBoardRegistersNoSquareHitboxes: the final position is read-only.
func TestResultBoardRegistersNoSquareHitboxes(t *testing.T) {
	_, reg := renderedResult(t, resultFixture(), defaultAppearance(), 120, 32)
	for y := 0; y < 32; y++ {
		for x := 0; x < 120; x++ {
			if b, ok := reg.At(x, y); ok && strings.HasPrefix(b.ID, "square:") {
				t.Fatalf("the result board registered %s at %d,%d", b.ID, x, y)
			}
		}
	}
}

// TestResultHeadlineIsTheBigFontInTheOutcomesColour: at 120x32 the word is drawn
// in 7-pixel letters, and what colours them follows the outcome: green for a
// win, red for a loss, and the ivory of the ink for a draw.
func TestResultHeadlineIsTheBigFontInTheOutcomesColour(t *testing.T) {
	a := defaultAppearance()
	for _, tc := range []struct {
		o    Outcome
		want family
	}{
		{OutcomeWin, family{"green", 90, 150, 0.15, 0.5, 0}},
		{OutcomeLoss, family{"red", 345, 20, 0.3, 0.6, 0}},
		{OutcomeDraw, family{"ivory", 25, 70, 0, 0.6, 0}},
	} {
		v := resultFixture()
		v.Outcome = tc.o
		cv, _ := renderedResult(t, v, a, 120, 32)
		rc := layoutResult(v, a, 120, 32)
		if !rc.Plan.Big || rc.Headline.H != sprite.TextRows {
			t.Fatalf("outcome %d: headline is %+v in plan %+v, want the big font", tc.o, rc.Headline, rc.Plan)
		}
		inked := 0
		for y := rc.Headline.Y; y < rc.Headline.Y+rc.Headline.H; y++ {
			for x := rc.Headline.X; x < rc.Headline.X+sprite.TextWidth(v.Headline); x++ {
				c := cv.At(x, y)
				if !strings.Contains("▀▄█", c.Glyph) {
					continue
				}
				inked++
				if !tc.want.has(c.Fg) {
					h, s, val := hsv(c.Fg)
					t.Fatalf("outcome %d: headline cell %d,%d is %s (hue %.0f sat %.2f val %.2f), not %s",
						tc.o, x, y, c.Fg, h, s, val, tc.want.name)
				}
			}
		}
		if inked < 100 {
			t.Errorf("outcome %d: only %d inked cells in %q", tc.o, inked, v.Headline)
		}
	}
}

// TestResultHeadlineFallsBackToBoldTextWhenTheWordDoesNotFit: a column narrower
// than the word, or no colour to draw the big letters with, gets the word as one
// bold line in the outcome's colour.
func TestResultHeadlineFallsBackToBoldTextWhenTheWordDoesNotFit(t *testing.T) {
	v := resultFixture()
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
		cv, _ := renderedResult(t, v, a, 80, 24)
		rc := layoutResult(v, a, 80, 24)
		if rc.Plan.Big || rc.Headline.H != 1 {
			t.Fatalf("%s: headline %+v in plan %+v, want one text row", appName(a), rc.Headline, rc.Plan)
		}
		row := rowString(cv, rc.Headline.X, rc.Headline.Y, len(v.Headline))
		if row != v.Headline {
			t.Errorf("%s: headline row = %q, want %q", appName(a), row, v.Headline)
		}
		c := cv.At(rc.Headline.X, rc.Headline.Y)
		if c.Attr&canvas.Bold == 0 {
			t.Errorf("%s: the headline is not bold", appName(a))
		}
		if !a.Plain() && c.Fg != a.Look.Good {
			t.Errorf("a win's text headline is %s, want the good colour %s", c.Fg, a.Look.Good)
		}
	}
}

func rowString(cv *canvas.Canvas, x, y, n int) string {
	var b strings.Builder
	for i := 0; i < n; i++ {
		b.WriteString(cv.At(x+i, y).Glyph)
	}
	return b.String()
}

// TestResultCardHitboxesAreTheirRectangles: each action's hitbox is exactly the
// card that is drawn, whose four corners are border glyphs, at every size and in
// both looks.
func TestResultCardHitboxesAreTheirRectangles(t *testing.T) {
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
		for _, sz := range resultSizes {
			v := resultFixture()
			cv, reg := renderedResult(t, v, a, sz.w, sz.h)
			rc := layoutResult(v, a, sz.w, sz.h)
			if len(rc.Cards) != len(v.Actions) {
				t.Fatalf("%s %dx%d: %d cards for %d actions", appName(a), sz.w, sz.h, len(rc.Cards), len(v.Actions))
			}
			for i, act := range v.Actions {
				got, n := bbox(reg, string(act.ID), sz.w, sz.h)
				if got != rc.Cards[i] || n != got.W*got.H {
					t.Errorf("%s %dx%d: %s hitbox %+v (%d cells), want the card %+v", appName(a), sz.w, sz.h, act.ID, got, n, rc.Cards[i])
				}
				corners := []canvas.Cell{
					cv.At(got.X, got.Y), cv.At(got.X+got.W-1, got.Y),
					cv.At(got.X, got.Y+got.H-1), cv.At(got.X+got.W-1, got.Y+got.H-1),
				}
				for _, c := range corners {
					if c.Glyph != a.Look.Border.TL && c.Glyph != a.Look.Border.TR && c.Glyph != a.Look.Border.BL && c.Glyph != a.Look.Border.BR {
						t.Errorf("%s %dx%d: %s has a corner %q that is not a border", appName(a), sz.w, sz.h, act.ID, c.Glyph)
					}
				}
			}
		}
	}
}

// TestResultCardsCarryTheirKeyAsABadge: the single-key shortcut is on the card,
// at its right end, so what it is called and how to do it read together.
func TestResultCardsCarryTheirKeyAsABadge(t *testing.T) {
	a := defaultAppearance()
	v := resultFixture()
	cv, _ := renderedResult(t, v, a, 120, 32)
	rc := layoutResult(v, a, 120, 32)
	for i, act := range v.Actions {
		r := rc.Cards[i]
		end := r.X + r.W - 2 // the badge ends at the card's right inset
		start := end - component.BadgeWidth(act.Shortcut)
		if got := rowString(cv, start, r.Y+1, end-start); got != " "+act.Shortcut+" " {
			t.Errorf("%s badge = %q, want %q", act.ID, got, " "+act.Shortcut+" ")
		}
		if c := cv.At(start, r.Y+1); c.Bg != a.Look.Line {
			t.Errorf("%s badge is on %s, want the quiet badge colour %s", act.ID, c.Bg, a.Look.Line)
		}
	}
}

// TestResultPrimaryCardRestsInBrassAndFocusOutranksIt.
func TestResultPrimaryCardRestsInBrassAndFocusOutranksIt(t *testing.T) {
	a := defaultAppearance()
	v := resultFixture()
	v.Actions[0].Focused = false
	cv, _ := renderedResult(t, v, a, 120, 32)
	rc := layoutResult(v, a, 120, 32)
	if got := cv.At(rc.Cards[0].X, rc.Cards[0].Y).Fg; got != a.Look.AccentDim {
		t.Errorf("an idle primary card's border is %s, want dim brass", got)
	}
	if got := cv.At(rc.Cards[1].X, rc.Cards[1].Y).Fg; got != a.Look.Line {
		t.Errorf("an ordinary card's border is %s, want the line colour", got)
	}
	v.Actions[1].Focused = true
	cv, _ = renderedResult(t, v, a, 120, 32)
	c := cv.At(rc.Cards[1].X, rc.Cards[1].Y)
	if c.Fg != a.Look.Accent || c.Attr&canvas.Bold == 0 {
		t.Errorf("a focused card's border = %+v, want bold brass", c)
	}
	if cv.At(rc.Cards[1].X+2, rc.Cards[1].Y+1).Glyph != "▸" {
		t.Error("a focused card has no marker")
	}
}

// TestResultPlansGiveUpDetailInAFixedOrder: as the rows shrink the column keeps
// its three cards whole and drops, in order, the big headline, the clocks'
// separate rows, the record, and the air between cards.
func TestResultPlansGiveUpDetailInAFixedOrder(t *testing.T) {
	a, v := defaultAppearance(), resultFixture()
	side := 60
	for _, tc := range []struct {
		rows int
		want resultPlan
	}{
		{28, resultPlan{Big: true, Facts: 5, CardGap: 1}},
		{25, resultPlan{Big: true, Facts: 5, CardGap: 1}},
		{24, resultPlan{Facts: 5, CardGap: 1}},
		{22, resultPlan{Facts: 5, CardGap: 1}},
		{21, resultPlan{Facts: 4, CardGap: 1}},
		{20, resultPlan{Facts: 3, CardGap: 1}},
		{19, resultPlan{Facts: 3, CardGap: 0}},
		{17, resultPlan{Facts: 2, CardGap: 0}},
		{16, resultPlan{Facts: 0, CardGap: 1}},
		{15, resultPlan{Facts: 0, CardGap: 0}},
	} {
		if got := chooseResultPlan(v, a, side, tc.rows); got != tc.want {
			t.Errorf("rows %d: plan %+v, want %+v (needs %d)", tc.rows, got, tc.want, tc.want.rows(v, a))
		}
	}
	// A column too narrow for the word skips the big plans; plain skips them and
	// the plans whose cards touch.
	if p := chooseResultPlan(v, a, sprite.TextWidth("CHECKMATE")-1, 28); p.Big {
		t.Errorf("a %d-wide column got the big headline", sprite.TextWidth("CHECKMATE")-1)
	}
	for rows := 14; rows <= 28; rows++ {
		if p := chooseResultPlan(v, plainAppearance(), side, rows); p.CardGap == 0 || p.Big {
			t.Errorf("plain with %d rows chose %+v: ASCII cards that touch are a doubled rule", rows, p)
		}
	}
}

// TestResultFactsMergeTheClocksBeforeDroppingAnything.
func TestResultFactsMergeTheClocksBeforeDroppingAnything(t *testing.T) {
	a, v := defaultAppearance(), resultFixture()
	labels := func(n int) string {
		var out []string
		for _, f := range resultFacts(v, n, a) {
			out = append(out, f.Label)
		}
		return strings.Join(out, ",")
	}
	for n, want := range map[int]string{
		5: "Opponent,Time control,Your clock,Their clock,Record",
		4: "Opponent,Time control,Clocks,Record",
		3: "Opponent,Time control,Clocks",
		2: "Opponent,Time control",
		0: "",
	} {
		if got := labels(n); got != want {
			t.Errorf("%d rows: %s, want %s", n, got, want)
		}
	}
	if got := resultFacts(v, 4, a)[2].Value; got != "you 0:42 left · them 1:58 left" {
		t.Errorf("merged clocks = %q", got)
	}
	if got := resultFacts(v, 5, a)[2].Value; got != "0:42 left" {
		t.Errorf("your clock = %q", got)
	}
	v.TheirMs = 8400
	if got := resultFacts(v, 5, a)[3].Value; got != "0:08.4 left" {
		t.Errorf("a clock under ten seconds = %q, want its tenths", got)
	}

	v.Untimed = true
	if got := labels(5); got != "Opponent,Time control,Record" {
		t.Errorf("untimed: %s, want no clocks to show", got)
	}
	v.Opponent = ""
	if got := labels(5); got != "Time control,Record" {
		t.Errorf("a fact with no value is listed anyway: %s", got)
	}
}

// TestResultDetailAddsTheSavedNoteWholeOrNotAtAll.
func TestResultDetailAddsTheSavedNoteWholeOrNotAtAll(t *testing.T) {
	v := resultFixture()
	if got := resultDetail(v, 60, "…"); got != "Re8# was checkmate. Saved to your games." {
		t.Errorf("wide detail = %q", got)
	}
	if got := resultDetail(v, 39, "…"); got != "Re8# was checkmate." {
		t.Errorf("a column too narrow for the whole note shows %q", got)
	}
	v.Saved = false
	if got := resultDetail(v, 60, "…"); got != "Re8# was checkmate." {
		t.Errorf("an unsaved game says it was saved: %q", got)
	}
	v.Detail = "A detail much longer than the column that it is being fitted into"
	if got := resultDetail(v, 20, "…"); canvas.Width(got) > 20 || !strings.HasSuffix(got, "…") {
		t.Errorf("an over-long detail is %q", got)
	}
}

// TestResultColumnFitsEverySizeWithNothingClipped: at every size and in both
// looks the column is inside the page rows, every card is whole, cards never
// touch in plain mode, and the board and the column do not overlap.
func TestResultColumnFitsEverySizeWithNothingClipped(t *testing.T) {
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
		for _, sz := range resultSizes {
			for _, v := range []ResultView{resultFixture(), untimedResult()} {
				rc := layoutResult(v, a, sz.w, sz.h)
				name := appName(a) + " " + fmt.Sprintf("%dx%d", sz.w, sz.h)
				page := canvas.Rect{X: 0, Y: resultTopRows, W: sz.w, H: sz.h - resultTopRows - resultFooterRows}
				if !rectInside(rc.Column, page) || !rectInside(rc.Board, page) {
					t.Errorf("%s: column %+v or board %+v is outside the page %+v", name, rc.Column, rc.Board, page)
				}
				if rc.Board.X+rc.Board.W+resultGap > rc.Column.X {
					t.Errorf("%s: the board %+v runs into the column %+v", name, rc.Board, rc.Column)
				}
				if len(rc.Cards) != 3 {
					t.Fatalf("%s: %d cards", name, len(rc.Cards))
				}
				for i, c := range rc.Cards {
					if !rectInside(c, rc.Column) {
						t.Errorf("%s: card %d %+v is outside the column %+v", name, i, c, rc.Column)
					}
					if i > 0 {
						gap := c.Y - (rc.Cards[i-1].Y + rc.Cards[i-1].H)
						if gap < 0 || (a.Plain() && gap < 1) {
							t.Errorf("%s: cards %d and %d are %d rows apart", name, i-1, i, gap)
						}
					}
				}
			}
		}
	}
}

func untimedResult() ResultView {
	v := resultFixture()
	v.Untimed, v.TimeControl = true, "untimed"
	return v
}

func rectInside(r, outer canvas.Rect) bool {
	return r.X >= outer.X && r.Y >= outer.Y && r.X+r.W <= outer.X+outer.W && r.Y+r.H <= outer.Y+outer.H
}

// TestResultStaysUnderTheFrameBudget: a result frame is a Large board and a
// few lines, far under what a clock tick would cost on a slow link.
func TestResultStaysUnderTheFrameBudget(t *testing.T) {
	out := RenderResult(resultFixture(), defaultAppearance(), 120, 32)
	t.Logf("result frame: %d bytes", len(out))
	if len(out) > 40<<10 {
		t.Errorf("result frame is %d bytes, over the 40 KiB budget", len(out))
	}
}

// TestResultInPlainIsASCIIWithTheKeysOnTheCards.
func TestResultInPlainIsASCIIWithTheKeysOnTheCards(t *testing.T) {
	out := RenderResult(resultFixture(), plainAppearance(), 100, 30)
	if strings.Contains(out, "\x1b[3") || strings.Contains(out, "\x1b[4") {
		t.Error("plain result carries colour")
	}
	text := ansi.Strip(out)
	for _, r := range text {
		if r > 0x7e && r != '\n' {
			t.Fatalf("plain result has the non-ASCII %q", r)
		}
	}
	for _, want := range []string{"CHECKMATE", "REMATCH", "[r]", "[n]", "[esc]", "Opponent"} {
		if !strings.Contains(text, want) {
			t.Errorf("plain result lacks %q\n%s", want, text)
		}
	}
}
