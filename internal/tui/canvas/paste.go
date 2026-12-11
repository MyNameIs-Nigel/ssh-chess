package canvas

import (
	"image/color"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// PasteANSI draws a block of already-styled text onto the canvas with its
// top-left at x,y: one line of s per row. It is the adapter between the
// string renderers (lipgloss output) and the canvas, and it is what makes an
// unpainted gap impossible regardless of how the string was assembled — a run
// the string left on the "default" background takes the background of the
// cell beneath it.
//
// Only SGR sequences are interpreted: bold, faint, reverse, and foreground and
// background colour in the basic, 256-colour and truecolor forms. Italic,
// underline and the like are dropped, as are cursor movement and every other
// escape. Anything past the canvas edge is clipped.
//
// Style resets at the end of every line, matching how the canvas serialises.
func (c *Canvas) PasteANSI(x, y int, s string) {
	c.PasteANSIIn(Rect{X: x, Y: y, W: c.w, H: c.h}, s)
}

// PasteANSIIn is PasteANSI clipped to r: the text starts at r's top-left and
// nothing outside r is touched, so a row that overruns its box cannot run over
// a neighbour or a border.
func (c *Canvas) PasteANSIIn(r Rect, s string) {
	p := ansi.GetParser()
	defer ansi.PutParser(p)
	for i, line := range strings.Split(s, "\n") {
		if i >= r.H {
			return
		}
		if r.Y+i < 0 || r.Y+i >= c.h {
			continue
		}
		c.pasteLine(p, r.X, r.Y+i, r.X+r.W, strings.TrimSuffix(line, "\r"))
	}
}

// pasteLine draws one line from x, writing only columns below limit.
func (c *Canvas) pasteLine(p *ansi.Parser, x, y, limit int, line string) {
	var st Style
	var state byte
	put := func(x int, glyph string) {
		if x < limit {
			c.put(x, y, glyph, st)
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

// FromANSI parses a rendered frame back into a w-by-h canvas with no ground:
// any cell the text never reached keeps the zero style. It is how tests (and a
// dialog laid over an already-rendered screen) read cells out of a string.
func FromANSI(s string, w, h int) *Canvas {
	c := New(w, h, Style{})
	c.PasteANSI(0, 0, s)
	return c
}

// applySGR folds one SGR parameter list into st.
func applySGR(st Style, params ansi.Params) Style {
	if len(params) == 0 {
		return Style{}
	}
	for i := 0; i < len(params); i++ {
		code := params[i].Param(0)
		switch {
		case code == 0:
			st = Style{}
		case code == 1:
			st.Attr |= Bold
		case code == 2:
			st.Attr |= Faint
		case code == 7:
			st.Attr |= Reverse
		case code == 22:
			st.Attr &^= Bold | Faint
		case code == 27:
			st.Attr &^= Reverse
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
