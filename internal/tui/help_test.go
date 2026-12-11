package tui

import (
	"strings"
	"testing"

	"github.com/mynameis-nigel/ssh-chess/internal/store"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/canvas"
	"github.com/mynameis-nigel/ssh-chess/internal/tui/component"
	"github.com/mynameis-nigel/ssh-chess/internal/version"
)

// TestHelpPageAndGameplayDialogSayTheSameThing: the keys are written once, so
// the page and the dialog cannot disagree.
func TestHelpPageAndGameplayDialogSayTheSameThing(t *testing.T) {
	h := newHarness(t)
	v := h.game.helpView()
	if len(v.Groups) != 2 || v.Groups[0].Title != "DASHBOARD" || v.Groups[1].Title != "GAMEPLAY" {
		t.Fatalf("groups = %+v", v.Groups)
	}
	h.game.openHelpDialog()
	dv, ok := h.game.dialogView()
	if !ok || len(dv.Keys) != len(v.Groups[1].Keys) {
		t.Fatalf("gameplay help dialog has %d keys, the page's GAMEPLAY group %d", len(dv.Keys), len(v.Groups[1].Keys))
	}
	for i, k := range dv.Keys {
		if k != v.Groups[1].Keys[i] {
			t.Errorf("key %d is %+v in the dialog and %+v on the page", i, k, v.Groups[1].Keys[i])
		}
	}
	if !strings.HasPrefix(dv.Body, "Terminal RTT:") {
		t.Errorf("dialog body = %q, want the terminal round trip line", dv.Body)
	}
	if v.RTT == "" || !strings.HasPrefix(v.RTT, "Terminal RTT:") {
		t.Errorf("page RTT = %q", v.RTT)
	}
}

// TestHelpSaysWhatBuildThisIsAndWhereReleasesLive: there is no support address and
// none is invented; the page says what kind of build this is and where release
// information lives. The version is set explicitly, so this holds whatever the
// test binary was linked with.
func TestHelpSaysWhatBuildThisIsAndWhereReleasesLive(t *testing.T) {
	g := newHarness(t).game
	for ver, build := range map[string]string{"dev": "DEV BUILD", "2.4.3": "RELEASE"} {
		if v := g.helpViewFor(ver); v.Version != ver || v.Build != build {
			t.Errorf("version %q is %q / %q, want %q / %q", ver, v.Version, v.Build, ver, build)
		}
	}
	v := g.helpViewFor("2.4.3")
	if v.ReleaseNotes != releaseNotesAt || !strings.Contains(releaseNotesAt, "ssh-chess/releases") {
		t.Errorf("release notes = %q", v.ReleaseNotes)
	}
	for _, grp := range v.Groups {
		for _, k := range grp.Keys {
			if strings.Contains(k.Label, "@") || strings.Contains(strings.ToLower(k.Label), "support") {
				t.Errorf("the help invents a support destination: %q", k.Label)
			}
		}
	}
	if v.Disconnect.Shortcut != "q" || v.Disconnect.ID != "footer.disconnect" {
		t.Errorf("disconnect = %+v", v.Disconnect)
	}
}

// TestHelpPageTakesTheRunningBuildsVersion is the production wiring: the page the
// model draws is for internal/version's Version, whatever that was linked as.
func TestHelpPageTakesTheRunningBuildsVersion(t *testing.T) {
	v := newHarness(t).game.helpView()
	if v.Version != version.Version || v.Build != buildKind(version.Version) {
		t.Errorf("help says %q / %q for a build of %q", v.Version, v.Build, version.Version)
	}
}

// TestGamesPageStatesTheRealCount: the Archive card counts the games the record
// does, and the copy never claims they can be browsed.
func TestGamesPageStatesTheRealCount(t *testing.T) {
	h := newHarness(t)
	h.game.record = store.Record{Wins: 3, Losses: 2, Draws: 1}
	v := h.game.gamesView()
	if v.Finished != 6 {
		t.Errorf("finished = %d, want 6", v.Finished)
	}
	if !strings.Contains(v.Archive.Description, "arrives in a future release") {
		t.Errorf("archive copy = %q: it must say browsing does not exist yet", v.Archive.Description)
	}
	if !v.Watch.Locked {
		t.Error("watch is not locked")
	}
	for in, want := range map[int]string{
		0: "Every game you finish is kept move by move. Browsing them and exporting PGN arrive in a future release.",
		1: "1 finished game, kept move by move. Browsing them and exporting PGN arrive in a future release.",
		6: "6 finished games, kept move by move. Browsing them and exporting PGN arrive in a future release.",
	} {
		if got := archiveInfoBody(in); got != want {
			t.Errorf("archiveInfoBody(%d) = %q", in, got)
		}
	}
}

// TestDialogActionsShowTheKeysThatDoThem: each confirmation's cards carry their
// shortcut as a badge, and those keys do what the badge says.
func TestDialogActionsShowTheKeysThatDoThem(t *testing.T) {
	h := newHarness(t)
	h.game.openDisconnectDialog()
	keys := map[string]string{}
	for _, a := range h.game.dialogActionList() {
		keys[string(a.ID)] = a.Shortcut
	}
	if keys["dialog.cancel"] != "esc" || keys["dialog.disconnect"] != "y" {
		t.Errorf("disconnect actions = %v", keys)
	}
	h.key("esc")
	if h.game.dialog.Kind != dialogNone || h.game.quitting {
		t.Error("esc did not cancel")
	}
	h.game.openLockedDialog("MULTIPLAYER", multiplayerLockedBody())
	if dv, _ := h.game.dialogView(); dv.Badge != "IN BETA" || dv.Variant == 0 {
		t.Errorf("locked dialog = %+v", dv)
	}
}

// TestHelpLabelsFitTheColumnAtTheFloor: at 80x24 a Help column is 36 cells and the
// widest key (shift+tab) and its gap take 11 of them, so a label of more than 25
// would be cut with an ellipsis on the smallest terminal the game supports.
func TestHelpLabelsFitTheColumnAtTheFloor(t *testing.T) {
	for _, keys := range [][]component.KeyHint{dashboardKeys, gameplayKeys} {
		for _, k := range keys {
			if w := canvas.Width(k.Label); w > 25 {
				t.Errorf("label %q is %d cells wide, over the 25 an 80x24 column has", k.Label, w)
			}
		}
	}
}
