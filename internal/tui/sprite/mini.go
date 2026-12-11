package sprite

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// Mini is the size of a position thumbnail, in cells: two columns and one row
// to a square, which is two pixels each way in the half-block grid.
const (
	MiniWidth  = 16
	MiniHeight = 8
)

// MiniLook is the palette of a thumbnail.
type MiniLook struct {
	Light, Dark  theme.Color // the squares
	White, Black theme.Color // the men, as solid blocks
}

// MiniBoard draws a thumbnail of a position with its top-left cell at x,y:
// MiniWidth by MiniHeight cells, every square a 2x1-cell block of its colour
// and every man a solid block of his side's. It shows where the material is,
// not which man is which, which is all a card advertising a game needs.
//
// board is indexed a1 = 0 ... h8 = 63, white at the bottom unless flipped.
// A plain canvas gets nothing; a thumbnail is colour or it is not there.
func MiniBoard(cv *canvas.Canvas, x, y int, board *[64]Piece, flipped bool, look MiniLook) {
	if cv.Plain() {
		return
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
			c := look.Dark
			if (file+rank)%2 == 1 {
				c = look.Light
			}
			if p := board[rank*8+file]; p != None {
				c = look.Black
				if p.White() {
					c = look.White
				}
			}
			for i := 0; i < 2; i++ {
				cv.Put(x+dc*2+i, y+dr, " ", canvas.Style{Fg: c, Bg: c})
			}
		}
	}
}
