package hitbox

import "testing"

func TestAtFindsBox(t *testing.T) {
	r := New()
	r.Add(Box{X: 2, Y: 3, W: 4, H: 2, ID: "square-e4"})

	cases := []struct {
		name   string
		x, y   int
		wantID string
	}{
		{"top-left corner", 2, 3, "square-e4"},
		{"bottom-right corner", 5, 4, "square-e4"},
		{"middle", 3, 3, "square-e4"},
		{"one left", 1, 3, ""},
		{"one right", 6, 3, ""},
		{"one above", 2, 2, ""},
		{"one below", 2, 5, ""},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			b, ok := r.At(tc.x, tc.y)
			if tc.wantID == "" {
				if ok {
					t.Fatalf("At(%d,%d) found %q, want nothing", tc.x, tc.y, b.ID)
				}
				return
			}
			if !ok {
				t.Fatalf("At(%d,%d) found nothing, want %q", tc.x, tc.y, tc.wantID)
			}
			if b.ID != tc.wantID {
				t.Fatalf("At(%d,%d).ID = %q, want %q", tc.x, tc.y, b.ID, tc.wantID)
			}
		})
	}
}

// TestOverlapResolvesToLastAdded is the property overlays depend on: a dialog
// drawn over a menu claims the clicks simply by rendering second.
func TestOverlapResolvesToLastAdded(t *testing.T) {
	r := New()
	r.Add(Box{X: 0, Y: 0, W: 10, H: 10, ID: "menu"})
	r.Add(Box{X: 2, Y: 2, W: 4, H: 4, ID: "overlay"})

	b, ok := r.At(3, 3)
	if !ok || b.ID != "overlay" {
		t.Fatalf("At(3,3) = %q/%v, want overlay", b.ID, ok)
	}
	// Outside the overlay the menu still wins.
	b, ok = r.At(8, 8)
	if !ok || b.ID != "menu" {
		t.Fatalf("At(8,8) = %q/%v, want menu", b.ID, ok)
	}
}

func TestClearRemovesEverything(t *testing.T) {
	r := New()
	r.Add(Box{X: 0, Y: 0, W: 5, H: 5, ID: "gone"})
	if r.Len() != 1 {
		t.Fatalf("Len() = %d, want 1", r.Len())
	}

	r.Clear()

	if r.Len() != 0 {
		t.Fatalf("Len() after Clear() = %d, want 0", r.Len())
	}
	if _, ok := r.At(1, 1); ok {
		t.Fatal("At(1,1) found a box after Clear()")
	}
}

func TestZeroSizedBoxIsNeverHit(t *testing.T) {
	r := New()
	r.Add(Box{X: 4, Y: 4, W: 0, H: 0, ID: "degenerate"})

	if _, ok := r.At(4, 4); ok {
		t.Fatal("a zero-sized box was hit")
	}
}

func TestDataRoundTrips(t *testing.T) {
	r := New()
	r.Add(Box{X: 0, Y: 0, W: 1, H: 1, ID: "square", Data: 28})

	b, ok := r.At(0, 0)
	if !ok {
		t.Fatal("box not found")
	}
	sq, ok := b.Data.(int)
	if !ok || sq != 28 {
		t.Fatalf("Data = %v, want int 28", b.Data)
	}
}
