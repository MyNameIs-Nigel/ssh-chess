package view

import (
	"fmt"
	"regexp"
	"strings"
	"testing"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// frameOf draws one gameplay frame straight onto a canvas — the cells a
// renderer such as Bubble Tea v2's diffs to decide what to write — and returns
// it with the measurements it was drawn by.
func frameOf(t *testing.T, v GameplayView, a theme.Appearance, w, h int) (*canvas.Canvas, gameplayRects) {
	t.Helper()
	fit := fitFor(a, w, h)
	rc := layoutGameplay(fit.Layout, v.Board, a, w, h)
	cv := newScreen(a, w, h)
	drawGameplay(cv, v, a, rc, nil)
	return cv, rc
}

type cellPos struct{ x, y int }

// changedCells is every cell that differs between two frames of the same size.
func changedCells(a, b *canvas.Canvas) map[cellPos]bool {
	out := map[cellPos]bool{}
	for y := 0; y < a.H(); y++ {
		for x := 0; x < a.W(); x++ {
			if a.At(x, y) != b.At(x, y) {
				out[cellPos{x, y}] = true
			}
		}
	}
	return out
}

// region is a set of rectangles cells may legitimately change in.
type region []canvas.Rect

func (r region) has(p cellPos) bool {
	for _, rc := range r {
		if p.x >= rc.X && p.x < rc.X+rc.W && p.y >= rc.Y && p.y < rc.Y+rc.H {
			return true
		}
	}
	return false
}

// squareRect is a square's block on screen under the rendered frame's board.
func squareRect(rc gameplayRects, v BoardView, sq int) canvas.Rect {
	g := rc.Geometry
	dr, dc := 7-RankOf(sq), FileOf(sq)
	if v.Flipped {
		dr, dc = RankOf(sq), 7-FileOf(sq)
	}
	return canvas.Rect{X: rc.Board.X + RankGutter + dc*g.CellWidth, Y: rc.Board.Y + dr*g.CellHeight, W: g.CellWidth, H: g.CellHeight}
}

// clockAreas is where either plate's clock is drawn in a frame.
func clockAreas(rc gameplayRects, v GameplayView, a theme.Appearance, plain bool) region {
	cards := [2]struct {
		card PlayerCard
		side Color
		r    canvas.Rect
	}{{v.Board.Black, Black, rc.Top}, {v.Board.White, White, rc.Bottom}}
	if v.Board.Flipped {
		cards[0].card, cards[0].side, cards[1].card, cards[1].side = v.Board.White, White, v.Board.Black, Black
	}
	var out region
	for _, c := range cards {
		p := plate{a: a, card: c.card, side: c.side, tier: rc.Tier}
		out = append(out, p.clockArea(plain, c.r))
	}
	return out
}

// sizes the cell-diff contracts are held at: the three geometries, both plate
// families, and the plain canvas.
var diffCases = []struct {
	name string
	a    theme.Appearance
	w, h int
}{
	{"large 120x32", walnutAppearance(theme.SizeAuto), 120, 32},
	{"large 100x30", walnutAppearance(theme.SizeAuto), 100, 30},
	{"standard 80x24", walnutAppearance(theme.SizeAuto), 80, 24},
	{"compact 80x24", walnutAppearance(theme.SizeCompact), 80, 24},
	{"stacked 80x40", walnutAppearance(theme.SizeAuto), 80, 40},
	{"plain 100x30", theme.Appearance{Chrome: mustChrome("brutalist"), Board: theme.DefaultBoard(), Size: theme.SizeAuto}, 100, 30},
}

func mustChrome(name string) theme.ChromeTheme {
	c, ok := theme.ChromeByName(name)
	if !ok {
		panic("no chrome " + name)
	}
	return c
}

// TestAClockTickChangesOnlyClockCells is the cheap-frame contract: between two
// consecutive frames of a running clock, the cells that differ are the clock's
// own and nothing else. Bubble Tea's cell-diff renderer turns exactly this
// diff into the bytes it writes, so it is what the clock costs on the wire.
func TestAClockTickChangesOnlyClockCells(t *testing.T) {
	for _, tc := range diffCases {
		for _, tick := range []struct{ from, to int64 }{
			{298000, 297000}, // 4:58 -> 4:57
			{600000, 599000}, // 10:00 -> 9:59: the text changes width
			{10100, 9900},    // 0:10 -> 0:09.9: the clock goes low and red
			{9900, 9800},     // tenths running down
			{61000, 59000},   // 1:01 -> 0:59
		} {
			t.Run(fmt.Sprintf("%s/%d-%dms", tc.name, tick.from, tick.to), func(t *testing.T) {
				before, after := midgameBoard(), midgameBoard()
				before.White.ClockMs, after.White.ClockMs = tick.from, tick.to
				bv, av := GameplayView{Board: before}, GameplayView{Board: after}

				fa, rc := frameOf(t, bv, tc.a, tc.w, tc.h)
				fb, _ := frameOf(t, av, tc.a, tc.w, tc.h)
				diff := changedCells(fa, fb)
				if len(diff) == 0 {
					t.Fatalf("%d -> %d ms changed nothing: the clock did not move", tick.from, tick.to)
				}
				allowed := append(clockAreas(rc, bv, tc.a, tc.a.ASCIIOnly()), clockAreas(rc, av, tc.a, tc.a.ASCIIOnly())...)
				for p := range diff {
					if !allowed.has(p) {
						t.Fatalf("%d -> %d ms changed cell %d,%d (%+v -> %+v), which is not a clock cell",
							tick.from, tick.to, p.x, p.y, fa.At(p.x, p.y), fb.At(p.x, p.y))
					}
				}
			})
		}
	}
}

// TestAMoveChangesOnlyWhatMoved: when the opponent's move arrives, the cells
// that change are the two squares of that move, the two squares of the move
// before it (their last-move tint goes), the move list, the status row, the
// plates — which clock is running, the captures and the lead — and the band's
// move number. The rest of the board, which is nearly all of the screen, is
// untouched.
func TestAMoveChangesOnlyWhatMoved(t *testing.T) {
	for _, tc := range diffCases {
		for _, capture := range []bool{false, true} {
			name := tc.name + "/quiet"
			if capture {
				name = tc.name + "/capture"
			}
			t.Run(name, func(t *testing.T) {
				before := midgameBoard()
				// Black to move; the board shows what is happening now.
				before.ToMove = Black
				before.White.Active, before.Black.Active = false, true
				before.Status, before.StatusTone = "WAITING FOR OPPONENT", ToneNeutral
				before.Cursor = -1

				// Black plays Nc6-d4, taking a white pawn there in the capture case.
				const from, to = 42, 27
				if capture {
					before.Board[to].Piece = WhitePawn
				}
				after := before
				if capture {
					after.Black.Captured = append(append([]Piece(nil), before.Black.Captured...), WhitePawn)
				}
				after.Board[from].Piece, after.Board[to].Piece = Empty, BlackKnight
				after.LastFrom, after.LastTo = from, to
				after.ToMove = White
				after.Black.Active, after.White.Active = false, true
				after.Black.ClockMs -= 3000
				after.Status, after.StatusTone = "YOUR MOVE", ToneAccent
				after.Moves = append(append([]MovePair(nil), before.Moves...), MovePair{Number: len(before.Moves) + 1, White: "Nf3", Black: "Nxe4"})

				bv, av := GameplayView{Board: before}, GameplayView{Board: after}
				fa, rc := frameOf(t, bv, tc.a, tc.w, tc.h)
				fb, _ := frameOf(t, av, tc.a, tc.w, tc.h)
				diff := changedCells(fa, fb)

				allowed := region{
					squareRect(rc, before, from), squareRect(rc, before, to),
					squareRect(rc, before, before.LastFrom), squareRect(rc, before, before.LastTo),
					rc.Moves, rc.Status, rc.Top, rc.Bottom, rc.Band,
				}
				for p := range diff {
					if !allowed.has(p) {
						t.Fatalf("a move changed cell %d,%d (%+v -> %+v), which is not part of what moved",
							p.x, p.y, fa.At(p.x, p.y), fb.At(p.x, p.y))
					}
				}
				for _, sq := range []int{from, to} {
					if !anyIn(diff, squareRect(rc, before, sq)) {
						t.Errorf("square %s did not change although a piece moved from or to it", SquareName(sq))
					}
				}
				if len(diff) == 0 {
					t.Fatal("a move changed nothing")
				}
			})
		}
	}
}

func anyIn(diff map[cellPos]bool, r canvas.Rect) bool {
	for p := range diff {
		if (region{r}).has(p) {
			return true
		}
	}
	return false
}

// TestPlacingAPieceAlsoClearsItsSelection: the move you make yourself also
// drops the selection and the dots, so those squares change too — and only
// those, which the legal-destination list names.
func TestPlacingAPieceAlsoClearsItsSelection(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	before := midgameBoard()
	before.Selected, before.LegalTo, before.Cursor = 21, []int{38, 27, 11, 4}, 38
	after := before
	after.Selected, after.LegalTo = -1, nil
	after.Board[38].Piece, after.Board[21].Piece = after.Board[21].Piece, Empty
	after.LastFrom, after.LastTo = 21, 38

	fa, rc := frameOf(t, GameplayView{Board: before}, a, 120, 32)
	fb, _ := frameOf(t, GameplayView{Board: after}, a, 120, 32)
	allowed := region{rc.Status, rc.Band, rc.Top, rc.Bottom, rc.Moves}
	for _, sq := range append([]int{21, 38, before.LastFrom, before.LastTo}, before.LegalTo...) {
		allowed = append(allowed, squareRect(rc, before, sq))
	}
	for p := range changedCells(fa, fb) {
		if !allowed.has(p) {
			t.Fatalf("placing a piece changed cell %d,%d outside the squares involved", p.x, p.y)
		}
	}
}

// --- layout -------------------------------------------------------------

// TestLayoutAt120x32IsTheApprovedMockup pins the measurements of the frame the
// redesign was approved at, cell for cell: the band, the board with its
// labels, the two 6-row plates round a 13-row move list, the status chip, the
// rule and the keys.
func TestLayoutAt120x32IsTheApprovedMockup(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	fit := ComputeBoardFit(a.Size, 120, 32)
	if fit.Effective != theme.SizeLarge || fit.Layout.Plan != PlanSideBySide {
		t.Fatalf("120x32 chose %v %v, want Large side by side", fit.Effective, fit.Layout.Plan)
	}
	rc := layoutGameplay(fit.Layout, midgameBoard(), a, 120, 32)
	for name, got := range map[string]canvas.Rect{
		"band":   rc.Band,
		"board":  rc.Board,
		"top":    rc.Top,
		"moves":  rc.Moves,
		"bottom": rc.Bottom,
		"status": rc.Status,
		"footer": rc.Footer,
	} {
		want := map[string]canvas.Rect{
			"band":   {X: 0, Y: 0, W: 120, H: 1},
			"board":  {X: 2, Y: 2, W: 50, H: 25},
			"top":    {X: 54, Y: 2, W: 64, H: 6},
			"moves":  {X: 54, Y: 8, W: 64, H: 13},
			"bottom": {X: 54, Y: 21, W: 64, H: 6},
			"status": {X: 2, Y: 28, W: 116, H: 1},
			"footer": {X: 0, Y: 30, W: 120, H: 2},
		}[name]
		if got != want {
			t.Errorf("%s = %+v, want %+v", name, got, want)
		}
	}
	if rc.Tier != plateBig {
		t.Errorf("plate tier = %v, want the big plate", rc.Tier)
	}
}

// TestLayoutKeepsEverythingInsideTheScreenAndApart sweeps terminal sizes, board
// preferences and chromes: every rectangle is inside the screen, none of the
// regions overlap, and the board and column share the rows the layout gave them.
func TestLayoutKeepsEverythingInsideTheScreenAndApart(t *testing.T) {
	for _, a := range []theme.Appearance{
		walnutAppearance(theme.SizeAuto), walnutAppearance(theme.SizeLarge),
		walnutAppearance(theme.SizeStandard), walnutAppearance(theme.SizeCompact),
		{Chrome: mustChrome("brutalist"), Board: theme.DefaultBoard(), Size: theme.SizeAuto},
	} {
		for w := MinWidth; w <= 210; w += 7 {
			for h := MinHeight; h <= 64; h += 3 {
				fit := fitFor(a, w, h)
				rc := layoutGameplay(fit.Layout, midgameBoard(), a, w, h)
				screen := canvas.Rect{W: w, H: h}
				regions := map[string]canvas.Rect{
					"band": rc.Band, "board": rc.Board, "top": rc.Top, "bottom": rc.Bottom,
					"status": rc.Status, "footer": rc.Footer,
				}
				if rc.Plan == PlanSideBySide {
					regions["moves"] = rc.Moves
				}
				names := make([]string, 0, len(regions))
				for n, r := range regions {
					names = append(names, n)
					if r.Empty() || r.X < screen.X || r.Y < screen.Y || r.X+r.W > screen.W || r.Y+r.H > screen.H {
						t.Fatalf("%v %dx%d (%v): %s = %+v is outside the %dx%d screen or empty", a.Chrome.Name, w, h, fit.Effective, n, r, w, h)
					}
				}
				for i, n := range names {
					for _, m := range names[i+1:] {
						if overlaps(regions[n], regions[m]) {
							t.Fatalf("%v %dx%d (%v): %s %+v overlaps %s %+v", a.Chrome.Name, w, h, fit.Effective, n, regions[n], m, regions[m])
						}
					}
				}
				bw, bh := boardBlockSize(rc.Geometry)
				if rc.Board.W != bw || rc.Board.H != bh {
					t.Fatalf("%dx%d: board rect %+v is not the %dx%d block", w, h, rc.Board, bw, bh)
				}
			}
		}
	}
}

func overlaps(a, b canvas.Rect) bool {
	return a.X < b.X+b.W && b.X < a.X+a.W && a.Y < b.Y+b.H && b.Y < a.Y+a.H
}

// TestEverySizeRendersExactlyItsFrame: from the floor to an ultrawide terminal,
// for every position, mode and appearance the frame is exactly w columns by h
// rows, no row is wider than the terminal, and nothing panics on a zero view.
func TestEverySizeRendersExactlyItsFrame(t *testing.T) {
	views := map[string]BoardView{"midgame": midgameBoard(), "start": startingBoard(), "zero": {}}
	for _, a := range []theme.Appearance{walnutAppearance(theme.SizeAuto), appearanceByName(t, "brutalist"), appearanceByName(t, "parchment")} {
		for _, mode := range []GameplayMode{ModeLive, ModeSpectator, ModePlayback, ModeResult} {
			for name, bv := range views {
				for _, sz := range []struct{ w, h int }{{80, 24}, {80, 40}, {95, 24}, {100, 30}, {101, 31}, {120, 32}, {160, 48}, {200, 60}} {
					out := RenderGameplay(GameplayView{Board: bv, Mode: mode}, a, sz.w, sz.h)
					assertRowCount(t, out, sz.h)
					assertMaxWidth(t, out, sz.w)
					if got := canvas.FromANSI(out, sz.w, sz.h); got.W() != sz.w {
						t.Fatalf("%s/%v/%s %dx%d: bad canvas", a.Chrome.Name, mode, name, sz.w, sz.h)
					}
				}
			}
		}
	}
}

// TestPlatesStepDownBeforeAnythingIsCut: the plate family follows the room — the
// big plate with the pixel clock where it fits beside a name, the one-line
// clock below that — and a clock is never cut, only the name is.
func TestPlatesStepDownBeforeAnythingIsCut(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	for _, tc := range []struct {
		w, h int
		want plateTier
	}{
		{120, 32, plateBig},
		{100, 30, plateMedium}, // a 44-wide column: the digits would leave no room for a name
		{80, 24, plateMedium},
		{80, 40, plateStrip},
	} {
		fit := fitFor(a, tc.w, tc.h)
		rc := layoutGameplay(fit.Layout, midgameBoard(), a, tc.w, tc.h)
		if rc.Tier != tc.want {
			t.Errorf("%dx%d: tier %v, want %v", tc.w, tc.h, rc.Tier, tc.want)
		}
	}

	// Whatever the tier, both clocks are on screen whole.
	v := midgameBoard()
	for _, sz := range []struct{ w, h int }{{80, 24}, {100, 30}, {120, 32}, {80, 40}} {
		out := ansi.Strip(RenderBoard(v, a, sz.w, sz.h))
		if sz.w == 120 { // pixel digits at this size; the text is not on screen
			continue
		}
		for _, want := range []string{"0:09.4", "4:58"} {
			if !strings.Contains(out, want) {
				t.Errorf("%dx%d: clock %q is not on screen:\n%s", sz.w, sz.h, want, out)
			}
		}
	}
}

func TestPlateTierChoiceRespectsRoomForTheMoveList(t *testing.T) {
	const clockW = 23
	for _, tc := range []struct {
		panelW, rows int
		plain        bool
		want         plateTier
	}{
		{64, 25, false, plateBig},
		{64, 18, false, plateMedium}, // not enough rows for two 6-row plates and a list
		{64, 25, true, plateMedium},  // plain mode has no digits
		{44, 25, false, plateMedium}, // not enough width for digits and a name
		{40, 17, false, plateMedium},
		{30, 25, false, plateSmall}, // narrower than a token and a name
		{64, 12, false, plateSmall},
	} {
		if got := choosePlateTier(tc.panelW, tc.rows, clockW, tc.plain); got != tc.want {
			t.Errorf("choosePlateTier(%d, %d, plain=%v) = %v, want %v", tc.panelW, tc.rows, tc.plain, got, tc.want)
		}
	}
}

// --- parts ---------------------------------------------------------------

func TestClockLabelDropsTheLeadingZeroAndSaysUntimed(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	for _, tc := range []struct {
		ms      int64
		untimed bool
		want    string
	}{
		{298000, false, "4:58"},
		{600000, false, "10:00"},
		{10000, false, "0:10"},
		{9400, false, "0:09.4"},
		{0, false, "0:00"},
		{3898000, false, "1:04:58"},
		{12345, true, "untimed"},
	} {
		if got := clockLabel(a, PlayerCard{ClockMs: tc.ms, Untimed: tc.untimed}); got != tc.want {
			t.Errorf("clockLabel(%d, untimed=%v) = %q, want %q", tc.ms, tc.untimed, got, tc.want)
		}
	}
}

func TestThePlateOfTheRunningClockIsBrassAndLifted(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := midgameBoard()
	cv, rc := frameOf(t, GameplayView{Board: v}, a, 120, 32)
	t.Run("active", func(t *testing.T) {
		corner := cv.At(rc.Bottom.X, rc.Bottom.Y)
		if corner.Fg != a.Chrome.Accent || corner.Attr&canvas.Bold == 0 {
			t.Errorf("the running side's border = %+v, want bold brass", corner)
		}
		if got := cv.At(rc.Bottom.X+3, rc.Bottom.Y+5-1).Bg; got != a.Chrome.Lift {
			t.Errorf("the running side's fill = %q, want lift %q", got, a.Chrome.Lift)
		}
	})
	t.Run("idle", func(t *testing.T) {
		corner := cv.At(rc.Top.X, rc.Top.Y)
		if corner.Fg != a.Chrome.Line {
			t.Errorf("the idle side's border = %+v, want the line colour", corner)
		}
		if got := cv.At(rc.Top.X+3, rc.Top.Y+4).Bg; got != a.Chrome.Panel {
			t.Errorf("the idle side's fill = %q, want the panel", got)
		}
	})
}

// A low clock is the danger colour whether or not it is running, and the idle
// one is quieter than the running one.
func TestClockColoursRunLowAndIdle(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	colourOf := func(card PlayerCard) theme.Color {
		v := midgameBoard()
		v.White = card
		cv, rc := frameOf(t, GameplayView{Board: v}, a, 120, 32)
		p := plate{a: a, card: card, side: White, tier: rc.Tier}
		area := p.clockArea(false, rc.Bottom)
		for y := area.Y; y < area.Y+area.H; y++ {
			for x := area.X + clockMarkerCols; x < area.X+area.W; x++ {
				if c := cv.At(x, y); c.Glyph == "█" {
					return c.Fg
				}
			}
		}
		t.Fatalf("no digit pixels found for %+v", card)
		return ""
	}
	if got := colourOf(PlayerCard{ClockMs: 298000, Active: true, Connected: true}); got != a.Chrome.Accent {
		t.Errorf("running clock = %q, want brass %q", got, a.Chrome.Accent)
	}
	if got := colourOf(PlayerCard{ClockMs: 298000, Connected: true}); got != a.Chrome.Faint {
		t.Errorf("idle clock = %q, want faint %q", got, a.Chrome.Faint)
	}
	for _, active := range []bool{true, false} {
		if got := colourOf(PlayerCard{ClockMs: 9400, Active: active, Connected: true}); got != a.Chrome.Danger {
			t.Errorf("a low clock (active=%v) = %q, want the danger colour %q", active, got, a.Chrome.Danger)
		}
	}
}

func TestKingTokenIsTheOpposingSquare(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	cv, rc := frameOf(t, GameplayView{Board: midgameBoard()}, a, 120, 32)
	// Token top-left cell is two in and one down from each plate's corner.
	top := cv.At(rc.Top.X+2, rc.Top.Y+1)
	bottom := cv.At(rc.Bottom.X+2, rc.Bottom.Y+1)
	if top.Bg != a.Board.LightSquare {
		t.Errorf("the black king stands on %q, want a light square %q", top.Bg, a.Board.LightSquare)
	}
	if bottom.Bg != a.Board.DarkSquare {
		t.Errorf("the white king stands on %q, want a dark square %q", bottom.Bg, a.Board.DarkSquare)
	}
	if k := cv.At(rc.Top.X+2+3, rc.Top.Y+2); k.Glyph != "K" || k.Bg != a.Board.DarkPiece {
		t.Errorf("black king token stamp = %+v", k)
	}
}

func TestMaterialAndCapturesAreOnThePlate(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := midgameBoard() // White took a pawn and a bishop (4), Black two pawns and a knight (5)
	if got := materialLead(v); got != -1 {
		t.Fatalf("materialLead = %d, want black ahead by 1", got)
	}
	out := ansi.Strip(RenderBoard(v, a, 100, 30))
	if got := leadPattern.FindAllString(out, -1); len(got) != 1 || strings.TrimSpace(got[0]) != "+1" {
		t.Errorf("want exactly one lead, +1, on the side that is ahead; found %q in:\n%s", got, out)
	}
	v.White.Captured, v.Black.Captured = nil, nil
	if out := ansi.Strip(RenderBoard(v, a, 100, 30)); leadPattern.MatchString(out) {
		t.Errorf("a lead is shown with nothing captured:\n%s", out)
	}
	// Material is on the plates and nowhere else: the move list's note says
	// whose move it is and nothing about the captures.
	wide := ansi.Strip(RenderBoard(midgameBoard(), a, 120, 32))
	if strings.Contains(wide, "material") || strings.Contains(wide, "black +") || strings.Contains(wide, "white +") {
		t.Errorf("the move list repeats the material:\n%s", wide)
	}
	if !strings.Contains(wide, "white to move") {
		t.Errorf("the move list's note lost whose move it is:\n%s", wide)
	}
}

// leadPattern finds a material lead like " +3", which the time control's
// "3+2" never matches.
var leadPattern = regexp.MustCompile(`(^|\s)\+\d`)

func TestTrayShowsTheHeaviestFirstAndWholePiecesOnly(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	cv := canvas.New(20, 1, canvas.Style{Fg: a.Chrome.Ink, Bg: a.Chrome.Panel})
	end := drawTray(cv, a, 0, 0, 20, []Piece{BlackPawn, BlackQueen, BlackKnight, BlackPawn, BlackRook})
	var order []string
	for x := 0; x < end; x++ {
		order = append(order, cv.At(x, 0).Glyph)
	}
	want := []string{a.Piece(int(Queen), false), a.Piece(int(Rook), false), a.Piece(int(Knight), false), a.Piece(int(Pawn), false), a.Piece(int(Pawn), false)}
	if strings.Join(order, "") != strings.Join(want, "") {
		t.Errorf("tray order = %v, want %v", order, want)
	}
	if end2 := drawTray(cv, a, 0, 0, 3, []Piece{BlackQueen, BlackRook, BlackBishop, BlackKnight}); end2 != 3 {
		t.Errorf("a tray given 3 cells drew up to column %d", end2)
	}
}

func TestHeaderMetaIsReadOffTheView(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := midgameBoard()
	for _, tc := range []struct {
		name string
		mode GameplayMode
		edit func(*BoardView)
		want string
	}{
		{"live", ModeLive, nil, "vs THUNDEROUS KNIGHT #9dm1 · 3+2 BLITZ · move 13 · 2 watching"},
		{"flipped", ModeLive, func(b *BoardView) { b.Flipped = true }, "vs IRON BISHOP #7fq3 · 3+2 BLITZ · move 13 · 2 watching"},
		{"no watchers", ModeLive, func(b *BoardView) { b.Spectators = 0 }, "vs THUNDEROUS KNIGHT #9dm1 · 3+2 BLITZ · move 13"},
		{"unknown time", ModeLive, func(b *BoardView) { b.TimeControl, b.Spectators = "", 0 }, "vs THUNDEROUS KNIGHT #9dm1 · move 13"},
		{"result", ModeResult, nil, "vs THUNDEROUS KNIGHT #9dm1 · 3+2 BLITZ · game over"},
		{"playback", ModePlayback, nil, "vs THUNDEROUS KNIGHT #9dm1 · 3+2 BLITZ · replay"},
		{"spectator", ModeSpectator, nil, "IRON BISHOP #7fq3 vs THUNDEROUS KNIGHT #9dm1 · 3+2 BLITZ · move 13 · 2 watching · spectating"},
		{"no names", ModeLive, func(b *BoardView) { b.White.Handle, b.Black.Handle = "", "" }, "3+2 BLITZ · move 13 · 2 watching"},
	} {
		b := v
		if tc.edit != nil {
			tc.edit(&b)
		}
		if got := headerMeta(GameplayView{Board: b, Mode: tc.mode}, a); got != tc.want {
			t.Errorf("%s: headerMeta = %q, want %q", tc.name, got, tc.want)
		}
	}
	// Never an opening name, a rating or anything else not in the view.
	for _, word := range []string{"Lopez", "Sicilian", "rating", "ELO"} {
		if strings.Contains(headerMeta(GameplayView{Board: v}, a), word) {
			t.Errorf("the header says %q, which is not in the view", word)
		}
	}
}

func TestMoveNumber(t *testing.T) {
	for _, tc := range []struct {
		moves []MovePair
		want  int
	}{
		{nil, 1},
		{[]MovePair{{Number: 1, White: "e4"}}, 1},
		{[]MovePair{{Number: 1, White: "e4", Black: "e5"}}, 2},
		{[]MovePair{{Number: 1, White: "e4", Black: "e5"}, {Number: 2, White: "Nf3"}}, 2},
	} {
		if got := moveNumber(tc.moves); got != tc.want {
			t.Errorf("moveNumber(%d pairs) = %d, want %d", len(tc.moves), got, tc.want)
		}
	}
}

func TestMoveListPinsTheLatestAndCountsTheEarlierRows(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := midgameBoard() // twelve full moves
	cv, rc := frameOf(t, GameplayView{Board: v}, a, 120, 32)
	rows := rc.Moves.H - 2
	hidden := len(v.Moves) - rows
	if hidden <= 0 {
		t.Fatalf("fixture setup: %d moves fit %d rows", len(v.Moves), rows)
	}
	text := func(y int) string {
		var b strings.Builder
		for x := rc.Moves.X; x < rc.Moves.X+rc.Moves.W; x++ {
			b.WriteString(cv.At(x, y).Glyph)
		}
		return b.String()
	}
	if got := text(rc.Moves.Y); !strings.Contains(got, "MOVES") || !strings.Contains(got, fmt.Sprintf("↑ %d earlier", hidden)) {
		t.Errorf("title row = %q, want MOVES and the count of %d earlier rows", got, hidden)
	}
	if got := text(rc.Moves.Y + 1); !strings.Contains(got, fmt.Sprintf("%3d.", hidden+1)) {
		t.Errorf("first row = %q, want move %d", got, hidden+1)
	}
	last := text(rc.Moves.Y + rc.Moves.H - 2)
	if !strings.Contains(last, "12.") || !strings.Contains(last, "axb5") {
		t.Errorf("last row = %q, want move 12 with axb5", last)
	}
	// The latest ply is the brass chip, and nothing else is.
	chips := 0
	for y := rc.Moves.Y + 1; y < rc.Moves.Y+rc.Moves.H-1; y++ {
		for x := rc.Moves.X; x < rc.Moves.X+rc.Moves.W; x++ {
			if cv.At(x, y).Bg == a.Chrome.Accent {
				chips++
				if y != rc.Moves.Y+rc.Moves.H-2 {
					t.Errorf("a chip on row %d, not the latest", y)
				}
			}
		}
	}
	if chips != len(" axb5 ") {
		t.Errorf("the latest ply chip is %d cells, want %d", chips, len(" axb5 "))
	}

	empty := midgameBoard()
	empty.Moves = nil
	cv2, rc2 := frameOf(t, GameplayView{Board: empty}, a, 120, 32)
	var b strings.Builder
	for x := rc2.Moves.X; x < rc2.Moves.X+rc2.Moves.W; x++ {
		b.WriteString(cv2.At(x, rc2.Moves.Y+1).Glyph)
	}
	if !strings.Contains(b.String(), "no moves yet") {
		t.Errorf("an empty list says %q", b.String())
	}
}

func TestMoveListChipOnAnOpenPairIsWhitesMove(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := midgameBoard()
	v.Moves = v.Moves[:3]
	v.Moves[2].Black = "" // the game stands after 3. Bb5
	cv, rc := frameOf(t, GameplayView{Board: v}, a, 120, 32)
	row := rc.Moves.Y + 3
	chip := ""
	for x := rc.Moves.X; x < rc.Moves.X+rc.Moves.W; x++ {
		if cv.At(x, row).Bg == a.Chrome.Accent {
			chip += cv.At(x, row).Glyph
		}
	}
	if strings.TrimSpace(chip) != "Bb5" {
		t.Errorf("chip = %q, want White's Bb5 as the latest ply", chip)
	}
}

func TestStatusChipToneAndDetail(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	for _, tc := range []struct {
		tone Tone
		bg   theme.Color
	}{
		{ToneAccent, a.Chrome.Accent}, {ToneGood, a.Chrome.Good}, {ToneWarn, a.Chrome.Warn},
		{ToneDanger, a.Chrome.Danger}, {ToneNeutral, a.Chrome.Dim},
	} {
		v := midgameBoard()
		v.Status, v.StatusTone, v.Detail = "HELLO", tc.tone, "some detail"
		cv, rc := frameOf(t, GameplayView{Board: v}, a, 120, 32)
		if got := cv.At(rc.Status.X+1, rc.Status.Y).Bg; got != tc.bg {
			t.Errorf("tone %d chip = %q, want %q", tc.tone, got, tc.bg)
		}
		var line strings.Builder
		for x := rc.Status.X; x < rc.Status.X+rc.Status.W; x++ {
			line.WriteString(cv.At(x, rc.Status.Y).Glyph)
		}
		if got := strings.TrimSpace(line.String()); got != "HELLO   some detail" {
			t.Errorf("status row = %q", got)
		}
	}
}

func TestStatusFallsBackToWhatIsUnderTheCursor(t *testing.T) {
	for _, tc := range []struct {
		name string
		edit func(*BoardView)
		want string
	}{
		{"piece", func(v *BoardView) { v.Cursor = 21 }, "White knight on f3"},
		{"black piece", func(v *BoardView) { v.Cursor = 42 }, "Black knight on c6"},
		{"empty", func(v *BoardView) { v.Cursor = 12 }, "e2 is empty"},
		{"selected", func(v *BoardView) { v.Selected, v.LegalTo = 21, []int{38, 27, 11, 4} }, "Knight f3 selected · 4 moves"},
		{"selected one move", func(v *BoardView) { v.Selected, v.LegalTo = 21, []int{38} }, "Knight f3 selected · 1 move"},
		{"nothing", func(v *BoardView) { v.Cursor = -1 }, ""},
	} {
		v := midgameBoard()
		v.Cursor, v.Selected = -1, -1
		tc.edit(&v)
		if got := cursorDetail(v); got != tc.want {
			t.Errorf("%s: cursorDetail = %q, want %q", tc.name, got, tc.want)
		}
	}
}

func TestFooterKeepsWholeHintsAndTheBandKeepsItsMark(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := midgameBoard()
	for _, w := range []int{80, 100, 120} {
		out := ansi.Strip(RenderBoard(v, a, w, 30))
		lines := strings.Split(out, "\n")
		if !strings.HasPrefix(strings.TrimSpace(lines[0]), "♞ GAMBIT v1.0.0") {
			t.Errorf("%d: band = %q", w, lines[0])
		}
		keys := lines[len(lines)-1]
		for _, frag := range []string{"enter", "select"} {
			if strings.Contains(keys, frag[:3]) && !strings.Contains(keys, frag) {
				t.Errorf("%d: footer cut a hint: %q", w, keys)
			}
		}
	}
}

func TestReadOnlyModesHaveNoCursorEffects(t *testing.T) {
	// Spectators see the position and nothing is interactive: no hitboxes, and
	// the legend does not offer move keys it will not honour (that is the
	// caller's hint list; the view only declines to register squares).
	a := walnutAppearance(theme.SizeAuto)
	reg := hitbox.New()
	RenderGameplay(GameplayView{Board: midgameBoard(), Mode: ModeSpectator}, a, 120, 32, reg)
	if reg.Len() != 0 {
		t.Errorf("spectator registered %d hitboxes", reg.Len())
	}
}

// An untimed game has nothing to count: its plates say so in words, at every
// size, instead of drawing a row of dashes in the pixel font.
func TestUntimedPlatesSayUntimedInWords(t *testing.T) {
	a := walnutAppearance(theme.SizeAuto)
	v := midgameBoard()
	v.White.Untimed, v.Black.Untimed = true, true
	for _, sz := range []struct{ w, h int }{{80, 24}, {120, 32}, {80, 40}} {
		out := ansi.Strip(RenderBoard(v, a, sz.w, sz.h))
		if got := strings.Count(out, "untimed"); got != 2 {
			t.Errorf("%dx%d: %d plates say untimed, want 2:\n%s", sz.w, sz.h, got, out)
		}
		for _, bad := range []string{"—:—", "▄▄▄"} {
			if strings.Contains(out, bad) {
				t.Errorf("%dx%d: an untimed plate draws %q", sz.w, sz.h, bad)
			}
		}
	}
}
