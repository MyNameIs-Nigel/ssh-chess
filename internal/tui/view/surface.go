package view

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// surface is where a screen body draws: a canvas exactly the size of the
// body, so anything that overruns is clipped by construction, plus the screen
// position of its top-left cell so hitboxes can be registered in the terminal
// coordinates a mouse event arrives in.
//
// Draw in surface-local coordinates (0,0 is the body's top-left); register
// clickable regions with hit, which translates and clips them. A card half
// scrolled out of the body is clickable only where it is visible.
type surface struct {
	*canvas.Canvas
	ox, oy int
	reg    *hitbox.Registry
	chrome theme.ChromeTheme
	styles canvas.Styles
}

// newSurface returns a blank body-sized surface at screen position ox,oy,
// grounded in the chrome's panel colour.
func newSurface(a theme.Appearance, ox, oy, w, h int, reg *hitbox.Registry) surface {
	return surface{
		Canvas: canvas.NewFor(a.Chrome, w, h),
		ox:     ox, oy: oy, reg: reg,
		chrome: a.Chrome,
		styles: canvas.StylesFor(a.Chrome),
	}
}

// bounds is the whole surface in local coordinates.
func (s surface) bounds() canvas.Rect { return canvas.Rect{W: s.W(), H: s.H()} }

// hit registers the local rectangle r as the clickable region for id,
// translated to screen coordinates and clipped to the visible surface.
func (s surface) hit(id focus.ID, r canvas.Rect) {
	if s.reg == nil {
		return
	}
	x0, y0 := max(r.X, 0), max(r.Y, 0)
	x1, y1 := min(r.X+r.W, s.W()), min(r.Y+r.H, s.H())
	s.reg.AddRect(string(id), s.ox+x0, s.oy+y0, x1-x0, y1-y0, nil)
}

// place draws a finished surface onto the frame canvas at its screen origin.
func (s surface) placeOn(cv *canvas.Canvas) { cv.Overlay(s.Canvas, s.ox, s.oy) }
