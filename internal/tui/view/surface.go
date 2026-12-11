package view

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// surface is where a screen body draws: a window onto the frame canvas, so
// it draws in local coordinates (0,0 is the body's top-left), anything that
// overruns is clipped by construction, and nothing is copied — the body is
// painted on the frame itself.
//
// Register clickable regions with hit, which translates a local rectangle to
// the terminal coordinates a mouse event arrives in and clips it to the
// window. A card half scrolled out of the body is clickable only where it is
// visible.
type surface struct {
	*canvas.Canvas
	reg    *hitbox.Registry
	chrome theme.ChromeTheme
	styles canvas.Styles
}

// newSurface wraps win, a window onto the frame being painted, as a surface.
// Its screen origin is the window's own, so the frame canvas must be the
// screen.
func newSurface(a theme.Appearance, win *canvas.Canvas, reg *hitbox.Registry) surface {
	return surface{Canvas: win, reg: reg, chrome: a.Chrome, styles: canvas.StylesFor(a.Chrome)}
}

// bounds is the whole surface in local coordinates.
func (s surface) bounds() canvas.Rect { return canvas.Rect{W: s.W(), H: s.H()} }

// hit registers the local rectangle r as the clickable region for id,
// translated to screen coordinates and clipped to the visible surface.
func (s surface) hit(id focus.ID, r canvas.Rect) {
	if s.reg == nil {
		return
	}
	ox, oy := s.Origin()
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, s.W()), min(r.Y+r.H, s.H())
	s.reg.AddRect(string(id), ox+x0, oy+y0, x1-x0, y1-y0, nil)
}
