package canvas

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

func TestNewForUsesTheThemeGround(t *testing.T) {
	th, _ := theme.ChromeByName("clubhouse")
	c := NewFor(th, 3, 2)
	if got := c.At(1, 1); got.Bg != th.Panel || got.Fg != th.Ink || c.Plain() {
		t.Fatalf("clubhouse canvas cell = %+v plain=%v, want ink on the panel", got, c.Plain())
	}
	br, _ := theme.ChromeByName("brutalist")
	p := NewFor(br, 3, 2)
	if !p.Plain() || strings.Contains(p.String(), "38;") || strings.Contains(p.String(), "48;") {
		t.Fatalf("an ASCII-only theme must give a plain canvas, got %q", p.String())
	}
}

func TestNewLikeInheritsGroundAndMode(t *testing.T) {
	c := New(4, 4, gnd)
	if got := c.NewLike(2, 2).At(0, 0); got.Style != gnd {
		t.Errorf("NewLike ground = %+v, want %+v", got.Style, gnd)
	}
	if !NewPlain(1, 1).NewLike(2, 2).Plain() {
		t.Error("NewLike dropped plain mode")
	}
}

func TestStylesFor(t *testing.T) {
	club, _ := theme.ChromeByName("clubhouse")
	s := StylesFor(club)
	if s.Dim.Fg != club.Dim || s.Dim.Attr != 0 {
		t.Errorf("a coloured theme dims by colour alone, got %+v", s.Dim)
	}
	if s.Accent.Attr != Bold || s.Accent.Fg != club.Accent {
		t.Errorf("Accent = %+v, want bold brass", s.Accent)
	}
	if s.Line.Fg != club.Line {
		t.Errorf("Line = %+v", s.Line)
	}

	br, _ := theme.ChromeByName("brutalist")
	b := StylesFor(br)
	if b.Dim.Attr&Faint == 0 || b.Faint.Attr&Faint == 0 {
		t.Error("with no colour to carry it, dim text must use the faint attribute")
	}
	if b.Selected.Attr != Reverse {
		t.Errorf("an ASCII-only selection is reverse video, got %+v", b.Selected)
	}
}
