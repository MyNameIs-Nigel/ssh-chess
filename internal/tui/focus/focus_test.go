package focus

import (
	"os/exec"
	"strings"
	"testing"
)

// TestFocusLayerIsIndependent mirrors internal/tui/view's dependency guard:
// focus must render no gameplay authority irrelevant, and it must never gain
// a rendering or game dependency, or cmd/chess-gallery would need a running
// game to compute where the cursor is.
func TestFocusLayerIsIndependent(t *testing.T) {
	banned := []string{
		"charm.land/bubbletea/v2",
		"charm.land/wish/v2",
		"charm.land/lipgloss/v2",
		"github.com/mynameis-nigel/ssh-chess/internal/sim",
		"github.com/mynameis-nigel/ssh-chess/internal/match",
		"github.com/mynameis-nigel/ssh-chess/internal/store",
		"github.com/mynameis-nigel/ssh-chess/internal/bot",
		"github.com/mynameis-nigel/ssh-chess/internal/server",
	}
	out, err := exec.Command("go", "list", "-deps", "github.com/mynameis-nigel/ssh-chess/internal/tui/focus").CombinedOutput()
	if err != nil {
		t.Fatalf("go list -deps: %v\n%s", err, out)
	}
	deps := make(map[string]bool)
	for _, line := range strings.Split(string(out), "\n") {
		deps[strings.TrimSpace(line)] = true
	}
	for _, b := range banned {
		if deps[b] {
			t.Errorf("internal/tui/focus depends on %s — focus imports no rendering package", b)
		}
	}
}

func grid() Layout {
	return Layout{Items: []Item{
		{ID: "tabs.play", Region: RegionTabs, Row: 0, Col: 0},
		{ID: "tabs.games", Region: RegionTabs, Row: 0, Col: 1},
		{ID: "tabs.profile", Region: RegionTabs, Row: 0, Col: 2},
		{ID: "content.resume", Region: RegionContent, Row: 0, Col: 0},
		{ID: "content.bot", Region: RegionContent, Row: 0, Col: 1},
		{ID: "content.multiplayer", Region: RegionContent, Row: 1, Col: 0},
		{ID: "content.locked", Region: RegionContent, Row: 1, Col: 1, Disabled: true},
	}}
}

func TestReconcileKeepsSameIDAcrossReflow(t *testing.T) {
	prev := State{Region: RegionContent, Item: "content.bot"}
	// Reflow: content.bot moved from (0,1) to (1,0) — a two-column grid
	// collapsing to one column.
	reflowed := Layout{Items: []Item{
		{ID: "content.resume", Region: RegionContent, Row: 0, Col: 0},
		{ID: "content.bot", Region: RegionContent, Row: 1, Col: 0},
		{ID: "content.multiplayer", Region: RegionContent, Row: 2, Col: 0},
	}}
	got := Reconcile(prev, reflowed)
	if got.Item != "content.bot" || got.Region != RegionContent {
		t.Fatalf("Reconcile after reflow = %+v, want content.bot to survive", got)
	}
}

func TestReconcileFallsBackWhenItemDisappears(t *testing.T) {
	prev := State{Region: RegionContent, Item: "content.gone"}
	got := Reconcile(prev, grid())
	if got.Region != RegionContent {
		t.Fatalf("Reconcile disappeared item = %+v, want it to stay in RegionContent", got)
	}
	if got.Item != "content.resume" {
		t.Fatalf("Reconcile disappeared item = %+v, want the first enabled item in reading order", got)
	}
}

func TestReconcileSkipsDisabledItem(t *testing.T) {
	prev := State{Region: RegionContent, Item: "content.locked"}
	// content.locked is itself disabled, so even keeping the same id must
	// not succeed — rule 4: a truly disabled control is skipped.
	got := Reconcile(prev, grid())
	if got.Item == "content.locked" {
		t.Fatal("Reconcile focused a disabled item")
	}
}

func TestReconcileMovesToNextRegionWhenRegionDisappears(t *testing.T) {
	prev := State{Region: RegionDialog, Item: "dialog.confirm"}
	got := Reconcile(prev, grid())
	if got.Region == RegionDialog {
		t.Fatalf("Reconcile = %+v, RegionDialog no longer exists", got)
	}
	if got.Region != RegionFooter && got.Region != RegionTabs && got.Region != RegionContent {
		t.Fatalf("Reconcile landed in unexpected region %+v", got)
	}
}

func TestReconcileEmptyLayoutReturnsZeroStateWithoutPanic(t *testing.T) {
	got := Reconcile(State{Region: RegionContent, Item: "anything"}, Layout{})
	if got != (State{}) {
		t.Fatalf("Reconcile(empty) = %+v, want the zero State", got)
	}
}

func TestMoveWithinRegionUsesRowColumn(t *testing.T) {
	l := grid()
	state := State{Region: RegionContent, Item: "content.resume"}

	right := Move(state, l, Right)
	if right.Item != "content.bot" {
		t.Fatalf("Move(Right) = %+v, want content.bot", right)
	}

	down := Move(state, l, Down)
	if down.Item != "content.multiplayer" {
		t.Fatalf("Move(Down) = %+v, want content.multiplayer", down)
	}
}

// TestMoveSkipsDisabledCandidates covers the "does not block the search past
// it" half of Move's contract: a disabled item in the travel direction must
// not swallow the whole move, it must simply not be a valid landing spot.
func TestMoveSkipsDisabledCandidates(t *testing.T) {
	l := Layout{Items: []Item{
		{ID: "a", Region: RegionContent, Row: 0, Col: 0},
		{ID: "locked", Region: RegionContent, Row: 0, Col: 1, Disabled: true},
		{ID: "c", Region: RegionContent, Row: 0, Col: 2},
	}}
	got := Move(State{Region: RegionContent, Item: "a"}, l, Right)
	if got.Item != "c" {
		t.Fatalf("Move(Right) over a disabled item = %+v, want c", got)
	}
}

// TestMoveClampsWhenOnlyCandidateIsDisabled: a dead-end column with nothing
// enabled beyond it clamps rather than jumping to an unrelated column.
func TestMoveClampsWhenOnlyCandidateIsDisabled(t *testing.T) {
	l := grid()
	got := Move(State{Region: RegionContent, Item: "content.bot"}, l, Down)
	if got.Item != "content.bot" {
		t.Fatalf("Move(Down) into an all-disabled column = %+v, want it to clamp on content.bot", got)
	}
}

func TestMoveClampsAtEdge(t *testing.T) {
	l := grid()
	state := State{Region: RegionContent, Item: "content.resume"}
	got := Move(state, l, Left)
	if got != state {
		t.Fatalf("Move(Left) at the left edge = %+v, want it to clamp and stay put", got)
	}
	got = Move(state, l, Up)
	if got != state {
		t.Fatalf("Move(Up) at the top edge = %+v, want it to clamp and stay put", got)
	}
}

func TestMoveNeverCrossesRegions(t *testing.T) {
	l := grid()
	// content.multiplayer is the bottom-left content item; Down or Right
	// from it must never land in the tab strip or any other region.
	state := State{Region: RegionContent, Item: "content.multiplayer"}
	for _, dir := range []Direction{Left, Right, Up, Down} {
		got := Move(state, l, dir)
		if got.Region != RegionContent {
			t.Fatalf("Move(dir=%d) left RegionContent: %+v", dir, got)
		}
	}
}

func TestNextPrevRegionCyclesNonEmptyRegions(t *testing.T) {
	l := grid()
	state := State{Region: RegionTabs, Item: "tabs.play"}

	next := NextRegion(state, l)
	if next.Region != RegionContent {
		t.Fatalf("NextRegion = %+v, want RegionContent", next)
	}

	back := PrevRegion(next, l)
	if back.Region != RegionTabs || back.Item != "tabs.play" {
		t.Fatalf("PrevRegion = %+v, want to land back on tabs.play", back)
	}
}

func TestNextRegionWrapsAround(t *testing.T) {
	l := grid()
	state := State{Region: RegionContent, Item: "content.resume"}
	got := NextRegion(state, l)
	if got.Region != RegionTabs {
		t.Fatalf("NextRegion should wrap back to RegionTabs, got %+v", got)
	}
}

func TestFocusIDHonoursLockedVsDisabled(t *testing.T) {
	l := Layout{Items: []Item{
		{ID: "profile.appearance.locked-but-explains", Region: RegionContent, Disabled: false},
		{ID: "play.multiplayer.disabled", Region: RegionContent, Disabled: true},
	}}
	if _, ok := FocusID(l, "profile.appearance.locked-but-explains"); !ok {
		t.Fatal("FocusID refused a locked-but-focusable control")
	}
	if _, ok := FocusID(l, "play.multiplayer.disabled"); ok {
		t.Fatal("FocusID focused a disabled control")
	}
	if _, ok := FocusID(l, "nope"); ok {
		t.Fatal("FocusID found an id that does not exist")
	}
}

func TestStackRestoresInvoker(t *testing.T) {
	var s Stack
	invoker := State{Region: RegionContent, Item: "profile.appearance.board"}
	s = s.Push(invoker)
	s = s.Push(State{Region: RegionDialog, Item: "dialog.confirm.ok"})

	dialogState, s2 := s.Pop()
	if dialogState.Item != "dialog.confirm.ok" {
		t.Fatalf("first Pop = %+v, want the dialog state", dialogState)
	}
	restored, s3 := s2.Pop()
	if restored != invoker {
		t.Fatalf("second Pop = %+v, want the original invoker %+v", restored, invoker)
	}
	if len(s3) != 0 {
		t.Fatalf("stack should be empty after both pops, has %d entries", len(s3))
	}
}

func TestStackPopOnEmptyDoesNotPanic(t *testing.T) {
	var s Stack
	got, rest := s.Pop()
	if got != (State{}) || len(rest) != 0 {
		t.Fatalf("Pop on empty stack = %+v, %v", got, rest)
	}
}
