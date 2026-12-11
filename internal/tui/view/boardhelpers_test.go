package view

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// boardCanvas draws just the board block of v on a canvas of exactly its size,
// with the screen's ground under it.
func boardCanvas(v BoardView, a theme.Appearance, g BoardGeometry) *canvas.Canvas {
	bw, bh := boardBlockSize(g)
	cv := newScreen(a, bw, bh)
	drawBoard(cv, 0, 0, v, a, g)
	return cv
}

// boardRows is boardCanvas serialised, one string per row.
func boardRows(v BoardView, a theme.Appearance, g BoardGeometry) []string {
	return strings.Split(boardCanvas(v, a, g).String(), "\n")
}

// squareCells reads the cells of square sq out of a board block drawn at 0,0:
// [row][col], through the same display mapping the drawing uses.
func squareCells(cv *canvas.Canvas, v BoardView, g BoardGeometry, sq int) [][]canvas.Cell {
	dr, dc := 7-RankOf(sq), FileOf(sq)
	if v.Flipped {
		dr, dc = RankOf(sq), 7-FileOf(sq)
	}
	cells := make([][]canvas.Cell, g.CellHeight)
	for row := range cells {
		for col := 0; col < g.CellWidth; col++ {
			cells[row] = append(cells[row], cv.At(RankGutter+dc*g.CellWidth+col, dr*g.CellHeight+row))
		}
	}
	return cells
}

// glyphs joins one row of cells into text.
func glyphs(row []canvas.Cell) string {
	var b strings.Builder
	for _, c := range row {
		b.WriteString(c.Glyph)
	}
	return b.String()
}

// squareText is a square as text, one string per row.
func squareText(cells [][]canvas.Cell) []string {
	out := make([]string, len(cells))
	for i, row := range cells {
		out[i] = glyphs(row)
	}
	return out
}

// plainSquare is the whole square as one string with the rows joined by "/".
func plainSquare(cv *canvas.Canvas, v BoardView, g BoardGeometry, sq int) string {
	return strings.Join(squareText(squareCells(cv, v, g, sq)), "/")
}

// flatAppearance is a coloured appearance whose board does not tint states,
// the other branch of the board's colour logic.
func flatAppearance(t *testing.T) theme.Appearance {
	t.Helper()
	for _, a := range testAppearances() {
		if a.SquareStyle() == theme.SquareTinted && !a.Board.TintStates {
			return a
		}
	}
	t.Fatal("no flat-tint board among the test appearances")
	return theme.Appearance{}
}

// walnutAppearance is the default look: the clubhouse chrome on the walnut board.
func walnutAppearance(size theme.BoardSize) theme.Appearance {
	return theme.Appearance{Chrome: theme.DefaultChrome(), Board: theme.DefaultBoard(), Size: size}
}
