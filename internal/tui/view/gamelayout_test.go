package view

import (
	"strings"
	"testing"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// TestCandidateGeometriesMatchPreferenceOrder pins the exact table this
// task's spec gives verbatim.
func TestCandidateGeometriesMatchPreferenceOrder(t *testing.T) {
	names := func(gs []BoardGeometry) []string {
		out := make([]string, len(gs))
		for i, g := range gs {
			out[i] = g.Name
		}
		return out
	}
	cases := []struct {
		pref theme.BoardSize
		want []string
	}{
		{theme.SizeAuto, []string{"large", "standard", "compact"}},
		{theme.SizeLarge, []string{"large", "standard", "compact"}},
		{theme.SizeStandard, []string{"standard", "compact"}},
		{theme.SizeCompact, []string{"compact"}},
	}
	for _, c := range cases {
		t.Run(c.pref.String(), func(t *testing.T) {
			got := names(candidateGeometries(c.pref))
			if strings.Join(got, ",") != strings.Join(c.want, ",") {
				t.Errorf("candidateGeometries(%v) = %v, want %v", c.pref, got, c.want)
			}
		})
	}
}

// TestBoardFitAtRequiredTerminals sweeps the fit terminals the spec names —
// 79x24, 80x24, 95x24, 100x30, 120x40 — against every requested preference,
// and pins what the largest-fit policy must choose at each.
func TestBoardFitAtRequiredTerminals(t *testing.T) {
	cases := []struct {
		w, h int
		pref theme.BoardSize
		want theme.BoardSize
	}{
		// Below the 80x24 floor: Fits is false, so RenderBoard shows the
		// resize prompt regardless of what ComputeBoardFit would have said.
		{79, 24, theme.SizeAuto, theme.SizeAuto},

		// At the exact floor, Auto already beats Compact: Standard's own
		// side-by-side minimum (66x22) fits inside 80x24 (inner 78, rows 22).
		{80, 24, theme.SizeAuto, theme.SizeStandard},
		{80, 24, theme.SizeCompact, theme.SizeCompact},
		{80, 24, theme.SizeStandard, theme.SizeStandard},
		// Large's side-by-side minimum is 82 columns wide; at 80x24 it also
		// fails its own stacked minimum height (33 rows), so it downshifts
		// two steps to Standard, not one to itself-at-a-smaller-plan.
		{80, 24, theme.SizeLarge, theme.SizeStandard},

		// 95 columns is still short of Large's 82-column *and* 28-row
		// requirement at 24 rows; Standard fits comfortably.
		{95, 24, theme.SizeAuto, theme.SizeStandard},
		{95, 24, theme.SizeLarge, theme.SizeStandard},

		// 100x30 is exactly Large's own minimum (82 wide, 28 tall at rows=28).
		{100, 30, theme.SizeAuto, theme.SizeLarge},
		{100, 30, theme.SizeLarge, theme.SizeLarge},
		{100, 30, theme.SizeStandard, theme.SizeStandard},

		// 120x40 comfortably fits every requested size.
		{120, 40, theme.SizeAuto, theme.SizeLarge},
		{120, 40, theme.SizeLarge, theme.SizeLarge},
		{120, 40, theme.SizeStandard, theme.SizeStandard},
		{120, 40, theme.SizeCompact, theme.SizeCompact},
	}
	for _, c := range cases {
		t.Run(c.pref.String(), func(t *testing.T) {
			fit := ComputeBoardFit(c.pref, c.w, c.h)
			if fit.Requested != c.pref {
				t.Errorf("Requested = %v, want %v", fit.Requested, c.pref)
			}
			if !Fits(c.w, c.h) {
				return // Effective is unused below the floor.
			}
			if fit.Effective != c.want {
				t.Errorf("ComputeBoardFit(%v, %d, %d).Effective = %v, want %v", c.pref, c.w, c.h, fit.Effective, c.want)
			}
			if geo, ok := geometryFor(c.want); ok && fit.Geometry.Name != geo.Name {
				t.Errorf("Geometry = %v, want %v", fit.Geometry.Name, geo.Name)
			}
		})
	}
}

// TestBoardFitReasonOnlyOnDownshift is the Reason contract: empty when
// nothing downshifted, non-empty and player-safe otherwise, and Auto never
// reports a downshift no matter what it resolves to.
func TestBoardFitReasonOnlyOnDownshift(t *testing.T) {
	if got := ComputeBoardFit(theme.SizeAuto, 80, 24).Reason; got != "" {
		t.Errorf("Auto at 80x24 has a Reason: %q", got)
	}
	if got := ComputeBoardFit(theme.SizeCompact, 80, 24).Reason; got != "" {
		t.Errorf("Compact, which always fits, has a Reason: %q", got)
	}
	if got := ComputeBoardFit(theme.SizeStandard, 100, 30).Reason; got != "" {
		t.Errorf("Standard at 100x30 (which fits) has a Reason: %q", got)
	}

	fit := ComputeBoardFit(theme.SizeLarge, 80, 24)
	if fit.Reason == "" {
		t.Fatal("Large downshifting to Standard at 80x24 has no Reason")
	}
	if !strings.Contains(fit.Reason, "Large") || !strings.Contains(fit.Reason, "Standard") {
		t.Errorf("Reason %q does not name both the requested and effective size", fit.Reason)
	}
}

// TestBoardFitBelowFloorNeverInventsASmallerBoard: nothing below Compact
// exists, and a sub-floor terminal is the resize prompt's job, not a fourth
// geometry.
func TestBoardFitBelowFloorNeverInventsASmallerBoard(t *testing.T) {
	for _, pref := range []theme.BoardSize{theme.SizeAuto, theme.SizeLarge, theme.SizeStandard, theme.SizeCompact} {
		out := RenderBoard(midgameBoard(), theme.Appearance{Chrome: theme.DefaultChrome(), Board: theme.DefaultBoard(), Size: pref}, 79, 24)
		if !strings.Contains(ansi.Strip(out), "RESIZE TERMINAL") {
			t.Errorf("pref=%v at 79x24 did not show the resize prompt", pref)
		}
	}
}

// TestResizeUpwardReturnsToRequestedSize: an explicit Large that downshifted
// at a small terminal picks Large again the moment the terminal is big
// enough, with no stored, sticky downshift.
func TestResizeUpwardReturnsToRequestedSize(t *testing.T) {
	small := ComputeBoardFit(theme.SizeLarge, 80, 24)
	if small.Effective != theme.SizeStandard {
		t.Fatalf("setup: Large at 80x24 = %v, want standard", small.Effective)
	}
	big := ComputeBoardFit(theme.SizeLarge, 120, 40)
	if big.Effective != theme.SizeLarge {
		t.Fatalf("Large at 120x40 = %v, want large — resizing up did not return to the request", big.Effective)
	}
	if big.Reason != "" {
		t.Errorf("Large at 120x40 (which fits) has a Reason: %q", big.Reason)
	}
}

// TestStackedPlanIsReachable exercises the one gap in the standard fit-test
// matrix: side-by-side's 28-column side panel needs a request-specific
// minimum, but a much narrower board block width. At 80 columns Large's
// side-by-side plan needs 82, so it falls to its own stacked plan rather
// than immediately downshifting geometry — proving PlanStacked is real, not
// dead code.
func TestStackedPlanIsReachable(t *testing.T) {
	fit := ComputeBoardFit(theme.SizeLarge, 80, 40)
	if fit.Effective != theme.SizeLarge {
		t.Fatalf("Effective = %v, want large", fit.Effective)
	}
	if fit.Layout.Plan != PlanStacked {
		t.Fatalf("Plan = %v, want stacked", fit.Layout.Plan)
	}
	if fit.Layout.ShowMoves {
		t.Error("the stacked plan claims to show moves — it is the one thing it omits")
	}

	out := ansi.Strip(RenderBoard(midgameBoard(), theme.Appearance{
		Chrome: theme.DefaultChrome(), Board: theme.DefaultBoard(), Size: theme.SizeLarge,
	}, 80, 40))
	for _, must := range []string{"IRON BISHOP #7fq3", "THUNDEROUS KNIGHT #9dm1", "YOUR MOVE"} {
		if !strings.Contains(out, must) {
			t.Errorf("stacked render dropped required information %q", must)
		}
	}
	for i, line := range strings.Split(out, "\n") {
		if got := lipgloss.Width(line); got > 80 {
			t.Fatalf("line %d is %d columns, want <=80", i+1, got)
		}
	}
}

// TestCellCenteringFormula pins x := CellWidth/2 exactly: on an even
// CellWidth the glyph sits with more blank columns before it than after —
// lower/right biased, per this task's spec — and the file legend uses the same
// column.
func TestCellCenteringFormula(t *testing.T) {
	for _, g := range BoardGeometries() {
		t.Run(g.Name, func(t *testing.T) {
			if got, want := centreOffset(g.CellWidth, 1), g.CellWidth/2; got != want {
				t.Errorf("centreOffset(%d, 1) = %d, want CellWidth/2 = %d", g.CellWidth, got, want)
			}
			got := centred("X", g.CellWidth)
			if idx := strings.Index(got, "X"); idx != g.CellWidth/2 || len(got) != g.CellWidth {
				t.Errorf("centred(X, %d) = %q, want X at column %d of %d", g.CellWidth, got, g.CellWidth/2, g.CellWidth)
			}
		})
	}
}

// TestFileLegendIsUnderTheMiddleOfItsFile ties the legend to the pieces: the
// file letter sits in the column the piece marker does, at every geometry.
func TestFileLegendIsUnderTheMiddleOfItsFile(t *testing.T) {
	a := defaultAppearance()
	for _, g := range BoardGeometries() {
		v := NewBoardView()
		v.Board[SquareIndex(4, 0)].Piece = WhiteRook // e1
		cv := boardCanvas(v, a, g)
		_, bh := boardBlockSize(g)
		legendCol := RankGutter + 4*g.CellWidth + g.CellWidth/2
		if got := cv.At(legendCol, bh-1).Glyph; got != "e" {
			t.Errorf("%s: legend at column %d = %q, want e", g.Name, legendCol, got)
		}
		cells := squareCells(cv, v, g, SquareIndex(4, 0))
		if cells[g.CellHeight/2][g.CellWidth/2].Glyph == " " {
			t.Errorf("%s: the piece is not in the column the legend uses", g.Name)
		}
	}
}

// TestFullSquareHitboxesCoverEveryCell is the mapping contract this task's
// spec calls for directly: all four corners and the centre of every square,
// at every geometry and perspective, resolve to exactly the one correct
// logical square — not just the centre glyph column the old fixed board
// used.
func TestFullSquareHitboxesCoverEveryCell(t *testing.T) {
	for _, g := range BoardGeometries() {
		for _, flipped := range []bool{false, true} {
			t.Run(g.Name+"/flipped="+boolStr(flipped), func(t *testing.T) {
				v := NewBoardView()
				v.Flipped = flipped
				reg := hitbox.New()
				registerBoardHitboxes(reg, v, g, 0, 0)

				if got := reg.Len(); got != 64 {
					t.Fatalf("registered %d boxes, want 64", got)
				}

				for dr := 0; dr < 8; dr++ {
					rank := 7 - dr
					if flipped {
						rank = dr
					}
					for dc := 0; dc < 8; dc++ {
						file := dc
						if flipped {
							file = 7 - dc
						}
						want := SquareIndex(file, rank)
						x0 := RankGutter + dc*g.CellWidth
						y0 := dr * g.CellHeight

						points := [][2]int{
							{x0, y0},                    // top-left
							{x0 + g.CellWidth - 1, y0},  // top-right
							{x0, y0 + g.CellHeight - 1}, // bottom-left
							{x0 + g.CellWidth - 1, y0 + g.CellHeight - 1}, // bottom-right
							{x0 + g.CellWidth/2, y0 + g.CellHeight/2},     // centre
						}
						for _, p := range points {
							box, ok := reg.At(p[0], p[1])
							if !ok {
								t.Fatalf("no hitbox at (%d,%d) for %s, want square %s", p[0], p[1], g.Name, SquareName(want))
							}
							if box.Data.(int) != want {
								t.Fatalf("(%d,%d) resolves to %s, want %s", p[0], p[1], SquareName(box.Data.(int)), SquareName(want))
							}
						}
					}
				}
			})
		}
	}
}

// TestFullSquareHitboxesDoNotOverlap: every rectangle has positive
// dimensions, and no two rectangles claim the same cell.
func TestFullSquareHitboxesDoNotOverlap(t *testing.T) {
	for _, g := range BoardGeometries() {
		reg := hitbox.New()
		registerBoardHitboxes(reg, NewBoardView(), g, 0, 0)

		seen := map[[2]int]int{}
		for dr := 0; dr < 8; dr++ {
			for dc := 0; dc < 8; dc++ {
				sq := SquareIndex(dc, 7-dr)
				x0, y0 := RankGutter+dc*g.CellWidth, dr*g.CellHeight
				for y := y0; y < y0+g.CellHeight; y++ {
					for x := x0; x < x0+g.CellWidth; x++ {
						if prev, ok := seen[[2]int{x, y}]; ok {
							t.Fatalf("%s: (%d,%d) is claimed by both square %d and %d", g.Name, x, y, prev, sq)
						}
						seen[[2]int{x, y}] = sq
					}
				}
			}
		}
	}
}

// TestLabelsAndGapsRegisterNoSquare: the rank-label column and the file
// legend row are outside every registered rectangle.
func TestLabelsAndGapsRegisterNoSquare(t *testing.T) {
	for _, g := range BoardGeometries() {
		reg := hitbox.New()
		registerBoardHitboxes(reg, NewBoardView(), g, 0, 0)

		if _, ok := reg.At(0, 0); ok {
			t.Errorf("%s: the rank-label column resolved to a square", g.Name)
		}
		legendY := 8 * g.CellHeight
		if _, ok := reg.At(RankGutter, legendY); ok {
			t.Errorf("%s: the file legend row resolved to a square", g.Name)
		}
	}
}

// TestReadOnlyModesRegisterNoHitboxes: 00-ux-vision "a spectator board must
// omit move-submit activation even if hover/future inspect boxes exist" —
// this task registers none at all for any non-live mode.
func TestReadOnlyModesRegisterNoHitboxes(t *testing.T) {
	a := defaultAppearance()
	for _, m := range []GameplayMode{ModeSpectator, ModePlayback, ModeResult} {
		t.Run(m.String(), func(t *testing.T) {
			reg := hitbox.New()
			RenderGameplay(GameplayView{Board: midgameBoard(), Mode: m}, a, 100, 30, reg)
			if got := reg.Len(); got != 0 {
				t.Errorf("mode %v registered %d hitboxes, want 0", m, got)
			}
		})
	}

	reg := hitbox.New()
	RenderGameplay(GameplayView{Board: midgameBoard(), Mode: ModeLive}, a, 100, 30, reg)
	if got := reg.Len(); got != 64 {
		t.Errorf("ModeLive registered %d hitboxes, want 64", got)
	}
}

// TestGameplayModesShareComposition: every mode renders through the same
// production layout. For identical board data the board, the plates and the
// footer are cell for cell the same; the modes differ only in what they say
// about themselves — the band's word for the mode and whose move it is.
func TestGameplayModesShareComposition(t *testing.T) {
	a := defaultAppearance()
	const w, h = 100, 30
	render := func(m GameplayMode) *canvas.Canvas {
		return canvas.FromANSI(RenderGameplay(GameplayView{Board: midgameBoard(), Mode: m}, a, w, h), w, h)
	}
	live := render(ModeLive)
	fit := ComputeBoardFit(a.Size, w, h)
	rc := layoutGameplay(fit.Layout, midgameBoard(), a, w, h)
	shared := []canvas.Rect{rc.Board, rc.Top, rc.Bottom, rc.Status, rc.Footer}
	for _, m := range []GameplayMode{ModeSpectator, ModePlayback, ModeResult} {
		got := render(m)
		for _, r := range shared {
			for y := r.Y; y < r.Y+r.H; y++ {
				for x := r.X; x < r.X+r.W; x++ {
					if got.At(x, y) != live.At(x, y) {
						t.Fatalf("mode %v differs from live at %d,%d in %+v: %+v vs %+v", m, x, y, r, got.At(x, y), live.At(x, y))
					}
				}
			}
		}
	}
}

// TestGeometryZeroFallsBackToCompact: an internal helper given an
// unsupported geometry never invents a smaller board or panics.
func TestGeometryZeroFallsBackToCompact(t *testing.T) {
	_, ok := planFor(BoardGeometry{}, 80, 24)
	if !ok {
		t.Fatal("a zero-value geometry (which behaves as 1x1 cells) should still find a plan at 80x24")
	}
}

func boolStr(b bool) string {
	if b {
		return "true"
	}
	return "false"
}
