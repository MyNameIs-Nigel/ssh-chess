package sprite

import "github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"

// The bitmaps are the contract (docs/redesign-v2): 12 pixels wide, 6 tall, '#'
// for the piece. They are drawn on a 6x3-cell square with two pixels to a
// cell in each direction.
var bitmaps = [6][6]string{
	King: {
		".....##.....",
		"....####....",
		".....##.....",
		"..########..",
		"...######...",
		"..########..",
	},
	Queen: {
		"..#..##..#..",
		"..########..",
		"...######...",
		"....####....",
		"...######...",
		"..########..",
	},
	Rook: {
		"............",
		"..##.##.##..",
		"..########..",
		"...######...",
		"...######...",
		"..########..",
	},
	Bishop: {
		".....##.....",
		"....#.###...",
		"...######...",
		".....##.....",
		"....####....",
		"..########..",
	},
	Knight: {
		"......#.#...",
		".....#####..",
		"...#######..",
		"..###..####.",
		"......#####.",
		"...########.",
	},
	Pawn: {
		"............",
		"............",
		"....####....",
		"....####....",
		".....##.....",
		"...######...",
	},
}

// masks is every bitmap pre-cut into cells, built once: masks[shift][kind] is
// the sprite's 3 rows of 6 quadrant patterns, with the sprite moved shift
// sub-pixels right (0, or 1 when a letter is stamped on it). Drawing a square
// is then 18 table lookups and no allocation.
var masks = buildMasks()

type cellMask [Height][Width]canvas.Quad

func buildMasks() (m [2][6]cellMask) {
	for shift := range m {
		for k, rows := range bitmaps {
			on := func(x, y int) bool {
				x -= shift
				return x >= 0 && x < 12 && rows[y][x] == '#'
			}
			for r := 0; r < Height; r++ {
				for c := 0; c < Width; c++ {
					x, y := c*2, r*2
					m[shift][k][r][c] = canvas.QuadOf(on(x, y), on(x+1, y), on(x, y+1), on(x+1, y+1))
				}
			}
		}
	}
	return m
}
