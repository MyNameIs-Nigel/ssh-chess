package tui

import (
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/view"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

// The help, written once. The Help page lays these out as two columns and the
// gameplay-help dialog lists the gameplay keys under its title, so the two cannot
// say different things. Each label fits a 36-cell column, which is what a column
// is at the 80x24 floor.

// dashboardKeys is how the Play, Games, Profile and Help pages are driven.
var dashboardKeys = []component.KeyHint{
	{Key: "1 2 3", Label: "Play, Games, Profile"},
	{Key: "?", Label: "Help; esc goes back"},
	{Key: "tab", Label: "next section"},
	{Key: "shift+tab", Label: "previous section"},
	{Key: "arrows", Label: "move; on tabs, change tab"},
	{Key: "enter", Label: "choose the focused card"},
	{Key: "mouse", Label: "click any card or tab"},
	{Key: "esc", Label: "close a dialog, go back"},
	{Key: "q", Label: "leave GAMBIT"},
}

// gameplayKeys is how a game is played.
var gameplayKeys = []component.KeyHint{
	{Key: "arrows", Label: "move the cursor"},
	{Key: "enter", Label: "pick up, then put down"},
	{Key: "mouse", Label: "click a piece, then where"},
	{Key: "/", Label: "type a move: e4, Nf3, O-O"},
	{Key: "f", Label: "flip the board"},
	{Key: "d", Label: "offer a draw"},
	{Key: "y n", Label: "answer a draw offer"},
	{Key: "r", Label: "resign"},
	{Key: "esc", Label: "back to Play (clock runs)"},
	{Key: "q", Label: "leave GAMBIT"},
}

// releaseNotesAt is where release information lives: each release is published
// on the project's GitHub releases page (docs/releasing.md). It is where to read
// what changed, not a support address, and there is none of those.
const releaseNotesAt = "github.com/MyNameIs-Nigel/ssh-chess/releases"

// buildKind says what kind of build is running. internal/version carries only the
// version, which a release sets from its tag and a local build leaves as "dev",
// so that is all there is to read.
func buildKind(v string) string {
	if v == "dev" {
		return "DEV BUILD"
	}
	return "RELEASE"
}

// helpView is the Help page for the running build.
func (g *Game) helpView() view.HelpView { return g.helpViewFor(version.Version) }

// helpViewFor is the Help page for a build of the given version. The version is
// an argument so that what the page says about it can be tested whatever the
// test binary was linked with.
func (g *Game) helpViewFor(ver string) view.HelpView {
	return view.HelpView{
		Shell: g.shellView(),
		Groups: []view.HelpGroup{
			{Title: "DASHBOARD", Keys: dashboardKeys},
			{Title: "GAMEPLAY", Keys: gameplayKeys},
		},
		Version:      ver,
		Build:        buildKind(ver),
		RTT:          g.rtt.String(),
		ReleaseNotes: releaseNotesAt,
		Disconnect: component.Control{
			ID: "footer.disconnect", Title: "DISCONNECT",
			Description: "end this session, back to the arcade lobby",
			Shortcut:    "q",
			Variant:     component.Danger,
			Focused:     g.dash.Focus.Item == "footer.disconnect",
		},
	}
}
