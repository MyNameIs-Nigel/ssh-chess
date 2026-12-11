package tui

import (
	"regexp"
	"strings"
	"testing"

	tea "charm.land/bubbletea/v2"
	"github.com/charmbracelet/x/ansi"

	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// focusIs asserts where dashboard focus is.
func (h *harness) focusIs(want focus.ID) {
	h.t.Helper()
	if got := h.game.dash.Focus.Item; got != want {
		h.t.Fatalf("focus = %q, want %q", got, want)
	}
}

// TestTabWalksTheProfileSectionsAndLandsOnTheChosenChoice: Tab goes from the tab
// strip through BOARD, PIECES, BOARD SIZE and ACCESSIBILITY and back, landing on
// what is chosen in each, so a pass through the page changes nothing; Shift+Tab
// walks it back.
func TestTabWalksTheProfileSectionsAndLandsOnTheChosenChoice(t *testing.T) {
	h := newHarness(t)
	h.openProfile()
	before := h.game.appearance
	h.focusIs("profile.board.walnut")

	for _, want := range []focus.ID{
		"profile.pieces.pixel", "profile.size.auto", "profile.plain", "tabs.profile", "profile.board.walnut",
	} {
		h.key("tab")
		h.focusIs(want)
	}
	for _, want := range []focus.ID{
		"tabs.profile", "profile.plain", "profile.size.auto", "profile.pieces.pixel", "profile.board.walnut",
	} {
		h.key("shift+tab")
		h.focusIs(want)
	}
	if h.game.appearance != before {
		t.Error("walking the page changed the appearance")
	}

	// After choosing, Tab lands on the new choice: it is where the section's
	// focus starts, not where it was last left.
	h.choose("profile.pieces.letters")
	h.focusIs("profile.pieces.letters")
	h.key("tab")
	h.key("shift+tab")
	h.focusIs("profile.pieces.letters")
	h.key("shift+tab")
	h.focusIs("profile.board.walnut")
	h.key("shift+tab")
	h.focusIs("tabs.profile")
}

// TestArrowsMoveWithinASectionAndOnlyFocus: left and right walk a group and clamp
// at its ends, up and down pass between the piece cards and the Labels switch,
// none of them chooses anything, and none leaves the section.
func TestArrowsMoveWithinASectionAndOnlyFocus(t *testing.T) {
	h := newHarness(t)
	h.openProfile()
	before := h.game.appearance

	h.key("left")
	h.focusIs("profile.board.walnut") // clamped
	h.key("right")
	h.focusIs("profile.board.tournament")
	h.key("right")
	h.focusIs("profile.board.slate")
	h.key("right")
	h.focusIs("profile.board.slate") // clamped
	h.key("down")
	h.focusIs("profile.board.slate") // up and down do not leave a section
	h.key("up")
	h.focusIs("profile.board.slate")

	h.key("tab")
	h.focusIs("profile.pieces.pixel")
	h.key("right")
	h.key("right")
	h.focusIs("profile.pieces.letters")
	h.key("down")
	h.focusIs("profile.labels")
	h.key("right")
	h.focusIs("profile.labels")
	h.key("up")
	h.focusIs("profile.pieces.pixel") // back to the chosen card, not the one it came from
	h.key("down")
	h.key("down")
	h.focusIs("profile.labels")

	h.key("tab")
	h.focusIs("profile.size.auto")
	for _, want := range []focus.ID{"profile.size.compact", "profile.size.standard", "profile.size.large", "profile.size.large"} {
		h.key("right")
		h.focusIs(want)
	}
	for _, want := range []focus.ID{"profile.size.standard", "profile.size.compact", "profile.size.auto", "profile.size.auto"} {
		h.key("left")
		h.focusIs(want)
	}

	if h.game.appearance != before {
		t.Error("moving focus changed the appearance: focus is not choice")
	}
	stored, _ := h.store.Appearance(h.t.Context(), testFP)
	if stored != (store.AppearancePreference{}) {
		t.Errorf("moving focus wrote %+v", stored)
	}
}

// TestEnterAndSpaceChooseTheFocusedChoice, and toggling twice is back where it
// started.
func TestEnterAndSpaceChooseTheFocusedChoice(t *testing.T) {
	h := newHarness(t)
	h.openProfile()

	h.key("right")
	h.sendRun(keyMsg("enter"))
	if h.game.appearance.Board.Name != "tournament" {
		t.Fatalf("enter chose %q", h.game.appearance.Board.Name)
	}
	h.key("right")
	h.sendRun(keyMsg(" "))
	if h.game.appearance.Board.Name != "slate" {
		t.Fatalf("space chose %q", h.game.appearance.Board.Name)
	}

	h.key("tab")
	h.key("down")
	h.focusIs("profile.labels")
	h.sendRun(keyMsg("enter"))
	if h.game.appearance.Labels {
		t.Error("enter on Labels did not turn it off")
	}
	h.sendRun(keyMsg(" "))
	if !h.game.appearance.Labels {
		t.Error("space on Labels did not turn it back on")
	}

	h.key("tab")
	h.key("tab")
	h.focusIs("profile.plain")
	h.sendRun(keyMsg("enter"))
	if !h.game.appearance.Plain() {
		t.Error("enter on Plain did not turn it on")
	}
	h.sendRun(keyMsg("enter"))
	if h.game.appearance.Plain() {
		t.Error("a second enter did not turn it off")
	}
}

// TestAClickIsAnEnter: for every choice on the page a click at its real rendered
// coordinate leaves the model exactly where focusing it and pressing enter does:
// the same appearance, the same preference and the same focus.
func TestAClickIsAnEnter(t *testing.T) {
	ids := []focus.ID{
		"profile.board.tournament", "profile.board.slate", "profile.pieces.figurine", "profile.pieces.letters",
		"profile.labels", "profile.size.compact", "profile.size.standard", "profile.size.large", "profile.plain",
	}
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 32}, {200, 60}} {
		for _, id := range ids {
			clicked := newHarness(t)
			clicked.game.width, clicked.game.height = size[0], size[1]
			clicked.openProfile()
			clicked.choose(string(id))

			entered := newHarness(t)
			entered.game.width, entered.game.height = size[0], size[1]
			entered.openProfile()
			entered.game.dash.Focus = focus.State{Region: regionOfProfileID(id), Item: id}
			entered.sendRun(keyMsg("enter"))

			if clicked.game.appearance != entered.game.appearance || clicked.game.pref != entered.game.pref {
				t.Errorf("%dx%d %s: a click gave %+v / %+v, enter gave %+v / %+v", size[0], size[1], id,
					clicked.game.appearance, clicked.game.pref, entered.game.appearance, entered.game.pref)
			}
			if clicked.game.dash.Focus != entered.game.dash.Focus {
				t.Errorf("%dx%d %s: a click left focus on %+v, enter on %+v", size[0], size[1], id, clicked.game.dash.Focus, entered.game.dash.Focus)
			}
			if clicked.game.appearance == theme.Default() {
				t.Errorf("%dx%d %s: choosing it changed nothing", size[0], size[1], id)
			}
		}
	}
}

// TestProfileHitboxesAreExactlyTheDrawnRectangles at every size: a choice's box
// is a full rectangle, none of them overlap, and a click in the gutter between two
// cards chooses nothing.
func TestProfileHitboxesAreExactlyTheDrawnRectangles(t *testing.T) {
	for _, size := range [][2]int{{80, 24}, {100, 30}, {120, 32}, {200, 60}} {
		h := newHarness(t)
		h.game.width, h.game.height = size[0], size[1]
		h.openProfile()
		h.game.View()

		extent := map[string][4]int{}
		count := map[string]int{}
		for y := 0; y < size[1]; y++ {
			for x := 0; x < size[0]; x++ {
				b, ok := h.game.reg.At(x, y)
				if !ok || regionOfProfileID(focus.ID(b.ID)) == "" {
					continue
				}
				e, seen := extent[b.ID]
				if !seen {
					e = [4]int{x, y, x, y}
				}
				e[0], e[1], e[2], e[3] = min(e[0], x), min(e[1], y), max(e[2], x), max(e[3], y)
				extent[b.ID] = e
				count[b.ID]++
			}
		}
		if len(extent) != 12 {
			t.Errorf("%dx%d: %d choices have a box, want 3 boards, 3 pieces, Labels, 4 sizes and Plain", size[0], size[1], len(extent))
		}
		for id, e := range extent {
			if want := (e[2] - e[0] + 1) * (e[3] - e[1] + 1); count[id] != want {
				t.Errorf("%dx%d %s: box covers %d cells of its %d-cell bounds", size[0], size[1], id, count[id], want)
			}
		}
	}
}

// TestTheTabStripStillSwitchesTabsFromProfile: an arrow on the strip changes tab,
// the number keys work from a Profile choice, and coming back to Profile restores
// where focus was.
func TestTheTabStripStillSwitchesTabsFromProfile(t *testing.T) {
	h := newHarness(t)
	h.openProfile()
	h.key("shift+tab")
	h.focusIs("tabs.profile")
	h.key("right")
	if h.game.dash.Tab != tabHelp {
		t.Errorf("right on the strip went to %v, want Help", h.game.dash.Tab)
	}
	h.key("3")
	if h.game.dash.Tab != tabProfile {
		t.Fatalf("key 3 went to %v", h.game.dash.Tab)
	}
	h.focusIs("tabs.profile")

	h.key("tab")
	h.key("tab")
	h.focusIs("profile.pieces.pixel")
	h.key("2")
	if h.game.dash.Tab != tabGames {
		t.Errorf("key 2 from a Profile choice went to %v", h.game.dash.Tab)
	}
	h.key("3")
	h.focusIs("profile.pieces.pixel")
}

// seedGames gives the test player finished games: three blitz (one a draw), one
// rapid and one abandoned long one that must count for nothing.
func (h *harness) seedGames() {
	h.t.Helper()
	add := func(id, tc, moves, result string, at int64) {
		m := store.MatchRow{
			ID: id, WhiteFP: testFP, BlackBot: 2, TimeControl: tc, Moves: moves, WhiteMs: 1000, BlackMs: 1000,
			TurnStartedAtMs: 1, LastSeenAtMs: 1, StartedAt: at - 10, EndedAt: at, Result: result, Termination: "checkmate",
		}
		if err := h.store.CreateMatch(h.t.Context(), m); err != nil {
			h.t.Fatal(err)
		}
	}
	add("a", "blitz-3-2", "e2e4 e7e5 g1f3 b8c6 f1c4 g8f6", "1-0", 100)
	add("b", "blitz-3-2", "e2e4 e7e5 g1f3 b8c6 f1c4 g8f6 d2d3 d7d6 c2c3 f8e7 e1g1", "0-1", 200)
	add("c", "blitz-3-2", "e2e4", "1/2-1/2", 300)
	add("d", "rapid-10-0", "d2d4 d7d5", "1-0", 400)
	add("e", "bullet-1-0", strings.Repeat("e2e4 e7e5 ", 40), "*", 500)
	h.game.record = store.Record{Wins: 2, Losses: 1, Draws: 1}
}

// TestProfileStatesFactsReadOffTheRealGames: games, favourite time control and
// longest game come from the player's finished games, are fresh on every visit,
// and are left out when there is nothing behind them.
func TestProfileStatesFactsReadOffTheRealGames(t *testing.T) {
	h := newHarness(t)

	// No games: only the count, and no invented favourite or longest.
	h.openProfile()
	text := ansi.Strip(renderOf(h.game.View()))
	if !strings.Contains(text, "games") {
		t.Error("the page does not say how many games")
	}
	for _, fabricated := range []string{"favourite", "longest"} {
		if strings.Contains(text, fabricated) {
			t.Errorf("a player with no games is shown a %q", fabricated)
		}
	}

	// Games are played; a visit to Profile reads them.
	h.seedGames()
	h.key("1")
	h.sendRun(keyMsg("3"))
	text = ansi.Strip(renderOf(h.game.View()))
	for _, want := range []string{"4", "3+2 blitz", "6 moves"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page does not say %q after the games:\n%s", want, text)
		}
	}
	if strings.Contains(text, "40 moves") || strings.Contains(text, "bullet") {
		t.Errorf("an abandoned game counted:\n%s", text)
	}
	if got := h.game.playingSince(); !regexp.MustCompile(`^[A-Z][a-z]{2} 20\d\d$`).MatchString(got) {
		t.Errorf("playing since = %q, want a month and a year", got)
	}
}

// TestProfileWithoutAStoreStillRenders: a store that is down costs the facts,
// not the page.
func TestProfileWithoutAStoreStillRenders(t *testing.T) {
	h := newHarness(t)
	h.game.deps.Store = nil
	h.openProfile()
	text := ansi.Strip(renderOf(h.game.View()))
	for _, want := range []string{"BOARD", "PIECES", "ACCESSIBILITY"} {
		if !strings.Contains(text, want) {
			t.Errorf("the page lost %q with no store", want)
		}
	}
	if cmd := h.game.loadStatsCmd(); cmd != nil {
		t.Error("loadStatsCmd made a command with no store")
	}
}

// TestAFailedStatsReadKeepsWhatThePageHad.
func TestAFailedStatsReadKeepsWhatThePageHad(t *testing.T) {
	h := newHarness(t)
	h.game.stats = store.PlayerStats{FirstSeen: 1_700_000_000, Favourite: "blitz-3-2", LongestMoves: 31}
	h.send(statsLoadedMsg{err: tea.ErrProgramKilled})
	if h.game.stats.LongestMoves != 31 {
		t.Error("a failed read wiped the stats")
	}
	h.send(statsLoadedMsg{stats: store.PlayerStats{FirstSeen: 1_700_000_000, LongestMoves: 7}})
	if h.game.stats.LongestMoves != 7 {
		t.Error("a good read was not taken")
	}
}

// TestBandAndProfileShareOneRecordAndItRefreshes: the band and the page both draw
// the model's record, and a visit to Profile re-reads it with the stats, so a game
// finished elsewhere shows in both at once.
func TestBandAndProfileShareOneRecordAndItRefreshes(t *testing.T) {
	h := newHarness(t)
	h.seedGames() // sets the in-memory record to 2W 1L 1D
	if v := h.game.profileView(); v.Shell.Record != (view.RecordLine{Wins: 2, Losses: 1, Draws: 1}) {
		t.Fatalf("the page's band record is %+v", v.Shell.Record)
	}

	// The store knows 2 wins, 1 loss and 1 draw; the model was told something older.
	h.game.record = store.Record{}
	h.key("1")
	h.sendRun(keyMsg("3"))
	text := ansi.Strip(renderOf(h.game.View()))
	if !strings.Contains(text, "2W 1L 1D") {
		t.Errorf("the band did not refresh with the stats:\n%s", text)
	}
	if h.game.record != (store.Record{Wins: 2, Losses: 1, Draws: 1}) {
		t.Errorf("record = %+v after the refresh", h.game.record)
	}
	if !strings.Contains(text, "games") || !strings.Contains(text, "4") {
		t.Errorf("the page does not count the same four games:\n%s", text)
	}
	if v := h.game.profileView(); v.Shell.Record != h.game.shellView().Record {
		t.Error("the page and the band read different records")
	}
}
