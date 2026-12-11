package view

import (
	"strconv"

	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/sprite"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
)

// plateTier is how much a player plate has room to show. The screen picks one
// tier for both plates, so the two always match, and steps down only as far as
// the terminal forces it to.
type plateTier uint8

const (
	// plateStrip is the stacked plan's two unframed rows: name and clock, then
	// role and captures.
	plateStrip plateTier = iota
	// plateSmall is a framed plate of four rows with a one-line clock.
	plateSmall
	// plateMedium adds the king token: five rows.
	plateMedium
	// plateBig is the chess-clock plate of six rows: the token, and the time in
	// 7-pixel digits.
	plateBig
)

// rows is the height of a plate of the tier.
func (t plateTier) rows() int {
	switch t {
	case plateBig:
		return 6
	case plateMedium:
		return 5
	case plateSmall:
		return 4
	}
	return stackedStripRows
}

// The columns a big plate gives everything that is not the clock or the name:
// border and padding either side, the token, the gap after it, the gap before
// the clock, and the marker for the running clock.
const (
	bigPlateFixed   = 1 + 1 + sprite.Width + 2 + 2 + 2 + 1 + 1
	plateMinName    = 14
	mediumPlateMin  = 1 + 1 + sprite.Width + 2 + plateMinName + 2 + 2 + 7 + 2
	minMoveListRows = 7
)

// choosePlateTier picks the richest tier that leaves the move list its minimum
// height in a column of the given size. The big plate needs the digits (a
// clock of clockW cells) to fit beside a name; none of the pixel tiers apply on
// a plain canvas, which has no colour to draw them with.
func choosePlateTier(panelW, rows, clockW int, plain bool) plateTier {
	// Two plates, the move list, and in plain mode a row of air at each seam:
	// two ASCII boxes that touch read as one doubled rule.
	need := func(t plateTier) int { return 2*t.rows() + minMoveListRows + 2*seamRows(plain) }
	if !plain && panelW >= bigPlateFixed+plateMinName+clockW && need(plateBig) <= rows {
		return plateBig
	}
	if panelW >= mediumPlateMin && need(plateMedium) <= rows {
		return plateMedium
	}
	return plateSmall
}

// seamRows is the air between a plate and the move list: none on a coloured
// canvas, where the borders are quiet lines in the ground's own tone, and one
// row in plain mode, where two borders in a row would be a doubled rule.
func seamRows(plain bool) int {
	if plain {
		return 1
	}
	return 0
}

// plate is one side's identity, clock and captures, drawn as a chess-clock
// face: the side whose clock is running has the brass border, the lifted fill,
// a marker and the bright digits.
type plate struct {
	a     theme.Appearance
	s     canvas.Styles
	card  PlayerCard
	side  Color
	ahead int // points of material this side is ahead by; 0 when not ahead
	tier  plateTier
}

// draw paints the plate into r, which is exactly tier.rows() tall.
func (p plate) draw(cv *canvas.Canvas, r canvas.Rect) {
	t := p.a.Chrome
	fill := t.Panel
	if p.card.Active {
		fill = t.Lift
	}

	// Text starts two cells inside a border, one inside a strip's edge.
	left, row := r.X+2, r.Y+1
	if p.tier == plateStrip {
		cv.FillBG(r, fill)
		left, row = r.X+1, r.Y
	} else {
		border := p.s.Line
		if p.card.Active {
			border = canvas.Style{Fg: t.Accent, Attr: canvas.Bold}
		}
		cv.Box(r, t.Border, border, fill)
	}
	right := r.X + r.W - 2 // exclusive end of everything on the right

	textX := left
	if p.tier >= plateMedium && p.drawToken(cv, left, r.Y+1) {
		textX = left + sprite.Width + 2
	}

	// The clock first: it is the one thing that is never cut.
	area := p.clockArea(cv.Plain(), r)
	text := clockLabel(p.a, p.card)
	if p.digits(cv.Plain()) {
		sprite.Text(cv, area.X+clockMarkerCols, area.Y, text, sprite.Solid(p.clockColour()))
		if p.card.Active {
			cv.Text(area.X, area.Y+1, t.Glyph("arrow"), p.s.Accent)
		}
	} else {
		st := canvas.Style{Fg: p.clockColour(), Attr: canvas.Bold}
		if !p.card.Active && !p.lowTime() {
			st.Attr = 0
		}
		cv.Text(area.X+clockMarkerCols, area.Y, text, st)
		if p.card.Active {
			cv.Text(area.X, area.Y, t.Glyph("arrow"), p.s.Accent)
		}
	}
	clockLeft := area.X - 1

	// The name, cut to what the clock leaves.
	name := p.card.Handle
	if name == "" {
		name = t.Glyph("dash")
	}
	nameStyle := p.s.Ink
	nameStyle.Attr |= canvas.Bold
	nx := textX
	if !p.card.Connected {
		nx = cv.Text(nx, row, t.Glyph("off")+" ", p.s.Dim)
	}
	cv.Text(nx, row, ansi.Truncate(name, max(0, clockLeft-nx), t.Ellipsis()), nameStyle)

	// Role and captures.
	roleRow, trayRow := row+1, row+1
	switch p.tier {
	case plateBig:
		roleRow, trayRow = r.Y+2, r.Y+4
	case plateMedium:
		roleRow, trayRow = r.Y+2, r.Y+3
	}
	// The digits stand four rows tall beside them; a one-line clock is on the
	// name row and leaves these rows their full width.
	limit := right
	if p.digits(cv.Plain()) {
		limit = area.X - 1
	}
	x := textX
	if p.card.Role != "" {
		x = cv.Text(x, roleRow, ansi.Truncate(p.card.Role, max(0, limit-x), t.Ellipsis()), p.s.Dim)
	}
	if trayRow == roleRow && p.card.Role != "" {
		x += 2 // the captures share the role's row: a gap between them
	} else {
		x = textX
	}
	p.drawCaptures(cv, x, trayRow, limit-x)
}

// drawToken paints the king token — a king sprite on the board colour that
// shows his side best: the white king on a dark square, the black on a light
// one — and reports whether there was one to draw. Only a coloured, tinted
// board has pixel art to offer.
func (p plate) drawToken(cv *canvas.Canvas, x, y int) bool {
	if cv.Plain() || p.a.SquareStyle() != theme.SquareTinted {
		return false
	}
	king, bg := sprite.BlackKing, p.a.Board.LightSquare
	if p.side == White {
		king, bg = sprite.WhiteKing, p.a.Board.DarkSquare
	}
	sprite.Draw(cv, x, y, sprite.Square{Bg: bg, Piece: king, Letters: true}, sprite.LookOf(p.a.Board))
	return true
}

// digits reports whether the plate draws its clock in the 7-pixel font: only a
// big plate on a canvas with colour, and only for a clock that has a time on
// it. An untimed game has nothing to count, and says so in words.
func (p plate) digits(plain bool) bool {
	return p.tier == plateBig && !plain && !p.card.Untimed
}

// clockMarkerCols is the room kept before a clock for the marker of a running
// one: the marker and a space. It is kept whether or not the clock is running,
// so the digits never move when the turn changes.
const clockMarkerCols = 2

// clockArea is the rectangle the plate's clock occupies inside r, marker
// included: everything a tick of the clock can change. The digits sit at the
// right edge of the plate, four rows tall; a one-line clock is on the plate's
// name row, or on its middle row when the plate is big enough to have had
// digits.
func (p plate) clockArea(plain bool, r canvas.Rect) canvas.Rect {
	text := clockLabel(p.a, p.card)
	right := r.X + r.W - 2
	if p.digits(plain) {
		w := sprite.TextWidth(text) + clockMarkerCols
		return canvas.Rect{X: right - w, Y: r.Y + 1, W: w, H: sprite.TextRows}
	}
	row := r.Y + 1
	switch p.tier {
	case plateStrip:
		row = r.Y
	case plateBig:
		row = r.Y + 2
	}
	w := canvas.Width(text) + clockMarkerCols
	return canvas.Rect{X: right - w, Y: row, W: w, H: 1}
}

// clockLabel is what a plate's clock reads: FormatClock without the leading
// zero of its minutes, so five minutes is 5:00 and not 05:00 — the digits are
// the biggest thing on the screen and a zero in front of them is only weight —
// and the word "untimed" for a game with no clock, which the pixel font could
// only draw as a row of dashes.
func clockLabel(a theme.Appearance, c PlayerCard) string {
	if c.Untimed {
		return "untimed"
	}
	text := FormatClock(c.ClockMs, c.Untimed, a.ASCIIOnly())
	if len(text) > 2 && text[0] == '0' && text[1] >= '0' && text[1] <= '9' {
		return text[1:]
	}
	return text
}

// lowTime is a clock the player should be worried about: under ten seconds,
// where the tenths start, or out.
func (p plate) lowTime() bool { return !p.card.Untimed && p.card.ClockMs < 10000 }

// clockColour is the colour of the time: brass while the clock runs, faint
// while it waits, and the danger colour once it is low, running or not.
func (p plate) clockColour() theme.Color {
	t := p.a.Chrome
	switch {
	case p.lowTime():
		return t.Danger
	case p.card.Active:
		return t.Accent
	case p.tier == plateBig && !p.card.Untimed:
		return t.Faint
	}
	return t.Dim
}

// drawCaptures paints the men this side has taken, heaviest first, and then
// the material lead if it has one. It draws whole pieces only: a narrow plate
// shows fewer, never half.
func (p plate) drawCaptures(cv *canvas.Canvas, x, y, room int) {
	end := x + room
	x = drawTray(cv, p.a, x, y, room, p.card.Captured)
	if p.ahead > 0 {
		if len(p.card.Captured) > 0 {
			x++ // a gap between the men and the figure
		}
		if lead := "+" + strconv.Itoa(p.ahead); x+canvas.Width(lead) <= end {
			cv.Text(x, y, lead, p.s.Subtle)
		}
	}
}

// trayOrder is the order captured men are shown in: most valuable first, so
// the tray reads as material rather than as history.
var trayOrder = [...]PieceType{Queen, Rook, Bishop, Knight, Pawn}

// pieceValue is the conventional material value of a man.
func pieceValue(t PieceType) int {
	switch t {
	case Queen:
		return 9
	case Rook:
		return 5
	case Bishop, Knight:
		return 3
	case Pawn:
		return 1
	}
	return 0
}

// materialOf is the value of a tray.
func materialOf(pieces []Piece) int {
	n := 0
	for _, p := range pieces {
		n += pieceValue(p.Type())
	}
	return n
}

// drawTray draws captured men, heaviest first, one cell each, from x to at most
// x+room, and returns the column after the last. A man is drawn in his own
// colour on a square of the other tone: an espresso pawn on a dark panel, or an
// ivory one on a light panel, would vanish.
func drawTray(cv *canvas.Canvas, a theme.Appearance, x, y, room int, pieces []Piece) int {
	end := x + room
	for _, want := range trayOrder {
		for _, p := range pieces {
			if p.IsEmpty() || p.Type() != want {
				continue
			}
			if x >= end {
				return x
			}
			white := p.Color() == White
			cv.Text(x, y, a.Piece(int(p.Type()), white),
				canvas.Style{Fg: a.PieceColor(white), Bg: trayGround(a, white)})
			x++
		}
	}
	return x
}

// trayGround is the background a captured man sits on: a dark square for a
// white man and a light one for a black man, whatever the chrome behind the
// tray is.
func trayGround(a theme.Appearance, white bool) theme.Color {
	switch {
	case white && a.Board.DarkSquare != "":
		return a.Board.DarkSquare
	case !white && a.Board.LightSquare != "":
		return a.Board.LightSquare
	}
	return a.Chrome.Panel
}
