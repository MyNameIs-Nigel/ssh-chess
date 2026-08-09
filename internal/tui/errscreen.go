package tui

import (
	tea "charm.land/bubbletea/v2"
	"charm.land/lipgloss/v2"
)

type errScreen struct {
	width, height int
}

// NewErrScreen returns a fallback error screen, shown when a session reaches
// the Bubble Tea handler without a resolved identity. That should be
// impossible — the attach middleware exits first — but a model is required
// either way, and a blank terminal is worse than a sentence.
func NewErrScreen() Model { return errScreen{} }

func (errScreen) Init() tea.Cmd { return nil }

func (e errScreen) Update(msg tea.Msg) (tea.Model, tea.Cmd) {
	switch m := msg.(type) {
	case tea.WindowSizeMsg:
		e.width, e.height = m.Width, m.Height
	case tea.KeyPressMsg:
		_ = m
		return e, tea.Quit
	}
	return e, nil
}

func (e errScreen) View() tea.View {
	msg := "Could not open GAMBIT.\nPress any key to disconnect."
	v := tea.NewView(lipgloss.Place(max(e.width, 1), max(e.height, 1),
		lipgloss.Center, lipgloss.Center, msg))
	v.AltScreen = true
	v.WindowTitle = "GAMBIT"
	return v
}
