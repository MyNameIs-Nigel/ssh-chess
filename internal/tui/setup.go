package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Setup: the new-game page that turns an opponent, a time control and a side
// into a match. It is one page: every choice is on it at once and is a target,
// grouped into sections (the opponent ladder, the time controls, the sides and
// START). Everything is stored by stable content id, never by slice index, so a
// reload of the data cannot move a choice under the player.
//
// Focus ids name the choice: setup.opponent.3, setup.time.blitz-3-2,
// setup.colour.white and setup.start. Each section is its own focus region, so
// the arrow keys move within a section and clamp at its ends, and Tab moves
// between sections.

// setupState is everything setup owns between renders. It survives returning to
// Play and reopening setup during the same session (and a successful match start
// keeps it for Rematch), but is never persisted to SQLite.
type setupState struct {
	OpponentID    int
	TimeControlID string
	Colour        colourChoice
	Focus         focus.State
	Starting      bool
	// Invoker is the Play control that opened setup, and where esc puts focus
	// back.
	Invoker focus.ID
}

// The setup sections, in the order Tab walks them.
const (
	secOpponent focus.Region = "setup.opponent"
	secTime     focus.Region = "setup.time"
	secColour   focus.Region = "setup.colour"
	secStart    focus.Region = "setup.start"
)

var setupSections = []focus.Region{secOpponent, secTime, secColour, secStart}

const (
	opponentPrefix = "setup.opponent."
	timePrefix     = "setup.time."
	colourPrefix   = "setup.colour."
	startID        = focus.ID("setup.start")
)

// defaultOpponent is the level setup starts on: Normal, the middle of the
// ladder.
const defaultOpponent = 3

func opponentFocusID(level int) focus.ID { return focus.ID(opponentPrefix + strconv.Itoa(level)) }
func timeFocusID(id string) focus.ID     { return focus.ID(timePrefix + id) }
func colourFocusID(c colourChoice) focus.ID {
	return focus.ID(colourPrefix + c.id())
}

// regionOfSetupID is the section an id belongs to.
func regionOfSetupID(id focus.ID) focus.Region {
	s := string(id)
	switch {
	case strings.HasPrefix(s, opponentPrefix):
		return secOpponent
	case strings.HasPrefix(s, timePrefix):
		return secTime
	case strings.HasPrefix(s, colourPrefix):
		return secColour
	}
	return secStart
}

// initSetup seeds setup state the first time a session reaches it, or reconciles
// it if content has changed underneath an already-open session.
func (g *Game) initSetup() {
	if g.setup.OpponentID == 0 {
		g.setup.OpponentID = defaultOpponent
	}
	g.reconcileSetup()
	if g.setup.Focus.Item == "" {
		g.setup.Focus = g.sectionFocus(secOpponent)
	}
	g.setup.Focus = focus.Reconcile(g.setup.Focus, g.setupLayout())
}

// openSetup enters setup from a Play control. level is the opponent to preselect
// (a bot's piece was chosen), or 0 to keep whatever setup already holds.
func (g *Game) openSetup(invoker focus.ID, level int) {
	g.screen = scrSetup
	g.setup.Invoker = invoker
	g.setup.Starting = false
	if level != 0 {
		g.setup.OpponentID = level
	}
	g.initSetup()
	g.setup.Focus = g.sectionFocus(secOpponent)
}

// reconcileSetup snaps OpponentID/TimeControlID back to a valid configured value
// when content reloaded out from under a chosen id: on a reload or a missing id,
// the first valid configured value, with the summary showing what that is.
func (g *Game) reconcileSetup() {
	if _, ok := g.deps.Content.BotLevel(g.setup.OpponentID); !ok {
		g.setup.OpponentID = g.setupLevel().ID
	}
	if _, ok := g.deps.Content.TimeControl(g.setup.TimeControlID); !ok {
		g.setup.TimeControlID = g.setupTimeControl().ID
	}
}

// setupLevel resolves the chosen opponent, falling back to the first configured
// level, and finally to a literal placeholder so a renderer can never be handed
// a level that panics: empty bot data gives a disabled START, never a panic.
func (g *Game) setupLevel() content.BotLevel {
	if lv, ok := g.deps.Content.BotLevel(g.setup.OpponentID); ok {
		return lv
	}
	if len(g.deps.Content.BotLevels) > 0 {
		return g.deps.Content.BotLevels[0]
	}
	return content.BotLevel{ID: 1, Name: "Low", NativeDepth: 1}
}

func (g *Game) setupTimeControl() content.TimeControl {
	if tc, ok := g.deps.Content.TimeControl(g.setup.TimeControlID); ok {
		return tc
	}
	if len(g.deps.Content.TimeControls) > 0 {
		return g.deps.Content.TimeControls[0]
	}
	return content.TimeControl{ID: "untimed", Label: "UNTIMED", Untimed: true}
}

// sectionFocus is where Tab lands in a section: on the choice that is chosen
// there, so focus starts on the current value and a pass through the page
// changes nothing.
func (g *Game) sectionFocus(sec focus.Region) focus.State {
	var id focus.ID
	switch sec {
	case secOpponent:
		id = opponentFocusID(g.setupLevel().ID)
	case secTime:
		id = timeFocusID(g.setupTimeControl().ID)
	case secColour:
		id = colourFocusID(g.setup.Colour)
	default:
		id = startID
	}
	return focus.State{Region: sec, Item: id}
}

// timeControlBlurb is a plain clock explanation, "3 minutes + 2 seconds per
// move". Untimed says explicitly that neither player can flag.
func timeControlBlurb(tc content.TimeControl) string {
	if tc.Untimed {
		return "No clock. Neither player can flag."
	}
	mins := tc.InitialMs / 60000
	secs := (tc.InitialMs % 60000) / 1000
	unit := "minute"
	if mins != 1 {
		unit = "minutes"
	}
	blurb := fmt.Sprintf("%d %s", mins, unit)
	if secs > 0 {
		blurb += fmt.Sprintf(" %d seconds", secs)
	}
	if tc.IncrementMs > 0 {
		blurb += fmt.Sprintf(" + %d seconds per move", tc.IncrementMs/1000)
	}
	return blurb
}

// seatFor resolves the chosen colour into a seat, using the game's own seeded
// picker for RANDOM so a test can pin it. It is called at most once per Start
// activation (from startMatchCmd, itself called at most once by beginStart's
// Starting guard), so re-rendering the summary does not reroll: no render path
// ever calls this.
func (g *Game) seatFor(c colourChoice) sim.Color {
	switch c {
	case colourBlack:
		return sim.Black
	case colourRandom:
		if g.deps.CoinFlip != nil && g.deps.CoinFlip() {
			return sim.Black
		}
		return sim.White
	}
	return sim.White
}

// setupLayout is the page's focus geometry: one region per section, with the
// ladder a column and the chips rows. Arrow keys move within a region and clamp
// at its edges (focus.Move never crosses regions); Tab is setupTab.
func (g *Game) setupLayout() focus.Layout {
	var items []focus.Item
	for i, lv := range g.deps.Content.BotLevels {
		items = append(items, focus.Item{ID: opponentFocusID(lv.ID), Region: secOpponent, Row: i})
	}
	for i, tc := range g.deps.Content.TimeControls {
		items = append(items, focus.Item{ID: timeFocusID(tc.ID), Region: secTime, Col: i})
	}
	for i, c := range colourChoices {
		items = append(items, focus.Item{ID: colourFocusID(c), Region: secColour, Col: i})
	}
	items = append(items, focus.Item{ID: startID, Region: secStart})
	return focus.Layout{Items: items}
}

var colourChoices = []colourChoice{colourWhite, colourBlack, colourRandom}

// handleSetupKey resolves a key press on scrSetup.
func (g *Game) handleSetupKey(key string) (tea.Model, tea.Cmd) {
	g.setup.Focus = focus.Reconcile(g.setup.Focus, g.setupLayout())
	switch key {
	case "esc":
		g.leaveSetup()
	case "q":
		g.openDisconnectDialog()
	case "?":
		g.leaveSetup()
		g.openHelp()
	case "1":
		return g, g.setupToTab(tabPlay)
	case "2":
		return g, g.setupToTab(tabGames)
	case "3":
		return g, g.setupToTab(tabProfile)
	case "up", "k":
		g.setup.Focus = focus.Move(g.setup.Focus, g.setupLayout(), focus.Up)
	case "down", "j":
		g.setup.Focus = focus.Move(g.setup.Focus, g.setupLayout(), focus.Down)
	case "left", "h":
		g.setup.Focus = focus.Move(g.setup.Focus, g.setupLayout(), focus.Left)
	case "right", "l":
		g.setup.Focus = focus.Move(g.setup.Focus, g.setupLayout(), focus.Right)
	case "tab":
		g.setupTab(1)
	case "shift+tab":
		g.setupTab(-1)
	case "enter", " ":
		return g.activateSetup(g.setup.Focus.Item)
	}
	return g, nil
}

// setupTab is Tab and Shift+Tab: to the next or previous section, landing on its
// chosen choice, wrapping at either end. A directional move cannot do this: it
// never leaves the section it started in.
func (g *Game) setupTab(step int) {
	cur := 0
	for i, sec := range setupSections {
		if sec == g.setup.Focus.Region {
			cur = i
		}
	}
	g.setup.Focus = g.sectionFocus(setupSections[wrap(cur+step, len(setupSections))])
}

// leaveSetup is esc: back to Play with focus restored to the control that opened
// setup, or to Play a Bot when that control is gone.
func (g *Game) leaveSetup() {
	g.screen = scrDashboard
	g.dash.Tab = tabPlay
	want := g.setup.Invoker
	if want == "" {
		want = "content.playbot"
	}
	g.dash.Focus = focus.Reconcile(focus.State{Region: focus.RegionContent, Item: want}, g.dashboardLayout())
	if g.dash.Focus.Item != want {
		g.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.playbot"}
	}
	g.userMovedFocus = true
	g.rememberTabFocus()
}

// setupToTab leaves setup for another dashboard tab. Setup's choices are kept,
// so coming back finds them where they were.
func (g *Game) setupToTab(t tabID) tea.Cmd {
	g.screen = scrDashboard
	g.dash.Tab = tabPlay // gotoTab compares against the tab on screen
	if t == tabPlay {
		g.leaveSetup()
		return nil
	}
	return g.gotoTab(t)
}

// activateSetup is Enter, Space or a click on a choice: it chooses it, and on
// START begins the match.
func (g *Game) activateSetup(id focus.ID) (tea.Model, tea.Cmd) {
	s := string(id)
	switch {
	case id == startID:
		return g.beginStart()
	case strings.HasPrefix(s, opponentPrefix):
		if n, err := strconv.Atoi(strings.TrimPrefix(s, opponentPrefix)); err == nil {
			if _, ok := g.deps.Content.BotLevel(n); ok {
				g.setup.OpponentID = n
			}
		}
	case strings.HasPrefix(s, timePrefix):
		if tc := strings.TrimPrefix(s, timePrefix); g.hasTimeControl(tc) {
			g.setup.TimeControlID = tc
		}
	case strings.HasPrefix(s, colourPrefix):
		for _, c := range colourChoices {
			if colourFocusID(c) == id {
				g.setup.Colour = c
			}
		}
	}
	return g, nil
}

func (g *Game) hasTimeControl(id string) bool {
	_, ok := g.deps.Content.TimeControl(id)
	return ok
}

// beginStart validates the current selection and starts exactly one match:
// repeated Enter/click while Starting is a no-op, which is what makes "creates
// exactly one match and one bot driver" hold under a double click.
func (g *Game) beginStart() (tea.Model, tea.Cmd) {
	if g.setup.Starting {
		return g, nil
	}
	if _, ok := g.deps.Content.BotLevel(g.setup.OpponentID); !ok {
		g.openDialog(dialogProblem, "PROBLEM", "No opponents are configured right now.", g.setup.Focus)
		return g, nil
	}
	if _, ok := g.deps.Content.TimeControl(g.setup.TimeControlID); !ok {
		g.openDialog(dialogProblem, "PROBLEM", "No time controls are configured right now.", g.setup.Focus)
		return g, nil
	}
	g.setup.Starting = true
	return g, g.startMatchCmd()
}

// --- View assembly ---------------------------------------------------------

// personaPiece maps a persona's name to the piece that draws it.
func personaPiece(name string) view.PieceType {
	switch strings.ToLower(name) {
	case "king":
		return view.King
	case "queen":
		return view.Queen
	case "rook":
		return view.Rook
	case "bishop":
		return view.Bishop
	case "knight":
		return view.Knight
	}
	return view.Pawn
}

// estimatedMinutes is how long a game on the clock is likely to last, for the
// summary: both sides' time, each side being given its starting time plus 40
// moves of increment (40 being the length of a typical game), rounded up to a
// whole minute and, from 15 minutes up, to the next five. It is an upper-end
// guess: games that end in mate or resignation are shorter. It is 0 for an
// untimed game, which has no length to estimate.
//
//	minutes = ceil(2 * (initial + 40 * increment) / 60)     3+2 -> 9, 10+0 -> 20
func estimatedMinutes(tc content.TimeControl) int {
	if tc.Untimed {
		return 0
	}
	seconds := 2 * (tc.InitialMs/1000 + 40*(tc.IncrementMs/1000))
	mins := int((seconds + 59) / 60)
	if mins >= 15 {
		mins = (mins + 4) / 5 * 5
	}
	return max(mins, 1)
}

// setupSummary is the sentence the choices come to, and the line beneath it: how
// long the game is likely to take and that nothing is at stake.
func setupSummary(level content.BotLevel, tc content.TimeControl, c colourChoice) view.SetupSummary {
	clock := tc.Label
	switch {
	case tc.Untimed:
		clock = "untimed"
	case tc.Value() != "":
		clock = strings.TrimSpace(tc.Value() + " " + tc.Kind)
	}
	side := "you play white"
	switch c {
	case colourBlack:
		side = "you play black"
	case colourRandom:
		side = "you play a random side"
	}
	sum := view.SetupSummary{Line: fmt.Sprintf("%s bot · %s · %s", level.Name, clock, side)}
	if tc.Untimed {
		sum.Detail = "No clock: take as long as you like. Unrated; nothing to lose."
		return sum
	}
	unit := "minutes"
	n := estimatedMinutes(tc)
	if n == 1 {
		unit = "minute"
	}
	sum.Detail = fmt.Sprintf("About %d %s. Unrated; nothing to lose.", n, unit)
	return sum
}

func (g *Game) setupView() view.SetupView {
	c := g.deps.Content
	level, tc := g.setupLevel(), g.setupTimeControl()

	opponents := make([]view.OpponentChoice, len(c.BotLevels))
	for i, lv := range c.BotLevels {
		opponents[i] = view.OpponentChoice{
			ID: opponentFocusID(lv.ID), Piece: personaPiece(lv.PersonaPiece()),
			Name: lv.Display(), Level: lv.ID, LevelName: strings.ToLower(lv.Name),
			Blurb: lv.Blurb, Chosen: lv.ID == g.setup.OpponentID,
		}
	}
	times := make([]view.TimeChoice, len(c.TimeControls))
	for i, t := range c.TimeControls {
		times[i] = view.TimeChoice{ID: timeFocusID(t.ID), Value: t.Value(), Kind: t.Kind, Chosen: t.ID == g.setup.TimeControlID}
	}
	colours := make([]view.ColourChoice, len(colourChoices))
	for i, col := range colourChoices {
		colours[i] = view.ColourChoice{ID: colourFocusID(col), Label: col.String(), Side: view.Side(i), Chosen: col == g.setup.Colour}
	}

	start := component.Control{ID: startID, Title: "START GAME"}
	start.Disabled = g.setup.Starting || len(c.BotLevels) == 0 || len(c.TimeControls) == 0
	if g.setup.Starting {
		start.Title = "STARTING…"
	}

	return view.SetupView{
		Shell:     g.shellViewFor(g.setup.Focus, setupHints(), tabPlay),
		Opponents: opponents, Times: times, Colours: colours,
		Summary: setupSummary(level, tc, g.setup.Colour),
		Start:   start,
	}
}

// setupHints is the footer of the setup page.
func setupHints() []component.KeyHint {
	return []component.KeyHint{
		{Key: "tab", Label: "next section"}, {Key: "↑↓←→", Label: "move"}, {Key: "enter", Label: "choose"},
		{Key: "esc", Label: "back"}, {Key: "?", Label: "help"},
	}
}
