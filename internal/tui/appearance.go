package tui

import (
	"context"
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// Independent Chrome/Board/Size appearance controls, and the serialized,
// coalesced save behind them.
//
// The algorithm (docs/redesign/04-tabbed-shell-and-dashboard.md,
// "Appearance saves"):
//
//  1. A change updates g.appearance/g.pref in memory immediately — every
//     screen uses it on the very next frame, save or no save.
//  2. If no save is in flight, start one with a snapshot of the current
//     preference.
//  3. On that save's completion, if the live preference has since changed
//     (a player kept cycling while it was in flight), start exactly one new
//     save with the latest value.
//  4. Two writes are never in flight at once for one model.
//
// This is what makes rapid cycling safe: every intermediate value is
// preview-only, and only the value in memory at the moment a save actually
// starts is ever written — so the database always ends up holding the last
// choice the player made, never a stale one racing a fresh one.

// appearanceSavedMsg reports one SetAppearance call's outcome.
type appearanceSavedMsg struct {
	pref store.AppearancePreference
	err  error
}

func chromeNames() []string    { return theme.ChromeNames() }
func boardNames() []string     { return theme.BoardNames() }
func boardSizeNames() []string { return theme.BoardSizeNames() }

func boardSizeAll() []theme.BoardSize {
	return []theme.BoardSize{theme.SizeAuto, theme.SizeCompact, theme.SizeStandard, theme.SizeLarge}
}

func currentChromeID(a theme.Appearance) focus.ID {
	return focus.ID("appearance.chrome." + a.Chrome.Name)
}

func currentBoardID(a theme.Appearance) focus.ID {
	return focus.ID("appearance.board." + a.Board.Name)
}

func currentSizeID(a theme.Appearance) focus.ID {
	return focus.ID("appearance.size." + a.Size.String())
}

// profileChoices builds one Appearance group's pill row: every registered
// name in the group, Chosen on the live value, Focused on whichever pill the
// dashboard's current focus id names. Because selecting a pill both applies
// and focuses it (see selectChrome/selectBoard/selectSize below), the
// focused pill within a focused group is always the chosen one — which is
// exactly the "Chosen is not the same as Focused" case 00-ux-vision
// describes: a different, unfocused group can show a different Chosen pill
// at the same time.
func profileChoices(group string, names []string, chosen string, focused focus.ID) []view.AppearanceChoice {
	out := make([]view.AppearanceChoice, 0, len(names))
	for _, name := range names {
		id := focus.ID("appearance." + group + "." + name)
		out = append(out, view.AppearanceChoice{
			ID: id, Label: strings.ToUpper(name),
			Chosen: name == chosen, Focused: id == focused,
		})
	}
	return out
}

// selectChrome, selectBoard and selectSize apply one exact appearance value
// — reached either by cycling (appearance.go's cycleAppearancePill) or by a
// direct mouse click on any pill, chosen or not (dashboard.go's activate).
// Both paths converge here, and both queue the same coalesced save.
func (g *Game) selectChrome(name string) tea.Cmd {
	t, ok := theme.ChromeByName(name)
	if !ok {
		return nil
	}
	g.appearance.Chrome = t
	g.pref.Chrome = t.Name
	g.dash.Focus = focus.State{Region: focus.RegionContent, Item: currentChromeID(g.appearance)}
	return g.queueAppearanceSave()
}

func (g *Game) selectBoard(name string) tea.Cmd {
	t, ok := theme.BoardByName(name)
	if !ok {
		return nil
	}
	g.appearance.Board = t
	g.pref.Board = t.Name
	g.dash.Focus = focus.State{Region: focus.RegionContent, Item: currentBoardID(g.appearance)}
	return g.queueAppearanceSave()
}

func (g *Game) selectSize(name string) tea.Cmd {
	s, ok := theme.ParseBoardSize(name)
	if !ok {
		return nil
	}
	g.appearance.Size = s
	g.pref.Size = s.String()
	g.dash.Focus = focus.State{Region: focus.RegionContent, Item: currentSizeID(g.appearance)}
	return g.queueAppearanceSave()
}

// cycleAppearancePill is Left/Right on a focused Appearance pill: it moves
// to (and applies) the neighbouring choice in the same group, wrapping at
// either end — the doc's "Left/right cycles the focused choice".
func (g *Game) cycleAppearancePill(dir focus.Direction) (tea.Model, tea.Cmd) {
	d := 1
	if dir == focus.Left {
		d = -1
	}
	id := string(g.dash.Focus.Item)
	switch {
	case strings.HasPrefix(id, "appearance.chrome."):
		all := theme.ChromeAll()
		if len(all) == 0 {
			return g, nil
		}
		idx := wrap(chromeIndexOf(g.appearance.Chrome)+d, len(all))
		return g, g.selectChrome(all[idx].Name)
	case strings.HasPrefix(id, "appearance.board."):
		all := theme.BoardAll()
		if len(all) == 0 {
			return g, nil
		}
		idx := wrap(boardIndexOf(g.appearance.Board)+d, len(all))
		return g, g.selectBoard(all[idx].Name)
	case strings.HasPrefix(id, "appearance.size."):
		all := boardSizeAll()
		idx := wrap(sizeIndexOf(g.appearance.Size)+d, len(all))
		return g, g.selectSize(all[idx].String())
	}
	return g, nil
}

func chromeIndexOf(t theme.ChromeTheme) int {
	for i, candidate := range theme.ChromeAll() {
		if candidate.Name == t.Name {
			return i
		}
	}
	return 0
}

func boardIndexOf(t theme.BoardTheme) int {
	for i, candidate := range theme.BoardAll() {
		if candidate.Name == t.Name {
			return i
		}
	}
	return 0
}

func sizeIndexOf(s theme.BoardSize) int {
	for i, candidate := range boardSizeAll() {
		if candidate == s {
			return i
		}
	}
	return 0
}

// queueAppearanceSave starts a save now, unless one is already in flight —
// step 2 of the coalescing algorithm. When one is in flight, completion
// (appearanceSavedMsg below) is what notices the live preference moved on
// and starts the next save; nothing needs to happen here in that case.
func (g *Game) queueAppearanceSave() tea.Cmd {
	if g.saveInFlight {
		return nil
	}
	return g.startAppearanceSave()
}

// startAppearanceSave snapshots the current preference and writes it. The
// write is fire-and-forget from the keystroke's point of view — nothing
// blocks on a database round trip for a cosmetic preference — but never more
// than one runs at a time for this model (step 4).
func (g *Game) startAppearanceSave() tea.Cmd {
	pref := g.pref
	fp := g.sess.Identity.Fingerprint
	st := g.deps.Store
	if st == nil || fp == "" {
		return nil
	}
	g.saveInFlight = true
	log := g.deps.Log
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
		defer cancel()
		err := st.SetAppearance(ctx, fp, pref)
		if err != nil {
			// Fingerprint and database details deliberately stay out of the
			// log line — this is a cosmetic preference, not a security event,
			// and the wrapped store error already names the operation.
			log.Error("could not save appearance preference", "error", err)
		}
		return appearanceSavedMsg{pref: pref, err: err}
	}
}

// appearanceSaved handles step 3: if the live preference no longer matches
// what was just written, the player changed it again while the save was in
// flight, so one more save starts with the latest value. A failed save
// leaves the preview exactly as it was and only raises the non-modal
// warning; it does not retry on its own — the next change (which always
// calls queueAppearanceSave) is what retries it.
func (g *Game) appearanceSaved(m appearanceSavedMsg) tea.Cmd {
	g.saveInFlight = false
	g.saveWarn = m.err != nil
	if g.pref != m.pref {
		return g.startAppearanceSave()
	}
	return nil
}
