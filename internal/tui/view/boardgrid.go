package view

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
)

// BoardGeometry is one explicit square size drawBoard draws at. It is the
// sole board renderer production and the gallery both use, at every board
// size — drawBoard itself registers no hitboxes; that is
// registerBoardHitboxes' job, kept separate so a read-only mode can draw the
// identical grid and simply skip calling it (see GameplayMode).
type BoardGeometry struct {
	Name       string
	CellWidth  int
	CellHeight int
	// Grid draws the squares as an ASCII grid: a rule along the top of every
	// square and a line down its left, closed by one more column and one more
	// row, so a board with no colour is read from its lines. Only the plain
	// board has one, and only a geometry two rows tall has room for it.
	Grid bool
}

// framed returns g with its grid on or off, off wherever it does not fit.
func (g BoardGeometry) framed(on bool) BoardGeometry {
	g.Grid = on && g.CellHeight >= 2
	return g
}

// The three required geometries (00-ux-vision, "Board sizes"). Auto — the
// largest geometry that fits — is a fit *decision*, not a geometry of its
// own; gamelayout.go's ComputeBoardFit owns choosing one of these three for
// a live terminal.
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

// registerBoardHitboxes records one full-square click region per square: the
// rectangle covers the square's complete CellWidth x CellHeight block, not
// just its centre glyph column, so a click anywhere inside a Standard or
// Large square resolves rather than only a click on the piece itself.
//
// x0,y0 is the top-left cell of the board block in terminal coordinates, the
// same origin drawBoard is given. Regions are registered in display order
// through the same flip-aware file/rank mapping drawBoard draws with, which is
// what stops a flipped board from resolving clicks to the wrong squares.
func registerBoardHitboxes(reg *hitbox.Registry, v BoardView, g BoardGeometry, x0, y0 int) {
	if reg == nil {
		return
	}
	cw, ch := max(1, g.CellWidth), max(1, g.CellHeight)
	for dr := 0; dr < 8; dr++ {
		rank := 7 - dr
		if v.Flipped {
			rank = dr
		}
		for dc := 0; dc < 8; dc++ {
			file := dc
			if v.Flipped {
				file = 7 - dc
			}
			sq := SquareIndex(file, rank)
			reg.Add(hitbox.Box{
				X:  x0 + RankGutter + dc*cw,
				Y:  y0 + dr*ch,
				W:  cw,
				H:  ch,
				ID: "square:" + SquareName(sq),
				// Data is the square index, so a click resolves without the
				// caller having to parse the ID back.
				Data: sq,
			})
		}
	}
}
