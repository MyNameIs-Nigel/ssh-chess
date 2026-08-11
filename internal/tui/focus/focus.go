// Package focus models GAMBIT's navigation geometry separately from pixels.
//
// It replaces "selected row index" with stable semantic ids: a view renders
// a Layout describing where each activatable id currently sits, and this
// package reconciles a previous State against it, moves the cursor around
// within it, and remembers an invoker across a nested dialog. It imports no
// rendering package — geometry in, geometry out — so it can be unit tested
// without a terminal and reused unchanged by every screen.
package focus

// ID is a stable, meaningful identifier for one focusable control, e.g.
// "play.bot" or "appearance.board.ivory". It is never a rendered index:
// indexes shift under reflow and pagination, ids do not.
type ID string

// Region groups focusable items into one of the dashboard's navigation
// bands. Tab moves between regions; arrow keys move within one.
type Region string

const (
	RegionTabs    Region = "tabs"
	RegionContent Region = "content"
	RegionDialog  Region = "dialog"
	RegionFooter  Region = "footer"
)

// State is the currently focused item.
//
// The zero State (Region: "", Item: "") means nothing is focused, and every
// operation in this package can both produce and safely accept it.
type State struct {
	Region Region
	Item   ID
}

// Item is one entry in a rendered Layout: an id, the region it belongs to,
// and its row/column position in that region's reading order.
//
// Row and Col are navigation coordinates, not pixels — a two-column card
// grid uses small integers regardless of how many terminal columns each card
// actually occupies.
type Item struct {
	ID       ID
	Region   Region
	Row, Col int
	Disabled bool
}

// Layout is the complete set of focusable items for the current render pass.
type Layout struct {
	Items []Item
}

// find returns the item with the given id, if any.
func (l Layout) find(id ID) (Item, bool) {
	for _, it := range l.Items {
		if it.ID == id {
			return it, true
		}
	}
	return Item{}, false
}

// regionOrder is the canonical cycle Tab/Shift+Tab walks. A region present in
// a Layout but absent here (a future custom region) is appended after these
// four, in first-seen order, so the cycle never silently drops it.
var regionOrder = []Region{RegionTabs, RegionContent, RegionDialog, RegionFooter}

// regionsIn returns every distinct region present in the layout, ordered by
// regionOrder first and then by first appearance for anything else.
func regionsIn(l Layout) []Region {
	seen := make(map[Region]bool)
	var out []Region
	for _, r := range regionOrder {
		for _, it := range l.Items {
			if it.Region == r && !seen[r] {
				seen[r] = true
				out = append(out, r)
				break
			}
		}
	}
	for _, it := range l.Items {
		if !seen[it.Region] {
			seen[it.Region] = true
			out = append(out, it.Region)
		}
	}
	return out
}

// readingOrder reports whether a is before b in top-to-bottom,
// left-to-right order, with the original slice position as the final
// tiebreaker so equal Row/Col items still get a stable order.
func readingOrder(items []Item) []Item {
	out := make([]Item, len(items))
	copy(out, items)
	for i := 1; i < len(out); i++ {
		for j := i; j > 0; j-- {
			a, b := out[j-1], out[j]
			if a.Row < b.Row || (a.Row == b.Row && a.Col <= b.Col) {
				break
			}
			out[j-1], out[j] = out[j], out[j-1]
		}
	}
	return out
}

// firstEnabled returns the first non-disabled item of the given region in
// reading order.
func firstEnabled(l Layout, r Region) (Item, bool) {
	var inRegion []Item
	for _, it := range l.Items {
		if it.Region == r {
			inRegion = append(inRegion, it)
		}
	}
	for _, it := range readingOrder(inRegion) {
		if !it.Disabled {
			return it, true
		}
	}
	return Item{}, false
}

// Reconcile keeps prev's focused id when the new layout still has it,
// otherwise falls back to the nearest enabled item by the rules in
// redesign/01: same region first, then the next non-empty region, then the
// previous one, and finally the zero State for a layout with nothing
// focusable at all. It never panics, including on a zero-value Layout.
func Reconcile(prev State, layout Layout) State {
	if it, ok := layout.find(prev.Item); ok && !it.Disabled {
		return State{Region: it.Region, Item: it.ID}
	}

	if it, ok := firstEnabled(layout, prev.Region); ok {
		return State{Region: it.Region, Item: it.ID}
	}

	regions := regionsIn(layout)
	if len(regions) == 0 {
		return State{}
	}

	start := indexOf(regions, prev.Region)
	for i := 1; i <= len(regions); i++ {
		r := regions[wrap(start+i, len(regions))]
		if it, ok := firstEnabled(layout, r); ok {
			return State{Region: it.Region, Item: it.ID}
		}
	}
	for i := 1; i <= len(regions); i++ {
		r := regions[wrap(start-i, len(regions))]
		if it, ok := firstEnabled(layout, r); ok {
			return State{Region: it.Region, Item: it.ID}
		}
	}
	return State{}
}

// FocusID focuses id directly if it exists in layout and is enabled. It
// reports false for an unknown or disabled id, leaving the caller's current
// State untouched.
func FocusID(layout Layout, id ID) (State, bool) {
	it, ok := layout.find(id)
	if !ok || it.Disabled {
		return State{}, false
	}
	return State{Region: it.Region, Item: it.ID}, true
}

func indexOf(regions []Region, r Region) int {
	for i, x := range regions {
		if x == r {
			return i
		}
	}
	return -1 // prev.Region absent from the cycle: NextRegion/Reconcile start at index 0.
}

func wrap(i, n int) int {
	if n == 0 {
		return 0
	}
	i %= n
	if i < 0 {
		i += n
	}
	return i
}
