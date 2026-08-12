package view

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// BoardGeometry is one explicit square size RenderBoardGrid draws at. It
// proves appearance and geometry in pure output only — it does not choose
// which geometry a live terminal should get (redesign/06) and it registers
// no hitboxes.
type BoardGeometry struct {
	Name       string
	CellWidth  int
	CellHeight int
}

// The three required geometries (00-ux-vision, "Board sizes"). Auto — the
// largest geometry that fits — is a fit *decision*, not a geometry of its
// own, and belongs to redesign/06.
func CompactBoardGeometry() BoardGeometry {
	return BoardGeometry{Name: "compact", CellWidth: 3, CellHeight: 1}
}
func StandardBoardGeometry() BoardGeometry {
	return BoardGeometry{Name: "standard", CellWidth: 4, CellHeight: 2}
}
func LargeBoardGeometry() BoardGeometry {
	return BoardGeometry{Name: "large", CellWidth: 6, CellHeight: 3}
}

// BoardGeometries lists the three required geometries in display order.
func BoardGeometries() []BoardGeometry {
	return []BoardGeometry{CompactBoardGeometry(), StandardBoardGeometry(), LargeBoardGeometry()}
}

// BoardGeometryByName looks a geometry up by its Name.
func BoardGeometryByName(name string) (BoardGeometry, bool) {
	for _, g := range BoardGeometries() {
		if g.Name == name {
			return g, true
		}
	}
	return BoardGeometry{}, false
}

// RenderBoardGrid draws the 8x8 grid plus rank/file labels at an explicit
// cell geometry: CompactBoardGeometry reproduces RenderBoard's own fixed
// 3x1 cell exactly (same width/height math, same rank gutter), Standard and
// Large scale both dimensions up. Every geometry shares the same width
// formula RenderBoard's own BoardWidth constant documents — RankGutter plus
// 8 cells wide — so a caller can lay the returned rows out exactly like
// boardBlock's.
func RenderBoardGrid(v BoardView, a theme.Appearance, g BoardGeometry) []string {
	cw := max(1, g.CellWidth)
	ch := max(1, g.CellHeight)

	rows := make([]string, 0, 8*ch+1)
	for dr := 0; dr < 8; dr++ {
		rank := 7 - dr
		if v.Flipped {
			rank = dr
		}
		for cr := 0; cr < ch; cr++ {
			var b strings.Builder
			if cr == ch/2 {
				b.WriteString(a.Chrome.DimStyle().Render(fmt.Sprintf("%d", rank+1)))
				b.WriteString(a.Chrome.Fill(max(0, RankGutter-1)))
			} else {
				b.WriteString(a.Chrome.Fill(RankGutter))
			}
			for dc := 0; dc < 8; dc++ {
				file := dc
				if v.Flipped {
					file = 7 - dc
				}
				b.WriteString(renderGridCell(v, a, SquareIndex(file, rank), cw, ch, cr))
			}
			rows = append(rows, b.String())
		}
	}

	var legend strings.Builder
	legend.WriteString(a.Chrome.Fill(RankGutter))
	for dc := 0; dc < 8; dc++ {
		file := dc
		if v.Flipped {
			file = 7 - dc
		}
		legend.WriteString(a.Chrome.DimStyle().Render(centerLabel(string(files[file]), cw)))
	}
	rows = append(rows, legend.String())

	return rows
}

// renderGridCell draws one CellWidth-wide row of a (possibly multi-row)
// square: cellRow is which of the g.CellHeight rows this call is drawing.
// The piece glyph only ever appears on the vertical centre row — g.CellHeight/2
// — so it stays centred in the square at every geometry; every other row
// repeats the square's own treatment (background fill for a tinted board,
// or its edge markers for a bracketed/dotted one) so a highlight fills or
// marks the whole square, not just its centre line.
func renderGridCell(v BoardView, a theme.Appearance, sq, cw, ch, cellRow int) string {
	p := v.Board[sq].Piece
	light := squareIsLight(sq)
	st, cursor := stateOf(v, sq)
	center := cellRow == ch/2
	reverse := cursor && center

	glyph := ""
	fg := a.Chrome.Dim
	if !p.IsEmpty() {
		white := p.Color() == White
		fg = a.PieceColor(white)
		if center {
			glyph = a.Piece(int(p.Type()), white)
		}
	} else if st == stateLegal && center {
		glyph = a.Chrome.Glyph("dot")
		fg = a.Board.LegalMove
	}

	switch a.SquareStyle() {
	case theme.SquareBracketed:
		l, r := markers(st, light)
		mid := strings.Repeat(" ", max(0, cw-2))
		if center {
			mid = centerLabel(glyph, max(0, cw-2))
		}
		return lipgloss.NewStyle().Reverse(reverse).Render(l + mid + r)

	case theme.SquareDotted:
		if st == stateBase {
			text := " "
			if center {
				text = glyph
				if text == "" && light {
					text = " "
				} else if text == "" {
					text = "·"
				}
			}
			return a.BoardFg(fg).Reverse(reverse).Render(centerLabel(text, cw))
		}
		l, r := markers(st, light)
		mid := strings.Repeat(" ", max(0, cw-2))
		if center {
			mid = centerLabel(glyph, max(0, cw-2))
		}
		frame := a.BoardFg(stateAccent(a, st))
		return frame.Render(l) + a.BoardFg(fg).Reverse(reverse).Render(mid) + frame.Render(r)

	default:
		text := " "
		if center {
			text = glyph
		}
		return a.BoardFgBg(fg, stateColor(a, st, light)).Reverse(reverse).Render(centerLabel(text, cw))
	}
}

// centerLabel pads s to exactly w display columns, split as evenly as
// possible around it.
func centerLabel(s string, w int) string {
	if w <= 0 {
		return ""
	}
	sw := lipgloss.Width(s)
	if sw >= w {
		return s
	}
	left := (w - sw) / 2
	right := w - sw - left
	return strings.Repeat(" ", left) + s + strings.Repeat(" ", right)
}
