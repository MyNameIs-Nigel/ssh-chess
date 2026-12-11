package canvas

import (
	"math/rand"
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func TestStringExactOutput(t *testing.T) {
	c := New(4, 2, Style{Fg: ink, Bg: ground})
	c.Text(1, 0, "ab", Style{Fg: brass, Attr: Bold})
	want := "" +
		"\x1b[38;2;238;230;210;48;2;13;21;18m \x1b[1;38;2;232;184;96mab\x1b[0;38;2;238;230;210;48;2;13;21;18m \x1b[m\n" +
		"\x1b[38;2;238;230;210;48;2;13;21;18m    \x1b[m"
	if got := c.String(); got != want {
		t.Fatalf("String() =\n%q\nwant\n%q", got, want)
	}
}

func TestStringEmitsOneSequencePerRun(t *testing.T) {
	c := New(120, 32, Style{Fg: ink, Bg: ground})
	out := c.String()
	// One opening sequence and one closing reset per row, nothing between.
	if n := strings.Count(out, "\x1b["); n != 2*32 {
		t.Errorf("a uniform 120x32 canvas has %d escape sequences, want %d (open + close per row)", n, 2*32)
	}
	if want := 32*(len("\x1b[38;2;238;230;210;48;2;13;21;18m")+120+len("\x1b[m")) + 31; len(out) != want {
		t.Errorf("uniform 120x32 canvas is %d bytes, want exactly %d", len(out), want)
	}

	// Two colour changes on one row cost exactly two more sequences.
	c.Text(10, 3, "xxxxx", Style{Fg: brass})
	if n := strings.Count(c.String(), "\x1b["); n != 2*32+2 {
		t.Errorf("one coloured run added %d sequences, want 2", n-2*32)
	}
}

func TestStringDeltasWriteOnlyWhatChanged(t *testing.T) {
	c := New(3, 1, Style{})
	c.Text(0, 0, "a", Style{Fg: "#010203", Bg: "#040506"})
	c.Text(1, 0, "b", Style{Fg: "#0a0b0c", Bg: "#040506"}) // fg only
	c.Text(2, 0, "c", Style{Fg: "#0a0b0c", Bg: "#040506", Attr: Bold})
	c.FillBG(Rect{0, 0, 3, 1}, "#040506")
	want := "\x1b[38;2;1;2;3;48;2;4;5;6ma\x1b[38;2;10;11;12mb\x1b[1mc\x1b[m"
	if got := c.String(); got != want {
		t.Fatalf("String() = %q\nwant      %q", got, want)
	}
}

func TestStringResetsWhenSomethingTurnsOff(t *testing.T) {
	c := New(3, 1, Style{})
	c.Text(0, 0, "a", Style{Fg: "#010203", Attr: Bold | Reverse})
	c.Text(1, 0, "b", Style{Fg: "#010203", Attr: Reverse}) // bold off
	c.Text(2, 0, "c", Style{})                             // colour off
	want := "\x1b[1;7;38;2;1;2;3ma\x1b[0;7;38;2;1;2;3mb\x1b[mc"
	if got := c.String(); got != want {
		t.Fatalf("String() = %q\nwant      %q", got, want)
	}
}

func TestEveryRowEndsDefaultAndNoStyleCrossesALine(t *testing.T) {
	c := New(5, 3, gnd)
	c.Text(3, 0, "ab", Style{Fg: brass, Attr: Bold}) // style still open at the row's end
	c.Text(0, 1, "x", Style{Attr: Reverse})
	rows := strings.Split(c.String(), "\n")
	if len(rows) != 3 {
		t.Fatalf("got %d rows, want 3", len(rows))
	}
	for i, r := range rows {
		if !strings.HasSuffix(r, "\x1b[m") {
			t.Errorf("row %d does not end with a reset: %q", i, r)
		}
	}
	// Each row must parse alone to the same cells as in context: nothing leaks.
	for i, r := range rows {
		alone := FromANSI(r, 5, 1)
		for x := 0; x < 5; x++ {
			if alone.At(x, 0) != c.At(x, i) {
				t.Errorf("row %d col %d parsed alone as %+v, in the canvas it is %+v", i, x, alone.At(x, 0), c.At(x, i))
			}
		}
	}
}

func TestPlainCanvasEmitsNoColour(t *testing.T) {
	c := NewPlain(12, 2)
	c.Text(0, 0, "title", Style{Fg: brass, Bg: lift, Attr: Bold})
	c.Text(6, 0, "dim", Style{Fg: brass, Attr: Faint})
	c.Text(0, 1, "sel", Style{Bg: brass, Attr: Reverse})
	out := c.String()
	if strings.Contains(out, "38;") || strings.Contains(out, "48;") {
		t.Fatalf("plain output contains a colour parameter: %q", out)
	}
	for _, row := range strings.Split(out, "\n") {
		stripped := stripSGR(row)
		if len([]rune(stripped)) != 12 {
			t.Errorf("plain row %q is %d columns, want 12", stripped, len([]rune(stripped)))
		}
	}
	// And bold, faint and reverse all survive.
	for _, sgr := range []string{"\x1b[1m", "\x1b[2m", "\x1b[7m"} {
		if !strings.Contains(out, sgr) {
			t.Errorf("plain output lost %q: %q", sgr, out)
		}
	}
}

func stripSGR(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); i++ {
		if s[i] == 0x1b {
			for i < len(s) && s[i] != 'm' {
				i++
			}
			continue
		}
		b.WriteByte(s[i])
	}
	return b.String()
}

func TestInvalidColoursAreNotWritten(t *testing.T) {
	c := New(2, 1, Style{})
	c.Text(0, 0, "a", Style{Fg: "5", Bg: "not-a-colour"})
	c.Text(1, 0, "b", Style{Fg: "#12"})
	if out := c.String(); strings.Contains(out, "\x1b[") {
		t.Fatalf("an unparseable colour was serialised: %q", out)
	}
}

// TestSerialiseParseRoundTrip is the property test for the pair: for random
// styled canvases, parsing the serialised string reproduces every cell.
func TestSerialiseParseRoundTrip(t *testing.T) {
	rng := rand.New(rand.NewSource(7))
	cols := []theme.Color{"", "#0d1512", "#e8b860", "#ff6b5e", "#010101"}
	glyphs := []string{"a", "Z", " ", "─", "▀", "♞︎", "·", "✓"}
	for iter := 0; iter < 200; iter++ {
		w, h := 1+rng.Intn(20), 1+rng.Intn(6)
		c := New(w, h, Style{})
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				c.cells[c.idx(x, y)] = Cell{
					Glyph: glyphs[rng.Intn(len(glyphs))],
					Style: Style{Fg: cols[rng.Intn(len(cols))], Bg: cols[rng.Intn(len(cols))], Attr: Attr(rng.Intn(8))},
				}
			}
		}
		back := FromANSI(c.String(), w, h)
		for y := 0; y < h; y++ {
			for x := 0; x < w; x++ {
				if got, want := back.At(x, y), c.At(x, y); got != want {
					t.Fatalf("iter %d cell %d,%d: parsed %+v, serialised from %+v\n%q", iter, x, y, got, want, c.String())
				}
			}
		}
	}
}

func BenchmarkStringFrame(b *testing.B) {
	c := New(120, 32, gnd)
	for y := 0; y < 32; y += 2 {
		c.Text(2, y, "A line of text in the ground ink", Style{})
		c.Text(40, y, "and some brass", Style{Fg: brass, Attr: Bold})
	}
	c.Box(Rect{1, 4, 60, 10}, light, Style{Fg: brass}, lift)
	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		_ = c.String()
	}
}

func BenchmarkNewFrame(b *testing.B) {
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		_ = New(120, 32, gnd)
	}
}
