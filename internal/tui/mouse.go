package tui

import (
	"strings"

	tea "charm.land/bubbletea/v2"

	"github.com/mynameis-nigel/ssh-chess/internal/tui/focus"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/input"
)

// Mouse and key translation.
//
// Neither does any thinking. A click resolves to a square through the hitbox
// registry the last render populated and then goes down exactly the same path
// as pressing enter there; a key press becomes one of internal/tui/input's own
// Key values. Keeping both translations this thin is what stops mouse
// behaviour from drifting away from keyboard behaviour as either grows.

func (g *Game) handleClick(msg tea.MouseClickMsg) (tea.Model, tea.Cmd) {
	if g.overlay != ovNone {
		// A click anywhere dismisses a dismissible overlay, and is swallowed
		// by the ones that need an answer.
		switch g.overlay {
		case ovHelp, ovLocked, ovError, ovArchiveInfo, ovWatchLocked:
			g.overlay = ovNone
		}
		return g, nil
	}

	mouse := msg.Mouse()
	box, ok := g.reg.At(mouse.X, mouse.Y)
	if !ok {
		return g, nil
	}

	if g.screen == scrDashboard {
		return g.handleDashboardClick(box.ID)
	}
	if g.screen != scrBoard || !g.haveSnap {
		return g, nil
	}

	sq, ok := box.Data.(int)
	if !ok {
		return g, nil
	}

	next, mv, submitted := g.input.Click(sq, g.moveSource(), g.flipped)
	g.input = next
	if g.input.Mode == input.ModePromoting {
		g.overlay = ovPromotion
	}
	if submitted {
		g.play(mv)
	}
	return g, nil
}

// handleDashboardClick is a left click on any dashboard hitbox. Mouse and
// keyboard converge on the same activate dispatcher: the box's own id
// (registered by view.RenderPlay/Games/Profile/Help as the control's
// semantic focus.ID string, never parsed or inferred) becomes the new focus,
// and is then activated exactly as Enter on that control would be
// (docs/redesign/04, "Full keyboard and mouse parity").
func (g *Game) handleDashboardClick(boxID string) (tea.Model, tea.Cmd) {
	if boxID == "" {
		return g, nil
	}
	id := focus.ID(boxID)
	g.dash.Focus = focus.State{Region: regionOfBoxID(id), Item: id}
	g.userMovedFocus = true
	g.rememberTabFocus()
	return g.activate(id)
}

// regionOfBoxID classifies a clicked box id into a focus.Region, purely from
// which fixed prefix families a dashboard control's own semantic id always
// uses — not by inspecting the layout, since a clicked appearance pill may
// not be the one entry the keyboard layout currently carries for its group.
func regionOfBoxID(id focus.ID) focus.Region {
	s := string(id)
	switch {
	case strings.HasPrefix(s, "tabs."):
		return focus.RegionTabs
	case strings.HasPrefix(s, "footer."):
		return focus.RegionFooter
	}
	return focus.RegionContent
}

// translateKey turns a bubbletea key press into internal/tui/input's own Key.
//
// The rune case is deliberately case-preserving: the notation parser treats
// "b" as a file and "B" as a bishop, and guessing between them is worse than
// failing.
func translateKey(msg tea.KeyPressMsg, key string) (input.Key, bool) {
	switch key {
	case "up":
		return input.Key{Type: input.KeyUp}, true
	case "down":
		return input.Key{Type: input.KeyDown}, true
	case "left":
		return input.Key{Type: input.KeyLeft}, true
	case "right":
		return input.Key{Type: input.KeyRight}, true
	case "enter":
		return input.Key{Type: input.KeyEnter}, true
	case " ", "space":
		return input.Key{Type: input.KeySpace}, true
	case "esc":
		return input.Key{Type: input.KeyEsc}, true
	case "backspace":
		return input.Key{Type: input.KeyBackspace}, true
	}
	if r := []rune(key); len(r) == 1 {
		return input.RuneKey(r[0]), true
	}
	return input.Key{}, false
}
