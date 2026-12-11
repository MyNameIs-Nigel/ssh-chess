package sprite

import (
	"sync"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The Play page's hero: an ivory knight on a brass plinth, and a faded
// checkerboard floor under it. Both are pixel art drawn with the half blocks,
// like the position thumbnail, but at an arbitrary size: the knight is a
// polygon rasterised to the pixel grid it is asked for, so it keeps a smooth
// outline at every size the page can afford.
//
// Rasterising is the expensive part, and it depends on the size alone, so it is
// done once per size and kept: a frame only looks the cells up and writes them.
// The page chooses from a handful of sizes, so the cache stays that small.

// HeroLook is the palette the hero takes from the theme: the plinth is brass.
// The knight itself is a picture and keeps its own colours.
type HeroLook struct {
	Brass, BrassDim theme.Color
}

// The knight's own colours. They are the ivory of the white pieces, shaded to
// give the head some volume, and are fixed: the knight is a picture, not a
// token that a board theme recolours.
//
// Every one is warm: cream, tan, brown, and a deep brown for the notches in the
// mane and the eye. They are chosen for terminals with 256 colours, which is what
// most SSH clients get: each lands in a warm cell after quantising, where the
// first choices became olive, rose and (for the notches, once) a grey that read
// as blue beside the ivory. The notches' #7a5a2a becomes the brown #875f00 and
// the eye's #3a2410 the dark red-brown #5f0000. TestHeroKeepsItsColoursInANSI256
// pins all of it.
const (
	knightIvory theme.Color = "#f6ecd3"
	knightShade theme.Color = "#cdb68b"
	knightDeep  theme.Color = "#af875f"
	knightRim   theme.Color = "#fffaf0"
	knightMane  theme.Color = "#7a5a2a"
	knightEye   theme.Color = "#3a2410"
)

// The knight's colours, exported for the tests that hold them to the 256-colour
// palette.
const (
	KnightIvory = knightIvory
	KnightShade = knightShade
	KnightDeep  = knightDeep
	KnightMane  = knightMane
	KnightEye   = knightEye
	KnightRim   = knightRim
)

// heroRole is what a hero pixel is made of: an index into the palette a draw
// builds from the look, so the rasterised grid does not depend on the theme.
type heroRole uint8

const (
	roleNone heroRole = iota
	roleIvory
	roleShade
	roleDeep
	roleRim
	roleMane
	roleEye
	roleBrass
	roleBrassDim
	roleBrassHi
	roleCount
)

// knightPoly is the knight's silhouette in unit coordinates, y down, from the
// foot of the neck round the nose, ears and mane and back.
var knightPoly = [...][2]float64{
	{0.30, 1.00}, {0.34, 0.66}, {0.44, 0.56}, {0.36, 0.53}, {0.20, 0.56},
	{0.10, 0.52}, {0.07, 0.44}, {0.12, 0.37}, {0.26, 0.24}, {0.34, 0.15},
	{0.37, 0.04}, {0.44, 0.00}, {0.50, 0.09}, {0.62, 0.11}, {0.76, 0.20},
	{0.86, 0.36}, {0.90, 0.56}, {0.88, 1.00},
}

// inPoly reports whether the point is inside the polygon (even-odd rule).
func inPoly(x, y float64) bool {
	in := false
	for i, j := 0, len(knightPoly)-1; i < len(knightPoly); j, i = i, i+1 {
		xi, yi, xj, yj := knightPoly[i][0], knightPoly[i][1], knightPoly[j][0], knightPoly[j][1]
		if (yi > y) != (yj > y) && x < (xj-xi)*(y-yi)/(yj-yi)+xi {
			in = !in
		}
	}
	return in
}

// heroGrid is a rasterised knight and plinth, w by h pixels.
type heroGrid struct {
	w, h int
	px   []heroRole
}

func (g *heroGrid) at(x, y int) heroRole {
	if x < 0 || y < 0 || x >= g.w || y >= g.h {
		return roleNone
	}
	return g.px[y*g.w+x]
}

func (g *heroGrid) set(x, y int, r heroRole) {
	if x >= 0 && y >= 0 && x < g.w && y < g.h {
		g.px[y*g.w+x] = r
	}
}

// rasterise draws the knight in the top 82% of a w-by-h grid and the plinth in
// the rest. The body is shaded by how far across its row a pixel is: a bright
// rim along the leading edge and the top, ivory, then two steps of shadow
// toward the mane.
func rasterise(w, h int) *heroGrid {
	g := &heroGrid{w: w, h: h, px: make([]heroRole, w*h)}
	body := float64(h) * 0.82
	bodyRows := int(body)
	in := func(x, y int) bool {
		return inPoly((float64(x)+0.5)/float64(w), (float64(y)+0.5)/body)
	}
	for y := 0; y < bodyRows; y++ {
		minX, maxX := w, -1
		for x := 0; x < w; x++ {
			if in(x, y) {
				minX, maxX = min(minX, x), max(maxX, x)
			}
		}
		for x := 0; x < w; x++ {
			if !in(x, y) {
				continue
			}
			t := float64(x-minX) / float64(max(1, maxX-minX))
			role := roleIvory
			switch {
			case x == minX || !in(x, y-1):
				role = roleRim
			case t > 0.80:
				role = roleDeep
			case t > 0.55:
				role = roleShade
			}
			g.set(x, y, role)
		}
	}
	// Notches in the mane along the back.
	for i := 0; i < 5; i++ {
		y := int(body*0.18) + i*int(body*0.11)
		for x := w - 1; x >= 0; x-- {
			if g.at(x, y) != roleNone {
				g.set(x-1, y, roleMane)
				g.set(x-2, y, roleMane)
				break
			}
		}
	}
	// The eye and the nostril.
	g.set(int(float64(w)*0.33), int(body*0.27), roleEye)
	g.set(int(float64(w)*0.34), int(body*0.27), roleEye)
	g.set(int(float64(w)*0.12), int(body*0.44), roleMane)

	// The plinth: a collar, then a wider base, in brass lit from the left.
	for y := bodyRows; y < h; y++ {
		inset := int(float64(w) * 0.22)
		if y >= bodyRows+2 {
			inset = int(float64(w) * 0.12)
		}
		if y >= h-2 {
			inset = int(float64(w) * 0.06)
		}
		for x := inset; x < w-inset; x++ {
			t := float64(x-inset) / float64(w-2*inset)
			role := roleBrass
			switch {
			case t > 0.7:
				role = roleBrassDim
			case y == bodyRows || y == bodyRows+2 || y == h-2:
				role = roleBrassHi
			}
			g.set(x, y, role)
		}
	}
	return g
}

// heroCell is one terminal cell of a rasterised grid: the two pixels it shows.
type heroCell struct{ top, bot heroRole }

// heroCells is a grid cut into cells, two pixel rows to a cell.
type heroCells struct {
	w, rows int
	cells   []heroCell
}

func cut(g *heroGrid) *heroCells {
	rows := (g.h + 1) / 2
	c := &heroCells{w: g.w, rows: rows, cells: make([]heroCell, g.w*rows)}
	for r := 0; r < rows; r++ {
		for x := 0; x < g.w; x++ {
			c.cells[r*g.w+x] = heroCell{g.at(x, 2*r), g.at(x, 2*r+1)}
		}
	}
	return c
}

// A cache is a mutex-guarded memo of the things this file builds once.
type cache[K comparable, V any] struct {
	mu sync.Mutex
	m  map[K]V
}

func (c *cache[K, V]) get(k K, build func() V) V {
	c.mu.Lock()
	defer c.mu.Unlock()
	if v, ok := c.m[k]; ok {
		return v
	}
	if c.m == nil {
		c.m = make(map[K]V)
	}
	v := build()
	c.m[k] = v
	return v
}

var knights cache[[2]int, *heroCells]

// KnightRows is the height in cell rows of a knight w by h pixels: two pixel
// rows to a row of cells.
func KnightRows(h int) int { return (h + 1) / 2 }

// DrawKnight paints the hero knight on its plinth, w by h pixels (w cells wide,
// KnightRows(h) tall) with its top-left cell at x,y. Only the figure's own
// pixels are drawn: the rest of the rectangle keeps what is under it. A plain
// canvas gets nothing; the knight is colour art.
func DrawKnight(cv *canvas.Canvas, x, y, w, h int, look HeroLook) {
	if cv.Plain() || w <= 0 || h <= 0 {
		return
	}
	cells := knights.get([2]int{w, h}, func() *heroCells { return cut(rasterise(w, h)) })
	var pal [roleCount]theme.Color
	pal[roleIvory], pal[roleShade], pal[roleDeep] = knightIvory, knightShade, knightDeep
	pal[roleRim], pal[roleMane], pal[roleEye] = knightRim, knightMane, knightEye
	pal[roleBrass], pal[roleBrassDim] = look.Brass, look.BrassDim
	pal[roleBrassHi] = theme.Mix(look.Brass, "#ffffff", 0.35)

	for r := 0; r < cells.rows; r++ {
		for c := 0; c < cells.w; c++ {
			cl := cells.cells[r*cells.w+c]
			top, bot := pal[cl.top], pal[cl.bot]
			switch {
			case cl.top == roleNone && cl.bot == roleNone:
			case cl.top == cl.bot:
				cv.Put(x+c, y+r, " ", canvas.Style{Fg: top, Bg: top})
			case cl.bot == roleNone:
				cv.Put(x+c, y+r, "▀", canvas.Style{Fg: top})
			case cl.top == roleNone:
				cv.Put(x+c, y+r, "▄", canvas.Style{Fg: bot})
			default:
				cv.Put(x+c, y+r, "▀", canvas.Style{Fg: top, Bg: bot})
			}
		}
	}
}

// FloorLook is the palette of the checker floor under the hero: the board's two
// squares and the ground they fade into.
type FloorLook struct {
	Light, Dark, Ground theme.Color
}

type floorKey struct {
	look FloorLook
	w    int
}

var floors cache[floorKey, []theme.Color]

// floorTile is the width of one checker tile in cells; a tile is a row tall.
const floorTile = 6

// floorFade is how many cells in from either end the floor takes to reach its
// full colour.
const floorFade = 10

// floorGrey is how far the floor's tiles are pulled toward the grey of their own
// brightness. A dark brown has no cell of its own in a 256-colour palette and
// lands on olive or maroon; a near-grey lands on the grey ramp, and reads as the
// board's shadow either way.
const floorGrey = 0.9

// muted is a square's colour sunk 80% into the ground and desaturated.
func muted(square, ground theme.Color) theme.Color {
	c := theme.Mix(square, ground, 0.80)
	r, g, b, ok := c.RGB()
	if !ok {
		return c
	}
	grey := uint8(0.299*float64(r) + 0.587*float64(g) + 0.114*float64(b) + 0.5)
	return theme.Mix(c, theme.RGBColor(grey, grey, grey), floorGrey)
}

// DrawFloor paints a w-by-rows strip of faded checkerboard at x,y: tiles of
// the board's two squares, sunk 80% into the ground (and desaturated, see
// floorGrey) so they sit behind whatever stands on them, and fading to the ground at both ends so the strip
// has no hard edge to float against. The tiles alternate by column and row. A
// plain canvas gets nothing.
func DrawFloor(cv *canvas.Canvas, x, y, w, rows int, look FloorLook) {
	if cv.Plain() || w <= 0 || rows <= 0 {
		return
	}
	// One colour per cell of a row pair, cached: Mix parses and formats hex, and
	// a frame has no business doing that for every cell of a decoration.
	colours := floors.get(floorKey{look, w}, func() []theme.Color {
		light := muted(look.Light, look.Ground)
		dark := muted(look.Dark, look.Ground)
		out := make([]theme.Color, 2*w) // [tile parity][column]
		for c := 0; c < w; c++ {
			edge := float64(min(c, w-1-c)) / floorFade
			for p, base := range [2]theme.Color{light, dark} {
				col := base
				if edge < 1 {
					col = theme.Mix(look.Ground, base, edge)
				}
				out[p*w+c] = col
			}
		}
		return out
	})
	for r := 0; r < rows; r++ {
		for c := 0; c < w; c++ {
			col := colours[((c/floorTile+r)%2)*w+c]
			cv.Put(x+c, y+r, " ", canvas.Style{Fg: col, Bg: col})
		}
	}
}
