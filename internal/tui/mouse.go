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
	mouse := msg.Mouse()
	box, ok := g.reg.At(mouse.X, mouse.Y)

	if g.dialog.Kind != dialogNone {
		// While modal, ignore every base hit even if coordinates resolve —
		// the dialog is the input authority (00-ux-vision, "Hitboxes and
		// overlays"). Dialog boxes are registered after the base screen's own,
		// so a real click on one always wins the lookup; this guard only
		// matters for the part of the screen the dialog does not cover.
		if !ok || !isDialogBoxID(box.ID) {
			return g, nil
		}
		id := focus.ID(box.ID)
		g.dialog.Focus = focus.State{Region: focus.RegionDialog, Item: id}
		return g.activateDialog(id)
	}
	if !ok {
		return g, nil
	}

	switch g.screen {
	case scrDashboard:
		return g.handleDashboardClick(box.ID)
	case scrSetup:
		return g.handleSetupClick(box.ID)
	case scrResult:
		return g.handleResultClick(box.ID)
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
	switch {
	case g.input.Mode == input.ModePromoting && g.dialog.Kind != dialogPromotion:
		g.openDialog(dialogPromotion, "PROMOTE PAWN", "Choose a piece.", focus.State{})
	case g.input.Mode != input.ModePromoting && g.dialog.Kind == dialogPromotion:
		g.closeDialog()
	}
	if submitted {
		g.play(mv)
	}
	return g, nil
}

// handleSetupClick is a left click on any setup hitbox: a choice, START or one
// of the shell's tabs. A choice's box id is exactly its focus id, so the click
// does what Enter on it does; a tab leaves setup for that tab.
func (g *Game) handleSetupClick(boxID string) (tea.Model, tea.Cmd) {
	if boxID == "" {
		return g, nil
	}
	id := focus.ID(boxID)
	if t, ok := tabFromFocusID(id); ok {
		return g, g.setupToTab(t)
	}
	g.setup.Focus = focus.State{Region: regionOfSetupID(id), Item: id}
	return g.activateSetup(id)
}

// handleResultClick is a left click on a result action card.
func (g *Game) handleResultClick(boxID string) (tea.Model, tea.Cmd) {
	if boxID == "" {
		return g, nil
	}
	id := focus.ID(boxID)
	g.result.Focus = focus.State{Region: focus.RegionContent, Item: id}
	return g.activateResult(id)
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
