package tui

import (
	"context"
	"fmt"
	"strconv"
	"strings"
	"time"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
)

// The Profile page's appearance choices, and the serialized, coalesced save
// behind them.
//
// Focus ids name the choice: profile.board.walnut, profile.pieces.figurine,
// profile.size.auto, and the two switches profile.labels and profile.plain.
// Each group is its own focus region, so the arrow keys move within a group and
// clamp at its ends, and Tab moves between groups (landing on the chosen
// choice, so a pass through the page changes nothing). Enter or Space chooses,
// and a click does what Enter does.
//
// The save algorithm (docs/redesign/04-tabbed-shell-and-dashboard.md,
// "Appearance saves"):
//
//  1. A change updates g.appearance/g.pref in memory immediately — every
//     screen uses it on the very next frame, save or no save.
//  2. If no save is in flight, start one with a snapshot of the current
//     preference.
//  3. On that save's completion, if the live preference has since changed
//     (a player kept choosing while it was in flight), start exactly one new
//     save with the latest value.
//  4. Two writes are never in flight at once for one model.
//
// This is what makes rapid choosing safe: every intermediate value is
// preview-only, and only the value in memory at the moment a save actually
// starts is ever written — so the database always ends up holding the last
// choice the player made, never a stale one racing a fresh one. A failed save
// leaves the choice exactly as it is on screen and only raises a note.

// appearanceSavedMsg reports one SetAppearance call's outcome.
type appearanceSavedMsg struct {
	pref store.AppearancePreference
	err  error
}

// The Profile sections, in the order Tab walks them after the tab strip.
const (
	secBoard  focus.Region = "profile.board"
	secPieces focus.Region = "profile.pieces"
	secSize   focus.Region = "profile.size"
	secAccess focus.Region = "profile.access"
)

var profileSections = []focus.Region{secBoard, secPieces, secSize, secAccess}

const (
	boardPrefix  = "profile.board."
	piecesPrefix = "profile.pieces."
	sizePrefix   = "profile.size."
	labelsID     = focus.ID("profile.labels")
	plainID      = focus.ID("profile.plain")
)

func boardFocusID(name string) focus.ID  { return focus.ID(boardPrefix + name) }
func piecesFocusID(name string) focus.ID { return focus.ID(piecesPrefix + name) }
func sizeFocusID(name string) focus.ID   { return focus.ID(sizePrefix + name) }

func boardSizeAll() []theme.BoardSize {
	return []theme.BoardSize{theme.SizeAuto, theme.SizeCompact, theme.SizeStandard, theme.SizeLarge}
}

// regionOfProfileID is the section a Profile id belongs to, or "" for an id that
// is not one of the page's choices.
func regionOfProfileID(id focus.ID) focus.Region {
	s := string(id)
	switch {
	case strings.HasPrefix(s, boardPrefix):
		return secBoard
	case strings.HasPrefix(s, piecesPrefix), id == labelsID:
		return secPieces
	case strings.HasPrefix(s, sizePrefix):
		return secSize
	case id == plainID:
		return secAccess
	}
	return ""
}

// chosenID is the id of the choice that is chosen in a section, which is where
// Tab lands and where focus starts.
func (g *Game) chosenID(sec focus.Region) focus.ID {
	a := g.appearance
	switch sec {
	case secBoard:
		return boardFocusID(a.Board.Name)
	case secPieces:
		return piecesFocusID(a.Pieces.String())
	case secSize:
		return sizeFocusID(a.Size.String())
	}
	return plainID
}

// profileContentItems is the Profile page's focus geometry: each group a region,
// the choices of a group in a row, and the Labels switch under the piece styles.
func (g *Game) profileContentItems() []focus.Item {
	var items []focus.Item
	for i, p := range theme.Palettes() {
		items = append(items, focus.Item{ID: boardFocusID(p.Name), Region: secBoard, Col: i})
	}
	for i, name := range theme.PieceStyleNames() {
		items = append(items, focus.Item{ID: piecesFocusID(name), Region: secPieces, Col: i})
	}
	items = append(items, focus.Item{ID: labelsID, Region: secPieces, Row: 1})
	for i, name := range theme.BoardSizeNames() {
		items = append(items, focus.Item{ID: sizeFocusID(name), Region: secSize, Col: i})
	}
	return append(items, focus.Item{ID: plainID, Region: secAccess})
}

// profileLanding moves a focus that has just entered a Profile section onto the
// section's chosen choice. Anything else is returned as it was.
func (g *Game) profileLanding(s focus.State) focus.State {
	for _, sec := range profileSections {
		if s.Region == sec {
			return focus.State{Region: sec, Item: g.chosenID(sec)}
		}
	}
	return s
}

// profileMove is an arrow key on a Profile choice. Left and right walk the
// group; up and down only matter in the piece styles, where they pass between
// the three cards and the Labels switch beneath them. Nothing crosses into
// another section: that is Tab's job.
func (g *Game) profileMove(dir focus.Direction) {
	cur := g.dash.Focus
	if cur.Region == secPieces && (dir == focus.Down || dir == focus.Up) {
		switch {
		case dir == focus.Down && cur.Item != labelsID:
			g.dash.Focus = focus.State{Region: secPieces, Item: labelsID}
		case dir == focus.Up && cur.Item == labelsID:
			g.dash.Focus = focus.State{Region: secPieces, Item: g.chosenID(secPieces)}
		}
		return
	}
	g.dash.Focus = focus.Move(cur, g.dashboardLayout(), dir)
}

// activateProfile is Enter, Space or a click on a Profile choice: it chooses it,
// applying it to the very next frame, and queues the save.
func (g *Game) activateProfile(id focus.ID) tea.Cmd {
	s := string(id)
	switch {
	case strings.HasPrefix(s, boardPrefix):
		return g.selectBoard(strings.TrimPrefix(s, boardPrefix))
	case strings.HasPrefix(s, piecesPrefix):
		return g.selectPieces(strings.TrimPrefix(s, piecesPrefix))
	case strings.HasPrefix(s, sizePrefix):
		return g.selectSize(strings.TrimPrefix(s, sizePrefix))
	case id == labelsID:
		return g.setLabels(!g.appearance.Labels)
	case id == plainID:
		return g.setPlain(!g.appearance.Plain())
	}
	return nil
}

// The selectors apply one exact value, whether it was reached by the keyboard or
// a click, and queue the same coalesced save. Focus follows the choice, so the
// marker is on what was just chosen.

func (g *Game) selectBoard(name string) tea.Cmd {
	p, ok := theme.PaletteByName(name)
	if !ok {
		return nil
	}
	g.appearance.Board = p
	g.pref.Board = p.Name
	g.dash.Focus = focus.State{Region: secBoard, Item: boardFocusID(p.Name)}
	return g.queueAppearanceSave()
}

func (g *Game) selectPieces(name string) tea.Cmd {
	p, ok := theme.ParsePieceStyle(name)
	if !ok {
		return nil
	}
	g.appearance.Pieces = p
	g.pref.Pieces = p.String()
	g.dash.Focus = focus.State{Region: secPieces, Item: piecesFocusID(p.String())}
	return g.queueAppearanceSave()
}

func (g *Game) selectSize(name string) tea.Cmd {
	s, ok := theme.ParseBoardSize(name)
	if !ok {
		return nil
	}
	g.appearance.Size = s
	g.pref.Size = s.String()
	g.dash.Focus = focus.State{Region: secSize, Item: sizeFocusID(s.String())}
	return g.queueAppearanceSave()
}

func (g *Game) setLabels(on bool) tea.Cmd {
	g.appearance.Labels = on
	g.pref.Labels = store.FlagOf(on)
	g.dash.Focus = focus.State{Region: secPieces, Item: labelsID}
	return g.queueAppearanceSave()
}

func (g *Game) setPlain(on bool) tea.Cmd {
	g.appearance = g.appearance.WithPlain(on)
	g.pref.Plain = store.FlagOf(on)
	g.dash.Focus = focus.State{Region: secAccess, Item: plainID}
	return g.queueAppearanceSave()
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

// --- The page's data -------------------------------------------------------

// statsLoadedMsg carries a fresh read of the player's stats and record, which are
// one read so that the band and the page, which both draw g.record, are refreshed
// together and cannot come from different moments.
type statsLoadedMsg struct {
	stats  store.PlayerStats
	record store.Record
	err    error
}

// loadStatsCmd re-reads the player's stats, which a finished game has changed
// since the last read. It is started when the Profile tab is opened, so the page
// is never older than the visit.
func (g *Game) loadStatsCmd() tea.Cmd {
	st := g.deps.Store
	fp := g.sess.Identity.Fingerprint
	if st == nil || fp == "" {
		return nil
	}
	return func() tea.Msg {
		ctx, cancel := context.WithTimeout(context.Background(), storeTimeout)
		defer cancel()
		s, err := st.PlayerStats(ctx, fp)
		if err != nil {
			return statsLoadedMsg{err: err}
		}
		rec, err := st.Record(ctx, fp)
		return statsLoadedMsg{stats: s, record: rec, err: err}
	}
}

// profileStats is the facts the Profile page states, each read off the player's
// real games. A fact with nothing behind it is left out.
func (g *Game) profileStats() []view.StatLine {
	total := g.record.Wins + g.record.Losses + g.record.Draws
	out := []view.StatLine{{Label: "games", Value: strconv.Itoa(total)}}
	if tc, ok := g.deps.Content.TimeControl(g.stats.Favourite); ok && total > 0 {
		clock := strings.TrimSpace(tc.Value() + " " + tc.Kind)
		if tc.Untimed {
			clock = "untimed"
		}
		out = append(out, view.StatLine{Label: "favourite", Value: clock})
	}
	if n := g.stats.LongestMoves; n > 0 && total > 0 {
		out = append(out, view.StatLine{Label: "longest game", Value: fmt.Sprintf("%d %s", n, plural(n, "move", "moves"))})
	}
	return out
}

// playingSince is when the account began, "Nov 2026", or "" when unknown.
func (g *Game) playingSince() string {
	if g.stats.FirstSeen <= 0 {
		return ""
	}
	return time.Unix(g.stats.FirstSeen, 0).UTC().Format("Jan 2006")
}

func (g *Game) profileView() view.ProfileView {
	a := g.appearance
	v := view.ProfileView{
		Shell:  g.shellView(),
		Handle: g.handle,
		Since:  g.playingSince(),
		Stats:  g.profileStats(),
		Labels: view.ProfileToggle{ID: labelsID, On: a.Labels},
		Plain:  view.ProfileToggle{ID: plainID, On: a.Plain()},

		SaveFailed: g.saveWarn,
	}
	for _, p := range theme.Palettes() {
		v.Boards = append(v.Boards, view.AppearanceChoice{ID: boardFocusID(p.Name), Name: p.Name, Chosen: p.Name == a.Board.Name})
	}
	for _, name := range theme.PieceStyleNames() {
		v.Pieces = append(v.Pieces, view.AppearanceChoice{ID: piecesFocusID(name), Name: name, Chosen: name == a.Pieces.String()})
	}
	for _, s := range boardSizeAll() {
		v.Sizes = append(v.Sizes, view.AppearanceChoice{ID: sizeFocusID(s.String()), Name: s.String(), Chosen: s == a.Size})
	}
	return v
}
