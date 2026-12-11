package view

import (
	"strconv"
	"strings"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/hitbox"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// SetupView is the new-game page: one screen with the opponent, the time
// control and the side to play, a plain sentence saying what they add up to, and
// the one button that starts the game. Every choice is shown at once and every
// one is a target, so there is nothing to open.
type SetupView struct {
	Shell ShellView
	// Opponents are the bots, weakest first; the strength pips count along them.
	Opponents []OpponentChoice
	Times     []TimeChoice
	Colours   []ColourChoice
	Summary   SetupSummary
	// Start is the button: its id, its label, and Disabled while a game is being
	// created or there is nothing to start.
	Start component.Control
}

// OpponentChoice is one bot on the ladder.
type OpponentChoice struct {
	ID focus.ID
	// Piece is the persona, the piece that stands for the bot. Name is the bot's
	// name ("BISHOP"); Level and LevelName its strength ("3", "normal").
	Piece     PieceType
	Name      string
	Level     int
	LevelName string
	Blurb     string
	Chosen    bool
}

// TimeChoice is one time control: Value ("3+2") over Kind ("blitz"). An untimed
// preset has no Value, which is drawn as an infinity sign.
type TimeChoice struct {
	ID          focus.ID
	Value, Kind string
	Chosen      bool
}

// Side is which colour a ColourChoice plays.
type Side uint8

// The three choices of side.
const (
	SideWhite Side = iota
	SideBlack
	SideRandom
)

// ColourChoice is one of the sides on offer.
type ColourChoice struct {
	ID     focus.ID
	Label  string
	Side   Side
	Chosen bool
}

// SetupSummary is what the choices come to: a sentence, and a second line with
// the clock's length and anything the player should know.
type SetupSummary struct {
	Line, Detail string
}

// The setup page's fixed geometry, in cells.
const (
	setupRightW    = 54 // five chips of ten and the gaps between them
	setupLeftMax   = 62
	setupColGap    = 3
	setupChipW     = 10
	setupColourW   = 17
	setupCardH     = 5 // an opponent card
	setupChipH     = 4
	setupColourH   = 5
	setupStartH    = 3
	setupLabelRows = 1
	setupTwoColCW  = 100 // the narrowest content column that has two columns
	setupTightMax  = 96  // the stacked page does not stretch past this
)

// setupRects is where every part of the setup page sits.
type setupRects struct {
	Roomy bool // two columns of cards, or the stacked one-line page
	Title canvas.Rect
	// Labels, drawn in the same order as the sections.
	OppLabel, TimeLabel, ColourLabel, SummaryLabel canvas.Rect
	Opp, Time, Colour                              []canvas.Rect
	Summary                                        canvas.Rect
	Start                                          canvas.Rect
}

// setupNeedRows is how many rows the roomy page needs for n opponents: the title
// and a row of air under it, then the taller of the two columns.
func setupNeedRows(n int) int {
	left := setupLabelRows + n*setupCardH
	right := setupLabelRows + setupChipH + 1 + setupLabelRows + setupColourH + 1 + setupLabelRows + 2 + 1 + setupStartH
	return 1 + 2 + max(left, right)
}

// layoutSetup measures the page. It is the roomy two-column page when the column
// is wide enough and the page tall enough for it and there is colour to draw its
// cards with; otherwise the stacked page of one-line choices, which fits the 80x24
// floor and is all plain mode has to say (stacked boxes would be doubled rules).
func layoutSetup(r shellRects, v SetupView, plain bool) setupRects {
	n, nt, nc := len(v.Opponents), len(v.Times), len(v.Colours)
	page := r.Page
	if !plain && r.CW >= setupTwoColCW && page.H >= setupNeedRows(n) {
		return layoutSetupRoomy(r, n, nt, nc)
	}
	return layoutSetupTight(r, n, nt, nc, v)
}

func layoutSetupRoomy(r shellRects, n, nt, nc int) setupRects {
	page := r.Page
	leftW := min(setupLeftMax, r.CW-2*shellMargin-setupColGap-setupRightW-1)
	x := r.X0 + (r.CW-(leftW+setupColGap+setupRightW))/2
	rx := x + leftW + setupColGap

	sr := setupRects{Roomy: true}
	y := page.Y + 1
	sr.Title = canvas.Rect{X: x, Y: y, W: leftW + setupColGap + setupRightW, H: 1}
	top := y + 2 // the labels

	sr.OppLabel = canvas.Rect{X: x, Y: top, W: leftW, H: 1}
	for i := 0; i < n; i++ {
		sr.Opp = append(sr.Opp, canvas.Rect{X: x, Y: top + 1 + i*setupCardH, W: leftW, H: setupCardH})
	}

	sr.TimeLabel = canvas.Rect{X: rx, Y: top, W: setupRightW, H: 1}
	chipW := setupChipW
	if nt > 0 && nt*(chipW+1)-1 > setupRightW {
		chipW = max(8, (setupRightW-(nt-1))/nt)
	}
	for i := 0; i < nt; i++ {
		sr.Time = append(sr.Time, canvas.Rect{X: rx + i*(chipW+1), Y: top + 1, W: chipW, H: setupChipH})
	}
	y = top + 1 + setupChipH + 1
	sr.ColourLabel = canvas.Rect{X: rx, Y: y, W: setupRightW, H: 1}
	cw := setupColourW
	if nc > 0 && nc*(cw+1)-1 > setupRightW {
		cw = max(12, (setupRightW-(nc-1))/nc)
	}
	for i := 0; i < nc; i++ {
		sr.Colour = append(sr.Colour, canvas.Rect{X: rx + i*(cw+1), Y: y + 1, W: cw, H: setupColourH})
	}
	y += 1 + setupColourH + 1
	sr.SummaryLabel = canvas.Rect{X: rx, Y: y, W: setupRightW, H: 1}
	sr.Summary = canvas.Rect{X: rx, Y: y + 1, W: setupRightW, H: 2}
	y += 1 + 2 + 1
	sr.Start = canvas.Rect{X: rx, Y: y, W: setupRightW, H: setupStartH}
	return sr
}

// layoutSetupTight is the page of one-line choices: the title, then each group
// under its label, stacked in one column. Rows left over go back as air, where
// the page most needs it: after the ladder, between the two groups of chips,
// before the summary, before the button, under the title, above it; and then the
// button grows to three rows.
func layoutSetupTight(r shellRects, n, nt, nc int, v SetupView) setupRects {
	page := r.Page
	w := min(page.W-2*shellMargin, setupTightMax)
	x := r.X0 + (r.CW-w)/2

	// What the page must have: the title, the labels and one row for each choice
	// group, two summary lines and a one-row button.
	need := 1 + (1 + n) + (1 + 1) + (1 + 1) + 2 + 1
	slack := max(0, page.H-need)
	const (
		airLadder = iota
		airGroups
		airSummary
		airStart
		airTitle
		airTop
		airSlots
	)
	var air [airSlots]int
	for i := 0; i < airSlots && slack > 0; i++ {
		air[i] = 1
		slack--
	}

	sr := setupRects{}
	y := page.Y + air[airTop]
	sr.Title = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y += 1 + air[airTitle]
	sr.OppLabel = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y++
	for i := 0; i < n; i++ {
		sr.Opp = append(sr.Opp, canvas.Rect{X: x, Y: y, W: w, H: 1})
		y++
	}
	y += air[airLadder]
	sr.TimeLabel = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y++
	sr.Time = tightRow(x, y, w, nt, func(i int) int { return tightTimeWidth(v.Times[i]) })
	y += 1 + air[airGroups]
	sr.ColourLabel = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y++
	sr.Colour = tightRow(x, y, w, nc, func(i int) int { return tightColourWidth(v.Colours[i]) })
	y += 1 + air[airSummary]
	sr.Summary = canvas.Rect{X: x, Y: y, W: w, H: 2}
	y += 2
	// The button takes what is left, up to three rows, with a row of air before
	// it when there are rows for both.
	y += air[airStart]
	left := page.Y + page.H - y
	sr.Start = canvas.Rect{X: x, Y: y, W: w, H: min(setupStartH, max(1, left))}
	return sr
}

// tightRow places n chips in a row at x,y with two cells between them, each as
// wide as width(i) says. Chips that run past w are placed anyway and clipped by
// the page; the layout is chosen so that they do not at the sizes it is used.
func tightRow(x, y, w, n int, width func(i int) int) []canvas.Rect {
	var out []canvas.Rect
	for i := 0; i < n; i++ {
		cw := min(width(i), max(0, x+w-x))
		out = append(out, canvas.Rect{X: x, Y: y, W: cw, H: 1})
		x += cw + 2
	}
	return out
}

// tightTimeWidth is a one-line time chip: a cell for the marker, the words, a
// space and the cell for the tick.
func tightTimeWidth(t TimeChoice) int { return 1 + canvas.Width(tightTimeText(t)) + 2 }

func tightTimeText(t TimeChoice) string {
	v := t.Value
	if v == "" {
		v = "∞"
	}
	return strings.TrimSpace(v + " " + t.Kind)
}

// tightColourWidth is a one-line side chip: the marker, the token, the label and
// the tick.
func tightColourWidth(c ColourChoice) int { return 1 + 3 + 1 + canvas.Width(c.Label) + 2 }

// RenderSetup is PaintSetup as the string a terminal is sent.
func RenderSetup(v SetupView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintSetup(v, a, w, h, reg...).String()
}

// PaintSetup paints the new-game page: the shell and, under it, the opponents,
// time controls and sides to choose between, what they come to, and START GAME.
func PaintSetup(v SetupView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	return paintDashboard(a, v.Shell, w, h, r, func(cv *canvas.Canvas, sr shellRects) {
		sp := setupPainter{cv: cv, a: a, v: v, s: canvas.StylesFor(a.Look), reg: r}
		l := layoutSetup(sr, v, a.Plain())
		sp.title(l.Title)
		sp.label(l.OppLabel, "OPPONENT")
		for i, o := range v.Opponents {
			sp.opponent(o, i, l.Opp[i])
		}
		sp.label(l.TimeLabel, "TIME CONTROL")
		for i, t := range v.Times {
			sp.timeChoice(t, l.Time[i])
		}
		sp.label(l.ColourLabel, "PLAY AS")
		for i, c := range v.Colours {
			sp.colour(c, l.Colour[i])
		}
		if l.Roomy {
			sp.label(l.SummaryLabel, "SUMMARY")
		}
		sp.summary(l.Summary)
		sp.start(l.Start)
	})
}

// setupPainter draws the setup page's parts with everything they share
// resolved once.
type setupPainter struct {
	cv  *canvas.Canvas
	a   theme.Appearance
	v   SetupView
	s   canvas.Styles
	reg *hitbox.Registry
}

func (p setupPainter) focused(id focus.ID) bool {
	return id != "" && p.v.Shell.Focus.Item == id
}

func (p setupPainter) hit(id focus.ID, r canvas.Rect) {
	if p.reg != nil && id != "" && !r.Empty() {
		p.reg.AddRect(string(id), r.X, r.Y, r.W, r.H, nil)
	}
}

func (p setupPainter) title(r canvas.Rect) {
	if r.Empty() {
		return
	}
	st := p.s.Ink
	st.Attr |= canvas.Bold
	x := p.cv.Text(r.X, r.Y, "New game", st)
	p.cv.Text(x+1, r.Y, p.a.Look.Glyph("dot")+" against a bot", p.s.Dim)
}

func (p setupPainter) label(r canvas.Rect, text string) {
	if r.Empty() {
		return
	}
	st := p.s.Subtle
	st.Attr |= canvas.Bold
	p.cv.Text(r.X, r.Y, text, st)
}

// pips draws a bot's strength as n filled squares of total, brass for the ones
// that count and the dim brass for the rest, and returns how many cells it used.
func (p setupPainter) pips(x, y, n, total int) int {
	t := p.a.Look
	for i := 0; i < total; i++ {
		if i < n {
			p.cv.Text(x+i, y, t.Glyph("pip"), canvas.Style{Fg: t.Accent})
		} else {
			p.cv.Text(x+i, y, t.Glyph("pipoff"), canvas.Style{Fg: t.AccentDim})
		}
	}
	return total
}

// opponent draws one rung of the ladder: a card when it has the rows for one, a
// single line when it does not.
func (p setupPainter) opponent(o OpponentChoice, i int, r canvas.Rect) {
	p.hit(o.ID, r)
	focused := p.focused(o.ID)
	t := p.a.Look
	total := len(p.v.Opponents)
	level := "level " + strconv.Itoa(o.Level)
	if o.LevelName != "" && r.H >= setupCardH {
		level += " " + t.Glyph("dot") + " " + o.LevelName
	}
	name := p.s.Ink
	if focused {
		name = p.s.Accent
	}
	name.Attr |= canvas.Bold
	kind := sprite.Kind(o.Piece)

	if r.H >= setupCardH {
		component.DrawCardFrame(p.cv, t, component.Card{Focused: focused, Chosen: o.Chosen}, r)
		drawToken(p.cv, p.a, r.X+3, r.Y+1, sprite.Of(kind, true), 0)
		textX := r.X + 11
		right := r.X + r.W - 3
		if focused {
			p.cv.Text(r.X+9, r.Y+1, t.Glyph("arrow"), p.s.Accent)
		}
		p.cv.Text(textX, r.Y+1, ansi.Truncate(o.Name, max(0, right-total-1-textX), t.Ellipsis()), name)
		p.pips(right-total, r.Y+1, i+1, total)

		w := right - textX
		blurb := o.Blurb
		if canvas.Width(blurb) <= w {
			p.cv.Text(textX, r.Y+2, blurb, p.s.Subtle)
			p.cv.Text(textX, r.Y+3, ansi.Truncate(level, w, t.Ellipsis()), p.s.Faint)
		} else {
			// The blurb needs two lines, so the level moves up beside the name,
			// without its word.
			short := "level " + strconv.Itoa(o.Level)
			p.cv.Text(textX+canvas.Width(o.Name)+2, r.Y+1, ansi.Truncate(short, max(0, right-total-2-textX-canvas.Width(o.Name)-2), t.Ellipsis()), p.s.Faint)
			lines := strings.Split(ansi.Wrap(blurb, w, ""), "\n")
			for j := 0; j < 2 && j < len(lines); j++ {
				p.cv.Text(textX, r.Y+2+j, ansi.Truncate(lines[j], w, t.Ellipsis()), p.s.Subtle)
			}
		}
		if o.Chosen {
			p.cv.Text(right-1, r.Y+3, t.Glyph("check"), p.s.Accent)
		}
		return
	}
	p.opponentLine(o, i, total, level, name, r)
}

// opponentLine is the ladder rung on one row:
//
//	▸ [B] BISHOP  Thinks a few moves ahead. A fair fight.   ■■■□  level 3 · normal ✓
func (p setupPainter) opponentLine(o OpponentChoice, i, total int, level string, name canvas.Style, r canvas.Rect) {
	t := p.a.Look
	focused := p.focused(o.ID)
	rowFill(p.cv, t, r, focused)
	y := r.Y
	if focused {
		p.cv.Text(r.X, y, t.Glyph("arrow"), p.s.Accent)
	}
	x := r.X + 2
	x += drawMiniToken(p.cv, p.a, x, y, sprite.Of(sprite.Kind(o.Piece), true)) + 1
	nameW := 0
	for _, oc := range p.v.Opponents {
		nameW = max(nameW, canvas.Width(oc.Name))
	}
	p.cv.Text(x, y, o.Name, name)
	x += nameW + 2

	// Right group, built leftward: the tick, the level, the pips.
	end := r.X + r.W
	if o.Chosen {
		end--
		p.cv.Text(end, y, t.Glyph("check"), p.s.Accent)
		end--
	}
	end -= canvas.Width(level)
	p.cv.Text(end, y, level, p.s.Faint)
	end -= 2 + total
	p.pips(end, y, i+1, total)
	if room := end - 2 - x; room > 3 {
		p.cv.Text(x, y, ansi.Truncate(o.Blurb, room, t.Ellipsis()), p.s.Subtle)
	}
}

// rowFill lifts a one-line choice when it has focus: the fill is the card's own,
// without a border to hold it.
func rowFill(cv *canvas.Canvas, t theme.Look, r canvas.Rect, focused bool) {
	if focused {
		cv.FillBG(r, t.Lift)
	}
}

// timeChoice draws one time control: a chip with its time over its kind, or a
// line of words when there is only a row for it.
func (p setupPainter) timeChoice(c TimeChoice, r canvas.Rect) {
	p.hit(c.ID, r)
	t := p.a.Look
	focused := p.focused(c.ID)
	value := c.Value
	if value == "" {
		value = p.infinity()
	}
	st := p.s.Ink
	if c.Chosen || focused {
		st = p.s.Accent
	}
	st.Attr |= canvas.Bold

	if r.H >= setupChipH {
		component.DrawCardFrame(p.cv, t, component.Card{Focused: focused, Chosen: c.Chosen}, r)
		p.cv.Text(r.X+2, r.Y+1, value, st)
		p.cv.Text(r.X+2, r.Y+2, ansi.Truncate(c.Kind, max(0, r.W-3), ""), p.s.Dim)
		if focused {
			p.cv.Text(r.X+1, r.Y+1, t.Glyph("arrow"), p.s.Accent)
		}
		if c.Chosen {
			p.cv.Text(r.X+r.W-3, r.Y+1, t.Glyph("check"), p.s.Accent)
		}
		return
	}
	// One row: " 3+2 blitz ✓" with the marker in the first cell.
	rowFill(p.cv, t, r, focused)
	if focused {
		p.cv.Text(r.X, r.Y, t.Glyph("arrow"), p.s.Accent)
	}
	text := tightTimeText(c)
	if c.Value == "" {
		text = strings.TrimSpace(value + " " + c.Kind)
	}
	x := p.cv.Text(r.X+1, r.Y, text, st)
	if c.Chosen {
		p.cv.Text(x+1, r.Y, t.Glyph("check"), p.s.Accent)
	}
}

// infinity is the untimed value: ∞ where there is Unicode, "--" where there is
// not.
func (p setupPainter) infinity() string {
	if p.a.Plain() {
		return "--"
	}
	return "∞"
}

// colour draws one side: a card with a king on it, or a line of words.
func (p setupPainter) colour(c ColourChoice, r canvas.Rect) {
	p.hit(c.ID, r)
	t := p.a.Look
	focused := p.focused(c.ID)
	st := p.s.Ink
	if c.Chosen || focused {
		st = p.s.Accent
	}
	st.Attr |= canvas.Bold

	if r.H >= setupColourH {
		component.DrawCardFrame(p.cv, t, component.Card{Focused: focused, Chosen: c.Chosen}, r)
		p.sideToken(c.Side, r.X+2, r.Y+1)
		if focused {
			p.cv.Text(r.X+8, r.Y+2, t.Glyph("arrow"), p.s.Accent)
		}
		p.cv.Text(r.X+9, r.Y+2, ansi.Truncate(c.Label, max(0, r.W-10), ""), st)
		if c.Chosen {
			p.cv.Text(r.X+9, r.Y+3, t.Glyph("check"), p.s.Accent)
		}
		return
	}
	rowFill(p.cv, t, r, focused)
	if focused {
		p.cv.Text(r.X, r.Y, t.Glyph("arrow"), p.s.Accent)
	}
	x := r.X + 1
	x += p.miniSide(c.Side, x, r.Y) + 1
	x = p.cv.Text(x, r.Y, c.Label, st)
	if c.Chosen {
		p.cv.Text(x+1, r.Y, t.Glyph("check"), p.s.Accent)
	}
}

// sideToken draws the king that stands for a side: the white king on a dark
// square, the black on a light one, and for RANDOM a king split down the middle,
// white on one half and black on the other.
func (p setupPainter) sideToken(side Side, x, y int) {
	switch side {
	case SideBlack:
		drawToken(p.cv, p.a, x, y, sprite.BlackKing, 0)
	case SideRandom:
		if p.cv.Plain() {
			drawPlainToken(p.cv, p.a, x, y, sprite.WhiteKing, false)
			p.cv.Text(x+2, y+1, "?", canvas.Style{Attr: canvas.Bold})
			return
		}
		half := sprite.Width / 2
		drawToken(p.cv, p.a, x, y, sprite.WhiteKing, 0)
		// The right half is the black king: the same square, drawn into a window
		// that clips it to the half it owns.
		win := p.cv.Window(canvas.Rect{X: x + half, Y: y, W: sprite.Width - half, H: sprite.Height})
		drawToken(win, p.a, -half, 0, sprite.BlackKing, 0)
	default:
		drawToken(p.cv, p.a, x, y, sprite.WhiteKing, 0)
	}
}

// miniSide is sideToken on one row, three cells wide: a king in the side's
// colours, split for RANDOM, and returns its width.
func (p setupPainter) miniSide(side Side, x, y int) int {
	switch side {
	case SideBlack:
		return drawMiniToken(p.cv, p.a, x, y, sprite.BlackKing)
	case SideRandom:
		if p.cv.Plain() {
			p.cv.Text(x, y, "[?]", canvas.Style{Attr: canvas.Bold})
			return 3
		}
		w := drawMiniToken(p.cv, p.a, x, y, sprite.WhiteKing)
		win := p.cv.Window(canvas.Rect{X: x + 2, Y: y, W: 1, H: 1})
		drawMiniToken(win, p.a, -2, 0, sprite.BlackKing)
		return w
	}
	return drawMiniToken(p.cv, p.a, x, y, sprite.WhiteKing)
}

// summary draws the sentence the choices add up to, and the line under it.
func (p setupPainter) summary(r canvas.Rect) {
	if r.Empty() {
		return
	}
	t := p.a.Look
	p.cv.Text(r.X, r.Y, ansi.Truncate(p.v.Summary.Line, r.W, t.Ellipsis()), p.s.Ink)
	if r.H > 1 {
		p.cv.Text(r.X, r.Y+1, ansi.Truncate(p.v.Summary.Detail, r.W, t.Ellipsis()), p.s.Dim)
	}
}

// start draws the one solid button of the game: the accent as a fill with the
// ground's ink, with enter on its right. Focus lifts the fill a step and adds
// the marker, and without colour the fill is reverse video.
func (p setupPainter) start(r canvas.Rect) {
	if r.Empty() {
		return
	}
	c := p.v.Start
	title := c.Title
	if title == "" {
		title = "START GAME"
	}
	p.hit(c.ID, r)
	t := p.a.Look
	focused := p.focused(c.ID)
	row := r.Y + r.H/2

	var fill, ink canvas.Style
	switch {
	case p.cv.Plain():
		fill = canvas.Style{Attr: canvas.Reverse}
		ink = fill
	case c.Disabled:
		fill = canvas.Style{Fg: t.Dim, Bg: t.Line}
		ink = fill
	default:
		bg := t.Accent
		if focused {
			bg = theme.Mix(t.Accent, "#ffffff", 0.18)
		}
		fill = canvas.Style{Fg: t.Bg, Bg: bg}
		ink = canvas.Style{Fg: t.Bg, Bg: bg, Attr: canvas.Bold}
	}
	p.cv.Fill(r, fill)
	if r.W < 20 {
		p.cv.Text(r.X+1, row, ansi.Truncate(title, r.W-2, ""), ink)
		return
	}
	if focused {
		p.cv.Text(r.X+2, row, t.Glyph("arrow"), ink)
	}
	if c.Disabled {
		p.cv.Text(r.X+4, row, t.Glyph("cross")+" "+title, ink)
	} else {
		p.cv.Text(r.X+4, row, title, ink)
	}
	hint := fill
	hint.Fg = theme.Mix(t.Accent, t.Bg, 0.62)
	if c.Disabled || p.cv.Plain() {
		hint.Fg = fill.Fg
	}
	if focused {
		hint.Attr |= canvas.Bold
	}
	p.cv.TextRight(r.X+r.W-3, row, "enter", hint)
}
