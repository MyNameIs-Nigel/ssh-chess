package view

import (
	"fmt"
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

// AppearanceChoice is one option in an appearance group on the Profile page: a
// palette, a piece style or a board size.
type AppearanceChoice struct {
	ID focus.ID
	// Name is the stored value ("walnut", "pixel", "auto"). The page draws it in
	// capitals and, for a palette or a style, previews it.
	Name   string
	Chosen bool
}

// ProfileToggle is an on/off switch on the Profile page.
type ProfileToggle struct {
	ID focus.ID
	On bool
}

// ProfileView is the Profile tab: who the player is and how their game looks. The
// record is the shell's (Shell.Record), the one the band shows: a page that
// carried its own copy could say something else beside it.
// Everything on the right is a live preview of the Appearance the page is drawn
// with, so choosing an option changes the page the same frame.
type ProfileView struct {
	Shell  ShellView
	Handle string
	// Since is when the account began, "Nov 2026", or "" when it is not known.
	Since string
	// Stats are facts read off the player's real games, label and value, in
	// the order shown. A fact that is not known is left out rather than
	// invented.
	Stats []StatLine

	// Boards, Pieces and Sizes are the three groups of options. Labels switches
	// the SAN letter on pixel pieces and Plain the colour-free ASCII mode.
	Boards, Pieces, Sizes []AppearanceChoice
	Labels, Plain         ProfileToggle

	// SaveFailed shows the non-blocking note that the last choice could not be
	// stored. The choice itself is not undone.
	SaveFailed bool
}

// The Profile page's fixed geometry, in cells.
const (
	profileLeftW     = 28  // the identity column
	profileGap       = 5   // between the columns: two of air each side of the rule
	profileCardMax   = 22  // a card does not stretch past this
	profileBoardH    = 7   // border, a row of air, the squares, air, the name, border
	profilePieceH    = 6   // border, the squares, air, the name, border
	profileSwatchW   = 6   // two 3-cell squares: the one-row preview
	profileTwoColCW  = 100 // the narrowest content column that has two columns
	profileRoomyRows = 23  // the right column and the row of air above it
	profileTightMax  = 76  // the single column does not stretch past this

	// piecesLabelRoom is what the PIECES label and the cell after it take of its
	// row; the Labels switch gets the rest.
	piecesLabelRoom = len("PIECES") + 2
)

// profileRects is where every part of the Profile page sits.
type profileRects struct {
	Roomy bool // two columns of cards, or the single column of chips

	// The identity.
	Handle, Since                canvas.Rect
	RecordLabel, Record, RecordL canvas.Rect // the label, the big digits, their small labels
	Stats                        canvas.Rect
	Rule                         canvas.Rect // the vertical rule between the columns, roomy only

	BoardLabel, PiecesLabel, SizeLabel, AccessLabel canvas.Rect
	Boards, Pieces, Sizes                           []canvas.Rect
	Labels, Plain                                   canvas.Rect
	AccessNote                                      canvas.Rect
	Note                                            canvas.Rect
}

// cardWidth is how wide a card is when avail cells hold three with a cell
// between them.
func cardWidth(avail int) int { return min(profileCardMax, (avail-2)/3) }

// choiceWidth is the width of a one-row choice: the lead cell, the marker slot,
// a cell of air, the swatch and its air when it has one, the text, a cell of air,
// the tick slot and a cell of trailing fill. The marker and tick slots are always
// reserved, so focusing or choosing never moves the text.
func choiceWidth(text string, swatch int) int {
	w := 3 + canvas.Width(text) + 3
	if swatch > 0 {
		w += swatch + 1
	}
	return w
}

// toggleWidth is the width of a switch: the marker slot, the box, the label and
// a trailing cell.
func toggleWidth(label string) int { return 2 + 3 + 1 + canvas.Width(label) + 1 }

// layoutProfile measures the page. It is the two-column page of cards when the
// column is wide and tall enough and there is colour to preview with, and
// otherwise one column of one-row choices, which is what fits the 80x24 floor
// and is all that plain mode has to say.
func layoutProfile(r shellRects, v ProfileView, plain bool) profileRects {
	page := r.Page
	if !plain && r.CW >= profileTwoColCW && page.H >= profileRoomyRows {
		return layoutProfileRoomy(r, v)
	}
	return layoutProfileTight(r, v, plain)
}

func layoutProfileRoomy(r shellRects, v ProfileView) profileRects {
	page := r.Page
	avail := r.CW - 2*shellMargin - profileLeftW - profileGap
	cw := cardWidth(avail)
	rightW := 3*cw + 2
	total := profileLeftW + profileGap + rightW
	x := r.X0 + (r.CW-total)/2
	rx := x + profileLeftW + profileGap

	// A page with more rows than it needs sits a little below the top, not
	// at it: a third of the slack, so a tall terminal is composed, not empty.
	slack := page.H - profileRoomyRows
	y0 := page.Y + 1 + slack/3

	pr := profileRects{Roomy: true}
	pr.Handle = canvas.Rect{X: x, Y: y0, W: profileLeftW, H: 1}
	pr.Since = canvas.Rect{X: x, Y: y0 + 1, W: profileLeftW, H: 1}
	pr.RecordLabel = canvas.Rect{X: x, Y: y0 + 3, W: profileLeftW, H: 1}
	pr.Record = canvas.Rect{X: x, Y: y0 + 4, W: profileLeftW, H: sprite.TextRows}
	pr.RecordL = canvas.Rect{X: x, Y: y0 + 4 + sprite.TextRows, W: profileLeftW, H: 1}
	pr.Stats = canvas.Rect{X: x, Y: y0 + 10, W: profileLeftW, H: max(1, len(v.Stats))}
	pr.Rule = canvas.Rect{X: x + profileLeftW + profileGap/2, Y: y0, W: 1, H: profileRoomyRows - 1}

	y := y0
	pr.BoardLabel = canvas.Rect{X: rx, Y: y, W: rightW, H: 1}
	y++
	for i := range v.Boards {
		pr.Boards = append(pr.Boards, canvas.Rect{X: rx + i*(cw+1), Y: y, W: cw, H: profileBoardH})
	}
	y += profileBoardH + 1

	lw := labelsToggleW(rightW-piecesLabelRoom, false)
	pr.Labels = canvas.Rect{X: rx + rightW - lw, Y: y, W: lw, H: 1}
	pr.PiecesLabel = canvas.Rect{X: rx, Y: y, W: pr.Labels.X - rx - 1, H: 1}
	y++
	for i := range v.Pieces {
		pr.Pieces = append(pr.Pieces, canvas.Rect{X: rx + i*(cw+1), Y: y, W: cw, H: profilePieceH})
	}
	y += profilePieceH + 1

	pr.SizeLabel = canvas.Rect{X: rx, Y: y, W: rightW, H: 1}
	y++
	pr.Sizes = sizeRow(v.Sizes, rx, y)
	y += 2

	pr.AccessLabel = canvas.Rect{X: rx, Y: y, W: rightW, H: 1}
	y++
	pr.Plain = canvas.Rect{X: rx, Y: y, W: toggleWidth(plainLabel), H: 1}
	pr.AccessNote = canvas.Rect{X: rx, Y: y + 1, W: rightW, H: 1}

	// The note goes under the facts, in the column that has the room: the right
	// column fills the page to its last row.
	pr.Note = canvas.Rect{X: x, Y: y0 + 15, W: profileLeftW, H: 4}
	return pr
}

// labelsToggleW is the width of the Labels switch with its hint when there are
// avail cells for it, and without the hint when there are not or when the hint
// would be untrue: plain mode has no pixel pieces to put letters on.
func labelsToggleW(avail int, plain bool) int {
	if full := toggleWidth(labelsLabel) + 1 + canvas.Width(labelsHint); full <= avail && !plain {
		return full
	}
	return toggleWidth(labelsLabel)
}

// sizeRow places the board size chips in a row at x,y, a cell between them.
func sizeRow(sizes []AppearanceChoice, x, y int) []canvas.Rect {
	var out []canvas.Rect
	for _, s := range sizes {
		cw := choiceWidth(strings.ToUpper(s.Name), 0)
		out = append(out, canvas.Rect{X: x, Y: y, W: cw, H: 1})
		x += cw + 1
	}
	return out
}

// layoutProfileTight is the page of one-row choices: the identity in three
// lines, then each group under its label, in one column. Rows left over go back
// as air where the page most needs it: between the identity and the first
// group, between the groups, and under the handle.
func layoutProfileTight(r shellRects, v ProfileView, plain bool) profileRects {
	page := r.Page
	w := min(page.W-2*shellMargin, profileTightMax)
	x := r.X0 + (r.CW-w)/2

	// What the page must have: the handle, the record, the facts, and a label
	// and a row of choices for each of the four groups.
	const need = 3 + 4*2
	slack := max(0, page.H-1-need)
	const (
		airGroups = iota
		airBoard
		airPieces
		airSize
		airIdentity
		airSlots
	)
	var air [airSlots]int
	for i := 0; i < airSlots && slack > 0; i++ {
		air[i] = 1
		slack--
	}

	pr := profileRects{}
	y := page.Y + 1
	pr.Handle = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y += 1 + air[airIdentity]
	pr.Record = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y++
	pr.Stats = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y += 1 + air[airGroups]

	pr.BoardLabel = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y++
	cx := x
	swatch := profileSwatchW
	if plain {
		swatch = 0 // there is no colour to show a palette in
	}
	for _, b := range v.Boards {
		cw := choiceWidth(strings.ToUpper(b.Name), swatch)
		pr.Boards = append(pr.Boards, canvas.Rect{X: cx, Y: y, W: cw, H: 1})
		cx += cw + 1
	}
	y += 1 + air[airBoard]

	lw := labelsToggleW(w-piecesLabelRoom, plain)
	pr.Labels = canvas.Rect{X: x + w - lw, Y: y, W: lw, H: 1}
	pr.PiecesLabel = canvas.Rect{X: x, Y: y, W: pr.Labels.X - x - 1, H: 1}
	y++
	cx = x
	for _, p := range v.Pieces {
		cw := choiceWidth(strings.ToUpper(p.Name), 0)
		pr.Pieces = append(pr.Pieces, canvas.Rect{X: cx, Y: y, W: cw, H: 1})
		cx += cw + 1
	}
	y += 1 + air[airPieces]

	pr.SizeLabel = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y++
	pr.Sizes = sizeRow(v.Sizes, x, y)
	y += 1 + air[airSize]

	pr.AccessLabel = canvas.Rect{X: x, Y: y, W: w, H: 1}
	y++
	pr.Plain = canvas.Rect{X: x, Y: y, W: toggleWidth(plainLabel), H: 1}
	pr.Note = canvas.Rect{X: x, Y: page.Y + page.H - 1, W: w, H: 1}
	return pr
}

const (
	labelsLabel = "Labels"
	labelsHint  = "K Q R B N on pixel pieces"
	plainLabel  = "Plain ASCII, no colour"
	plainHint   = "ASCII letters, no colour. Your board returns when it is off."
)

// RenderProfile is PaintProfile as the string a terminal is sent.
func RenderProfile(v ProfileView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintProfile(v, a, w, h, reg...).String()
}

// PaintProfile paints the Profile tab: the player on the left, and on the right
// the board, the pieces, the board size and the accessibility switch, each shown
// as it would look. Every option is a target, and choosing one changes the page
// at once.
func PaintProfile(v ProfileView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	return paintDashboard(a, v.Shell, w, h, r, func(cv *canvas.Canvas, sr shellRects) {
		p := profilePainter{cv: cv, a: a, v: v, s: canvas.StylesFor(a.Look), reg: r, w: w, h: h}
		l := layoutProfile(sr, v, a.Plain())
		p.identity(l)
		p.groups(l)
		if v.SaveFailed {
			p.note(l.Note)
		}
	})
}

// profilePainter draws the Profile page's parts with everything they share
// resolved once.
type profilePainter struct {
	cv   *canvas.Canvas
	a    theme.Appearance
	v    ProfileView
	s    canvas.Styles
	reg  *hitbox.Registry
	w, h int // the terminal, for what Auto resolves to
}

func (p profilePainter) focused(id focus.ID) bool {
	return id != "" && p.v.Shell.Focus.Item == id
}

func (p profilePainter) hit(id focus.ID, r canvas.Rect) {
	if p.reg != nil && id != "" && !r.Empty() {
		p.reg.AddRect(string(id), r.X, r.Y, r.W, r.H, nil)
	}
}

func (p profilePainter) label(r canvas.Rect, text string) int {
	st := p.s.Subtle
	st.Attr |= canvas.Bold
	return p.cv.Text(r.X, r.Y, text, st)
}

// identity draws the handle, when the player began, the record and the facts.
func (p profilePainter) identity(l profileRects) {
	t := p.a.Look
	handle := p.v.Handle
	if handle == "" {
		handle = "UNKNOWN"
	}
	name := p.s.Ink
	name.Attr |= canvas.Bold

	if !l.Roomy {
		x := p.cv.Text(l.Handle.X, l.Handle.Y, ansi.Truncate(handle, l.Handle.W, t.Ellipsis()), name)
		if since := p.since(); since != "" && x+2+canvas.Width(since) <= l.Handle.X+l.Handle.W {
			p.cv.Text(x+2, l.Handle.Y, since, p.s.Dim)
		}
		p.recordText(l.Record)
		p.factsLine(l.Stats)
		return
	}

	p.cv.Text(l.Handle.X, l.Handle.Y, ansi.Truncate(handle, l.Handle.W, t.Ellipsis()), name)
	if since := p.since(); since != "" {
		p.cv.Text(l.Since.X, l.Since.Y, ansi.Truncate(since, l.Since.W, t.Ellipsis()), p.s.Dim)
	}
	p.label(l.RecordLabel, "RECORD")
	p.recordBig(l)
	labelW := 0
	for _, st := range p.v.Stats {
		labelW = max(labelW, canvas.Width(st.Label))
	}
	labelW += 2
	for i, st := range p.v.Stats {
		y := l.Stats.Y + i
		p.cv.Text(l.Stats.X, y, ansi.Truncate(st.Label, labelW-1, t.Ellipsis()), p.s.Dim)
		p.cv.Text(l.Stats.X+labelW, y, ansi.Truncate(st.Value, max(0, l.Stats.W-labelW), t.Ellipsis()), p.s.Ink)
	}
	for y := 0; y < l.Rule.H; y++ {
		p.cv.Text(l.Rule.X, l.Rule.Y+y, t.Border.V, p.s.Line)
	}
}

func (p profilePainter) since() string {
	if p.v.Since == "" {
		return ""
	}
	return "playing since " + p.v.Since
}

// tallyItem is one count of the record: its digits, its word and the colour it is
// drawn in.
type tallyItem struct {
	n, word string
	ink     canvas.Style
}

// tally is the three counts of the record: wins, losses and draws.
func (p profilePainter) tally() [3]tallyItem {
	rec := p.v.Shell.Record
	word := func(n int, one, many string) string {
		if n == 1 {
			return one
		}
		return many
	}
	return [3]tallyItem{
		{strconv.Itoa(rec.Wins), word(rec.Wins, "win", "wins"), p.s.Good},
		{strconv.Itoa(rec.Losses), word(rec.Losses, "loss", "losses"), p.s.Danger},
		{strconv.Itoa(rec.Draws), word(rec.Draws, "draw", "draws"), p.s.Subtle},
	}
}

// recordBig draws the record in 7-pixel digits, wins in the good colour, losses
// in the bad and draws quiet, each over its word — or, when the three counts do
// not fit the column side by side, as three lines of words, which always do.
func (p profilePainter) recordBig(l profileRects) {
	tally := p.tally()
	const gap = 3
	total := -gap
	for _, c := range tally {
		total += max(sprite.TextWidth(c.n), canvas.Width(c.word)) + gap
	}
	if total > l.Record.W {
		for i, c := range tally {
			y := l.Record.Y + i
			p.cv.Text(l.Record.X, y, c.n, c.ink)
			p.cv.Text(l.Record.X+canvas.Width(c.n)+1, y, c.word, p.s.Dim)
		}
		return
	}
	x := l.Record.X
	for _, c := range tally {
		colW := max(sprite.TextWidth(c.n), canvas.Width(c.word))
		sprite.Text(p.cv, x, l.Record.Y, c.n, sprite.Solid(c.ink.Fg))
		p.cv.Text(x, l.RecordL.Y, c.word, p.s.Dim)
		x += colW + gap
	}
}

// recordText is the record on one line: "RECORD  0 wins · 2 losses · 0 draws".
func (p profilePainter) recordText(r canvas.Rect) {
	x := p.label(r, "RECORD") + 2
	for i, c := range p.tally() {
		if i > 0 {
			x = p.cv.Text(x, r.Y, " "+p.a.Look.Glyph("dot")+" ", p.s.Faint)
		}
		x = p.cv.Text(x, r.Y, c.n, c.ink)
		x = p.cv.Text(x, r.Y, " "+c.word, p.s.Dim)
	}
}

// factsLine is the stats on one line: "games 2 · favourite 3+2 blitz".
func (p profilePainter) factsLine(r canvas.Rect) {
	if len(p.v.Stats) == 0 {
		return
	}
	parts := make([]string, len(p.v.Stats))
	for i, st := range p.v.Stats {
		parts[i] = st.Label + " " + st.Value
	}
	line := strings.Join(parts, " "+p.a.Look.Glyph("dot")+" ")
	p.cv.Text(r.X, r.Y, ansi.Truncate(line, r.W, p.a.Look.Ellipsis()), p.s.Subtle)
}

// groups draws the four groups of choices.
func (p profilePainter) groups(l profileRects) {
	t := p.a.Look

	x := p.label(l.BoardLabel, "BOARD")
	if l.Roomy {
		p.cv.Text(x+1, l.BoardLabel.Y, t.Glyph("dot")+" changes apply instantly", p.s.Faint)
	}
	for i, c := range p.v.Boards {
		if l.Roomy {
			p.boardCard(c, l.Boards[i])
		} else {
			p.boardChip(c, l.Boards[i])
		}
	}

	p.label(l.PiecesLabel, "PIECES")
	for i, c := range p.v.Pieces {
		if l.Roomy {
			p.pieceCard(c, l.Pieces[i])
		} else {
			p.chip(c.ID, strings.ToUpper(c.Name), c.Chosen, l.Pieces[i], nil)
		}
	}
	p.toggle(p.v.Labels, labelsLabel, l.Labels)

	x = p.label(l.SizeLabel, "BOARD SIZE")
	for i, c := range p.v.Sizes {
		p.chip(c.ID, strings.ToUpper(c.Name), c.Chosen, l.Sizes[i], nil)
	}
	p.cv.Text(x+1, l.SizeLabel.Y, ansi.Truncate(t.Glyph("dot")+" "+p.sizeNote(), max(0, l.SizeLabel.X+l.SizeLabel.W-x-1), t.Ellipsis()), p.s.Faint)

	p.label(l.AccessLabel, "ACCESSIBILITY")
	p.toggle(p.v.Plain, plainLabel, l.Plain)
	if l.Roomy {
		p.cv.Text(l.AccessNote.X+2, l.AccessNote.Y, ansi.Truncate(plainHint, max(0, l.AccessNote.W-2), t.Ellipsis()), p.s.Faint)
	}
}

// sizeNote says what the board size comes to on this terminal: "showing LARGE at
// 120x32". When the size asked for does not fit it says so, and what it shows
// instead. Plain mode's board is a grid a row and column larger, so the same
// terminal can resolve differently there, which is why it asks the appearance.
func (p profilePainter) sizeNote() string {
	fit := fitFor(p.a, p.w, p.h)
	note := fmt.Sprintf("showing %s at %dx%d", strings.ToUpper(fit.Effective.String()), p.w, p.h)
	if fit.Requested != theme.SizeAuto && fit.Requested != fit.Effective {
		note = fmt.Sprintf("%s does not fit, %s", strings.ToUpper(fit.Requested.String()), note)
	}
	return note
}

// noteText says a choice could not be stored. The choice is already on the screen
// and stays there; the next change tries again.
const noteText = "Not saved. Your choice still applies and is retried on your next change."

// note draws noteText in r, wrapped onto as many of its rows as it needs.
func (p profilePainter) note(r canvas.Rect) {
	if r.Empty() {
		return
	}
	lines := strings.Split(ansi.Wrap(noteText, r.W, ""), "\n")
	for i := 0; i < r.H && i < len(lines); i++ {
		p.cv.Text(r.X, r.Y+i, ansi.Truncate(strings.TrimSpace(lines[i]), r.W, p.a.Look.Ellipsis()), p.s.Warn)
	}
}

// previewSquares draws n adjacent squares of the board in appearance a, starting
// at square sq0 along rank 1, with pieces on them, each as the board would draw
// it at geometry g. It is the board's own square painter, so a preview is the
// real thing in that palette and that piece style, not a picture of it.
func previewSquares(cv *canvas.Canvas, a theme.Appearance, g BoardGeometry, x, y, sq0 int, pieces ...Piece) {
	bv := NewBoardView()
	for i, pc := range pieces {
		bv.Board[sq0+i] = Square{Piece: pc}
	}
	p := boardPainter{
		cv: cv, v: bv, a: a, g: g, cw: g.CellWidth, ch: g.CellHeight,
		styles: canvas.StylesFor(a.Look), look: spriteLook(a),
	}
	for i := range pieces {
		p.square(x+i*g.CellWidth, y, sq0+i)
	}
}

// The squares of a preview: b1 is light and c1 dark, so a white knight on b1 and
// a black pawn on c1 show a piece on each colour of the palette, and a1, b1, c1
// make dark, light, dark.
const (
	sqA1 = 0
	sqB1 = 1
	sqC1 = 2
)

// boardPreview is two squares of a palette: a knight on the light and a pawn on
// the dark.
func boardPreview(cv *canvas.Canvas, a theme.Appearance, pal theme.BoardPalette, g BoardGeometry, x, y int) {
	pa := a
	pa.Board = pal
	previewSquares(cv, pa, g, x, y, sqB1, NewPiece(Knight, White), NewPiece(Pawn, Black))
}

// boardCard draws a palette as a card with two squares of it above its name.
func (p profilePainter) boardCard(c AppearanceChoice, r canvas.Rect) {
	pal, ok := theme.PaletteByName(c.Name)
	p.card(c, r, func() {
		if ok {
			boardPreview(p.cv, p.a, pal, LargeBoardGeometry(), r.X+(r.W-2*sprite.Width)/2, r.Y+1)
		}
	})
}

// pieceCard draws a piece style as a card with three men of it, on the board the
// player has, above its name.
func (p profilePainter) pieceCard(c AppearanceChoice, r canvas.Rect) {
	style, ok := theme.ParsePieceStyle(c.Name)
	p.card(c, r, func() {
		if !ok {
			return
		}
		pa := p.a
		pa.Pieces = style
		previewSquares(p.cv, pa, LargeBoardGeometry(), r.X+(r.W-3*sprite.Width)/2, r.Y+1, sqA1,
			NewPiece(King, White), NewPiece(Knight, Black), NewPiece(Pawn, White))
	})
}

// card draws the frame of a choice's card, then its preview, then its name row:
// the marker, the name in capitals and the tick. The frame goes first because it
// fills the card.
func (p profilePainter) card(c AppearanceChoice, r canvas.Rect, preview func()) {
	t := p.a.Look
	p.hit(c.ID, r)
	focused := p.focused(c.ID)
	component.DrawCardFrame(p.cv, t, component.Card{Focused: focused, Chosen: c.Chosen}, r)
	preview()

	y := r.Y + r.H - 2
	st := p.s.Ink
	if focused || c.Chosen {
		st = p.s.Accent
	}
	st.Attr |= canvas.Bold
	if focused {
		p.cv.Text(r.X+2, y, t.Glyph("arrow"), p.s.Accent)
	}
	room := max(0, r.W-component.CardInsetX-component.CardInsetRight-2)
	x := p.cv.Text(r.X+component.CardInsetX, y, ansi.Truncate(strings.ToUpper(c.Name), room, t.Ellipsis()), st)
	if c.Chosen {
		p.cv.Text(x+1, y, t.Glyph("check"), p.s.Accent)
	}
}

// boardChip draws a palette as one row: two small squares of it, then its name.
func (p profilePainter) boardChip(c AppearanceChoice, r canvas.Rect) {
	pal, ok := theme.PaletteByName(c.Name)
	if p.a.Plain() || !ok {
		p.chip(c.ID, strings.ToUpper(c.Name), c.Chosen, r, nil)
		return
	}
	p.chip(c.ID, strings.ToUpper(c.Name), c.Chosen, r, func(x, y int) int {
		boardPreview(p.cv, p.a, pal, CompactBoardGeometry(), x, y)
		return profileSwatchW
	})
}

// chip draws a one-row choice in r: the marker slot, an optional swatch, the
// name and the tick slot. Focus is the lifted fill with the marker and the accent
// colour; a chosen choice is the dim brass fill with a tick; one that is both
// keeps the lift, since a fill can only be one of them, and shows the tick. With no
// colour the marker and the tick are all that is left, and enough.
func (p profilePainter) chip(id focus.ID, text string, chosen bool, r canvas.Rect, swatch func(x, y int) int) {
	t := p.a.Look
	p.hit(id, r)
	focused := p.focused(id)

	ink := p.s.Ink
	switch {
	case focused:
		p.cv.FillBG(r, t.Lift)
		ink = p.s.Accent
	case chosen:
		p.cv.FillBG(r, t.AccentDim)
		ink.Fg = t.Ink
	}
	ink.Attr |= canvas.Bold

	if focused {
		p.cv.Text(r.X+1, r.Y, t.Glyph("arrow"), p.s.Accent)
	}
	x := r.X + 3
	if swatch != nil {
		x += swatch(x, r.Y) + 1
	}
	x = p.cv.Text(x, r.Y, text, ink)
	if chosen {
		tick := ink
		p.cv.Text(x+1, r.Y, t.Glyph("check"), tick)
	}
}

// toggle draws an on/off switch in r: the marker slot, a box that is [x] or [ ],
// and its label, with a hint after it when there is room.
func (p profilePainter) toggle(tg ProfileToggle, label string, r canvas.Rect) {
	t := p.a.Look
	p.hit(tg.ID, r)
	focused := p.focused(tg.ID)
	ink := p.s.Subtle
	if focused {
		p.cv.FillBG(r, t.Lift)
		ink = p.s.Accent
		p.cv.Text(r.X+1-1, r.Y, t.Glyph("arrow"), p.s.Accent)
	}
	box := "[ ]"
	if tg.On {
		box = "[x]"
		ink = p.s.Accent
	}
	ink.Attr |= canvas.Bold
	x := p.cv.Text(r.X+2, r.Y, box, ink)
	x = p.cv.Text(x+1, r.Y, label, ink)
	if hint := labelsHintFor(label); hint != "" && r.X+r.W-x-1 >= canvas.Width(hint) {
		p.cv.Text(x+1, r.Y, hint, p.s.Faint)
	}
}

// labelsHintFor is the hint that follows a switch's label, if it has one.
func labelsHintFor(label string) string {
	if label == labelsLabel {
		return labelsHint
	}
	return ""
}
