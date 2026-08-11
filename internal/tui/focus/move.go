package focus

// Direction is one arrow-key press.
type Direction uint8

const (
	Left Direction = iota
	Right
	Up
	Down
)

// Move moves within state's own region using row/column geometry. It clamps
// at an edge rather than wrapping, and it never crosses into a different
// region — that is Tab/Shift+Tab's job (NextRegion/PrevRegion), not an
// arrow key's, so a page's last row of controls can never dump focus into
// the tab strip by surprise.
//
// A disabled item is never a landing target, but it does not block the
// search past it either — the nearest enabled item beyond it still counts.
func Move(state State, layout Layout, dir Direction) State {
	cur, ok := layout.find(state.Item)
	if !ok {
		return state
	}

	var best *Item
	for i := range layout.Items {
		it := layout.Items[i]
		if it.Region != cur.Region || it.Disabled || it.ID == cur.ID {
			continue
		}
		if !inDirection(cur, it, dir) {
			continue
		}
		if best == nil || closer(cur, it, *best, dir) {
			candidate := it
			best = &candidate
		}
	}
	if best == nil {
		return state
	}
	return State{Region: best.Region, Item: best.ID}
}

func inDirection(from, to Item, dir Direction) bool {
	switch dir {
	case Left:
		return to.Row == from.Row && to.Col < from.Col
	case Right:
		return to.Row == from.Row && to.Col > from.Col
	case Up:
		return to.Col == from.Col && to.Row < from.Row
	case Down:
		return to.Col == from.Col && to.Row > from.Row
	}
	return false
}

// closer reports whether candidate sits nearer to from than the current best
// does, for the given direction.
func closer(from, candidate, best Item, dir Direction) bool {
	switch dir {
	case Left:
		return candidate.Col > best.Col
	case Right:
		return candidate.Col < best.Col
	case Up:
		return candidate.Row > best.Row
	case Down:
		return candidate.Row < best.Row
	}
	return false
}

// NextRegion moves to the first enabled item of the next non-empty region
// after state's, cycling through the regions actually present in layout.
// PrevRegion does the same walking backward. Both no-op (return state
// unchanged) when layout has no other non-empty region to move to.
func NextRegion(state State, layout Layout) State { return stepRegion(state, layout, 1) }

func PrevRegion(state State, layout Layout) State { return stepRegion(state, layout, -1) }

func stepRegion(state State, layout Layout, step int) State {
	regions := regionsIn(layout)
	if len(regions) == 0 {
		return State{}
	}
	start := indexOf(regions, state.Region)
	for i := 1; i <= len(regions); i++ {
		r := regions[wrap(start+step*i, len(regions))]
		if it, ok := firstEnabled(layout, r); ok {
			return State{Region: it.Region, Item: it.ID}
		}
	}
	return state
}
