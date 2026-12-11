package canvas

import (
	"strconv"
	"strings"
)

// String serialises the canvas: one line per row, joined by "\n", with no
// trailing newline.
//
// SGR is written only where the style changes between neighbouring cells, so
// a row of one colour costs one sequence, and a change of foreground alone
// costs only the foreground parameters. A sequence that must turn something
// off (a colour back to default, bold off) starts from a reset instead. Every
// row begins from the terminal default and is closed with a reset, so no
// style survives past the end of a line.
//
// A plain canvas writes no colour parameters at all.
func (c *Canvas) String() string {
	var b strings.Builder
	// Typical cell: one glyph byte (box drawing is three) plus amortised SGR.
	b.Grow(c.w*c.h*2 + c.h*4)
	buf := make([]byte, 0, 64)
	for y := 0; y < c.h; y++ {
		if y > 0 {
			b.WriteByte('\n')
		}
		var cur, curRaw Style
		for x := 0; x < c.w; x++ {
			cell := &c.cells[c.idx(x, y)]
			if cell.Style != curRaw {
				next := c.wire(cell.Style)
				if next != cur {
					buf = appendSGR(buf[:0], cur, next)
					b.Write(buf)
					cur = next
				}
				curRaw = cell.Style
			}
			b.WriteString(cell.Glyph)
		}
		if cur != (Style{}) {
			b.WriteString("\x1b[m")
		}
	}
	return b.String()
}

// wire reduces a style to what will actually be written: nothing but
// attributes on a plain canvas, and no colour that is not a #rrggbb value.
func (c *Canvas) wire(st Style) Style {
	if c.plain {
		st.Fg, st.Bg = "", ""
		return st
	}
	if _, _, _, ok := st.Fg.RGB(); !ok {
		st.Fg = ""
	}
	if _, _, _, ok := st.Bg.RGB(); !ok {
		st.Bg = ""
	}
	return st
}

// appendSGR appends the shortest sequence that takes a terminal from prev to
// next. Both are already reduced by wire.
func appendSGR(buf []byte, prev, next Style) []byte {
	if next == (Style{}) {
		return append(buf, "\x1b[m"...)
	}
	buf = append(buf, "\x1b["...)
	sep := false
	param := func(p string) {
		if sep {
			buf = append(buf, ';')
		}
		buf = append(buf, p...)
		sep = true
	}
	colour := func(lead string, col string) {
		r, g, b := hexRGB(col)
		if sep {
			buf = append(buf, ';')
		}
		buf = append(buf, lead...)
		buf = append(buf, ";2;"...)
		buf = strconv.AppendUint(buf, uint64(r), 10)
		buf = append(buf, ';')
		buf = strconv.AppendUint(buf, uint64(g), 10)
		buf = append(buf, ';')
		buf = strconv.AppendUint(buf, uint64(b), 10)
		sep = true
	}

	// Anything that has to be switched off needs a reset; the sequence then
	// restates everything that should still be on.
	reset := prev.Attr&^next.Attr != 0 ||
		(prev.Fg != "" && next.Fg == "") ||
		(prev.Bg != "" && next.Bg == "")
	if reset {
		param("0")
		prev = Style{}
	}
	if add := next.Attr &^ prev.Attr; add != 0 {
		if add&Bold != 0 {
			param("1")
		}
		if add&Faint != 0 {
			param("2")
		}
		if add&Reverse != 0 {
			param("7")
		}
	}
	if next.Fg != prev.Fg {
		colour("38", string(next.Fg))
	}
	if next.Bg != prev.Bg {
		colour("48", string(next.Bg))
	}
	return append(buf, 'm')
}

// hexRGB parses an already-validated "#rrggbb".
func hexRGB(s string) (r, g, b uint8) {
	var v [3]uint8
	for i := range v {
		hi, lo := nibble(s[1+i*2]), nibble(s[2+i*2])
		v[i] = hi<<4 | lo
	}
	return v[0], v[1], v[2]
}

func nibble(c byte) uint8 {
	switch {
	case c >= 'a':
		return c - 'a' + 10
	case c >= 'A':
		return c - 'A' + 10
	}
	return c - '0'
}
