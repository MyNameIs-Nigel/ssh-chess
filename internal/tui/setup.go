package tui

import (
	"fmt"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/content"
	"github.com/mynameis-nigel/ssh-chess/internal/sim"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Setup: the nested Play flow that turns Opponent/Time/Colour choices into a
// match. redesign/05 replaces the Phase 2 four-row menu (screens.go's old
// setupRows) with four boxed summary fields plus modal choosers, all driven
// by stable content ids rather than a slice index — the doc's "Store
// choices by stable content id, not current slice index."

// setupState is everything Setup owns between renders. It survives
// returning to Play and reopening Setup during the same session (and a
// successful match start keeps it for Rematch), but is never persisted to
// SQLite in this redesign.
type setupState struct {
	OpponentID    int
	TimeControlID string
	Colour        colourChoice
	Focus         focus.State
	Starting      bool
}

// setupFieldIDs is the reading order the four summary fields render in and
// navigate through: Opponent/Time as one row, Colour/Start as the next, at
// Comfortable width and above; the same order stacked at Compact.
var setupFieldIDs = []focus.ID{"setup.opponent", "setup.time", "setup.colour", "setup.start"}

// initSetup seeds setup state the first time a session reaches Setup, or
// reconciles it if content has changed underneath an already-open session.
// It never panics on empty content: setupLevel/setupTimeControl already
// fall back safely, and Start is disabled by setupView when nothing is
// actually configured.
func (g *Game) initSetup() {
	if g.setup.Focus.Item == "" {
		g.setup.Focus = focus.State{Region: focus.RegionContent, Item: "setup.opponent"}
	}
	if g.setup.OpponentID == 0 {
		g.setup.OpponentID = 3
	}
	g.reconcileSetup()
}

// reconcileSetup snaps OpponentID/TimeControlID back to a valid configured
// value when content reloaded out from under a chosen id — the doc's "On
// content reload or missing ids, reconcile to the first valid configured
// value and show the actual resulting summary."
func (g *Game) reconcileSetup() {
	if _, ok := g.deps.Content.BotLevel(g.setup.OpponentID); !ok {
		g.setup.OpponentID = g.setupLevel().ID
	}
	if _, ok := g.deps.Content.TimeControl(g.setup.TimeControlID); !ok {
		g.setup.TimeControlID = g.setupTimeControl().ID
	}
}

// setupLevel resolves the chosen opponent, falling back to the first
// configured level, and finally to a literal placeholder so a renderer can
// never be handed a level that panics — the doc's "Empty bot/time data
// produces an error dialog and a disabled Start, never a panic."
func (g *Game) setupLevel() content.BotLevel {
	if lv, ok := g.deps.Content.BotLevel(g.setup.OpponentID); ok {
		return lv
	}
	if len(g.deps.Content.BotLevels) > 0 {
		return g.deps.Content.BotLevels[0]
	}
	return content.BotLevel{ID: 1, Name: "PAWN", NativeDepth: 1}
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

// levelBlurb is the one-line description of an opponent, from phase2/03's
// table. It is here rather than in the TOML because it is UI copy, and the
// TOML is balance data an operator retunes.
func levelBlurb(id int) string {
	switch id {
	case 1:
		return "hangs pieces"
	case 2:
		return "punishes free material"
	case 3:
		return "has a plan, occasionally a bad one"
	case 4:
		return "solid club player"
	case 5:
		return "you will need to be good"
	case 6:
		return "no"
	}
	return ""
}

// timeControlBlurb is the chooser's plain clock explanation, e.g. "3 minutes
// + 2 seconds per move" — the doc's phrasing verbatim for a 3+2 preset.
// Untimed says explicitly that neither player can flag.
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

// colourBlurb explains a colour choice; Random's is explicit about the
// seeded coin flip resolving only when Start is activated.
func colourBlurb(c colourChoice) string {
	switch c {
	case colourBlack:
		return "you play the black pieces"
	case colourRandom:
		return "a seeded coin flip chooses your seat when Start is activated"
	}
	return "you play the white pieces"
}

// seatFor resolves the chosen colour into a seat, using the game's own
// seeded picker for RANDOM so a test can pin it. It is called at most once
// per Start activation (from startMatchCmd, itself called at most once by
// beginStart's Starting guard) — "re-rendering the summary does not
// reroll" holds because no render path ever calls this.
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

// setupLayout is the four summary fields' focus geometry: contentColumns
// mirrors dashboard.go's own responsive-band threshold, so Setup's grid
// never disagrees with what RenderSetup's cardGrid call actually drew.
func (g *Game) setupLayout() focus.Layout {
	cols := contentColumns(g.width)
	items := make([]focus.Item, len(setupFieldIDs))
	for i, id := range setupFieldIDs {
		items[i] = focus.Item{ID: id, Region: focus.RegionContent, Row: i / cols, Col: i % cols}
	}
	return focus.Layout{Items: items}
}

// handleSetupKey resolves a key press on scrSetup.
func (g *Game) handleSetupKey(key string) (tea.Model, tea.Cmd) {
	g.setup.Focus = focus.Reconcile(g.setup.Focus, g.setupLayout())
	switch key {
	case "esc":
		// esc from setup returns to Play and restores play.bot, per
		// docs/redesign/04's "Back and idle behavior" — never a general
		// "wherever we came from", always this one destination.
		g.screen = scrDashboard
		g.dash.Tab = tabPlay
		g.dash.Focus = focus.State{Region: focus.RegionContent, Item: "content.playbot"}
		g.rememberTabFocus()
	case "q":
		g.quitting = true
		return g, tea.Quit
	case "?":
		g.openDialog(dialogGameplayHelp, "GAMEPLAY HELP", g.helpBody(), focus.State{})
	case "up", "k":
		g.setup.Focus = focus.Move(g.setup.Focus, g.setupLayout(), focus.Up)
	case "down", "j":
		g.setup.Focus = focus.Move(g.setup.Focus, g.setupLayout(), focus.Down)
	case "left", "h":
		return g.setupLeftRight(-1)
	case "right", "l":
		return g.setupLeftRight(1)
	case "tab":
		g.setup.Focus = focus.State{Region: focus.RegionContent, Item: setupFieldIDs[wrap(setupFieldIndex(g.setup.Focus.Item)+1, len(setupFieldIDs))]}
	case "shift+tab":
		g.setup.Focus = focus.State{Region: focus.RegionContent, Item: setupFieldIDs[wrap(setupFieldIndex(g.setup.Focus.Item)-1, len(setupFieldIDs))]}
	case "enter", " ":
		return g.activateSetup(g.setup.Focus.Item)
	}
	return g, nil
}

// setupFieldIndex is setupFieldIDs' inverse — Tab/Shift+Tab cycle through
// all four fields in order regardless of which row/column the current
// responsive band put them in, which a directional focus.Move cannot do on
// its own (it never crosses out of the row/column it started in).
func setupFieldIndex(id focus.ID) int {
	for i, f := range setupFieldIDs {
		if f == id {
			return i
		}
	}
	return 0
}

// setupLeftRight is the fast path: left/right directly on a focused summary
// field cycles and immediately updates it without opening its chooser.
func (g *Game) setupLeftRight(d int) (tea.Model, tea.Cmd) {
	switch g.setup.Focus.Item {
	case "setup.opponent":
		g.cycleOpponent(d)
	case "setup.time":
		g.cycleTimeControl(d)
	case "setup.colour":
		g.setup.Colour = colourChoice(wrap(int(g.setup.Colour)+d, 3))
	default:
		dir := focus.Right
		if d < 0 {
			dir = focus.Left
		}
		g.setup.Focus = focus.Move(g.setup.Focus, g.setupLayout(), dir)
	}
	return g, nil
}

func (g *Game) cycleOpponent(d int) {
	levels := g.deps.Content.BotLevels
	if len(levels) == 0 {
		return
	}
	idx := 0
	for i, lv := range levels {
		if lv.ID == g.setup.OpponentID {
			idx = i
			break
		}
	}
	g.setup.OpponentID = levels[wrap(idx+d, len(levels))].ID
}

func (g *Game) cycleTimeControl(d int) {
	tcs := g.deps.Content.TimeControls
	if len(tcs) == 0 {
		return
	}
	idx := 0
	for i, tc := range tcs {
		if tc.ID == g.setup.TimeControlID {
			idx = i
			break
		}
	}
	g.setup.TimeControlID = tcs[wrap(idx+d, len(tcs))].ID
}

// activateSetup is Enter/click on a summary field: Start begins the match,
// everything else opens its chooser — "Enter always opens the chooser
// except on Start."
func (g *Game) activateSetup(id focus.ID) (tea.Model, tea.Cmd) {
	switch id {
	case "setup.opponent":
		g.openOpponentChooser()
	case "setup.time":
		g.openTimeChooser()
	case "setup.colour":
		g.openColourChooser()
	case "setup.start":
		return g.beginStart()
	}
	return g, nil
}

func (g *Game) openOpponentChooser() {
	if len(g.deps.Content.BotLevels) == 0 {
		g.openDialog(dialogProblem, "PROBLEM", "No opponents are configured right now.", g.setup.Focus)
		return
	}
	g.openDialog(dialogChooser, "CHOOSE OPPONENT", "", g.setup.Focus)
	g.dialog.Subject = "opponent"
	g.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: focus.ID(fmt.Sprintf("dialog.opponent.%d", g.setup.OpponentID))}
}

func (g *Game) openTimeChooser() {
	if len(g.deps.Content.TimeControls) == 0 {
		g.openDialog(dialogProblem, "PROBLEM", "No time controls are configured right now.", g.setup.Focus)
		return
	}
	g.openDialog(dialogChooser, "CHOOSE TIME CONTROL", "", g.setup.Focus)
	g.dialog.Subject = "time"
	g.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: focus.ID("dialog.time." + g.setup.TimeControlID)}
}

func (g *Game) openColourChooser() {
	g.openDialog(dialogChooser, "CHOOSE COLOUR", "", g.setup.Focus)
	g.dialog.Subject = "colour"
	g.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: focus.ID("dialog.colour." + g.setup.Colour.id())}
}

// chooserColumns is redesign/05's rule for a setup chooser's grid: three or
// fewer choices read as one row; more (all six opponent levels, all five
// time controls) split across two columns.
func chooserColumns(n int) int {
	if n <= 3 {
		return n
	}
	return 2
}

// chooserActions builds the currently open chooser's boxed choices from
// loaded content — never a duplicate hardcoded balance list, per the doc's
// acceptance criterion.
func (g *Game) chooserActions() []component.Control {
	switch g.dialog.Subject {
	case "opponent":
		levels := g.deps.Content.BotLevels
		out := make([]component.Control, len(levels))
		for i, lv := range levels {
			id := focus.ID(fmt.Sprintf("dialog.opponent.%d", lv.ID))
			out[i] = component.Control{
				ID: id, Title: lv.Label(), Description: levelBlurb(lv.ID),
				Chosen: lv.ID == g.setup.OpponentID, Focused: id == g.dialog.Focus.Item,
			}
		}
		return out
	case "time":
		tcs := g.deps.Content.TimeControls
		out := make([]component.Control, len(tcs))
		for i, tc := range tcs {
			id := focus.ID("dialog.time." + tc.ID)
			out[i] = component.Control{
				ID: id, Title: tc.Label, Description: timeControlBlurb(tc),
				Chosen: tc.ID == g.setup.TimeControlID, Focused: id == g.dialog.Focus.Item,
			}
		}
		return out
	case "colour":
		choices := []colourChoice{colourWhite, colourBlack, colourRandom}
		out := make([]component.Control, len(choices))
		for i, c := range choices {
			id := focus.ID("dialog.colour." + c.id())
			out[i] = component.Control{
				ID: id, Title: c.String(), Description: colourBlurb(c),
				Chosen: c == g.setup.Colour, Focused: id == g.dialog.Focus.Item,
			}
		}
		return out
	}
	return nil
}

// activateChooser applies whichever choice was activated and closes the
// dialog, restoring focus to the field that opened it.
func (g *Game) activateChooser(id focus.ID) (tea.Model, tea.Cmd) {
	s := string(id)
	switch g.dialog.Subject {
	case "opponent":
		if n, ok := trimIntSuffix(s, "dialog.opponent."); ok {
			g.setup.OpponentID = n
		}
	case "time":
		g.setup.TimeControlID = strings.TrimPrefix(s, "dialog.time.")
	case "colour":
		switch strings.TrimPrefix(s, "dialog.colour.") {
		case "white":
			g.setup.Colour = colourWhite
		case "black":
			g.setup.Colour = colourBlack
		case "random":
			g.setup.Colour = colourRandom
		}
	}
	g.closeDialog()
	return g, nil
}

func trimIntSuffix(s, prefix string) (int, bool) {
	if !strings.HasPrefix(s, prefix) {
		return 0, false
	}
	rest := strings.TrimPrefix(s, prefix)
	n := 0
	if rest == "" {
		return 0, false
	}
	for _, r := range rest {
		if r < '0' || r > '9' {
			return 0, false
		}
		n = n*10 + int(r-'0')
	}
	return n, true
}

// beginStart validates the current selection and starts exactly one match:
// repeated Enter/click while Starting is a no-op, which is what makes
// "creates exactly one match and one bot driver" hold under a double click.
func (g *Game) beginStart() (tea.Model, tea.Cmd) {
	if g.setup.Starting {
		return g, nil
	}
	if _, ok := g.deps.Content.BotLevel(g.setup.OpponentID); !ok {
		g.openDialog(dialogProblem, "PROBLEM", "This opponent is no longer available. Choose another.", g.setup.Focus)
		return g, nil
	}
	if _, ok := g.deps.Content.TimeControl(g.setup.TimeControlID); !ok {
		g.openDialog(dialogProblem, "PROBLEM", "This time control is no longer available. Choose another.", g.setup.Focus)
		return g, nil
	}
	g.setup.Starting = true
	return g, g.startMatchCmd()
}

// --- View assembly ---------------------------------------------------------

func (g *Game) setupView() view.SetupView {
	level := g.setupLevel()
	tc := g.setupTimeControl()
	focused := g.setup.Focus.Item

	field := func(id focus.ID, title, desc string) component.Control {
		c := component.Control{ID: id, Title: title, Description: desc, Focused: id == focused}
		if c.Focused {
			c.Meta = "LEFT/RIGHT CHANGE · ENTER CHOOSE"
		}
		return c
	}

	summary := fmt.Sprintf("%s · %s · %s", level.Label(), tc.Label, g.setup.Colour.String())
	start := field("setup.start", "START", summary)
	start.Variant = component.Primary
	start.Disabled = g.setup.Starting || len(g.deps.Content.BotLevels) == 0 || len(g.deps.Content.TimeControls) == 0
	if g.setup.Starting {
		start.Title = "STARTING…"
	}

	return view.SetupView{
		Opponent:    field("setup.opponent", "OPPONENT", fmt.Sprintf("%s — %s", level.Label(), levelBlurb(level.ID))),
		TimeControl: field("setup.time", "TIME", fmt.Sprintf("%s — %s", tc.Label, timeControlBlurb(tc))),
		Colour:      field("setup.colour", "COLOUR", fmt.Sprintf("%s — %s", g.setup.Colour.String(), colourBlurb(g.setup.Colour))),
		Start:       start,
	}
}
