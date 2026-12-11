package tui

import (
	"fmt"
	"strconv"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

// The Tabbed Clubhouse: dashboard tab/focus state, semantic action dispatch
// and per-page view assembly. This supersedes the Phase 2 title/lobby/
// archive/profile screens (docs/redesign/00-ux-vision-and-information-
// architecture.md, "The Tabbed Clubhouse") — PLAY, GAMES, PROFILE and HELP
// are content within the single scrDashboard screen, not separate screens.

// tabID is one of the four top-level dashboard destinations.
type tabID int

const (
	tabPlay tabID = iota
	tabGames
	tabProfile
	tabHelp
)

// tabOrder is display and clamp order: Tab/Shift+Tab and the tab strip's
// left/right both walk this slice, and both clamp at either end rather than
// wrapping (00-ux-vision, "Tabs clamp rather than wrap").
var tabOrder = []tabID{tabPlay, tabGames, tabProfile, tabHelp}

func (t tabID) focusID() focus.ID {
	switch t {
	case tabGames:
		return "tabs.games"
	case tabProfile:
		return "tabs.profile"
	case tabHelp:
		return "tabs.help"
	}
	return "tabs.play"
}

func (t tabID) label() string {
	switch t {
	case tabGames:
		return "GAMES"
	case tabProfile:
		return "PROFILE"
	case tabHelp:
		return "HELP"
	}
	return "PLAY"
}

// key is the key that switches to the tab, drawn before its label.
func (t tabID) key() string {
	switch t {
	case tabGames:
		return "2"
	case tabProfile:
		return "3"
	case tabHelp:
		return "?"
	}
	return "1"
}

func tabFromFocusID(id focus.ID) (tabID, bool) {
	for _, t := range tabOrder {
		if t.focusID() == id {
			return t, true
		}
	}
	return tabPlay, false
}

func tabIndex(t tabID) int {
	for i, x := range tabOrder {
		if x == t {
			return i
		}
	}
	return 0
}

// dashboardState is the doc's required minimum: which tab is active, the one
// focused item across the whole dashboard, and the tab Help restores to when
// it was opened with `?`. Per-tab focus memory (the doc's "each tab restores
// its prior semantic focus") lives beside it on Game as tabFocus, since it is
// bookkeeping the model needs rather than the single current focus itself.
type dashboardState struct {
	Tab       tabID
	Focus     focus.State
	ReturnTab tabID
}

// contentColumns is the doc's "one below Comfortable, two at or above it",
// mirrored from internal/tui/view's unexported bandFor/columnsFor so the
// keyboard focus geometry this package builds agrees with the responsive
// band the renderer actually drew — the two must not drift apart, which is
// why both derive from the same 96-column threshold view.go's band type
// documents.
func contentColumns(width int) int {
	if width >= 96 {
		return 2
	}
	return 1
}

// resumeAvailable reports whether the Play page should show a ready Resume
// control: a subscriber is attached, a snapshot has arrived, and the match
// has not ended.
func (g *Game) resumeAvailable() bool {
	return g.sub != nil && g.haveSnap && !g.snap.Over()
}

// resumeLoading reports whether a resume is still in flight — the session
// carries a ResumeID but resumeCmd has not yet installed a subscriber. The
// Play page shows a disabled, honestly-labelled Resume rather than hiding it
// and then popping it in (00-ux-vision, "Honest states").
func (g *Game) resumeLoading() bool {
	return g.sess.ResumeID != "" && g.sub == nil && g.matchID == ""
}

// dashboardLayout builds the complete focus.Layout for the active tab: the
// tab strip plus that tab's own content/footer items. It is rebuilt on every
// key press and render, exactly as hitboxes are — reflow must never leave a
// stale layout behind (00-ux-vision, "Responsive rendering follows four
// rules... 1. Compute layout from terminal dimensions and view data before
// rendering.").
func (g *Game) dashboardLayout() focus.Layout {
	items := g.tabItems()
	switch g.dash.Tab {
	case tabPlay:
		items = append(items, g.playContentItems()...)
	case tabGames:
		items = append(items, g.gamesContentItems()...)
	case tabProfile:
		items = append(items, g.profileContentItems()...)
	case tabHelp:
		items = append(items, focus.Item{ID: "footer.disconnect", Region: focus.RegionFooter, Row: 0, Col: 0})
	}
	return focus.Layout{Items: items}
}

func (g *Game) tabItems() []focus.Item {
	items := make([]focus.Item, len(tabOrder))
	for i, t := range tabOrder {
		items[i] = focus.Item{ID: t.focusID(), Region: focus.RegionTabs, Row: 0, Col: i}
	}
	return items
}

// botFocusID is the focus id of one of the bots on the Play a Bot card.
func botFocusID(level int) focus.ID { return focus.ID("content.bot." + strconv.Itoa(level)) }

// playContentItems is the Play page's focus geometry. It reads as the page
// does, top to bottom: Resume (when there is a game), then Play a Bot with the
// bots on its card to its right, then Multiplayer. Up and down walk the rows
// (playMove); left and right walk within one.
func (g *Game) playContentItems() []focus.Item {
	var items []focus.Item
	row := 0
	if g.resumeAvailable() || g.resumeLoading() {
		items = append(items, focus.Item{ID: "content.resume", Region: focus.RegionContent, Row: row})
		row++
	}
	items = append(items, focus.Item{ID: "content.playbot", Region: focus.RegionContent, Row: row})
	ladder := g.playHasLadder()
	for i, lv := range g.deps.Content.BotLevels {
		// A ladder lists the bots down the card, a row each; otherwise they stand
		// along it, to the right of the card's own place.
		if ladder {
			items = append(items, focus.Item{ID: botFocusID(lv.ID), Region: focus.RegionContent, Row: row + 1 + i})
		} else {
			items = append(items, focus.Item{ID: botFocusID(lv.ID), Region: focus.RegionContent, Row: row, Col: i + 1})
		}
	}
	if ladder {
		row += len(g.deps.Content.BotLevels)
	}
	row++
	items = append(items, focus.Item{ID: "content.multiplayer", Region: focus.RegionContent, Row: row})
	return items
}

// playHasLadder asks the view whether the Play page at this terminal size lists
// the bots as a ladder, so that the arrow keys walk what is drawn.
func (g *Game) playHasLadder() bool {
	var card *view.ResumeCard
	switch {
	case g.resumeAvailable():
		card = g.resumeCardNow()
	case g.resumeLoading():
		card = &view.ResumeCard{Loading: true}
	}
	w, h := g.termSize()
	return view.PlayHasLadder(w, h, card, g.appearance.ASCIIOnly(), len(g.deps.Content.BotLevels))
}

// playMove is up and down on the Play page: to the first control of the row
// above or below. focus.Move cannot, because it only moves between controls in
// the same column and the bots on a card are a row of their own.
func (g *Game) playMove(dir focus.Direction) {
	layout := g.dashboardLayout()
	var cur *focus.Item
	for i := range layout.Items {
		if layout.Items[i].ID == g.dash.Focus.Item {
			cur = &layout.Items[i]
		}
	}
	if cur == nil {
		return
	}
	want := cur.Row - 1
	if dir == focus.Down {
		want = cur.Row + 1
	}
	for _, it := range layout.Items {
		if it.Region == focus.RegionContent && it.Row == want && it.Col == 0 {
			g.dash.Focus = focus.State{Region: it.Region, Item: it.ID}
			return
		}
	}
}

func (g *Game) gamesContentItems() []focus.Item {
	cols := contentColumns(g.width)
	peers := []focus.ID{"content.archive", "content.watch"}
	items := make([]focus.Item, len(peers))
	for i, id := range peers {
		items[i] = focus.Item{ID: id, Region: focus.RegionContent, Row: i / cols, Col: i % cols}
	}
	return items
}

// profileContentItems is one focus stop per Appearance group — Chrome,
// Board, Size — landing on whichever choice is currently chosen in that
// group. Left/Right on a chosen stop cycles to the neighbouring choice and
// applies it in the same step (see appearance.go), so the focused item's id
// always names the group's live value rather than a separate cursor.
func (g *Game) profileContentItems() []focus.Item {
	return []focus.Item{
		{ID: currentChromeID(g.appearance), Region: focus.RegionContent, Row: 0, Col: 0},
		{ID: currentBoardID(g.appearance), Region: focus.RegionContent, Row: 1, Col: 0},
		{ID: currentSizeID(g.appearance), Region: focus.RegionContent, Row: 2, Col: 0},
	}
}

// isAppearancePillID reports whether id names a specific appearance choice
// ("appearance.chrome.ivory") rather than any other dashboard control.
func isAppearancePillID(id focus.ID) bool {
	s := string(id)
	return strings.HasPrefix(s, "appearance.chrome.") ||
		strings.HasPrefix(s, "appearance.board.") ||
		strings.HasPrefix(s, "appearance.size.")
}

// rememberTabFocus saves the dashboard's current focus as the tab's
// last-focused item, so returning to the tab later restores it
// (00-ux-vision, "Each tab restores its prior semantic focus after leaving
// and returning").
func (g *Game) rememberTabFocus() {
	if g.tabFocus == nil {
		g.tabFocus = make(map[tabID]focus.State)
	}
	g.tabFocus[g.dash.Tab] = g.dash.Focus
}

// gotoTab switches the active tab, remembering the outgoing tab's focus and
// restoring (or computing fresh) focus for the incoming one. It never
// detaches a match, resets setup choices or starts a store query — switching
// tabs is presentation only.
func (g *Game) gotoTab(t tabID) tea.Cmd {
	if t == g.dash.Tab {
		return nil
	}
	g.rememberTabFocus()
	g.dash.Tab = t
	g.userMovedFocus = true

	if prev, ok := g.tabFocus[t]; ok {
		g.dash.Focus = focus.Reconcile(prev, g.dashboardLayout())
		return nil
	}
	g.dash.Focus = g.defaultFocusFor(t)
	return nil
}

// defaultFocusFor is the first focus a tab gets the first time it is opened
// this session.
func (g *Game) defaultFocusFor(t tabID) focus.State {
	switch t {
	case tabPlay:
		if g.resumeAvailable() || g.resumeLoading() {
			return focus.State{Region: focus.RegionContent, Item: "content.resume"}
		}
		return focus.State{Region: focus.RegionContent, Item: "content.playbot"}
	case tabGames:
		return focus.State{Region: focus.RegionContent, Item: "content.archive"}
	case tabProfile:
		return focus.State{Region: focus.RegionContent, Item: currentChromeID(g.appearance)}
	case tabHelp:
		return focus.State{Region: focus.RegionFooter, Item: "footer.disconnect"}
	}
	return focus.State{Region: focus.RegionTabs, Item: t.focusID()}
}

// reconcileDashboardFocus keeps g.dash.Focus valid whenever page data may
// have changed underneath it — a resize, a resume arriving or disappearing,
// an appearance change — without ever resetting a focus that is still
// present (docs/redesign/04, "The model reconciles semantic focus when page
// data changes... Render functions do not mutate model focus": this is the
// model doing it, not a render function).
func (g *Game) reconcileDashboardFocus() {
	g.dash.Focus = focus.Reconcile(g.dash.Focus, g.dashboardLayout())
}

// handleDashboardKey resolves a key press on scrDashboard into focus
// movement or one activation, per the doc's keyboard contract.
func (g *Game) handleDashboardKey(key string) (tea.Model, tea.Cmd) {
	g.reconcileDashboardFocus()
	switch key {
	case "tab":
		g.moveRegion(1)
		return g, nil
	case "shift+tab":
		g.moveRegion(-1)
		return g, nil
	case "left", "h":
		return g.handleDirection(focus.Left)
	case "right", "l":
		return g.handleDirection(focus.Right)
	case "up", "k":
		return g.handleDirection(focus.Up)
	case "down", "j":
		return g.handleDirection(focus.Down)
	case "enter", " ":
		return g.activate(g.dash.Focus.Item)
	case "esc":
		return g.handleDashboardEscape()
	case "1":
		return g, g.gotoTab(tabPlay)
	case "2":
		return g, g.gotoTab(tabGames)
	case "3":
		return g, g.gotoTab(tabProfile)
	case "?":
		g.openHelp()
		return g, nil
	case "q":
		g.openDisconnectDialog()
		return g, nil
	}
	return g, nil
}

// moveRegion is Tab/Shift+Tab: it walks to the next or previous non-empty
// focus region, and re-lands on the currently active tab (rather than
// always the first tab in reading order) whenever it enters the tab strip,
// so cycling focus never visually jumps the active tab.
func (g *Game) moveRegion(step int) {
	layout := g.dashboardLayout()
	var next focus.State
	if step >= 0 {
		next = focus.NextRegion(g.dash.Focus, layout)
	} else {
		next = focus.PrevRegion(g.dash.Focus, layout)
	}
	if next.Region == focus.RegionTabs {
		next = focus.State{Region: focus.RegionTabs, Item: g.dash.Tab.focusID()}
	}
	g.dash.Focus = next
	g.userMovedFocus = true
	g.rememberTabFocus()
}

// handleDirection is every arrow key on the dashboard. The tab strip's
// left/right changes and activates the adjacent tab immediately; an
// Appearance group's left/right cycles and applies the neighbouring choice;
// everything else moves spatially within the current region and does not
// activate.
func (g *Game) handleDirection(dir focus.Direction) (tea.Model, tea.Cmd) {
	g.userMovedFocus = true
	if g.dash.Focus.Region == focus.RegionTabs && (dir == focus.Left || dir == focus.Right) {
		next := clampTab(tabIndex(g.dash.Tab), dir)
		return g, g.gotoTab(next)
	}
	if isAppearancePillID(g.dash.Focus.Item) && (dir == focus.Left || dir == focus.Right) {
		return g.cycleAppearancePill(dir)
	}
	if g.dash.Tab == tabPlay && g.dash.Focus.Region == focus.RegionContent && (dir == focus.Up || dir == focus.Down) {
		g.playMove(dir)
	} else {
		g.dash.Focus = focus.Move(g.dash.Focus, g.dashboardLayout(), dir)
	}
	g.rememberTabFocus()
	return g, nil
}

func clampTab(i int, dir focus.Direction) tabID {
	if dir == focus.Left {
		i--
	} else {
		i++
	}
	if i < 0 {
		i = 0
	}
	if i >= len(tabOrder) {
		i = len(tabOrder) - 1
	}
	return tabOrder[i]
}

// handleDashboardEscape is the doc's Help/`?` return rule; every other tab
// has no dashboard-level escape target (an open dialog swallows esc first,
// in handleDialogKey).
func (g *Game) handleDashboardEscape() (tea.Model, tea.Cmd) {
	if g.dash.Tab != tabHelp {
		return g, nil
	}
	if g.helpViaQuestion {
		g.helpViaQuestion = false
		return g, g.gotoTab(g.dash.ReturnTab)
	}
	g.dash.Focus = focus.State{Region: focus.RegionTabs, Item: tabHelp.focusID()}
	return g, nil
}

// openHelp is `?` from anywhere on the dashboard: it remembers the previous
// tab so esc can return to it, per 00-ux-vision.
func (g *Game) openHelp() {
	if g.dash.Tab == tabHelp {
		return
	}
	g.dash.ReturnTab = g.dash.Tab
	g.helpViaQuestion = true
	_ = g.gotoTab(tabHelp)
}

// activate is the one semantic dispatcher every dashboard keyboard and mouse
// path funnels through (the doc's `func (g *Game) activate(id focus.ID)
// (tea.Model, tea.Cmd)`). A render function never calls it directly, and it
// never submits a match intent — only the board's own key/click handlers do
// that.
func (g *Game) activate(id focus.ID) (tea.Model, tea.Cmd) {
	s := string(id)
	switch {
	case strings.HasPrefix(s, "tabs."):
		if t, ok := tabFromFocusID(id); ok {
			g.dash.Focus = focus.State{Region: focus.RegionTabs, Item: id}
			return g, g.gotoTab(t)
		}
		return g, nil
	case strings.HasPrefix(s, "appearance.chrome."):
		return g, g.selectChrome(strings.TrimPrefix(s, "appearance.chrome."))
	case strings.HasPrefix(s, "appearance.board."):
		return g, g.selectBoard(strings.TrimPrefix(s, "appearance.board."))
	case strings.HasPrefix(s, "appearance.size."):
		return g, g.selectSize(strings.TrimPrefix(s, "appearance.size."))
	}
	if n, ok := trimIntSuffix(s, "content.bot."); ok {
		g.openSetup(id, n)
		return g, nil
	}
	switch id {
	case "content.resume":
		if g.resumeAvailable() {
			g.screen = scrBoard
		}
		return g, nil
	case "content.playbot":
		g.openSetup(id, 0)
		return g, nil
	case "content.multiplayer":
		g.openDialog(dialogLocked, "MULTIPLAYER — LOCKED", multiplayerLockedBody(), g.dash.Focus)
		return g, nil
	case "content.archive":
		g.openDialog(dialogLocked, "ARCHIVE", archiveInfoBody(g.record), g.dash.Focus)
		return g, nil
	case "content.watch":
		g.openDialog(dialogLocked, "WATCH LIVE — LOCKED", watchLockedBody(), g.dash.Focus)
		return g, nil
	case "footer.disconnect":
		g.openDisconnectDialog()
		return g, nil
	}
	return g, nil
}

// --- View assembly ---------------------------------------------------------

func (g *Game) shellView() view.ShellView {
	return g.shellViewFor(g.dash.Focus, g.dashboardHints(), g.dash.Tab)
}

// shellViewFor is the band, tabs and keys a dashboard page is drawn under, with
// active the tab shown as chosen and focus the page's one focused item. The tab
// strip is shown as focused only when focus is in it.
func (g *Game) shellViewFor(f focus.State, hints []component.KeyHint, active tabID) view.ShellView {
	tabs := make([]component.Tab, len(tabOrder))
	for i, t := range tabOrder {
		tabs[i] = component.Tab{
			ID:      t.focusID(),
			Label:   t.label(),
			Key:     t.key(),
			Active:  t == active,
			Focused: f.Region == focus.RegionTabs && f.Item == t.focusID(),
		}
	}
	return view.ShellView{
		Handle:  g.handle,
		Version: version.Version,
		Record:  view.RecordLine{Wins: g.record.Wins, Losses: g.record.Losses, Draws: g.record.Draws},
		Tabs:    tabs,
		Focus:   f,
		Hints:   hints,
	}
}

// dashboardHints is the footer: the keys that do something right now, most
// useful first so a narrow terminal drops the least useful from the end.
func (g *Game) dashboardHints() []component.KeyHint {
	if g.dash.Tab == tabPlay && g.dash.Focus.Region == focus.RegionContent {
		return []component.KeyHint{
			{Key: "↑↓", Label: "move"}, {Key: "enter", Label: g.playEnterLabel()},
			{Key: "1-3", Label: "tabs"}, {Key: "?", Label: "help"}, {Key: "q", Label: "leave"},
		}
	}
	hints := []component.KeyHint{
		{Key: "tab", Label: "next region"},
		{Key: "arrows", Label: "move"},
		{Key: "enter", Label: "select"},
		{Key: "1-3", Label: "tabs"},
	}
	if g.dash.Tab != tabHelp {
		hints = append(hints, component.KeyHint{Key: "?", Label: "help"})
	}
	return append(hints, component.KeyHint{Key: "q", Label: "leave"})
}

// playEnterLabel names what enter does on the focused control of the Play page.
func (g *Game) playEnterLabel() string {
	id := string(g.dash.Focus.Item)
	switch {
	case id == "content.resume":
		return "resume"
	case id == "content.multiplayer":
		return "details"
	case strings.HasPrefix(id, "content.bot."):
		if n, ok := trimIntSuffix(id, "content.bot."); ok {
			if lv, ok := g.deps.Content.BotLevel(n); ok {
				return "new game vs " + strings.ToLower(lv.Display())
			}
		}
	}
	return "new game"
}

// numberWord spells a small count, for copy like "Four bots".
func numberWord(n int) string {
	words := []string{"No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine"}
	if n >= 0 && n < len(words) {
		return words[n]
	}
	return strconv.Itoa(n)
}

func (g *Game) playView() view.PlayView {
	c := g.deps.Content
	nBots, nClocks := len(c.BotLevels), len(c.TimeControls)
	desc := fmt.Sprintf("%s %s, %s time %s, a real clock.", numberWord(nBots), plural(nBots, "bot", "bots"),
		strings.ToLower(numberWord(nClocks)), plural(nClocks, "control", "controls"))
	bots := make([]view.BotToken, len(c.BotLevels))
	for i, lv := range c.BotLevels {
		bots[i] = view.BotToken{
			ID: botFocusID(lv.ID), Piece: personaPiece(lv.PersonaPiece()), Name: strings.ToUpper(lv.Name),
			Persona: lv.Display(), Level: lv.ID, LevelName: strings.ToLower(lv.Name), Blurb: lv.Blurb,
		}
	}
	v := view.PlayView{
		Shell:   g.shellView(),
		PlayBot: component.Control{ID: "content.playbot", Title: "PLAY A BOT", Description: desc},
		Bots:    bots,
		Multi: component.Control{
			ID: "content.multiplayer", Title: "MULTIPLAYER",
			Description: "Quick match, challenges and friend codes.",
			Locked:      multiplayerLocked,
		},
	}
	switch {
	case g.resumeAvailable():
		v.Resume = g.resumeCardNow()
	case g.resumeLoading():
		// Honest loading state: a resumable match is attached but its snapshot
		// has not arrived, so activation is a no-op (see activate's
		// content.resume case) until it does.
		v.Resume = &view.ResumeCard{Loading: true}
	}
	return v
}

func (g *Game) gamesView() view.GamesView {
	return view.GamesView{
		Shell: g.shellView(),
		Archive: component.Control{
			ID: "content.archive", Title: "ARCHIVE",
			Description: archiveHint(g.record),
			Focused:     g.dash.Focus.Item == "content.archive",
		},
		Watch: component.Control{
			ID: "content.watch", Title: "WATCH LIVE",
			Description: "Spectate a live game.",
			Locked:      watchLocked, Meta: "arrives in a future release",
			Focused: g.dash.Focus.Item == "content.watch",
		},
	}
}

func (g *Game) profileView() view.ProfileView {
	focused := g.dash.Focus.Item
	total := g.record.Wins + g.record.Losses + g.record.Draws
	w, h := g.termSize()
	fit := view.ComputeBoardFit(g.appearance.Size, w, h)
	return view.ProfileView{
		Shell:  g.shellView(),
		Handle: g.handle,
		Record: view.RecordLine{Wins: g.record.Wins, Losses: g.record.Losses, Draws: g.record.Draws},
		Stats: []view.StatLine{
			{Label: "GAMES", Value: strconv.Itoa(total)},
			{Label: "APPEARANCE", Value: g.appearanceStatus()},
		},
		Chrome: profileChoices("chrome", chromeNames(), g.appearance.Chrome.Name, focused),
		Board:  profileChoices("board", boardNames(), g.appearance.Board.Name, focused),
		Size:   profileChoices("size", boardSizeNames(), g.appearance.Size.String(), focused),

		// redesign/06's ComputeBoardFit is the real fit formula — the same one
		// RenderBoard itself calls when it renders the attached match, so
		// Profile's note and the board a player actually reaches always agree.
		RequestedSize: strings.ToUpper(fit.Requested.String()),
		EffectiveSize: strings.ToUpper(fit.Effective.String()),
		SizeNote:      fit.Reason,
	}
}

// appearanceStatus surfaces the appearance-save coalescing algorithm's one
// player-visible failure state: a non-modal warning that never reverts the
// preview (docs/redesign/04, "Appearance saves").
func (g *Game) appearanceStatus() string {
	if g.saveWarn {
		return "PREFERENCE NOT SAVED — showing your choice, retrying in the background"
	}
	return "saved"
}

func (g *Game) helpView() view.HelpView {
	return view.HelpView{
		Shell: g.shellView(),
		Sections: []view.HelpSection{
			{Title: "DASHBOARD", Lines: []string{
				g.rtt.String(),
				"tab / shift+tab move between regions",
				"arrows move within a region, or change tab on the tab strip",
				"enter or space activates the focused control",
				"? opens this page, esc returns to where you were",
			}},
			{Title: "GAMEPLAY", Lines: []string{
				"arrows move the cursor, enter picks a piece up and drops it",
				"/ then a move (e4, Nf3, O-O) and enter to type it",
				"f flips the board, d offers a draw, r resigns, esc returns to Play",
			}},
		},
		Version: version.Version,
		Disconnect: component.Control{
			ID: "footer.disconnect", Title: "DISCONNECT",
			Description: "End this session and return to the arcade lobby.",
			Variant:     component.Danger,
			Focused:     g.dash.Focus.Item == "footer.disconnect",
		},
	}
}

// trimIntSuffix reads the number after prefix in s: "content.bot.3" with the
// prefix "content.bot." is 3. It reports false when s does not start with the
// prefix or what follows is not a plain number.
func trimIntSuffix(s, prefix string) (int, bool) {
	rest, ok := strings.CutPrefix(s, prefix)
	if !ok || rest == "" {
		return 0, false
	}
	n, err := strconv.Atoi(rest)
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}
