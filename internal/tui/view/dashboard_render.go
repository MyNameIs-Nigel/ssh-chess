package view

import (
	"fmt"
	"strings"

	"charm.land/lipgloss/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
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

// versionMeta formats "vX.Y.Z channel", matching RenderTitle's own
// formatting so the string is identical wherever it appears.
func versionMeta(version, channel string) string {
	v := version
	if v != "" {
		v = "v" + v
	}
	if channel != "" {
		v = strings.TrimSpace(v + " " + channel)
	}
	return v
}

// cardGrid lays out controls into a 1- or 2-column grid depending on w's
// band, and returns both the rendered rows and a focus.Layout in the same
// order the caller passed.
//
// Row is i/cols and Col is i%cols for every control — which is what keeps
// Tab/Shift+Tab order identical whether the grid is one column or two:
// sorting items by (Row, Col) reproduces the original index for any column
// count, so a page's reading order never changes merely because it reflowed
// (00-ux-vision, "Focus order... does not change merely because a wide
// two-column grid reflows into one column").
//
// Card height is availRows divided among the rows the grid needs, clamped
// to [3,5] — component.RenderControl already condenses a card's description
// before ever losing its title row, so shrinking cardH at the 24-row floor
// is what makes "optional descriptions condense before controls disappear"
// (00-ux-vision) fall out of existing behaviour rather than needing new
// truncation logic here.
func cardGrid(a theme.Appearance, region focus.Region, controls []component.Control, w, availRows, x0, y0 int, reg *hitbox.Registry) ([]string, focus.Layout) {
	if len(controls) == 0 {
		return nil, focus.Layout{}
	}
	cols := min(columnsFor(bandFor(w)), len(controls))
	numRows := (len(controls) + cols - 1) / cols
	cardH := max(3, min(5, availRows/max(1, numRows)))

	var out []string
	var items []focus.Item
	y := y0
	for i := 0; i < len(controls); i += cols {
		row := i / cols
		rowControls := controls[i:min(i+cols, len(controls))]
		widths := distributeWidths(w, 2, len(rowControls))

		var blocks []string
		x := x0
		for j, c := range rowControls {
			blocks = append(blocks, component.RenderControl(a.Chrome, c, widths[j], cardH))
			if reg != nil {
				reg.AddRect(string(c.ID), x, y, widths[j], cardH, nil)
			}
			items = append(items, focus.Item{ID: c.ID, Region: region, Row: row, Col: j, Disabled: c.Disabled})
			x += widths[j] + 2
		}
		joined := blocks[0]
		for _, b := range blocks[1:] {
			joined = lipgloss.JoinHorizontal(lipgloss.Top, joined, a.Chrome.Fill(2), b)
		}
		out = append(out, strings.Split(joined, "\n")...)
		y += cardH
	}
	return out, focus.Layout{Items: items}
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

// renderShell draws the four dashboard regions every Play/Games/Profile/Help
// page shares — identity header, tab strip, page body, context bar — and
// hands the caller the interior width and remaining row budget to draw its
// body into.
func renderShell(a theme.Appearance, sh ShellView, w, h int, reg *hitbox.Registry, body func(inner, rows, x0, y0 int) []string) string {
	return frame(a, "GAMBIT", w, h, func(inner, rows int) []string {
		x0, y0 := shellOrigin(w)
		out := []string{}

		handle := sh.Handle
		if handle == "" {
			handle = "UNKNOWN"
		}
		meta := versionMeta(sh.Version, sh.Channel)
		out = append(out, spread(a, a.Chrome.DimStyle().Render(meta), a.Chrome.AccentStyle().Render(handle), inner))

		tabsOut, rects := component.RenderTabs(a.Chrome, sh.Tabs, inner)
		tabRows := strings.Split(tabsOut, "\n")
		if tabsOut == "" {
			tabRows = []string{"", ""}
		}
		out = append(out, tabRows...)
		if reg != nil {
			for _, r := range rects {
				reg.AddRect(string(r.ID), x0+r.X, y0+len(out)-len(tabRows), r.W, 2, nil)
			}
		}
		out = append(out, "")

		bodyRows := max(0, rows-len(out)-1)
		out = append(out, padTo(body(inner, bodyRows, x0, y0+len(out)), bodyRows)...)

		out = padTo(out, rows-1)
		out = append(out, component.RenderKeybar(a.Chrome, sh.Hints, inner))
		return out
	})
}

// RenderPlay draws the Play tab: an optional full-width Resume card above
// the Play a Bot / Multiplayer pair.
func RenderPlay(v PlayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(inner, rows, x0, y0 int) []string {
		var out []string
		y := y0
		if v.Resume != nil {
			turn := "their move"
			if v.Resume.YourMove {
				turn = "YOUR MOVE"
			}
			body := strings.Join([]string{
				fmt.Sprintf("vs %s", v.Resume.Opponent),
				v.Resume.TimeControl,
				fmt.Sprintf("move %d", v.Resume.Move),
				FormatClock(v.Resume.ClockMs, v.Resume.Untimed, a.ASCIIOnly()),
				turn,
			}, sep(a))
			resumeH := min(4, max(3, rows))
			c := component.Control{
				ID: "content.resume", Title: "RESUME", Description: body,
				Variant: component.Primary, Meta: turn,
				Focused: v.Shell.Focus.Region == focus.RegionContent && v.Shell.Focus.Item == "content.resume",
			}
			out = append(out, strings.Split(component.RenderControl(a.Chrome, c, inner, resumeH), "\n")...)
			if r != nil {
				r.AddRect(string(c.ID), x0, y, inner, resumeH, nil)
			}
			y += resumeH
			rows -= resumeH
		}

		peers := []component.Control{v.PlayBot, v.Multi}
		grid, _ := cardGrid(a, focus.RegionContent, peers, inner, rows, x0, y, r)
		out = append(out, grid...)
		return out
	})
}

// RenderGames draws the Games tab: Archive and Watch Live as a peer pair.
func RenderGames(v GamesView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(inner, rows, x0, y0 int) []string {
		grid, _ := cardGrid(a, focus.RegionContent, []component.Control{v.Archive, v.Watch}, inner, rows, x0, y0, r)
		return grid
	})
}

// RenderProfile draws the Profile tab: identity, record/stats, then the
// three independent Appearance groups as rows of boxed pills.
func RenderProfile(v ProfileView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(inner, rows, x0, y0 int) []string {
		var out []string
		y := y0

		if v.Since != "" {
			out = append(out, a.Chrome.DimStyle().Render("playing since "+v.Since))
		}
		out = append(out, a.Chrome.InkStyle().Render(formatRecord(a, v.Record)))
		for _, s := range v.Stats {
			out = append(out, spread(a, a.Chrome.DimStyle().Render(s.Label), a.Chrome.InkStyle().Render(s.Value), inner))
		}
		out = append(out, "")
		y += len(out)

		out = append(out, a.Chrome.HeadingStyle().Render(a.Chrome.Headline("APPEARANCE")))
		y++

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
			out = append(out, a.Chrome.DimStyle().Render(g.label))
			y++
			rowOut, _ := pillRow(a, g.items, inner, x0, y, r)
			out = append(out, rowOut...)
			y += len(rowOut)
		}

		if v.RequestedSize != "" {
			note := "requested " + v.RequestedSize + " · effective " + v.EffectiveSize
			if v.SizeNote != "" {
				note += " · " + v.SizeNote
			}
			out = append(out, a.Chrome.DimStyle().Render(note))
		}
		return out
	})
}

// pillRow renders one Appearance group as a run of small boxed choices,
// wrapping onto additional rows when the terminal is too narrow for all of
// them on one — the same "pack until it doesn't fit" idea RenderTabs and
// RenderKeybar already use, just row-wrapping instead of dropping.
func pillRow(a theme.Appearance, choices []AppearanceChoice, w, x0, y0 int, reg *hitbox.Registry) ([]string, focus.Layout) {
	const pillH = 3
	var out []string
	var items []focus.Item
	var lineControls []component.Control
	var lineIDs []focus.ID
	lineW := 0
	row := 0
	x := x0

	flush := func() {
		if len(lineControls) == 0 {
			return
		}
		blocks := make([]string, len(lineControls))
		cx := x0
		for i, c := range lineControls {
			cw := pillWidth(c.Title)
			blocks[i] = component.RenderControl(a.Chrome, c, cw, pillH)
			if reg != nil {
				reg.AddRect(string(lineIDs[i]), cx, y0+len(out), cw, pillH, nil)
			}
			items = append(items, focus.Item{ID: lineIDs[i], Region: focus.RegionContent, Row: row, Col: i})
			cx += cw + 1
		}
		joined := blocks[0]
		for _, b := range blocks[1:] {
			joined = lipgloss.JoinHorizontal(lipgloss.Top, joined, a.Chrome.Fill(1), b)
		}
		out = append(out, strings.Split(joined, "\n")...)
		row++
		lineControls, lineIDs, lineW, x = nil, nil, 0, x0
	}

	for _, c := range choices {
		cw := pillWidth(c.Label)
		if lineW > 0 && lineW+1+cw > w {
			flush()
		}
		lineControls = append(lineControls, component.Control{
			ID: c.ID, Title: c.Label, Chosen: c.Chosen, Focused: c.Focused,
		})
		lineIDs = append(lineIDs, c.ID)
		lineW += cw + 1
		x += cw + 1
	}
	flush()
	return out, focus.Layout{Items: items}
}

func pillWidth(label string) int {
	return max(10, lipgloss.Width(label)+6)
}

// RenderHelp draws the Help tab: dashboard/gameplay summaries, version and
// support data, and a boxed Disconnect action.
func RenderHelp(v HelpView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return renderShell(a, v.Shell, w, h, r, func(inner, rows, x0, y0 int) []string {
		var out []string
		y := y0

		controls := make([]component.Control, 0, len(v.Sections))
		for _, s := range v.Sections {
			controls = append(controls, component.Control{
				ID:          focus.ID("help." + strings.ToLower(strings.ReplaceAll(s.Title, " ", "-"))),
				Title:       s.Title,
				Description: strings.Join(s.Lines, " "),
			})
		}
		sectionRows := max(3, rows-6)
		grid, _ := cardGrid(a, focus.RegionContent, controls, inner, sectionRows, x0, y, r)
		out = append(out, grid...)
		y += len(grid)

		if v.Offset > 0 || len(v.Sections) > 0 && totalHelpLines(v.Sections) > sectionRows {
			out = append(out, a.Chrome.DimStyle().Render(fmt.Sprintf("position %d", v.Offset)))
		}

		meta := versionMeta(v.Version, v.Channel)
		out = append(out, a.Chrome.DimStyle().Render(strings.TrimSpace("GAMBIT "+meta)))
		support := v.Support
		if support == "" {
			support = "no support destination yet — release notes will say where to find one"
		}
		out = append(out, a.Chrome.DimStyle().Render(support))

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
		dh := 3
		out = append(out, strings.Split(component.RenderControl(a.Chrome, d, inner, dh), "\n")...)
		if r != nil {
			r.AddRect(string(d.ID), x0, y0+len(out)-dh, inner, dh, nil)
		}
		return out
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
	return frame(a, "PLAY / NEW BOT GAME", w, h, func(inner, rows int) []string {
		x0, y0 := shellOrigin(w)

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

		grid, _ := cardGrid(a, focus.RegionContent, fields, inner, max(1, rows-1), x0, y0, r)
		out := padTo(grid, rows-1)
		out = append(out, hint(a, "arrows move", "left/right change", "enter choose", "esc back"))
		return out
	})
}

// RenderResult draws the redesigned game-over screen: the final board at
// redesign/06's real fit — the same ComputeBoardFit RenderGameplay derives
// for a live board, so Result never shows a board size the player could not
// have reached playing the game — plus outcome/record and boxed actions
// beside it.
//
// The side panel here only ever needs to hold RECORD and up to three action
// cards, far less demanding than a live gameplay panel's move list and both
// player cards, so — unlike RenderGameplay — Result always composes
// side-by-side; the frame's own MaxContentWidth cap keeps the panel well
// under the width a card grid would ever reflow to two columns at, so the
// three actions always read as one clear vertical list.
func RenderResult(v ResultView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	fit := ComputeBoardFit(a.Size, w, h)
	return frame(a, "GAME OVER", w, h, func(inner, rows int) []string {
		out := []string{""}
		out = append(out, centreText(a, a.Chrome.HeadingStyle().Render(a.Chrome.Headline(v.Headline)), inner))
		out = append(out, centreText(a, a.Chrome.DimStyle().Render(v.Detail), inner))
		out = append(out, "")

		g := fit.Geometry
		bw, bh := boardBlockSize(g)
		side := max(1, inner-bw-BoardGap)
		colRows := max(bh, rows-len(out)-1)

		right := []string{
			a.Chrome.DimStyle().Render("RECORD"),
			a.Chrome.InkStyle().Render(formatRecord(a, v.Record)),
			"",
		}
		actionRows := max(3, colRows-len(right))
		x0, y0 := shellOrigin(w)
		grid, _ := cardGrid(a, focus.RegionContent, v.Actions, side, actionRows, x0+bw+BoardGap, y0+len(out)+len(right), r)
		right = append(right, grid...)

		board := centreRows(RenderBoardGrid(v.Board, a, g), colRows)
		out = append(out, joinColumns(a, board, padTo(right, colRows), bw, BoardGap)...)

		out = padTo(out, rows-1)
		out = append(out, hint(a, "arrows choose", "enter select"))
		return out
	})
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
	if dw < 20 || dh < 6 {
		dw, dh = w, h
	}
	return dw, dh
}

// RenderDialog draws d as a modal composited over base — base is any already
// rendered w-by-h screen, and the dialog wins overlap per 00-ux-vision's
// "Overlays render last and therefore win overlap" rule.
//
// When reg is given, every action's complete box is registered as a hitbox
// at its true screen position — the panel's own centred origin plus the
// rect component.RenderDialog returned — so a click on a dialog action
// resolves exactly like Enter on it (00-ux-vision, "Every visible action
// also has a full-control mouse target"). Unlike every other Render*
// function's reg parameter, this one deliberately does *not* clear the
// registry first: base is already fully rendered and its own hitboxes are
// already registered, and the doc requires dialog controls to be registered
// *after* them so the dialog wins on overlap — clearing here would erase the
// base screen's hitboxes out from under it.
func RenderDialog(v DialogView, base string, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	dw, dh := dialogSize(v, w, h)
	d := component.Dialog{Title: v.Title, Body: v.Body, Variant: v.Variant, Actions: v.Actions, Columns: v.Columns}
	rendered, rects := component.RenderDialog(a.Chrome, d, dw, dh)
	panel := a.Chrome.Fold(rendered)

	if len(reg) > 0 && reg[0] != nil {
		x0 := max(0, (w-dw)/2)
		y0 := max(0, (h-dh)/2)
		for _, rect := range rects {
			reg[0].AddRect(string(rect.ID), x0+rect.X, y0+rect.Y, rect.W, rect.H, nil)
		}
	}
	return compositeCentered(base, panel, w, h)
}

// compositeCentered splices overlay, centred, on top of base — both already
// exactly w columns by h rows. It uses ansi.Cut rather than plain string
// slicing so an ANSI escape spanning the splice point is never broken.
func compositeCentered(base, overlay string, w, h int) string {
	baseLines := strings.Split(base, "\n")
	overlayLines := strings.Split(overlay, "\n")
	if len(overlayLines) == 0 {
		return base
	}
	ow := lipgloss.Width(overlayLines[0])
	oh := len(overlayLines)
	x := max(0, (w-ow)/2)
	y := max(0, (h-oh)/2)

	out := make([]string, len(baseLines))
	copy(out, baseLines)
	for i := 0; i < oh && y+i < len(out); i++ {
		line := out[y+i]
		left := cutSafe(line, 0, x)
		right := cutSafe(line, x+ow, w)
		out[y+i] = left + overlayLines[i] + right
	}
	return strings.Join(out, "\n")
}

// cutSafe is ansi.Cut with clamping — right below left, or either past the
// line's own width, returns "" instead of ansi.Cut's own edge-case panics.
func cutSafe(s string, left, right int) string {
	if right <= left {
		return ""
	}
	w := lipgloss.Width(s)
	if left >= w {
		return ""
	}
	return ansi.Cut(s, left, min(right, w))
}
