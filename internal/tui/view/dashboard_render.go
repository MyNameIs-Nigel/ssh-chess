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

// RenderSetup draws the match setup flow: opponent, time control and colour
// as groups of boxed choices, a plain-language summary, and Start.
func RenderSetup(v SetupView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return frame(a, "SETUP", w, h, func(inner, rows int) []string {
		x0, y0 := shellOrigin(w)
		var out []string
		y := y0

		groups := []struct {
			label string
			items []SetupChoice
		}{
			{"OPPONENT", v.Opponent}, {"TIME CONTROL", v.TimeControl}, {"COLOUR", v.Colour},
		}
		for _, g := range groups {
			if len(g.items) == 0 {
				continue
			}
			out = append(out, a.Chrome.DimStyle().Render(g.label))
			y++
			choices := make([]AppearanceChoice, len(g.items))
			for i, it := range g.items {
				choices[i] = AppearanceChoice{ID: it.ID, Label: it.Title, Chosen: it.Chosen, Focused: it.Focused}
			}
			rowOut, _ := pillRow(a, choices, inner, x0, y, r)
			out = append(out, rowOut...)
			y += len(rowOut)
			out = append(out, "")
			y++
		}

		if v.Summary != "" {
			out = append(out, a.Chrome.InkStyle().Render(v.Summary))
			y++
			out = append(out, "")
			y++
		}

		start := v.Start
		if start.ID == "" {
			start.ID = "setup.start"
		}
		if start.Title == "" {
			start.Title = "START"
		}
		if start.Variant == component.Ordinary {
			start.Variant = component.Primary
		}
		sh := 3
		out = append(out, strings.Split(component.RenderControl(a.Chrome, start, inner, sh), "\n")...)
		if r != nil {
			r.AddRect(string(start.ID), x0, y, inner, sh, nil)
		}

		out = padTo(out, rows-1)
		out = append(out, hint(a, "arrows choose", "enter start", "esc back"))
		return out
	})
}

// RenderResult draws the redesigned game-over screen: the final board,
// outcome/record, and boxed actions.
func RenderResult(v ResultView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	r := optionalRegistry(reg)
	return frame(a, "GAME OVER", w, h, func(inner, rows int) []string {
		side := max(1, inner-BoardWidth-BoardGap)
		out := []string{""}
		out = append(out, centreText(a, a.Chrome.HeadingStyle().Render(a.Chrome.Headline(v.Headline)), inner))
		out = append(out, centreText(a, a.Chrome.DimStyle().Render(v.Detail), inner))
		out = append(out, "")

		colRows := max(BoardHeight, rows-len(out)-1)

		right := []string{
			a.Chrome.DimStyle().Render("RECORD"),
			a.Chrome.InkStyle().Render(formatRecord(a, v.Record)),
			"",
		}
		actionRows := max(0, colRows-len(right))
		x0, y0 := shellOrigin(w)
		grid, _ := cardGrid(a, focus.RegionContent, v.Actions, side, actionRows, x0+BoardWidth+BoardGap, y0+len(out)+len(right), r)
		right = append(right, grid...)

		board := padTo(boardBlock(v.Board, a), colRows)
		out = append(out, joinColumns(a, board, padTo(right, colRows), BoardWidth, BoardGap)...)

		out = padTo(out, rows-1)
		out = append(out, hint(a, "arrows choose", "enter select"))
		return out
	})
}

// RenderDialog draws d as a modal composited over base — base is any already
// rendered w-by-h screen, and the dialog wins overlap per 00-ux-vision's
// "Overlays render last and therefore win overlap" rule.
func RenderDialog(v DialogView, base string, a theme.Appearance, w, h int) string {
	dw := min(w-4, 60)
	dh := min(h-4, 12)
	if dw < 20 || dh < 6 {
		dw, dh = w, h
	}
	d := component.Dialog{Title: v.Title, Body: v.Body, Variant: v.Variant, Actions: v.Actions}
	panel := a.Chrome.Fold(component.RenderDialog(a.Chrome, d, dw, dh))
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
