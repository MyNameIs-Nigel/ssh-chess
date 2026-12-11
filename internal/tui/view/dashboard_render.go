package view

import (
	"fmt"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// band is a responsive width band, per 00-ux-vision's "Responsive layout
// contract": Compact one-column, Comfortable two-column, Wide capped and
// centred. Wide reuses frame()'s existing MaxContentWidth cap and centring,
// so it is not a distinct branch below — only Compact and Comfortable ever
// change how a card grid is built.
type band uint8

const (
	bandCompact band = iota
	bandComfortable
	bandWide
)

// bandFor resolves the band a content width falls into.
func bandFor(w int) band {
	switch {
	case w >= 120:
		return bandWide
	case w >= 96:
		return bandComfortable
	default:
		return bandCompact
	}
}

// columnsFor is how many columns a page with peer actions uses at a band —
// one below Comfortable, two at or above it.
func columnsFor(b band) int {
	if b == bandCompact {
		return 1
	}
	return 2
}

// distributeWidths splits w into n column widths separated by gap columns,
// summing to exactly w so a caller never has to patch a rounding gap onto
// the last column by hand.
func distributeWidths(w, gap, n int) []int {
	if n <= 0 {
		return nil
	}
	avail := max(0, w-gap*(n-1))
	base := avail / n
	rem := avail - base*n
	out := make([]int, n)
	for i := range out {
		out[i] = base
		if i < rem {
			out[i]++
		}
	}
	return out
}

// versionMeta formats "vX.Y.Z", matching RenderTitle's own
// formatting so the string is identical wherever it appears.
func versionMeta(version string) string {
	v := version
	if v != "" {
		v = "v" + v
	}
	return v
}

// cardGrid draws controls into a 1- or 2-column grid on s, depending on the
// width's band, and returns the height it used.
//
// Row is i/cols and Col is i%cols for every control — which is what keeps
// Tab/Shift+Tab order identical whether the grid is one column or two:
// sorting items by (Row, Col) reproduces the original index for any column
// count, so a page's reading order never changes merely because it reflowed
// (00-ux-vision, "Focus order... does not change merely because a wide
// two-column grid reflows into one column").
//
// Card height is availRows divided among the rows the grid needs, clamped
// to [3,5] — component.DrawControl already condenses a card's description
// before ever losing its title row, so shrinking cardH at the 24-row floor
// is what makes "optional descriptions condense before controls disappear"
// (00-ux-vision) fall out of existing behaviour rather than needing new
// truncation logic here.
//
// Cards are drawn straight onto the canvas, so the gap between them is
// simply the ground: there is no string to forget to paint.
func cardGrid(s surface, controls []component.Control, r canvas.Rect) int {
	if len(controls) == 0 {
		return 0
	}
	cols := min(columnsFor(bandFor(r.W)), len(controls))
	numRows := (len(controls) + cols - 1) / cols
	cardH := max(3, min(5, r.H/max(1, numRows)))

	y := r.Y
	for i := 0; i < len(controls); i += cols {
		rowControls := controls[i:min(i+cols, len(controls))]
		widths := distributeWidths(r.W, 2, len(rowControls))
		x := r.X
		for j, c := range rowControls {
			card := canvas.Rect{X: x, Y: y, W: widths[j], H: cardH}
			component.DrawControl(s.Canvas, s.chrome, c, card)
			s.hit(c.ID, card)
			x += widths[j] + 2
		}
		y += cardH
	}
	return y - r.Y
}

// RenderGames is PaintGames as the string a terminal is sent.
func RenderGames(v GamesView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintGames(v, a, w, h, reg...).String()
}

// PaintGames paints the Games tab: Archive and Watch Live as a peer pair.
func PaintGames(v GamesView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	return paintShell(a, v.Shell, w, h, r, func(s surface) {
		cardGrid(s, []component.Control{v.Archive, v.Watch}, s.bounds())
	})
}

// RenderHelp is PaintHelp as the string a terminal is sent.
func RenderHelp(v HelpView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintHelp(v, a, w, h, reg...).String()
}

// PaintHelp paints the Help tab: dashboard/gameplay summaries, version and
// support data, and a boxed Disconnect action.
func PaintHelp(v HelpView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	return paintShell(a, v.Shell, w, h, r, func(s surface) {
		controls := make([]component.Control, 0, len(v.Sections))
		for _, sec := range v.Sections {
			controls = append(controls, component.Control{
				ID:          focus.ID("help." + strings.ToLower(strings.ReplaceAll(sec.Title, " ", "-"))),
				Title:       sec.Title,
				Description: strings.Join(sec.Lines, " "),
			})
		}
		sectionRows := max(3, s.H()-6)
		y := cardGrid(s, controls, canvas.Rect{W: s.W(), H: sectionRows})

		line := func(str string) {
			s.Text(0, y, ansi.Truncate(str, s.W(), a.Look.Ellipsis()), s.styles.Dim)
			y++
		}
		if v.Offset > 0 || len(v.Sections) > 0 && totalHelpLines(v.Sections) > sectionRows {
			line(fmt.Sprintf("position %d", v.Offset))
		}

		line(strings.TrimSpace("GAMBIT " + versionMeta(v.Version)))
		support := v.Support
		if support == "" {
			support = "no support destination yet — release notes will say where to find one"
		}
		line(support)

		d := v.Disconnect
		if d.ID == "" {
			d.ID = "footer.disconnect"
		}
		if d.Title == "" {
			d.Title = "DISCONNECT"
		}
		if d.Variant == component.Ordinary {
			d.Variant = component.Danger
		}
		card := canvas.Rect{Y: y, W: s.W(), H: 3}
		component.DrawControl(s.Canvas, a.Look, d, card)
		s.hit(d.ID, card)
	})
}

func totalHelpLines(sections []HelpSection) int {
	n := 0
	for _, s := range sections {
		n += 1 + len(s.Lines)
	}
	return n
}

// dialogSize picks a modal's panel size: 60 columns by up to 12 rows, or what a
// dialog with tall (pictured) actions needs.
func dialogSize(v DialogView, w, h int) (dw, dh int) {
	dw = min(w-4, 60)
	dh = min(h-4, 12)
	if v.ActionHeight > 3 && len(v.Actions) > 0 {
		// A chooser with pictures hugs its content: the borders, the body, a row
		// of air and the tall actions, rather than a fixed 12 rows with a gap.
		lines := max(1, (ansi.StringWidth(v.Body)+dw-5)/max(1, dw-4))
		dh = min(h-4, 2+lines+1+v.ActionHeight)
	}
	if dw < 20 || dh < 6 {
		dw, dh = w, h
	}
	return dw, dh
}

// drawDialogPieces draws each action's man in the middle of its card, under the
// title: a king-token square in the board's colours, the same sprite the board
// draws. It draws only where the card has the room and the board has pixels to
// offer; otherwise the card is its title alone, which is always enough.
func drawDialogPieces(panel *canvas.Canvas, a theme.Appearance, pieces []Piece, rects []component.DialogActionRect) {
	if panel.Plain() {
		return
	}
	for i, r := range rects {
		if i >= len(pieces) || pieces[i].IsEmpty() || r.H < PromotionActionHeight || r.W < sprite.Width+2 {
			continue
		}
		bg := a.Board.LightSquare
		if pieces[i].Color() == White {
			bg = a.Board.DarkSquare
		}
		sprite.Draw(panel, r.X+(r.W-sprite.Width)/2, r.Y+2,
			sprite.Square{Bg: bg, Piece: sprite.Piece(pieces[i]), Letters: a.Labels}, spriteLook(a))
	}
}
