package hitbox

// AddRect registers a complete component rectangle — border and interior
// cells alike, since Box already covers the whole bounding box rather than
// a sub-region — from the same x, y, w, h a caller used to join that
// component into the frame. A zero or negative rectangle is ignored rather
// than added: nothing was actually drawn there, so nothing should be
// clickable there either.
func (r *Registry) AddRect(id string, x, y, w, h int, data any) {
	if w <= 0 || h <= 0 {
		return
	}
	r.Add(Box{X: x, Y: y, W: w, H: h, ID: id, Data: data})
}
