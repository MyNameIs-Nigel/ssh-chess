package view

import (
	"fmt"
	"strings"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The gameplay screen's fixed geometry, in cells.
const (
	// gameplaySidePanelMinWidth is the smallest a side-by-side panel may be and
	// still carry both player plates and a usable move list — 00-ux-vision
	// "Gameplay layout plans", "Side panel at least 28 columns wide", with two
	// more for the plates' own borders.
	gameplaySidePanelMinWidth = 30

	// gameplayMargin is the air at the left and right of the content.
	gameplayMargin = 2

	// gameplayChromeRows is what is not the board in a side-by-side frame and
	// is never given up: the header band, the status row and the key row.
	gameplayChromeRows = 3

	// gameplayMinAir is the rows of air a frame always keeps: one between the
	// header band and the board, one between the board's file labels and the
	// status chip. A board jammed against either reads as clipped, so a size
	// that would need to give them up gets the next smaller board instead: a
	// Large frame is at least bh+gameplayChromeRows+gameplayMinAir = 30 rows.
	// Past that, in order, a frame gains the rule above the keys, a row of air
	// under the status, and then taller columns; see layoutGameplay.
	gameplayMinAir = 2

	// stackedStripRows is the height of one player strip in the stacked plan.
	stackedStripRows = 2
)

// GameplayPlan is which of the two deterministic gameplay layouts a
// GameplayLayout uses.
type GameplayPlan uint8

const (
	// PlanSideBySide puts the board on the perspective-leading side with a
	// side panel of both player cards, status/input and the move list.
	PlanSideBySide GameplayPlan = iota
	// PlanStacked is the fallback when no side panel fits: a compact player
	// strip above the board, the board, then the other strip, status and
	// keybar below. The move list is the one thing it omits.
	PlanStacked
)

// String names the plan, lowercase.
func (p GameplayPlan) String() string {
	if p == PlanStacked {
		return "stacked"
	}
	return "side-by-side"
}

// GameplayLayout is one candidate geometry's complete gameplay composition —
// board, both player summaries, status/input, keybar and moves — computed
// before it is chosen, per 00-ux-vision's "compute layout... before
// rendering; render exactly that layout." PanelWidth is the side-by-side
// panel's exact width at the terminal that produced it; it is 0 for a
// stacked plan, which has no side panel.
type GameplayLayout struct {
	Plan       GameplayPlan
	Geometry   BoardGeometry
	PanelWidth int
	// ShowMoves is false only for the stacked plan: fit may trim the move
	// list before it trims anything a stacked layout has room for, per the
	// required-information ordering — it never trims a clock or name.
	ShowMoves bool
}

// BoardFit is the outcome of the largest-fit selection: what board size was
// requested, what the terminal could actually hold, the geometry and
// complete layout that follows from it, and — when a downshift happened — a
// concise, player-safe explanation.
type BoardFit struct {
	Requested theme.BoardSize
	Effective theme.BoardSize
	Geometry  BoardGeometry
	Layout    GameplayLayout
	// Reason is "" when Effective matches what Requested resolves to (Auto
	// always resolves silently — choosing the largest fit is not a
	// downshift). Otherwise it names the requested size, which dimension ran
	// out, and what is shown instead.
	Reason string
}

// geometryFor maps an explicit board-size preference to its geometry. ok is
// false for SizeAuto, which has no single geometry of its own — Auto is a
// fit decision, not a size.
func geometryFor(sz theme.BoardSize) (BoardGeometry, bool) {
	switch sz {
	case theme.SizeCompact:
		return CompactBoardGeometry(), true
	case theme.SizeStandard:
		return StandardBoardGeometry(), true
	case theme.SizeLarge:
		return LargeBoardGeometry(), true
	}
	return BoardGeometry{}, false
}

// sizeForGeometry is geometryFor's inverse, used to report BoardFit.Effective.
func sizeForGeometry(g BoardGeometry) theme.BoardSize {
	switch g.Name {
	case "standard":
		return theme.SizeStandard
	case "large":
		return theme.SizeLarge
	}
	return theme.SizeCompact
}

// candidateGeometries is the preference-to-candidate-order table
// 00-ux-vision and this task's spec both name verbatim:
//
//	Auto      -> Large, Standard, Compact
//	Large     -> Large, Standard, Compact
//	Standard  -> Standard, Compact
//	Compact   -> Compact
//
// grid is whether the squares are drawn as an ASCII grid (the plain board),
// which each geometry tall enough for one then closes with a row and a column.
func candidateGeometries(pref theme.BoardSize, grid bool) []BoardGeometry {
	var gs []BoardGeometry
	switch pref {
	case theme.SizeStandard:
		gs = []BoardGeometry{StandardBoardGeometry(), CompactBoardGeometry()}
	case theme.SizeCompact:
		gs = []BoardGeometry{CompactBoardGeometry()}
	default: // SizeAuto and SizeLarge share an order.
		gs = []BoardGeometry{LargeBoardGeometry(), StandardBoardGeometry(), CompactBoardGeometry()}
	}
	for i := range gs {
		gs[i] = gs[i].framed(grid)
	}
	return gs
}

// boardBlockSize is a geometry's exact board block: RankGutter+8*CellWidth
// columns by 8*CellHeight+1 rows, the same formula drawBoard draws by
// and boardgrid_test.go pins per geometry. A gridded geometry adds the column
// and the row that close its grid.
func boardBlockSize(g BoardGeometry) (w, h int) {
	cw, ch := max(1, g.CellWidth), max(1, g.CellHeight)
	w, h = RankGutter+8*cw, 8*ch+1
	if g.Grid {
		w, h = w+1, h+1
	}
	return w, h
}

// planFor computes the exact gameplay layout for one candidate geometry on a
// w by h terminal — the same measurements gameplayRects draws by, so a plan
// chosen here is the plan rendered: nothing downstream recomputes it
// independently.
//
// Side-by-side is tried first — 00-ux-vision, "Prefer side-by-side... it
// gives the board vertical room" — and only when its panel would be narrower
// than gameplaySidePanelMinWidth does stacked get a chance. ok is false when
// neither plan fits this geometry at all, which the caller reads as "try the
// next, smaller candidate."
func planFor(g BoardGeometry, w, h int) (GameplayLayout, bool) {
	bw, bh := boardBlockSize(g)
	cw := contentWidth(w)

	if side := cw - 2*gameplayMargin - bw - BoardGap; side >= gameplaySidePanelMinWidth {
		if h >= bh+gameplayChromeRows+gameplayMinAir {
			return GameplayLayout{Plan: PlanSideBySide, Geometry: g, PanelWidth: side, ShowMoves: true}, true
		}
	}

	// Header, two strips, the board, status and the footer, and the same air.
	if cw-2*gameplayMargin >= bw {
		if h >= bh+gameplayChromeRows+2*stackedStripRows+gameplayMinAir {
			return GameplayLayout{Plan: PlanStacked, Geometry: g}, true
		}
	}

	return GameplayLayout{}, false
}

// ComputeBoardFit is the largest-fit selection redesign/06 owns: for each
// geometry candidate order gives pref, it computes that geometry's complete
// gameplay layout and picks the first whose exact width and height fit
// w x h. It never chooses by board dimensions alone — planFor already builds
// the whole layout, panel included, before this function accepts it.
//
// Callers derive it fresh on every render — from a window resize, a
// preference change, or simply the next frame — rather than caching it
// anywhere that could go stale; nothing here is a match/clock authority, so
// nothing here needs to survive between renders.
func ComputeBoardFit(pref theme.BoardSize, w, h int) BoardFit {
	return computeFit(pref, false, w, h)
}

// fitFor is the fit for an appearance: ComputeBoardFit with the board size it
// asks for and the grid its square style needs, which makes the plain board's
// blocks one row and column larger.
func fitFor(a theme.Appearance, w, h int) BoardFit {
	return computeFit(a.Size, a.SquareStyle() == theme.SquareBracketed, w, h)
}

func computeFit(pref theme.BoardSize, grid bool, w, h int) BoardFit {
	fit := BoardFit{Requested: pref, Effective: pref}
	if !Fits(w, h) {
		// Below the 80x24 floor every renderer shows the resize prompt
		// instead of calling into the fit at all; this value is never used.
		return fit
	}
	var chosen BoardGeometry
	var layout GameplayLayout
	found := false
	for _, g := range candidateGeometries(pref, grid) {
		if pl, ok := planFor(g, w, h); ok {
			chosen, layout, found = g, pl, true
			break
		}
	}
	if !found {
		// Unreachable at or above the supported 80x24 floor — Compact's
		// side-by-side minimum (62x14) is looser than the floor guarantees —
		// but a public function never invents a board smaller than Compact
		// or panics on an unexpected terminal shape.
		chosen = CompactBoardGeometry().framed(grid)
		bw, _ := boardBlockSize(chosen)
		layout = GameplayLayout{Plan: PlanSideBySide, Geometry: chosen,
			PanelWidth: max(1, contentWidth(w)-2*gameplayMargin-bw-BoardGap), ShowMoves: true}
	}

	fit.Geometry = chosen
	fit.Layout = layout
	fit.Effective = sizeForGeometry(chosen)

	if pref != theme.SizeAuto {
		if want, ok := geometryFor(pref); ok && want.Name != chosen.Name {
			fit.Reason = reasonFor(pref, fit.Effective, want, h)
		}
	}
	return fit
}

// reasonFor explains a downshift in one concise, player-safe sentence.
//
// The dimension it names is whichever the *requested* geometry's stacked
// plan — the loosest width requirement either plan has — still could not
// satisfy: a terminal too short for the request is named "height" even
// though its side-by-side panel would also have been too narrow, since
// widening it would not have helped either.
func reasonFor(requested, effective theme.BoardSize, requestedGeom BoardGeometry, h int) string {
	_, bh := boardBlockSize(requestedGeom)
	dim := "width"
	if h < bh+gameplayChromeRows+2*stackedStripRows+gameplayMinAir {
		dim = "height"
	}
	return fmt.Sprintf("%s needs more terminal %s; showing %s",
		titleCase(requested.String()), dim, titleCase(effective.String()))
}

func titleCase(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
