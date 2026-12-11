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

// shellOrigin is the top-left of a dashboard page's interior, given the
// terminal width — the same centring-pad-plus-border arithmetic boardOrigin
// uses, kept beside renderShell for the same reason: the two cannot drift
// apart without a test noticing.
func shellOrigin(w int) (x, y int) {
	cw := contentWidth(w)
	pad := 0
	if cw < w {
		pad = (w - cw) / 2
	}
	return pad + 1, 1
}

// shellChromeRows is what the shell takes above a page's body: the identity
// row, the two-row tab strip and a blank row. One more row at the foot holds
// the key bar.
const shellChromeRows = 4

// renderShell draws the four dashboard regions every Play/Games/Profile/Help
// page shares — identity header, tab strip, page body, context bar — and
// hands the caller a surface for the body.
func renderShell(a theme.Appearance, sh ShellView, w, h int, reg *hitbox.Registry, body func(s surface)) string {
	return paintFrame(a, "GAMBIT", w, h, func(cv *canvas.Canvas, in canvas.Rect) {
		st := canvas.StylesFor(a.Chrome)

		handle := sh.Handle
		if handle == "" {
			handle = "UNKNOWN"
		}
		handle = ansi.Truncate(handle, in.W, a.Chrome.Ellipsis())
		cv.TextRight(in.X+in.W, in.Y, handle, st.Accent)
		// The version yields to the handle on a narrow terminal.
		if meta := versionMeta(sh.Version); canvas.Width(meta)+1+canvas.Width(handle) <= in.W {
			cv.Text(in.X, in.Y, meta, st.Dim)
		}

		tabsOut, rects := component.RenderTabs(a.Chrome, sh.Tabs, in.W)
		cv.PasteANSI(in.X, in.Y+1, tabsOut)
		if reg != nil {
			for _, r := range rects {
				reg.AddRect(string(r.ID), in.X+r.X, in.Y+1, r.W, 2, nil)
			}
		}

		bodyRect := canvas.Rect{X: in.X, Y: in.Y + shellChromeRows, W: in.W, H: max(0, in.H-shellChromeRows-1)}
		body(newSurface(a, cv.Window(bodyRect), reg))

		cv.PasteANSI(in.X, in.Y+in.H-1, component.RenderKeybar(a.Chrome, sh.Hints, in.W))
	})
}

// RenderPlay draws the Play tab: an optional full-width Resume card above
// the Play a Bot / Multiplayer pair.
func RenderPlay(v PlayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(s surface) {
		y, rows := 0, s.H()
		if v.Resume != nil {
			turn := "their move"
			if v.Resume.YourMove {
				turn = "YOUR MOVE"
			}
			desc := strings.Join([]string{
				fmt.Sprintf("vs %s", v.Resume.Opponent),
				v.Resume.TimeControl,
				fmt.Sprintf("move %d", v.Resume.Move),
				FormatClock(v.Resume.ClockMs, v.Resume.Untimed, a.ASCIIOnly()),
			}, sep(a))
			resumeH := min(4, max(3, rows))
			c := component.Control{
				ID: "content.resume", Title: "RESUME", Description: desc,
				Variant: component.Primary, Meta: turn,
				Focused: v.Shell.Focus.Region == focus.RegionContent && v.Shell.Focus.Item == "content.resume",
			}
			card := canvas.Rect{Y: y, W: s.W(), H: resumeH}
			component.DrawControl(s.Canvas, a.Chrome, c, card)
			s.hit(c.ID, card)
			y += resumeH
			rows -= resumeH
		}

		cardGrid(s, []component.Control{v.PlayBot, v.Multi}, canvas.Rect{Y: y, W: s.W(), H: rows})
	})
}

// RenderGames draws the Games tab: Archive and Watch Live as a peer pair.
func RenderGames(v GamesView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(s surface) {
		cardGrid(s, []component.Control{v.Archive, v.Watch}, s.bounds())
	})
}

// RenderProfile draws the Profile tab: identity, record/stats, then the
// three independent Appearance groups as rows of boxed pills.
func RenderProfile(v ProfileView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(s surface) {
		y := 0
		text := func(str string, st canvas.Style) {
			s.Text(0, y, ansi.Truncate(str, s.W(), a.Chrome.Ellipsis()), st)
			y++
		}

		if v.Since != "" {
			text("playing since "+v.Since, s.styles.Dim)
		}
		text(formatRecord(a, v.Record), s.styles.Ink)
		for _, st := range v.Stats {
			s.Text(0, y, st.Label, s.styles.Dim)
			s.TextRight(s.W(), y, st.Value, s.styles.Ink)
			y++
		}
		y++

		text(a.Chrome.Headline("APPEARANCE"), s.styles.Heading)

		groups := []struct {
			label string
			items []AppearanceChoice
		}{
			{"CHROME", v.Chrome}, {"BOARD", v.Board}, {"SIZE", v.Size},
		}
		for _, g := range groups {
			if len(g.items) == 0 {
				continue
			}
			text(g.label, s.styles.Dim)
			y += pillRow(s, g.items, canvas.Rect{Y: y, W: s.W(), H: max(0, s.H()-y)})
		}

		if v.RequestedSize != "" {
			note := "requested " + v.RequestedSize + " · effective " + v.EffectiveSize
			if v.SizeNote != "" {
				note += " · " + v.SizeNote
			}
			text(note, s.styles.Dim)
		}
	})
}

// pillRow draws one Appearance group as a run of small boxed choices,
// wrapping onto additional rows when the terminal is too narrow for all of
// them on one — the same "pack until it doesn't fit" idea RenderTabs and
// RenderKeybar already use, just row-wrapping instead of dropping. It returns
// the height it used.
func pillRow(s surface, choices []AppearanceChoice, r canvas.Rect) int {
	const pillH = 3
	x, y := r.X, r.Y
	for _, c := range choices {
		pw := pillWidth(c.Label)
		if x > r.X && x+pw > r.X+r.W {
			x, y = r.X, y+pillH
		}
		pill := canvas.Rect{X: x, Y: y, W: pw, H: pillH}
		component.DrawControl(s.Canvas, s.chrome, component.Control{
			ID: c.ID, Title: c.Label, Chosen: c.Chosen, Focused: c.Focused,
		}, pill)
		s.hit(c.ID, pill)
		x += pw + 1
	}
	return y + pillH - r.Y
}

// pillWidth is a pill's width: border, padding, the two-cell marker slot, the
// label, a gap and the tick. Wide enough that no state can crowd the label.
func pillWidth(label string) int {
	return max(10, canvas.Width(label)+8)
}

// RenderHelp draws the Help tab: dashboard/gameplay summaries, version and
// support data, and a boxed Disconnect action.
func RenderHelp(v HelpView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(s surface) {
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
			s.Text(0, y, ansi.Truncate(str, s.W(), a.Chrome.Ellipsis()), s.styles.Dim)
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
		component.DrawControl(s.Canvas, a.Chrome, d, card)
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

// setupFieldDefaults fills in a field control's id/title when the caller
// left them zero-valued, so RenderSetup's totality test (a bare SetupView{})
// still produces distinct, clickable boxes rather than four empty rectangles
// sharing the empty-string id.
func setupFieldDefaults(c component.Control, id focus.ID, title string) component.Control {
	if c.ID == "" {
		c.ID = id
	}
	if c.Title == "" {
		c.Title = title
	}
	return c
}

// RenderSetup draws the match setup flow: four boxed summary fields —
// Opponent, Time, Colour and Start — each showing its current value and a
// plain-language description. At Comfortable width and above the four form
// a two-column grid (Opponent/Time, Colour/Start); at Compact they stack in
// the same reading order, per 00-ux-vision's "focus order... does not
// change merely because a wide two-column grid reflows into one column."
func RenderSetup(v SetupView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return paintFrame(a, "PLAY / NEW BOT GAME", w, h, func(cv *canvas.Canvas, in canvas.Rect) {
		s := newSurface(a, cv.Window(in), r)

		start := setupFieldDefaults(v.Start, "setup.start", "START")
		if start.Variant == component.Ordinary {
			start.Variant = component.Primary
		}
		fields := []component.Control{
			setupFieldDefaults(v.Opponent, "setup.opponent", "OPPONENT"),
			setupFieldDefaults(v.TimeControl, "setup.time", "TIME"),
			setupFieldDefaults(v.Colour, "setup.colour", "COLOUR"),
			start,
		}

		cardGrid(s, fields, canvas.Rect{W: s.W(), H: max(1, s.H()-1)})
		s.Text(0, s.H()-1, hint(a, "arrows move", "left/right change", "enter choose", "esc back"), s.styles.Dim)
	})
}

// RenderResult draws the redesigned game-over screen: the final board plus
// outcome, record and boxed actions beside it.
//
// The side panel here only ever needs to hold RECORD and up to three action
// cards, far less demanding than a live gameplay panel's move list and both
// player plates, so — unlike RenderGameplay — Result always composes
// side-by-side; the frame's own MaxContentWidth cap keeps the panel well
// under the width a card grid would ever reflow to two columns at, so the
// three actions always read as one clear vertical list.
func RenderResult(v ResultView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return paintFrame(a, "GAME OVER", w, h, func(cv *canvas.Canvas, in canvas.Rect) {
		s := newSurface(a, cv.Window(in), r)

		s.TextCentred(0, 1, s.W(), a.Chrome.Headline(v.Headline), s.styles.Heading)
		s.TextCentred(0, 2, s.W(), v.Detail, s.styles.Dim)
		top := 4

		// The board is the largest the preference allows that fits beside the
		// actions in the rows left under the headline, with a row for the hint.
		colRows := max(1, s.H()-top-1)
		g := resultGeometry(a, s.W(), colRows)
		bw, bh := boardBlockSize(g)
		side := max(1, s.W()-bw-BoardGap)
		drawBoard(s.Canvas, 0, top+max(0, colRows-bh)/2, v.Board, a, g)

		rx := bw + BoardGap
		s.Text(rx, top, "RECORD", s.styles.Dim)
		s.Text(rx, top+1, ansi.Truncate(formatRecord(a, v.Record), side, a.Chrome.Ellipsis()), s.styles.Ink)
		const recordRows = 3
		actionRows := max(3, colRows-recordRows)
		cardGrid(s, v.Actions, canvas.Rect{X: rx, Y: top + recordRows, W: side, H: actionRows})

		s.Text(0, s.H()-1, hint(a, "arrows choose", "enter select"), s.styles.Dim)
	})
}

// resultGeometry is the board size the result screen shows: the first the
// preference allows whose whole block fits beside a panel of the minimum width
// and inside rows. A result board that does not fit is clipped, which loses
// the file legend first, so this never picks one.
func resultGeometry(a theme.Appearance, w, rows int) BoardGeometry {
	grid := a.SquareStyle() == theme.SquareBracketed
	cands := candidateGeometries(a.Size, grid)
	for _, g := range cands {
		bw, bh := boardBlockSize(g)
		if bw+BoardGap+gameplaySidePanelMinWidth <= w && bh <= rows {
			return g
		}
	}
	return CompactBoardGeometry().framed(grid)
}

// dialogSize picks a modal's panel size. A grid dialog (Columns > 1, the
// setup choosers) is sized to fit every row of actions rather than the
// fixed 12-row cap an ordinary confirmation uses, since six opponent levels
// at two columns need three full rows plus their description text.
func dialogSize(v DialogView, w, h int) (dw, dh int) {
	dw = min(w-4, 60)
	dh = min(h-4, 12)
	if v.Columns > 1 && len(v.Actions) > 0 {
		cols := min(v.Columns, len(v.Actions))
		rowsN := (len(v.Actions) + cols - 1) / cols
		bodyRows := 0
		if v.Body != "" {
			bodyRows = 2
		}
		dw = min(w-4, 84)
		dh = min(h-2, rowsN*4+bodyRows+2)
	}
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
	if panel.Plain() || a.SquareStyle() != theme.SquareTinted {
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
			sprite.Square{Bg: bg, Piece: sprite.Piece(pieces[i]), Letters: true}, spriteLook(a))
	}
}

// RenderDialog draws d as a modal composited over base — base is any already
// rendered w-by-h screen, and the dialog wins overlap per 00-ux-vision's
// "Overlays render last and therefore win overlap" rule.
//
// base is read back into a canvas and the dialog, drawn on a canvas of its
// own, is overlaid whole: no cell of the dialog is ever a splice of the two.
//
// When reg is given, every action's complete box is registered as a hitbox
// at its true screen position — the panel's own centred origin plus the
// rect component.DialogCanvas returned — so a click on a dialog action
// resolves exactly like Enter on it (00-ux-vision, "Every visible action
// also has a full-control mouse target"). Unlike every other Render*
// function's reg parameter, this one deliberately does *not* clear the
// registry first: base is already fully rendered and its own hitboxes are
// already registered, and the doc requires dialog controls to be registered
// *after* them so the dialog wins on overlap — clearing here would erase the
// base screen's hitboxes out from under it.
func RenderDialog(v DialogView, base string, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	dw, dh := dialogSize(v, w, h)
	d := component.Dialog{Title: v.Title, Body: v.Body, Variant: v.Variant, Actions: v.Actions,
		Columns: v.Columns, ActionHeight: v.ActionHeight}
	panel, rects := component.DialogCanvas(a.Chrome, d, dw, dh)
	drawDialogPieces(panel, a, v.Pieces, rects)
	x0 := max(0, (w-dw)/2)
	y0 := max(0, (h-dh)/2)

	if len(reg) > 0 && reg[0] != nil {
		for _, rect := range rects {
			reg[0].AddRect(string(rect.ID), x0+rect.X, y0+rect.Y, rect.W, rect.H, nil)
		}
	}

	cv := newScreen(a, w, h)
	cv.PasteANSI(0, 0, base)
	cv.Overlay(panel, x0, y0)
	return a.Fold(cv.String())
}
