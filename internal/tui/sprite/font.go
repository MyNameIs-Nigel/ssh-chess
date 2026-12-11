package sprite

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// The display font: glyphs 7 pixels tall, drawn two pixels to a cell with the
// half blocks, so a line of it is 4 cell rows. It carries the digits and the
// clock punctuation of the plates, and the capital letters A to Z for the
// wordmark and the result headlines, which are words (CHECKMATE, RESIGNED,
// REPETITION) the screen picks from how a game ended.
//
// Glyphs are 3 to 7 pixels wide with one blank pixel column between them, so
// a text's width in cells is the sum of its glyph widths plus one per gap.

// TextRows is the height of a line of display text, in cell rows.
const TextRows = 4

// pixelRows is the font's height in pixels. The fourth cell row has one blank
// pixel row under the glyphs.
const pixelRows = 7

// spaceWidth is the advance of ' ', in cells.
const spaceWidth = 3

// glyphSource is the font as drawn; font is the same cut into bit rows once.
var glyphSource = map[rune][pixelRows]string{
	'0': {".##.", "#..#", "#..#", "#..#", "#..#", "#..#", ".##."},
	'1': {".#..", "##..", ".#..", ".#..", ".#..", ".#..", "###."},
	'2': {".##.", "#..#", "...#", "..#.", ".#..", "#...", "####"},
	'3': {"###.", "...#", "...#", ".##.", "...#", "...#", "###."},
	'4': {"#..#", "#..#", "#..#", "####", "...#", "...#", "...#"},
	'5': {"####", "#...", "###.", "...#", "...#", "#..#", ".##."},
	'6': {".##.", "#...", "#...", "###.", "#..#", "#..#", ".##."},
	'7': {"####", "...#", "..#.", "..#.", ".#..", ".#..", ".#.."},
	'8': {".##.", "#..#", "#..#", ".##.", "#..#", "#..#", ".##."},
	'9': {".##.", "#..#", "#..#", ".###", "...#", "...#", ".##."},
	':': {".", ".", "#", ".", ".", "#", "."},
	'.': {".", ".", ".", ".", ".", ".", "#"},
	'-': {"...", "...", "...", "###", "...", "...", "..."},
	'A': {".###.", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'B': {"####.", "#...#", "#...#", "####.", "#...#", "#...#", "####."},
	'C': {".###.", "#...#", "#....", "#....", "#....", "#...#", ".###."},
	'D': {"####.", "#...#", "#...#", "#...#", "#...#", "#...#", "####."},
	'E': {"#####", "#....", "#....", "####.", "#....", "#....", "#####"},
	'F': {"#####", "#....", "#....", "####.", "#....", "#....", "#...."},
	'G': {".###.", "#...#", "#....", "#.###", "#...#", "#...#", ".###."},
	'H': {"#...#", "#...#", "#...#", "#####", "#...#", "#...#", "#...#"},
	'I': {"###", ".#.", ".#.", ".#.", ".#.", ".#.", "###"},
	'J': {"...##", "....#", "....#", "....#", "....#", "#...#", ".###."},
	'K': {"#...#", "#..#.", "#.#..", "##...", "#.#..", "#..#.", "#...#"},
	'L': {"#....", "#....", "#....", "#....", "#....", "#....", "#####"},
	'M': {"#.....#", "##...##", "#.#.#.#", "#..#..#", "#.....#", "#.....#", "#.....#"},
	'N': {"#...#", "##..#", "#.#.#", "#.#.#", "#..##", "#...#", "#...#"},
	'O': {".###.", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'P': {"####.", "#...#", "#...#", "####.", "#....", "#....", "#...."},
	'Q': {".###.", "#...#", "#...#", "#...#", "#.#.#", "#..#.", ".##.#"},
	'R': {"####.", "#...#", "#...#", "####.", "#.#..", "#..#.", "#...#"},
	'S': {".####", "#....", "#....", ".###.", "....#", "....#", "####."},
	'T': {"#####", "..#..", "..#..", "..#..", "..#..", "..#..", "..#.."},
	'U': {"#...#", "#...#", "#...#", "#...#", "#...#", "#...#", ".###."},
	'V': {"#...#", "#...#", "#...#", "#...#", "#...#", ".#.#.", "..#.."},
	'W': {"#...#", "#...#", "#...#", "#.#.#", "#.#.#", "##.##", "#...#"},
	'X': {"#...#", "#...#", ".#.#.", "..#..", ".#.#.", "#...#", "#...#"},
	'Y': {"#...#", "#...#", ".#.#.", "..#..", "..#..", "..#..", "..#.."},
	'Z': {"#####", "....#", "...#.", "..#..", ".#...", "#....", "#####"},
}

// glyph is one font glyph cut into bit rows: bit x of rows[y] is the pixel at
// column x, row y.
type glyph struct {
	w    int
	rows [pixelRows]uint8
}

var font = buildFont()

func buildFont() map[rune]glyph {
	out := make(map[rune]glyph, len(glyphSource))
	for r, src := range glyphSource {
		g := glyph{w: len(src[0])}
		for y, row := range src {
			for x := 0; x < len(row); x++ {
				if row[x] == '#' {
					g.rows[y] |= 1 << x
				}
			}
		}
		out[r] = g
	}
	return out
}

// glyphOf finds the glyph for r. The em dash that FormatClock writes for an
// untimed clock draws as the hyphen; anything else the font lacks is not found
// and draws as a gap the width of a space.
func glyphOf(r rune) (glyph, bool) {
	if r == '—' {
		r = '-'
	}
	g, ok := font[r]
	return g, ok
}

// HasGlyph reports whether the font can draw r.
func HasGlyph(r rune) bool {
	_, ok := glyphOf(r)
	return r == ' ' || ok
}

// TextWidth is the width in cells of s drawn in the display font.
func TextWidth(s string) int {
	w := 0
	for _, r := range s {
		w += advance(r)
	}
	return max(0, w-1)
}

// advance is the columns a rune takes including the gap after it.
func advance(r rune) int {
	if g, ok := glyphOf(r); ok {
		return g.w + 1
	}
	return spaceWidth
}

// Ink colours a line of display text, one pixel row at a time. Pixel rows run
// 0 (top) to 6; a gradient is an Ink that varies with the row.
type Ink func(pixelRow int) theme.Color

// Solid is an Ink of one colour.
func Solid(c theme.Color) Ink { return func(int) theme.Color { return c } }

// Gradient is an Ink that blends from top at the first pixel row to bottom at
// the last. The seven colours are mixed once, here, rather than once for every
// cell a line draws.
func Gradient(top, bottom theme.Color) Ink {
	var rows [pixelRows]theme.Color
	for i := range rows {
		rows[i] = theme.Mix(top, bottom, float64(i)/float64(pixelRows-1))
	}
	return func(row int) theme.Color { return rows[max(0, min(row, pixelRows-1))] }
}

// Text draws s in the display font with its top-left cell at x,y, TextRows
// cell rows tall, and returns its width in cells.
//
// Only the set pixels are drawn: the background of every cell is whatever is
// on the canvas already, which is what lets a clock sit on a plate's fill. A
// full cell is a full block and a half a half block in the ink's colour, so a
// line in one colour is one colour change however long it is; a cell whose two
// pixels are inked differently by a gradient is an upper half block over the
// lower pixel's colour.
//
// A plain canvas gets nothing: this is colour art, and a caller with no colour
// to offer draws the text as text.
func Text(cv *canvas.Canvas, x, y int, s string, ink Ink) int {
	if cv.Plain() {
		return TextWidth(s)
	}
	col := x
	for _, r := range s {
		g, ok := glyphOf(r)
		if !ok {
			col += spaceWidth
			continue
		}
		for gx := 0; gx < g.w; gx++ {
			for cy := 0; cy < TextRows; cy++ {
				top := g.pixel(gx, 2*cy)
				bot := g.pixel(gx, 2*cy+1)
				switch {
				case top && bot:
					if a, b := ink(2*cy), ink(2*cy+1); a != b {
						cv.Put(col+gx, y+cy, "▀", canvas.Style{Fg: a, Bg: b})
					} else {
						cv.Put(col+gx, y+cy, "█", canvas.Style{Fg: a})
					}
				case top:
					cv.Put(col+gx, y+cy, "▀", canvas.Style{Fg: ink(2 * cy)})
				case bot:
					cv.Put(col+gx, y+cy, "▄", canvas.Style{Fg: ink(2*cy + 1)})
				}
			}
		}
		col += g.w + 1
	}
	return TextWidth(s)
}

// pixel reports whether the glyph has its pixel set at column x, row y. Rows
// past the glyph's seventh are blank.
func (g glyph) pixel(x, y int) bool {
	return y < pixelRows && g.rows[y]>>x&1 == 1
}
