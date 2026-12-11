package canvas

import "github.com/mynameis-nigel/ssh-chess/internal/tui/theme"

// NewFor returns a w-by-h canvas whose ground is the theme's panel colour and
// ink: the surface every component draws onto. An ASCII-only theme gets a
// plain canvas, so the same drawing code yields the colourless frame.
func NewFor(t theme.ChromeTheme, w, h int) *Canvas {
	if t.ASCIIOnly {
		return NewPlain(w, h)
	}
	return New(w, h, Style{Fg: t.Ink, Bg: t.Panel})
}

// Styles are a theme's text styles, resolved once so drawing code names a
// role instead of repeating a token and its attributes.
//
// Dim and Faint add the faint attribute only when the theme has no colour of
// its own to express them, so they still read as secondary in plain mode.
type Styles struct {
	Ink, Subtle, Dim, Faint Style
	Accent, AccentDim       Style
	Heading                 Style
	Good, Warn, Danger      Style
	// Line styles borders and rules; Selected is the current menu row.
	Line, Selected Style
}

// StylesFor resolves t's tokens into Styles.
func StylesFor(t theme.ChromeTheme) Styles {
	dim := func(c theme.Color) Style {
		st := Style{Fg: c}
		if t.ASCIIOnly || c == "" {
			st.Attr = Faint
		}
		return st
	}
	sel := Style{Fg: t.Selected, Attr: Bold}
	if t.ASCIIOnly {
		sel = Style{Attr: Reverse}
	}
	return Styles{
		Ink:       Style{Fg: t.Ink},
		Subtle:    Style{Fg: t.Subtle},
		Dim:       dim(t.Dim),
		Faint:     dim(t.Faint),
		Accent:    Style{Fg: t.Accent, Attr: Bold},
		AccentDim: Style{Fg: t.AccentDim},
		Heading:   Style{Fg: t.Accent, Attr: Bold},
		Good:      Style{Fg: t.Good},
		Warn:      Style{Fg: t.Warn},
		Danger:    Style{Fg: t.Danger, Attr: Bold},
		Line:      Style{Fg: t.Line},
		Selected:  sel,
	}
}
