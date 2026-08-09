// Package tui is the Bubble Tea layer: the root model, its screens, and the
// translation from key presses into internal/tui/input's own Key values.
//
// It is the only package that imports bubbletea. internal/tui/view renders,
// internal/tui/input decides what a key press means, and this package wires
// the two to a session — which is why both of those can be tested without a
// running program.
//
// In Phase 1 the model does one thing: render the title screen. It exists to
// prove the transport, the PTY, the theme and the identity all line up.
// phase2/05 grows it into the real game.
package tui

import (
	"image/color"
	"strings"

	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/identity"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/theme"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

// Model is the Bubble Tea model interface, aliased so internal/server never
// imports bubbletea directly — the same trick both sibling games use.
type Model = tea.Model

// ProgramOption is aliased for the same reason.
type ProgramOption = tea.ProgramOption

// Game is the root model.
type Game struct {
	id     identity.SessionIdentity
	theme  theme.Theme
	handle string

	width, height int
	menu          []view.MenuItem
	selected      int
}

// NewGame builds the Phase 1 root model.
func NewGame(id identity.SessionIdentity, th theme.Theme, width, height int) Model {
	return &Game{
		id:     id,
		theme:  th,
		handle: placeholderHandle(id.Fingerprint),
		width:  width,
		height: height,
		menu: []view.MenuItem{
			{Label: "PLAY A BOT", Locked: true, LockNote: "arrives in alpha"},
			{Label: "MULTIPLAYER", Locked: true, LockNote: "arrives in beta"},
			{Label: "QUIT", Hint: "disconnect"},
		},
		selected: 2,
	}
}

// placeholderHandle is a stand-in until phase2/04 builds internal/handle,
// which generates a real name from the key fingerprint.
//
// It shows enough of the fingerprint to prove identity resolution worked —
// two connections with the same key must show the same string, and that is
// the whole point of rendering it in Phase 1.
func placeholderHandle(fingerprint string) string {
	fp := strings.TrimPrefix(fingerprint, "SHA256:")
	if fp == "" {
		return "UNKNOWN PLAYER"
	}
	if len(fp) > 8 {
		fp = fp[:8]
	}
	return "PLAYER #" + fp
}

func (g *Game) Init() tea.Cmd { return nil }

func (g *Game) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		g.width, g.height = m.Width, m.Height
	case tea.KeyPressMsg:
		switch m.String() {
		case "q", "ctrl+c", "esc":
			return g, tea.Quit
		case "up", "k":
			g.selected = wrap(g.selected-1, len(g.menu))
		case "down", "j":
			g.selected = wrap(g.selected+1, len(g.menu))
		case "enter", " ":
			if g.selected >= 0 && g.selected < len(g.menu) && !g.menu[g.selected].Locked {
				return g, tea.Quit
			}
		}
	}
	return g, nil
}

func (g *Game) View() tea.View {
	v := tea.NewView(view.RenderTitle(view.TitleView{
		Version:  version.Version,
		Channel:  version.Channel,
		Tagline:  "Bots or humans. Real clocks.",
		Handle:   g.handle,
		Menu:     g.menu,
		Selected: g.selected,
	}, g.theme, max(g.width, 1), max(g.height, 1)))
	v.AltScreen = true
	v.WindowTitle = "GAMBIT"
	v.BackgroundColor = backgroundOf(g.theme)
	return v
}

// backgroundOf gives the terminal the theme's own ground colour, so the frame
// does not sit on whatever the player's terminal happens to be. ASCII-only
// themes deliberately get nothing: they are meant to inherit.
func backgroundOf(t theme.Theme) color.Color {
	if t.ASCIIOnly || t.Bg == "" {
		return nil
	}
	return lipgloss.Color(string(t.Bg))
}

func wrap(i, n int) int {
	if n <= 0 {
		return 0
	}
	return ((i % n) + n) % n
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}
