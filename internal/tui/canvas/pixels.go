package canvas

import "github.com/mynameis-nigel/ssh-chess/internal/tui/theme"

// Pixels is a grid of colours for pixel art. The empty Color is transparent:
// whatever is on the canvas underneath shows through.
type Pixels struct {
	w, h int
	px   []theme.Color
}

// NewPixels returns a transparent w-by-h pixel layer.
func NewPixels(w, h int) *Pixels {
	w, h = max(0, w), max(0, h)
	return &Pixels{w: w, h: h, px: make([]theme.Color, w*h)}
}

// W and H are the layer's size in pixels.
func (p *Pixels) W() int { return p.w }
func (p *Pixels) H() int { return p.h }

// Set colours one pixel; out-of-range coordinates are ignored.
func (p *Pixels) Set(x, y int, c theme.Color) {
	if x < 0 || y < 0 || x >= p.w || y >= p.h {
		return
	}
	p.px[y*p.w+x] = c
}

// Get returns a pixel's colour, "" for transparent or out of range.
func (p *Pixels) Get(x, y int) theme.Color {
	if x < 0 || y < 0 || x >= p.w || y >= p.h {
		return ""
	}
	return p.px[y*p.w+x]
}

// Rect colours a rectangle of pixels.
func (p *Pixels) Rect(x, y, w, h int, c theme.Color) {
	for j := y; j < y+h; j++ {
		for i := x; i < x+w; i++ {
			p.Set(i, j, c)
		}
	}
}

// Blit composites a pixel layer onto the canvas with its top-left at cell
// x,y, two pixel rows per cell row. A cell whose two pixels match becomes a
// solid background; a cell with one transparent pixel uses a half block over
// the background already there; a cell with two different pixels uses the
// upper half block with the lower pixel as its background. A fully
// transparent cell is left untouched.
//
// A plain canvas draws nothing: pixel art is meaningful only as colour, so a
// caller that wants a colourless equivalent must draw one itself.
func (c *Canvas) Blit(p *Pixels, x, y int) {
	if p == nil || c.plain {
		return
	}
	for row := 0; row < (p.h+1)/2; row++ {
		for col := 0; col < p.w; col++ {
			if !c.in(x+col, y+row) {
				continue
			}
			top, bot := p.Get(col, 2*row), p.Get(col, 2*row+1)
			cell := &c.cells[c.idx(x+col, y+row)]
			switch {
			case top == "" && bot == "":
				continue
			case top == bot:
				*cell = Cell{Glyph: " ", Style: Style{Fg: top, Bg: top}}
			case bot == "":
				*cell = Cell{Glyph: "▀", Style: Style{Fg: top, Bg: cell.Bg}}
			case top == "":
				*cell = Cell{Glyph: "▄", Style: Style{Fg: bot, Bg: cell.Bg}}
			default:
				*cell = Cell{Glyph: "▀", Style: Style{Fg: top, Bg: bot}}
			}
		}
	}
}
