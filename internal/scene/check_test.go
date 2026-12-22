package scene

import (
	"testing"

	"soulgem/internal/esp"
	"soulgem/internal/mathutil"
)

func TestCheck(t *testing.T) {
	// A 200-unit floor at z=0 and a wall along x=50.
	scene := &primitive{geometry: geometry{
		positions: []mathutil.Vec3{
			{0, 0, 0}, {200, 0, 0}, {200, 200, 0}, {0, 200, 0},
			{50, 0, 0}, {50, 200, 0}, {50, 200, 200}, {50, 0, 200},
		},
		tris: [][3]uint16{{0, 1, 2}, {0, 2, 3}, {4, 5, 6}, {4, 6, 7}},
	}}
	nav := esp.Navmesh{
		// Two on the floor, one floating 50 units up, one past the floor's edge.
		Verts: [][3]float64{{20, 20, 3}, {100, 20, 3}, {20, 100, 50}, {300, 300, 0}},
		Tris:  [][3]uint16{{0, 1, 2}},
	}
	got := check([]*primitive{scene}, []esp.Navmesh{nav})
	// Edges 0-1 and 1-2 cross the wall; 2-0 stays on its near side.
	if got.Support != 50 || got.Crossings != 2 || got.Edges != 3 {
		t.Fatalf("check = %+v, want 50%% support and 2 of 3 edges crossing", got)
	}
}
