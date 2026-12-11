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

// BotToken is one of the pieces on the Play a Bot card: a bot as the piece that
// stands for it, with the word for how strong it is. Clicking or pressing
// enter on one opens setup with that opponent chosen.
type BotToken struct {
	ID    focus.ID
	Piece PieceType
	// Name is the strength in words, "NORMAL", drawn beside the piece.
	Name string
	// Persona, Level, LevelName and Blurb are what the mini ladder shows for the
	// bot when the card has the room to list them: its name ("BISHOP"), its
	// strength ("3", "normal") and the line about how it plays.
	Persona, LevelName, Blurb string
	Level                     int
}

// PlayView is the landing tab: an optional Resume, Play a Bot with its
// opponents, and Multiplayer, beside the hero.
type PlayView struct {
	Shell ShellView
	// Resume is nil when there is no unfinished game: the honest empty state is
	// simply not showing the card.
	Resume  *ResumeCard
	PlayBot component.Control
	Bots    []BotToken
	Multi   component.Control
}

// ResumeID is the Resume card's semantic id: the page draws it, and the model
// focuses it.
const ResumeID focus.ID = "content.resume"

// The Play page's fixed geometry, in cells.
const (
	playLeftMax   = 64 // the card column when there is a hero beside it
	playCardsMax  = 80 // the card column when there is not
	playHeroGap   = 3  // between the cards and the hero
	playHeroMinW  = 36 // the narrowest hero: the wordmark is 35 wide
	playHeroMinCW = 100
	thumbGap      = 2 // between the position thumbnail and the card's text
)

// Heights of each card, richest first. A page takes the richest combination
// that fits, so the cards lose detail in a fixed order as the terminal shrinks
// instead of one of them being clipped.
//
// Resume 11: title, opponent, meta, air, the clock in big digits, a caption, and
// a thumbnail beside it all. 8 with big digits: one line of everything, the
// digits under a row of air, no thumbnail. 8 without them (plain mode): the same
// rows as 11 with the clock as a line of text, no thumbnail. 5: one line of
// everything and the clock as a line of text. A card is never taller than what
// it draws, so a clock of text does not sit in the space made for digits.
//
// Play a Bot, as a ladder (a persona to a rung of three rows, a row of air
// between rungs): 4n+4 rows for n bots, with the copy on its own line and a row
// of air under it; 4n+3 with the copy beside the title. Rungs with no air between
// them run the pieces into one column, so a page too short for either has the
// row of pieces instead. As a row of pieces: 8 with the copy on its own line and a row of
// air, 7 with the copy beside the title, 4 with one-row tokens.
// Multiplayer 4: the copy under the title. 3: the title alone.
var (
	multiHeights = [...]int{4, 3}
)

// resumeShape is what a Resume card has to show, which decides how tall it needs
// to be.
type resumeShape uint8

const (
	shapeNone resumeShape = iota
	shapeTimed
	shapeUntimed
	shapeLoading
)

// playSpec is what the layout needs to know about the page's content: the shape
// of the Resume card, whether there is colour to draw big digits and a thumbnail
// with, and how many bots there are to list.
type playSpec struct {
	Resume resumeShape
	Plain  bool
	Bots   int
}

// specOf reads a view's playSpec.
func specOf(v PlayView, plain bool) playSpec {
	sp := playSpec{Plain: plain, Bots: len(v.Bots)}
	switch {
	case v.Resume == nil:
	case v.Resume.Loading:
		sp.Resume = shapeLoading
	case v.Resume.Untimed:
		sp.Resume = shapeUntimed
	default:
		sp.Resume = shapeTimed
	}
	return sp
}

// resumeHeightsFor are the heights a Resume card of the spec may have, richest
// first.
func resumeHeightsFor(sp playSpec) []int {
	switch {
	case sp.Resume == shapeLoading:
		return []int{4}
	case sp.Plain:
		return []int{8, 5}
	case sp.Resume == shapeUntimed:
		return []int{11, 5} // the thumbnail wants 11 rows; without it, 5 say it all
	}
	return []int{11, 8}
}

// botVariant is one height of the Play a Bot card and, for a ladder, the rows
// between one bot and the next.
type botVariant struct{ h, stride int }

func botVariantsFor(n int, plain bool) []botVariant {
	var out []botVariant
	if n > 0 {
		out = append(out, botVariant{4*n + 4, 4}, botVariant{4*n + 3, 4})
	}
	out = append(out, botVariant{8, 0}, botVariant{7, 0})
	if plain {
		// Plain tokens are boxes, and a box on the card's last row would touch the
		// card's border and double it: every variant with boxes gets a row of air.
		for i := range out {
			out[i].h++
		}
	}
	return append(out, botVariant{4, 0})
}

// plainTokenAir is the row a plain card keeps between its token boxes and its
// bottom border.
func plainTokenAir(plain bool, tokenRows int) int {
	if plain && tokenRows >= 3 {
		return 1
	}
	return 0
}

// PlayHasLadder reports whether the Play page at w by h lists the bots as a
// ladder, one focusable row each. The model asks, so that its arrow keys walk
// what is on screen.
func PlayHasLadder(w, h int, resume *ResumeCard, plain bool, bots int) bool {
	if !Fits(w, h) {
		return false
	}
	v := PlayView{Resume: resume, Bots: make([]BotToken, bots)}
	return layoutPlay(layoutShell(w, h), specOf(v, plain)).Ladder > 0
}

// playRects is where every part of the Play page sits at one terminal size.
type playRects struct {
	Resume, Bot, Multi canvas.Rect // empty when absent
	Hero               heroRects
	TokenRows          int // 3 for sprite tokens, 1 for one-row tokens
	Ladder             int // 0 for a row of pieces; else the rows from one bot to the next
}

// heroRects is the hero composition's parts, all inside Region.
type heroRects struct {
	Region              canvas.Rect
	Knight, Floor, Mark canvas.Rect
	Tagline             canvas.Rect
	KnightW, KnightH    int // in pixels
	Shown, HasFloor     bool
	axis                int
	wordmarkW, taglineW int
}

// heroTier is one size of hero: the knight in pixels, the floor in cells.
type heroTier struct {
	knightW, knightH, floorW int
}

// heroTiers are the sizes of hero, largest first. The knight is a fixed set of
// sizes so its rasterisation can be shared by every session; a floor of zero
// width is none.
var heroTiers = [...]heroTier{
	{40, 46, 56},
	{30, 34, 48},
	{22, 24, 36},
	{18, 20, 0},
}

const (
	floorRows = 2
	wordRows  = sprite.TextRows
)

// rows is the height of a hero of the tier: the knight, the floor and a row of
// air under it, the wordmark and the tagline.
func (t heroTier) rows() int {
	n := sprite.KnightRows(t.knightH) + wordRows + 1 // the tagline
	if t.floorW > 0 {
		n += floorRows + 1
	} else {
		n++ // air between the knight's plinth and the wordmark
	}
	return n
}

const taglineText = "chess over ssh, with a real clock"

// layoutPlay measures the Play page: the card column, the hero beside it where
// there is room, and the vertical placement of each, centred in the page.
func layoutPlay(r shellRects, sp playSpec) playRects {
	page := r.Page
	var pr playRects
	hasResume := sp.Resume != shapeNone

	// Columns.
	inner := r.CW - 2*shellMargin
	heroW := 0
	leftW := min(inner, playCardsMax)
	leftX := r.X0 + (r.CW-leftW)/2
	if r.CW >= playHeroMinCW {
		leftW = min(playLeftMax, inner-playHeroGap-playHeroMinW)
		leftX = r.X0 + shellMargin
		heroW = inner - leftW - playHeroGap
	}

	// Rows: the richest heights that fit, with a row of air above them when
	// there is one to spare.
	rh, bv, mh := pickPlayHeights(page.H, sp)
	bh := bv.h
	total := bh + 1 + mh
	if hasResume {
		total += rh + 1
	}
	top := page.Y + max(0, page.H-total+1)/2
	if sp.Plain {
		top = page.Y + max(1, (page.H-total)/2)
	}
	y := top
	if hasResume {
		pr.Resume = canvas.Rect{X: leftX, Y: y, W: leftW, H: rh}
		y += rh + 1
	}
	pr.Bot = canvas.Rect{X: leftX, Y: y, W: leftW, H: bh}
	y += bh + 1
	pr.Multi = canvas.Rect{X: leftX, Y: y, W: leftW, H: mh}
	pr.TokenRows = 3
	if bh < 7 {
		pr.TokenRows = 1
	}
	pr.Ladder = bv.stride

	if heroW > 0 {
		pr.Hero = layoutHero(canvas.Rect{X: leftX + leftW + playHeroGap, Y: page.Y, W: heroW, H: page.H})
	}
	return pr
}

// pickPlayHeights chooses the card heights for a page of rows rows. Richer
// cards come first and fit with a row of air above them if they can; the last
// resort is the leanest set, whatever the page.
func pickPlayHeights(rows int, sp playSpec) (resume int, bot botVariant, multi int) {
	hasResume := sp.Resume != shapeNone
	resumes := []int{0}
	if hasResume {
		resumes = resumeHeightsFor(sp)
	}
	bots := botVariantsFor(sp.Bots, sp.Plain)
	// Cards stand clear of the rules above and below the page: a row of air at
	// each end in plain mode, where a border beside a rule would double it, and
	// at least the one above elsewhere.
	air := 1
	if sp.Plain {
		air = 2
	}
	// Resume is the card to thin first, then the bots, then Multiplayer: the
	// page keeps a ladder or a thumbnail only if it fits beside the others.
	for _, rh := range resumes {
		for _, bv := range bots {
			for _, mh := range multiHeights {
				total := bv.h + 1 + mh
				if hasResume {
					total += rh + 1
				}
				if total+air <= rows {
					return rh, bv, mh
				}
			}
		}
	}
	return resumes[len(resumes)-1], bots[len(bots)-1], multiHeights[len(multiHeights)-1]
}

// layoutHero places the hero in region, choosing the largest tier whose width
// and height fit and centring it. The hero is left unshown when none does.
func layoutHero(region canvas.Rect) heroRects {
	hr := heroRects{Region: region}
	for _, t := range heroTiers {
		if t.rows()+1 > region.H || max(t.floorW, playHeroMinW) > region.W {
			continue
		}
		hr.Shown = true
		hr.KnightW, hr.KnightH = t.knightW, t.knightH
		hr.HasFloor = t.floorW > 0
		hr.axis = region.X + region.W/2
		y := region.Y + max(0, region.H-t.rows()+1)/2

		kRows := sprite.KnightRows(t.knightH)
		hr.Knight = canvas.Rect{X: hr.axis - t.knightW/2, Y: y, W: t.knightW, H: kRows}
		y += kRows
		if hr.HasFloor {
			hr.Floor = canvas.Rect{X: hr.axis - t.floorW/2, Y: y, W: t.floorW, H: floorRows}
			y += floorRows
		}
		y++ // air between the floor (or the plinth) and the wordmark
		hr.wordmarkW = sprite.TextWidth("GAMBIT")
		hr.Mark = canvas.Rect{X: hr.axis - hr.wordmarkW/2, Y: y, W: hr.wordmarkW, H: wordRows}
		y += wordRows
		hr.taglineW = canvas.Width(taglineText)
		hr.Tagline = canvas.Rect{X: hr.axis - hr.taglineW/2, Y: y, W: hr.taglineW, H: 1}
		return hr
	}
	return hr
}

// RenderPlay is PaintPlay as the string a terminal is sent.
func RenderPlay(v PlayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) string {
	return PaintPlay(v, a, w, h, reg...).String()
}

// PaintPlay paints the Play tab: the shell, a column of cards (Resume when
// there is a game, Play a Bot, Multiplayer) and the hero beside it.
func PaintPlay(v PlayView, a theme.Appearance, w, h int, reg ...*hitbox.Registry) Frame {
	r := optionalRegistry(reg)
	return paintDashboard(a, v.Shell, w, h, r, func(cv *canvas.Canvas, sr shellRects) {
		pr := layoutPlay(sr, specOf(v, a.Plain()))
		p := playPainter{cv: cv, a: a, v: v, s: canvas.StylesFor(a.Look), reg: r}
		if v.Resume != nil {
			p.resume(*v.Resume, pr.Resume)
		}
		p.bot(pr.Bot, pr.TokenRows, pr.Ladder)
		p.multi(pr.Multi)
		if pr.Hero.Shown {
			p.hero(pr.Hero)
		}
	})
}

// playPainter draws the Play page's parts with everything they share resolved.
type playPainter struct {
	cv  *canvas.Canvas
	a   theme.Appearance
	v   PlayView
	s   canvas.Styles
	reg *hitbox.Registry
}

func (p playPainter) focused(id focus.ID) bool {
	return p.v.Shell.Focus.Item == id && id != ""
}

func (p playPainter) hit(id focus.ID, r canvas.Rect) {
	if p.reg != nil && id != "" && !r.Empty() {
		p.reg.AddRect(string(id), r.X, r.Y, r.W, r.H, nil)
	}
}

// resume draws the Resume card: who it is against, how it stands, your clock in
// big digits and a thumbnail of the position.
func (p playPainter) resume(c ResumeCard, r canvas.Rect) {
	card := component.Card{Title: "RESUME", Focused: p.focused(ResumeID)}
	switch {
	case c.Loading:
	case c.YourMove:
		card.Chip, card.ChipVariant = "YOUR MOVE", component.Warning
	default:
		card.Badge = "THEIR MOVE"
	}
	body := component.DrawCard(p.cv, p.a.Look, card, r)
	p.hit(ResumeID, r)
	if body.Empty() {
		return
	}
	s := p.s

	if c.Loading {
		p.cv.Text(body.X, body.Y, ansi.Truncate("Loading your unfinished game"+p.a.Look.Ellipsis(), body.W, ""), s.Dim)
		return
	}

	// The thumbnail takes the right-hand end of a card tall enough to hold it.
	textW := body.W
	if r.H >= 11 && !p.cv.Plain() {
		tx := r.X + r.W - 3 - sprite.MiniWidth
		textW = tx - thumbGap - body.X
		board := new([64]sprite.Piece)
		for i, pc := range c.Board {
			board[i] = sprite.Piece(pc)
		}
		sprite.MiniBoard(p.cv, tx, r.Y+2, board, c.Flipped, miniLook(p.a))
	}

	opp := "vs " + c.Opponent
	colour := ""
	if c.Colour != "" {
		colour = "you play " + c.Colour
	}
	move := "move " + strconv.Itoa(c.Move)

	clock := clockLabel(p.a, PlayerCard{ClockMs: c.ClockMs, Untimed: c.Untimed})
	digits := !p.cv.Plain() && !c.Untimed
	caption := "your clock is running"
	if !c.YourMove {
		caption = "waiting for " + c.Opponent
	}
	if c.Untimed {
		caption = "no clock to run"
	}
	ell := p.a.Look.Ellipsis()

	// The rich card is title, opponent, meta, air, the clock and a caption; the
	// compact one has a single line for the title and everything else, the clock
	// under a row of air, and the caption beside it. Which one is drawn follows
	// from the height the layout gave: a card is as tall as what it draws.
	if r.H >= 11 || (r.H == 8 && !digits) {
		p.opponentLine(body.X, body.Y, textW, opp, c.Detail)
		// The meta line gives up its words before it gives up a fact: "you play
		// white", then "white", then the side altogether.
		meta := firstFit(textW, joinParts(" · ", c.TimeControl, move, colour),
			joinParts(" · ", c.TimeControl, move, c.Colour), joinParts(" · ", c.TimeControl, move))
		p.cv.Text(body.X, body.Y+1, ansi.Truncate(meta, textW, ell), s.Subtle)
		textRow, captionRow := body.Y+3, body.Y+4
		if r.H >= 11 { // the text stands where the digits would, under the thumbnail's eye
			textRow, captionRow = body.Y+4, body.Y+7
		}
		p.clock(body.X, body.Y+3, textRow, clock, digits, c)
		p.cv.Text(body.X, captionRow, ansi.Truncate(caption, textW, ell), s.Dim)
		return
	}
	x := r.X + component.CardInsetX + canvas.Width("RESUME") + 2
	end := r.X + r.W - component.CardInsetRight - 1
	if card.Chip != "" {
		end -= component.ChipWidth(card.Chip) + 1
	} else if card.Badge != "" {
		end -= component.BadgeWidth(card.Badge) + 1
	}
	short := fitDetail(c.Detail, 13) // "bot · level 3"
	line := firstFit(end-x,
		joinParts(" · ", opp, c.Detail, c.TimeControl, move, colour),
		joinParts(" · ", opp, short, c.TimeControl, move, colour),
		joinParts(" · ", opp, c.TimeControl, move, c.Colour),
		joinParts(" · ", opp, c.TimeControl, move), opp)
	p.cv.Text(x, r.Y+1, ansi.Truncate(line, max(0, end-x), ell), s.Ink)
	clockW, capRow := canvas.Width(clock), body.Y+1
	if digits {
		clockW, capRow = sprite.TextWidth(clock), body.Y+2 // beside the digits' middle
	}
	p.clock(body.X, body.Y+1, body.Y+1, clock, digits, c)
	capX := body.X + clockW + 3
	p.cv.Text(capX, capRow, ansi.Truncate(caption, max(0, body.X+body.W-capX), ell), s.Dim)
}

// firstFit is the first of the candidates that is at most w wide, or the last.
func firstFit(w int, candidates ...string) string {
	for _, c := range candidates {
		if canvas.Width(c) <= w {
			return c
		}
	}
	return candidates[len(candidates)-1]
}

// opponentLine draws "vs BISHOP" in bold ink and the detail after it, with the
// detail losing parts from its end, and then going, before the name is cut.
func (p playPainter) opponentLine(x, y, w int, opp, detail string) {
	name := p.s.Ink
	name.Attr |= canvas.Bold
	opp = ansi.Truncate(opp, w, p.a.Look.Ellipsis())
	end := p.cv.Text(x, y, opp, name)
	if room := x + w - end - 2; room > 0 && detail != "" {
		p.cv.Text(end+2, y, fitDetail(detail, room), p.s.Subtle)
	}
}

// clock draws the player's time: in 7-pixel digits when there is colour for
// them, otherwise as bold text. The colour follows the board's plates: the
// danger colour under ten seconds, the warm one while it is your move, muted
// while it waits. The digits stand four rows tall from y; as text it is the one
// line textRow.
func (p playPainter) clock(x, y, textRow int, label string, digits bool, c ResumeCard) {
	t := p.a.Look
	col := t.Dim
	switch {
	case !c.Untimed && c.ClockMs < 10000:
		col = t.Danger
	case c.YourMove:
		col = t.Warn
	}
	if digits {
		sprite.Text(p.cv, x, y, label, sprite.Solid(col))
		return
	}
	st := canvas.Style{Fg: col, Attr: canvas.Bold}
	if c.Untimed {
		st = p.s.Ink
		st.Attr |= canvas.Bold
	}
	p.cv.Text(x, textRow, label, st)
}

// bot draws the Play a Bot card: the copy and the opponents as pieces, each a
// target of its own on top of the card's.
func (p playPainter) bot(r canvas.Rect, tokenRows, ladder int) {
	c := p.v.PlayBot
	id := c.ID
	card := component.Card{Title: c.Title, Focused: p.focused(id)}
	body := component.DrawCard(p.cv, p.a.Look, card, r)
	p.hit(id, r)
	if body.Empty() {
		return
	}
	t := p.a.Look
	// h is the card's height without the air a plain card keeps under its boxes.
	// With room the copy is a line of its own and a row of air separates it from
	// the pieces; in a shorter card it moves up beside the title.
	h := r.H - plainTokenAir(p.cv.Plain(), tokenRows)
	inline := h < 8
	if ladder > 0 {
		inline = h < 4*len(p.v.Bots)+4
	}
	tokenY := body.Y + 2
	if inline {
		tokenY = body.Y + 1
		if r.H < 7 && ladder == 0 {
			tokenY = body.Y
		}
		x := r.X + component.CardInsetX + canvas.Width(c.Title) + 2
		if room := r.X + r.W - component.CardInsetRight - x; room > 0 {
			p.cv.Text(x, r.Y+1, trimClauses(c.Description, room), p.s.Subtle)
		}
	} else {
		p.cv.Text(body.X, body.Y, ansi.Truncate(c.Description, body.W, t.Ellipsis()), p.s.Subtle)
	}

	n := len(p.v.Bots)
	if n == 0 {
		return
	}
	if ladder > 0 {
		for i, b := range p.v.Bots {
			p.rung(b, body.X, tokenY+i*ladder, body.W)
		}
		return
	}
	x := body.X
	for i, adv := range tokenAdvances(p.v.Bots, body.W, tokenRows) {
		p.token(p.v.Bots[i], x, tokenY, tokenRows)
		x += adv
	}
}

// rung is one bot on the card's ladder: its piece, its name, how it plays and its
// level, three rows tall and as wide as the card's body. The whole rung is the
// target, and focus is the same three cues as a token's: a ▸ before the name, the
// name in bold brass and brass notches on the piece.
func (p playPainter) rung(b BotToken, x, y, w int) {
	t := p.a.Look
	focused := p.focused(b.ID)
	var marks sprite.Marks
	name := p.s.Ink
	if focused {
		marks, name = sprite.Selected, p.s.Accent
		p.cv.Text(x+sprite.Width, y+1, t.Glyph("arrow"), p.s.Accent)
	}
	name.Attr |= canvas.Bold
	drawToken(p.cv, p.a, x, y, sprite.Of(sprite.Kind(b.Piece), true), marks)

	tx := x + sprite.Width + 2
	room := max(0, x+w-tx)
	persona := b.Persona
	if persona == "" {
		persona = b.Name
	}
	p.cv.Text(tx, y, ansi.Truncate(persona, room, t.Ellipsis()), name)
	p.cv.Text(tx, y+1, ansi.Truncate(b.Blurb, room, t.Ellipsis()), p.s.Subtle)
	level := "level " + strconv.Itoa(b.Level)
	if b.LevelName != "" {
		level += " " + t.Glyph("dot") + " " + b.LevelName
	}
	if b.Level > 0 {
		p.cv.Text(tx, y+2, ansi.Truncate(level, room, t.Ellipsis()), p.s.Faint)
	}
	p.hit(b.ID, canvas.Rect{X: x, Y: y, W: w, H: sprite.Height})
}

// tokenWidth is the room one token needs: its piece, a cell for the focus
// marker and its name.
func tokenWidth(b BotToken, rows int) int {
	piece := sprite.Width
	if rows < sprite.Height {
		piece = 3
	}
	return piece + 1 + canvas.Width(b.Name)
}

// tokenAdvances is how far apart the tokens start: each as wide as it needs, and
// the room left over shared out as the gap between them, from two cells (the
// narrowest a name and the next piece can sit) to five, so three bots on a card
// made for four are not spread across it, and four on a narrow card are not
// jammed together.
func tokenAdvances(bots []BotToken, w, rows int) []int {
	out := make([]int, len(bots))
	need := 0
	for i, b := range bots {
		out[i] = tokenWidth(b, rows)
		need += out[i]
	}
	gap := 2
	if len(bots) > 1 {
		gap = max(2, min(5, (w-need)/(len(bots)-1)))
	}
	for i := range out {
		out[i] += gap
	}
	return out
}

// token draws one opponent: the piece, and its strength's name beside it.
// Focus is a ▸ before the name, the name in bold brass, and brass notches on
// the piece, so it does not rest on colour.
func (p playPainter) token(b BotToken, x, y, rows int) {
	t := p.a.Look
	focused := p.focused(b.ID)
	nameSt := p.s.Dim
	if focused {
		nameSt = p.s.Accent
	}
	kind := sprite.Kind(b.Piece)
	var hit canvas.Rect
	if rows >= sprite.Height {
		var marks sprite.Marks
		if focused {
			marks = sprite.Selected
		}
		drawToken(p.cv, p.a, x, y, sprite.Of(kind, true), marks)
		if focused {
			p.cv.Text(x+sprite.Width, y+1, t.Glyph("arrow"), p.s.Accent)
		}
		p.cv.Text(x+sprite.Width+1, y+1, b.Name, nameSt)
		hit = canvas.Rect{X: x, Y: y, W: sprite.Width + 1 + canvas.Width(b.Name), H: sprite.Height}
	} else {
		w := drawMiniToken(p.cv, p.a, x, y, sprite.Of(kind, true))
		if focused {
			p.cv.Text(x+w, y, t.Glyph("arrow"), p.s.Accent)
		}
		p.cv.Text(x+w+1, y, b.Name, nameSt)
		hit = canvas.Rect{X: x, Y: y, W: w + 1 + canvas.Width(b.Name), H: 1}
	}
	p.hit(b.ID, hit)
}

// multi draws the locked Multiplayer card.
func (p playPainter) multi(r canvas.Rect) {
	c := p.v.Multi
	card := component.Card{Title: c.Title, Locked: c.Locked, Focused: p.focused(c.ID)}
	if c.Locked {
		card.Badge = "IN BETA"
	}
	body := component.DrawCard(p.cv, p.a.Look, card, r)
	p.hit(c.ID, r)
	if body.Empty() || r.H < 4 || c.Description == "" {
		return
	}
	st := p.s.Faint
	if card.Focused || !c.Locked {
		st = p.s.Dim
	}
	p.cv.Text(body.X, body.Y, ansi.Truncate(c.Description, body.W, p.a.Look.Ellipsis()), st)
}

// hero draws the knight on its plinth, the floor, the wordmark and the tagline.
// It is decoration: nothing here is a target or can take focus.
func (p playPainter) hero(h heroRects) {
	t := p.a.Look
	if !p.cv.Plain() {
		sprite.DrawKnight(p.cv, h.Knight.X, h.Knight.Y, h.KnightW, h.KnightH,
			sprite.HeroLook{Brass: t.Accent, BrassDim: t.AccentDim})
		if h.HasFloor {
			sprite.DrawFloor(p.cv, h.Floor.X, h.Floor.Y, h.Floor.W, h.Floor.H, p.floorLook())
		}
		sprite.Text(p.cv, h.Mark.X, h.Mark.Y, "GAMBIT", wordmarkInk(t))
	} else {
		// No colour, no pixels: the name, plainly.
		st := p.s.Accent
		p.cv.TextCentred(h.Region.X, h.Mark.Y+1, h.Region.W, "G A M B I T", st)
	}
	p.cv.Text(h.Tagline.X, h.Tagline.Y, taglineText, p.s.Dim)
}

func (p playPainter) floorLook() sprite.FloorLook {
	b := p.a.Board
	return sprite.FloorLook{Light: b.LightSquare, Dark: b.DarkSquare, Ground: p.a.Look.Bg}
}

// wordmarkInk is the brass gradient of the GAMBIT wordmark: the accent lightened
// a quarter at the top of the letters and darkened a quarter at the bottom,
// derived from the theme's accent so it stays brass in any chrome. The
// proportions are the ones that stay gold in 256 colours: every one of its seven
// rows quantises to a gold or tan (the first choice wandered through olive and
// rose), which TestWordmarkStaysGoldInANSI256 pins.
func wordmarkInk(t theme.Look) sprite.Ink {
	return sprite.Gradient(theme.Mix(t.Accent, "#ffffff", 0.25), theme.Mix(t.Accent, "#000000", 0.25))
}

// miniLook is the palette of the position thumbnail: the board's own squares
// and men. (They were pulled toward the ground so the thumbnail receded; a dark
// brown pulled that way has no cell in a 256-colour palette and lands on olive,
// so they are left as they are.)
func miniLook(a theme.Appearance) sprite.MiniLook {
	b := a.Board
	return sprite.MiniLook{Light: b.LightSquare, Dark: b.DarkSquare, White: b.LightPiece, Black: b.DarkPiece}
}

// trimClauses fits a sentence of comma-separated clauses into w columns by
// dropping clauses from its end ("Four bots, five time controls, a real clock."
// becomes "Four bots, five time controls." and then "Four bots."), so a line
// that is too long loses a whole thought rather than ending in an ellipsis.
// A sentence whose first clause is still too long is cut to w.
func trimClauses(s string, w int) string {
	for canvas.Width(s) > w {
		i := strings.LastIndex(s, ", ")
		if i < 0 {
			return ansi.Truncate(s, w, "")
		}
		s = s[:i] + "."
	}
	return s
}

// joinParts joins the non-empty parts with sep.
func joinParts(sep string, parts ...string) string {
	var out []string
	for _, s := range parts {
		if s != "" {
			out = append(out, s)
		}
	}
	return strings.Join(out, sep)
}

// fitDetail fits a chain of " · "-separated parts into w columns by dropping
// parts from the end, and returns "" when not even the first fits.
func fitDetail(detail string, w int) string {
	parts := strings.Split(detail, " · ")
	for n := len(parts); n > 0; n-- {
		if s := strings.Join(parts[:n], " · "); canvas.Width(s) <= w {
			return s
		}
	}
	return ""
}
