// Package hitbox maps terminal cell coordinates back to whatever the
// renderer drew there, so a mouse click can be resolved without any renderer
// state surviving the frame that produced it.
//
// The registry has no dependencies at all, by design: it is shared by the
// board, the menus and the archive list, and none of them should have to
// agree on anything but x, y and an id.
package hitbox

// Box is a clickable region.
type Box struct {
	X, Y, W, H int
	ID         string
	Data       any
}

// Registry tracks interactive regions for the current frame.
//
// Registries are rebuilt from scratch on every render pass rather than
// updated in place, which is what makes a stale box impossible: a region that
// was not drawn this frame cannot be clicked this frame.
type Registry struct {
	boxes []Box
}

// New creates an empty registry.
func New() *Registry { return &Registry{} }

// Add registers a box. Later boxes win on overlap, so a renderer can draw an
// overlay over a menu and let the overlay claim the clicks simply by
// rendering second.
func (r *Registry) Add(b Box) { r.boxes = append(r.boxes, b) }

// At returns the topmost box at x,y.
func (r *Registry) At(x, y int) (Box, bool) {
	for i := len(r.boxes) - 1; i >= 0; i-- {
		b := r.boxes[i]
		if x >= b.X && x < b.X+b.W && y >= b.Y && y < b.Y+b.H {
			return b, true
		}
	}
	return Box{}, false
}

// Len reports how many boxes are registered for this frame.
func (r *Registry) Len() int { return len(r.boxes) }

// Clear resets for the next frame, keeping the backing array.
func (r *Registry) Clear() { r.boxes = r.boxes[:0] }
