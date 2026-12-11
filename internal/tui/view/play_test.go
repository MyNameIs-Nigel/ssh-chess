package view

import (
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas/canvastest"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func freshPlayFixture() PlayView {
	v := playFixture()
	v.Resume = nil
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.playbot"}
	return v
}

// playSpecFor is the spec of the fixtures: a timed game or none, in colour, with
// the four bots.
func playSpecFor(resume bool) playSpec {
	sp := playSpec{Bots: 4}
	if resume {
		sp.Resume = shapeTimed
	}
	return sp
}

var playSizes = []struct{ w, h int }{{80, 24}, {100, 30}, {120, 30}, {120, 32}, {160, 40}, {200, 60}}

func inside(outer, r canvas.Rect) bool {
	return r.X >= outer.X && r.Y >= outer.Y && r.X+r.W <= outer.X+outer.W && r.Y+r.H <= outer.Y+outer.H
}

func overlap(a, b canvas.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// TestPlayMatchesTheApprovedCompositionAt120x32: the cards and the hero sit
// where the mockup puts them (screens.go in the approved reference).
func TestPlayMatchesTheApprovedCompositionAt120x32(t *testing.T) {
	pr := layoutPlay(layoutShell(120, 32), playSpecFor(true))
	for name, got := range map[string]struct{ have, want canvas.Rect }{
		"resume":      {pr.Resume, canvas.Rect{X: 2, Y: 5, W: 64, H: 11}},
		"play a bot":  {pr.Bot, canvas.Rect{X: 2, Y: 17, W: 64, H: 8}},
		"multiplayer": {pr.Multi, canvas.Rect{X: 2, Y: 26, W: 64, H: 4}},
	} {
		if got.have != got.want {
			t.Errorf("%s = %+v, want %+v", name, got.have, got.want)
		}
	}
	h := pr.Hero
	if !h.Shown || h.KnightW != 30 || h.KnightH != 34 || !h.HasFloor {
		t.Fatalf("hero = %+v, want the 30x34 knight with its floor", h)
	}
	if h.Knight.Y != 5 || h.Floor.Y != 22 || h.Floor.W != 48 || h.Mark.Y != 25 || h.Tagline.Y != 29 {
		t.Errorf("hero rows: knight y %d floor y %d (w %d) wordmark y %d tagline y %d; want 5, 22 (48), 25, 29",
			h.Knight.Y, h.Floor.Y, h.Floor.W, h.Mark.Y, h.Tagline.Y)
	}
	if h.Mark.W != 35 {
		t.Errorf("the wordmark is %d wide, want 35", h.Mark.W)
	}
}

// TestPlayDegradesWithoutClippingAnything: at every size, with and without a
// game, every card is whole inside the page, none touches another, and the hero
// is where it fits and absent where it does not.
func TestPlayDegradesWithoutClippingAnything(t *testing.T) {
	for _, sz := range playSizes {
		for _, resume := range []bool{true, false} {
			sr := layoutShell(sz.w, sz.h)
			pr := layoutPlay(sr, playSpecFor(resume))
			cards := []canvas.Rect{pr.Bot, pr.Multi}
			if resume {
				cards = append([]canvas.Rect{pr.Resume}, cards...)
			}
			for i, c := range cards {
				if !inside(sr.Page, c) || c.W < 20 || c.H < 3 {
					t.Errorf("%dx%d resume=%v: card %d %+v is outside the page %+v", sz.w, sz.h, resume, i, c, sr.Page)
				}
				for j := i + 1; j < len(cards); j++ {
					if overlap(c, cards[j]) {
						t.Errorf("%dx%d resume=%v: cards %d and %d overlap", sz.w, sz.h, resume, i, j)
					}
				}
				if pr.Hero.Shown && overlap(c, pr.Hero.Region) {
					t.Errorf("%dx%d resume=%v: card %d overlaps the hero's region", sz.w, sz.h, resume, i)
				}
			}
			if sz.w == 80 && pr.Hero.Shown {
				t.Errorf("80x24 must have no hero")
			}
			if sz.w >= 120 && sz.h >= 30 && !pr.Hero.Shown {
				t.Errorf("%dx%d has room for the hero and shows none", sz.w, sz.h)
			}
			if h := pr.Hero; h.Shown {
				for name, r := range map[string]canvas.Rect{"knight": h.Knight, "mark": h.Mark, "tagline": h.Tagline} {
					if !inside(h.Region, r) {
						t.Errorf("%dx%d: hero %s %+v is outside %+v", sz.w, sz.h, name, r, h.Region)
					}
				}
				if h.HasFloor && !inside(h.Region, h.Floor) {
					t.Errorf("%dx%d: hero floor outside its region", sz.w, sz.h)
				}
			}
		}
	}
}

// TestPlayHeroShrinksThenLosesItsFloorThenGoes: the hero steps down with the
// space, and at 100x30 it is smaller than at 120x32 rather than clipped.
func TestPlayHeroShrinksThenLosesItsFloorThenGoes(t *testing.T) {
	big := layoutPlay(layoutShell(200, 60), playSpecFor(true)).Hero
	mid := layoutPlay(layoutShell(120, 32), playSpecFor(true)).Hero
	small := layoutPlay(layoutShell(100, 30), playSpecFor(true)).Hero
	if big.KnightW <= mid.KnightW || mid.KnightW <= small.KnightW {
		t.Errorf("knight widths %d, %d, %d: want them to step down", big.KnightW, mid.KnightW, small.KnightW)
	}
	short := layoutPlay(layoutShell(120, 26), playSpecFor(false)).Hero
	if short.Shown && short.HasFloor {
		t.Errorf("a short terminal kept the floor: %+v", short)
	}
	if h := layoutPlay(layoutShell(120, 24), playSpecFor(true)).Hero; !h.Shown || h.HasFloor || h.KnightW != 18 {
		t.Errorf("an 18-row page wants the smallest knight and no floor: %+v", h)
	}
	if h := layoutPlay(layoutShell(120, 24), playSpecFor(true)).Hero; !inside(h.Region, h.Knight) || !inside(h.Region, h.Tagline) {
		t.Errorf("the smallest hero is clipped: %+v", h)
	}
}

// TestPlayCardColumnIsCentredWhenWide: past the cap the composition is centred
// and the band and rules still span the terminal (covered in the shell test);
// here the cards sit inside the capped column.
func TestPlayCardColumnIsCentredWhenWide(t *testing.T) {
	sr := layoutShell(200, 60)
	if sr.CW != dashboardMaxWidth || sr.X0 != (200-dashboardMaxWidth)/2 {
		t.Fatalf("column = %d at %d", sr.CW, sr.X0)
	}
	pr := layoutPlay(sr, playSpecFor(false))
	for _, r := range []canvas.Rect{pr.Bot, pr.Multi, pr.Hero.Region} {
		if r.X < sr.X0 || r.X+r.W > sr.X0+sr.CW {
			t.Errorf("%+v is outside the content column", r)
		}
	}
	// Vertically the stack is centred in the page, so a fresh player's page is
	// not a column of cards at the top and nothing under them.
	top, bottom := pr.Bot.Y-sr.Page.Y, sr.Page.Y+sr.Page.H-(pr.Multi.Y+pr.Multi.H)
	if d := top - bottom; d < -1 || d > 1 {
		t.Errorf("the fresh stack has %d rows above it and %d below", top, bottom)
	}
}

// TestPlayHitboxesAreExact: each card's hitbox is exactly its rectangle, each bot
// is exactly its piece and name, and the gutters and the hero are not targets.
func TestPlayHitboxesAreExact(t *testing.T) {
	a := defaultAppearance()
	for _, sz := range playSizes {
		for _, resume := range []bool{true, false} {
			v := freshPlayFixture()
			if resume {
				v = playFixture()
			}
			reg := hitbox.New()
			out := RenderPlay(v, a, sz.w, sz.h, reg)
			cv := canvastest.FromANSI(out, sz.w, sz.h)
			pr := layoutPlay(layoutShell(sz.w, sz.h), playSpecFor(resume))

			check := func(id string, want canvas.Rect) {
				t.Helper()
				r, n := bbox(reg, id, sz.w, sz.h)
				if n == 0 {
					t.Errorf("%dx%d: %s has no hitbox", sz.w, sz.h, id)
					return
				}
				if r != want || n != want.W*want.H {
					t.Errorf("%dx%d: %s hitbox %+v (%d cells), want exactly %+v", sz.w, sz.h, id, r, n, want)
				}
			}
			// A card's hitbox is its card minus the bots standing on it, so check
			// the cells outside the tokens against the card rectangle.
			for id, want := range map[string]canvas.Rect{"content.multiplayer": pr.Multi} {
				check(id, want)
			}
			if resume {
				check("content.resume", pr.Resume)
				for _, c := range [][2]int{{pr.Resume.X, pr.Resume.Y}, {pr.Resume.X + pr.Resume.W - 1, pr.Resume.Y + pr.Resume.H - 1}} {
					if g := cv.At(c[0], c[1]).Glyph; !strings.ContainsAny(g, "┌┘") {
						t.Errorf("resume corner %v = %q", c, g)
					}
				}
			}
			for y := pr.Bot.Y; y < pr.Bot.Y+pr.Bot.H; y++ {
				for x := pr.Bot.X; x < pr.Bot.X+pr.Bot.W; x++ {
					b, ok := reg.At(x, y)
					if !ok || (b.ID != "content.playbot" && !strings.HasPrefix(b.ID, "content.bot.")) {
						t.Fatalf("%dx%d: cell %d,%d of the Play a Bot card resolves to %q", sz.w, sz.h, x, y, b.ID)
					}
				}
			}
			// Each bot's box is a full rectangle holding its piece.
			for _, bt := range v.Bots {
				r, n := bbox(reg, string(bt.ID), sz.w, sz.h)
				if n == 0 || n != r.W*r.H || !inside(pr.Bot, r) {
					t.Errorf("%dx%d: bot %s hitbox %+v (%d cells) is not a rectangle on its card", sz.w, sz.h, bt.ID, r, n)
				}
				if pr.Ladder > 0 {
					if want := pr.Bot.W - component.CardInsetX - component.CardInsetRight; r.W != want || r.H != sprite.Height {
						t.Errorf("%dx%d: rung %s is %dx%d, want the card's body wide and three rows tall (%d)", sz.w, sz.h, bt.ID, r.W, r.H, want)
					}
				} else if r.W != tokenWidth(bt, pr.TokenRows) {
					t.Errorf("%dx%d: bot %s is %d wide, want its piece and name", sz.w, sz.h, bt.ID, r.W)
				}
			}
			// The card's own target is only its border and gaps: a click between
			// two bots goes to the card, and nothing outside any card is a target.
			for y := 0; y < sz.h; y++ {
				for x := 0; x < sz.w; x++ {
					b, ok := reg.At(x, y)
					if !ok || strings.HasPrefix(b.ID, "tabs.") {
						continue
					}
					cardAt := func(r canvas.Rect) bool { return x >= r.X && x < r.X+r.W && y >= r.Y && y < r.Y+r.H }
					if !cardAt(pr.Resume) && !cardAt(pr.Bot) && !cardAt(pr.Multi) {
						t.Fatalf("%dx%d: %s is a target at %d,%d, outside every card (the hero and gutters are not)", sz.w, sz.h, b.ID, x, y)
					}
				}
			}
		}
	}
}

// TestTabChipsAreTargetsExactlyTheirChips on every dashboard page.
func TestTabChipsAreTargetsExactlyTheirChips(t *testing.T) {
	a := defaultAppearance()
	for _, sz := range playSizes {
		reg := hitbox.New()
		RenderPlay(playFixture(), a, sz.w, sz.h, reg)
		sr := layoutShell(sz.w, sz.h)
		for _, id := range []string{"tabs.play", "tabs.games", "tabs.profile", "tabs.help"} {
			r, n := bbox(reg, id, sz.w, sz.h)
			if n == 0 || n != r.W*r.H || r.H != 1 || r.Y != 2 || r.X < sr.X0 {
				t.Errorf("%dx%d: %s hitbox %+v (%d cells), want a one-row chip on row 2", sz.w, sz.h, id, r, n)
			}
		}
	}
}

// TestHeroIsDecorationOnly: nothing in the hero's region can be clicked.
func TestHeroIsDecorationOnly(t *testing.T) {
	reg := hitbox.New()
	RenderPlay(playFixture(), defaultAppearance(), 120, 32, reg)
	h := layoutPlay(layoutShell(120, 32), playSpecFor(true)).Hero.Region
	for y := h.Y; y < h.Y+h.H; y++ {
		for x := h.X; x < h.X+h.W; x++ {
			if b, ok := reg.At(x, y); ok {
				t.Fatalf("hero cell %d,%d is a target (%s)", x, y, b.ID)
			}
		}
	}
}

// TestFocusIsMarkedWithoutColourOnEveryPlayControl: each of the Play page's
// focusable things looks different focused than not once colour is gone.
func TestFocusIsMarkedWithoutColourOnEveryPlayControl(t *testing.T) {
	a := defaultAppearance()
	for _, id := range []string{"content.resume", "content.playbot", "content.bot.2", "content.multiplayer"} {
		v := playFixture()
		v.Shell.Focus = focus.State{}
		plain := ansi.Strip(RenderPlay(v, a, 120, 32))
		v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: focus.ID(id)}
		focused := ansi.Strip(RenderPlay(v, a, 120, 32))
		if plain == focused {
			t.Errorf("focusing %s changes nothing once colour is stripped", id)
		}
		if !strings.Contains(focused, "▸") {
			t.Errorf("focusing %s draws no ▸ marker", id)
		}
		if strings.Count(focused, "▸") != strings.Count(plain, "▸")+1 {
			t.Errorf("focusing %s drew %d markers where there were %d", id, strings.Count(focused, "▸"), strings.Count(plain, "▸"))
		}
	}
}

// TestFocusingAControlNeverMovesItsText: the marker slot is reserved.
func TestFocusingAControlNeverMovesItsText(t *testing.T) {
	a := defaultAppearance()
	text := func(s string) string { return strings.ReplaceAll(s, "▸", " ") }
	// (A bot's piece is left out: focus draws brass notches on its sprite, by design.)
	for _, id := range []string{"content.resume", "content.playbot", "content.multiplayer"} {
		v := playFixture()
		v.Shell.Focus = focus.State{}
		before := text(ansi.Strip(RenderPlay(v, a, 120, 32)))
		v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: focus.ID(id)}
		after := text(ansi.Strip(RenderPlay(v, a, 120, 32)))
		if before != after {
			t.Errorf("focusing %s moved or changed text:\n%s\n---\n%s", id, before, after)
		}
	}
}

// resumeText renders a resume card and returns its rows as plain text.
func resumeText(t *testing.T, mutate func(*ResumeCard), w, h int) string {
	t.Helper()
	v := playFixture()
	mutate(v.Resume)
	return ansi.Strip(RenderPlay(v, defaultAppearance(), w, h))
}

// TestResumeCardSaysWhoWhatAndWhere: persona as the name, the bot line under it,
// then time control, move and side.
func TestResumeCardSaysWhoWhatAndWhere(t *testing.T) {
	out := resumeText(t, func(*ResumeCard) {}, 120, 32)
	for _, want := range []string{"RESUME", "YOUR MOVE", "vs BISHOP", "bot · level 3 · normal", "3+2 blitz · move 27 · you play white", "your clock is running"} {
		if !strings.Contains(out, want) {
			t.Errorf("the resume card is missing %q:\n%s", want, out)
		}
	}
	their := resumeText(t, func(c *ResumeCard) { c.YourMove = false; c.Opponent = "QUEEN" }, 120, 32)
	if !strings.Contains(their, "THEIR MOVE") || strings.Contains(their, "YOUR MOVE") || !strings.Contains(their, "waiting for QUEEN") {
		t.Errorf("their-move card:\n%s", their)
	}
}

// TestResumeCardDegradesByDroppingWholeFacts: narrower and shorter cards drop
// the bot line, then the words "you play", then the side, and never a name.
func TestResumeCardDegradesByDroppingWholeFacts(t *testing.T) {
	for _, tc := range []struct {
		w, h        int
		wantAll     []string
		wantAbsent  []string
		description string
	}{
		{100, 30, []string{"vs BISHOP", "bot · level 3", "3+2 blitz · move 27 · white"}, []string{"normal", "you play"}, "100x30 shortens"},
		{80, 24, []string{"vs BISHOP", "3+2 blitz", "move 27"}, nil, "80x24 is one line"},
	} {
		out := resumeText(t, func(*ResumeCard) {}, tc.w, tc.h)
		for _, w := range tc.wantAll {
			if !strings.Contains(out, w) {
				t.Errorf("%s: missing %q:\n%s", tc.description, w, out)
			}
		}
		for _, w := range tc.wantAbsent {
			if strings.Contains(out, w) {
				t.Errorf("%s: should have dropped %q:\n%s", tc.description, w, out)
			}
		}
		if strings.Contains(out, "…") && strings.Contains(out, "vs BISHOP") {
			if i := strings.Index(out, "…"); i >= 0 {
				t.Errorf("%s: a fact was cut with an ellipsis instead of being dropped whole:\n%s", tc.description, out)
			}
		}
	}
}

// TestResumeClockColoursAndTenths: warm while it is your move, the danger colour
// under ten seconds, muted while you wait; tenths only under ten seconds.
func TestResumeClockColoursAndTenths(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	t1 := a.Look
	clockColour := func(c ResumeCard) theme.Color {
		v := playFixture()
		*v.Resume = c
		pr := layoutPlay(layoutShell(120, 32), playSpecFor(true))
		cv := canvastest.FromANSI(RenderPlay(v, a, 120, 32), 120, 32)
		// The digits stand four rows tall from the fourth row of the card's body,
		// under the title, the opponent line, the meta line and a row of air.
		for dy := 0; dy < sprite.TextRows; dy++ {
			for dx := 0; dx < 24; dx++ {
				if cl := cv.At(pr.Resume.X+4+dx, pr.Resume.Y+5+dy); cl.Glyph == "█" || cl.Glyph == "▀" || cl.Glyph == "▄" {
					return cl.Fg
				}
			}
		}
		return ""
	}
	base := *playFixture().Resume
	for _, tc := range []struct {
		name string
		mod  func(*ResumeCard)
		want theme.Color
	}{
		{"your move, plenty of time", func(c *ResumeCard) {}, t1.Warn},
		{"your move, nine seconds", func(c *ResumeCard) { c.ClockMs = 9400 }, t1.Danger},
		{"their move, plenty of time", func(c *ResumeCard) { c.YourMove = false }, t1.Dim},
		{"their move, nine seconds", func(c *ResumeCard) { c.YourMove, c.ClockMs = false, 9400 }, t1.Danger},
	} {
		c := base
		tc.mod(&c)
		if got := clockColour(c); got != tc.want {
			t.Errorf("%s: clock is %q, want %q", tc.name, got, tc.want)
		}
	}
	if label := clockLabel(a, PlayerCard{ClockMs: 9400}); label != "0:09.4" {
		t.Errorf("under ten seconds the clock reads %q, want tenths", label)
	}
	if label := clockLabel(a, PlayerCard{ClockMs: 107200}); label != "1:47" {
		t.Errorf("a minute forty-seven reads %q, want no tenths", label)
	}
}

// TestResumeUntimedHasNoDigits: an untimed game says so in words.
func TestResumeUntimedHasNoDigits(t *testing.T) {
	out := resumeText(t, func(c *ResumeCard) { c.Untimed, c.TimeControl = true, "untimed" }, 120, 32)
	if !strings.Contains(out, "no clock to run") || strings.Contains(out, "your clock is running") {
		t.Errorf("untimed resume card:\n%s", out)
	}
}

// TestResumeThumbnailIsSeenFromYourSide: a white rook on a1 is at the bottom left
// of the thumbnail, and at the top right when you are Black.
func TestResumeThumbnailIsSeenFromYourSide(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	for _, flipped := range []bool{false, true} {
		v := playFixture()
		v.Resume.Board = [64]Piece{}
		v.Resume.Board[0] = WhiteRook
		v.Resume.Flipped = flipped
		cv := canvastest.FromANSI(RenderPlay(v, a, 120, 32), 120, 32)
		pr := layoutPlay(layoutShell(120, 32), playSpecFor(true))
		tx, ty := pr.Resume.X+pr.Resume.W-3-sprite.MiniWidth, pr.Resume.Y+2
		white := a.Board.LightPiece
		corner := func(dx, dy int) theme.Color { return cv.At(tx+dx, ty+dy).Bg }
		bl, tr := corner(0, sprite.MiniHeight-1), corner(sprite.MiniWidth-1, 0)
		if (bl == white) == flipped || (tr == white) != flipped {
			t.Errorf("flipped=%v: bottom-left %s top-right %s, want the rook (%s) in the corner nearest White's side", flipped, bl, tr, white)
		}
	}
}

// TestPlainPlayIsReadable: no colour, no pixels: letters in boxes, brackets for
// chips, every fact present, and only ASCII.
func TestPlainPlayIsReadable(t *testing.T) {
	a := plainAppearance()
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}} {
		out := RenderPlay(playFixture(), a, sz.w, sz.h)
		text := ansi.Strip(out)
		for i, r := range text {
			if r > 0x7e && r != '\n' {
				t.Fatalf("plain Play has %q (U+%04X) at byte %d", r, r, i)
			}
		}
		want := []string{"[YOUR MOVE]", "[IN BETA]", "[1 PLAY]", "RESUME", "PLAY A BOT", "vs BISHOP"}
		if sz.h >= 32 {
			want = append(want, "| P |", "| N |", "| B |", "| Q |") // boxed letters stand for the sprites
		} else {
			want = append(want, "[P]", "[N]", "[B]", "[Q]")
		}
		for _, w := range want {
			if !strings.Contains(text, w) {
				t.Errorf("%dx%d plain Play lacks %q:\n%s", sz.w, sz.h, w, text)
			}
		}
		if strings.Contains(out, "38;") || strings.Contains(out, "48;") {
			t.Errorf("plain Play carries colour")
		}
	}
}

// TestPlayIsReadableWithColourStripped: the page keeps its structure with the
// colour gone (cards have borders, chips have text).
func TestPlayIsReadableWithColourStripped(t *testing.T) {
	out := ansi.Strip(RenderPlay(playFixture(), defaultAppearance(), 120, 32))
	for _, want := range []string{"1 PLAY", "2 GAMES", "3 PROFILE", "? HELP", "WINTER", "RESUME", "YOUR MOVE", "PLAY A BOT",
		"LOW", "EASY", "NORMAL", "HARD", "MULTIPLAYER", "IN BETA", "chess over ssh, with a real clock", "enter select"} {
		if want == "WINTER" {
			want = "IRON BISHOP"
		}
		if !strings.Contains(out, want) {
			t.Errorf("Play lacks %q with colour stripped", want)
		}
	}
}

// TestPlayDrawsTheHeroFromTheCache: the knight is rasterised once per size, so a
// warm frame costs a few dozen allocations (44 without the race detector, which
// adds a few of its own), where rasterising the 30x34 knight alone is thousands.
// The bound is a regression guard, not a measurement: BenchmarkRenderPlay* is.
func TestPlayDrawsTheHeroFromTheCache(t *testing.T) {
	a := defaultAppearance()
	v := playFixture()
	reg := hitbox.New()
	RenderPlay(v, a, 120, 32, reg) // warm the caches
	warm := testing.AllocsPerRun(5, func() { RenderPlay(v, a, 120, 32, reg) })
	if warm > 150 {
		t.Errorf("a warm Play frame allocates %v times; the hero should come from the cache", warm)
	}
}

func BenchmarkRenderPlayFresh120x32(b *testing.B) {
	a, v, reg := defaultAppearance(), freshPlayFixture(), hitbox.New()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderPlay(v, a, 120, 32, reg)
	}
}

func BenchmarkRenderPlayResume120x32(b *testing.B) {
	a, v, reg := defaultAppearance(), playFixture(), hitbox.New()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderPlay(v, a, 120, 32, reg)
	}
}

func BenchmarkRenderSetup120x32(b *testing.B) {
	a, v, reg := defaultAppearance(), setupFixture(), hitbox.New()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = RenderSetup(v, a, 120, 32, reg)
	}
}

// TestResumeCardsHaveNoDeadRows: a Resume card is as tall as what it draws. Every
// variant (timed and untimed, colour and plain, loading) at every size has at most
// the one row of air the design keeps, so a clock that is one line of text does
// not sit in the space made for four rows of digits.
func TestResumeCardsHaveNoDeadRows(t *testing.T) {
	type variant struct {
		name  string
		a     theme.Appearance
		shape func(*PlayView)
	}
	colour, plain := walnutAppearance(theme.SizeAuto), plainAppearance()
	variants := []variant{
		{"timed", colour, func(*PlayView) {}},
		{"untimed", colour, func(v *PlayView) { v.Resume.Untimed, v.Resume.TimeControl = true, "untimed" }},
		{"plain timed", plain, func(*PlayView) {}},
		{"plain untimed", plain, func(v *PlayView) { v.Resume.Untimed, v.Resume.TimeControl = true, "untimed" }},
		{"loading", colour, func(v *PlayView) { v.Resume = &ResumeCard{Loading: true} }},
	}
	for _, vr := range variants {
		for _, sz := range playSizes {
			v := playFixture()
			vr.shape(&v)
			out := RenderPlay(v, vr.a, sz.w, sz.h)
			cv := canvastest.FromANSI(out, sz.w, sz.h)
			r := layoutPlay(layoutShell(sz.w, sz.h), specOf(v, vr.a.Plain())).Resume
			if r.Empty() {
				t.Fatalf("%s %dx%d: no resume card", vr.name, sz.w, sz.h)
			}
			fill := cv.At(r.X+1, r.Y+1).Bg // the card's own fill, read off its first interior cell
			dead := 0
			for y := r.Y + 1; y < r.Y+r.H-1; y++ {
				blank := true
				for x := r.X + 1; x < r.X+r.W-1; x++ {
					if c := cv.At(x, y); c.Glyph != " " || c.Bg != fill {
						blank = false
						break
					}
				}
				if blank {
					dead++
				}
			}
			if dead > 1 {
				t.Errorf("%s %dx%d: a %d-row Resume card has %d empty rows:\n%s", vr.name, sz.w, sz.h, r.H, dead, ansi.Strip(out))
			}
		}
	}
}

// TestLockedCardShowsOneCueNotTwo: Multiplayer's IN BETA badge is its lock cue,
// so the lock glyph is not drawn beside it — at any size, in colour or plain.
func TestLockedCardShowsOneCueNotTwo(t *testing.T) {
	for _, a := range []theme.Appearance{defaultAppearance(), plainAppearance()} {
		for _, sz := range playSizes {
			out := ansi.Strip(RenderPlay(playFixture(), a, sz.w, sz.h))
			if strings.Contains(out, "⚿") || strings.Contains(out, "#]") {
				t.Errorf("%s %dx%d: Multiplayer shows a lock glyph beside its badge:\n%s", appName(a), sz.w, sz.h, out)
			}
			want := "IN BETA"
			if a.Plain() {
				want = "[IN BETA]"
			}
			if !strings.Contains(out, want) {
				t.Errorf("%s %dx%d: no %s badge", appName(a), sz.w, sz.h, want)
			}
		}
	}
}

// TestFreshPlayListsTheBotsAsALadderWhenThereIsRoom: no game, room for a rung a
// bot with air between them: one rung per bot, each a full-width three-row target
// with the persona, the blurb and the level; the row of pieces where there is
// not. Resume takes the room back.
func TestFreshPlayListsTheBotsAsALadderWhenThereIsRoom(t *testing.T) {
	a := defaultAppearance()
	for _, sz := range []struct {
		w, h   int
		ladder bool
	}{{120, 32, true}, {100, 30, true}, {200, 60, true}, {80, 24, false}, {120, 24, false}} {
		v := freshPlayFixture()
		got := PlayHasLadder(sz.w, sz.h, nil, false, len(v.Bots))
		if got != sz.ladder {
			t.Errorf("%dx%d: ladder = %v, want %v", sz.w, sz.h, got, sz.ladder)
		}
		out := ansi.Strip(RenderPlay(v, a, sz.w, sz.h))
		if sz.ladder {
			for _, want := range []string{"PAWN", "KNIGHT", "BISHOP", "QUEEN", "Blunders often. A gentle first game.", "level 3 · normal"} {
				if !strings.Contains(out, want) {
					t.Errorf("%dx%d: the ladder lacks %q:\n%s", sz.w, sz.h, want, out)
				}
			}
		} else if strings.Contains(out, "Blunders often") {
			t.Errorf("%dx%d: blurbs on a card with no room for them", sz.w, sz.h)
		}
	}
	if PlayHasLadder(120, 32, playFixture().Resume, false, 4) {
		t.Error("a Resume card and a ladder do not fit at 120x32")
	}
	// A rung takes focus with the same three cues as a token.
	v := freshPlayFixture()
	v.Shell.Focus = focus.State{Region: focus.RegionContent, Item: "content.bot.3"}
	none := freshPlayFixture()
	none.Shell.Focus = focus.State{}
	idle := ansi.Strip(RenderPlay(none, a, 120, 32))
	if got := ansi.Strip(RenderPlay(v, a, 120, 32)); got == idle || strings.Count(got, "▸") != strings.Count(idle, "▸")+1 {
		t.Error("focusing a rung does not add a marker")
	}
}
