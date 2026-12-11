// Package canvastest reads a frame back out of the string a terminal is sent.
//
// A frame is painted on a canvas and written once, as SGR, so a test that wants
// to know what colour a cell ended up has to parse that string again. This is
// the parser, kept out of package canvas on purpose: nothing in the game pastes
// styled text onto a canvas, and a function that could would be an invitation to
// draw a screen from joined strings again.
package canvastest

import (
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// FromANSI parses a rendered frame into a w-by-h canvas with no ground: any cell
// the text never reached keeps the zero style, so a test can ask which cells a
// frame left without a background.
func FromANSI(s string, w, h int) *canvas.Canvas {
	c := canvas.New(w, h, canvas.Style{})
	Paste(c, 0, 0, s)
	return c
}

// Paste draws a block of already-styled text onto c with its top-left at x,y:
// one line of s per row. A run the string left on the default background takes
// the background of the cell beneath it.
//
// Only SGR sequences are interpreted: bold, faint, reverse, and foreground and
// background colour in the basic, 256-colour and truecolor forms. Italic,
// underline and the like are dropped, as are cursor movement and every other
// escape. Anything past the canvas edge is clipped. Style resets at the end of
// every line, matching how the canvas serialises.
func Paste(c *canvas.Canvas, x, y int, s string) {
	PasteIn(c, canvas.Rect{X: x, Y: y, W: c.W(), H: c.H()}, s)
}

// PasteIn is Paste clipped to r: the text starts at r's top-left and nothing
// outside r is touched.
func PasteIn(c *canvas.Canvas, r canvas.Rect, s string) {
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	for i, line := range strings.Split(s, "\n") {
		if i >= r.H {
			return
		}
		if r.Y+i < 0 || r.Y+i >= c.H() {
			continue
		}
		pasteLine(c, p, r.X, r.Y+i, r.X+r.W, strings.TrimSuffix(line, "\r"))
	}
}

// pasteLine draws one line from x, writing only columns below limit.
func pasteLine(c *canvas.Canvas, p *ansi.Parser, x, y, limit int, line string) {
	var st canvas.Style
	var state byte
	put := func(x int, glyph string) {
		if x < limit {
			c.Put(x, y, glyph, st)
		}
	}
	for len(line) > 0 {
		seq, w, n, next := ansi.DecodeSequence(line, state, p)
		state = next
		line = line[n:]
		switch {
		case strings.HasPrefix(seq, "\x1b"):
			cmd := ansi.Cmd(p.Command())
			if ansi.HasCsiPrefix(seq) && cmd.Final() == 'm' && cmd.Prefix() == 0 && cmd.Intermediate() == 0 {
				st = applySGR(st, p.Params())
			}
		case w == 1:
			put(x, seq)
			x++
		case w > 1:
			for i := 0; i < w; i++ {
				put(x+i, "?")
			}
			x += w
		}
		if x >= limit {
			return // the rest of the line is clipped; its styles cannot matter
		}
	}
}

// applySGR folds one SGR parameter list into st.
func applySGR(st canvas.Style, params ansi.Params) canvas.Style {
	if len(params) == 0 {
		return canvas.Style{}
	}
	for i := 0; i < len(params); i++ {
		code := params[i].Param(0)
		switch {
		case code == 0:
			st = canvas.Style{}
		case code == 1:
			st.Attr |= canvas.Bold
		case code == 2:
			st.Attr |= canvas.Faint
		case code == 7:
			st.Attr |= canvas.Reverse
		case code == 22:
			st.Attr &^= canvas.Bold | canvas.Faint
		case code == 27:
			st.Attr &^= canvas.Reverse
		case code >= 30 && code <= 37:
			st.Fg = colorOf(ansi.BasicColor(code - 30))
		case code >= 90 && code <= 97:
			st.Fg = colorOf(ansi.BasicColor(code - 90 + 8))
		case code >= 40 && code <= 47:
			st.Bg = colorOf(ansi.BasicColor(code - 40))
		case code >= 100 && code <= 107:
			st.Bg = colorOf(ansi.BasicColor(code - 100 + 8))
		case code == 39:
			st.Fg = ""
		case code == 49:
			st.Bg = ""
		case code == 38 || code == 48:
			var col color.Color
			n := ansi.ReadStyleColor(params[i:], &col)
			if n == 0 {
				return st // malformed: ignore the rest rather than misread it
			}
			if code == 38 {
				st.Fg = colorOf(col)
			} else {
				st.Bg = colorOf(col)
			}
			i += n - 1
		}
	}
	return st
}

func colorOf(c color.Color) theme.Color {
	if c == nil {
		return ""
	}
	r, g, b, _ := c.RGBA()
	return theme.RGBColor(uint8(r>>8), uint8(g>>8), uint8(b>>8))
}
