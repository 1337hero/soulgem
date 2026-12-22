package glb

import (
	"math"
	"testing"

	"soulgem/internal/mathutil"
)

func TestFollowMorphsMovesWithTheSkinBeneath(t *testing.T) {
	parts := []Part{
		{Name: "Brows", Positions: []mathutil.Vec3{{0.5, 0, 0.1}, {-5, -5, 0}, {0.5, 0.5, 1}}},
		{Name: "Hair", Positions: []mathutil.Vec3{{0, 0, 0}}},
		{
			Name:      "Head",
			Positions: []mathutil.Vec3{{0, 0, 0}, {2, 0, 0}, {0, 2, 0}},
			Triangles: [][3]uint16{{0, 1, 2}},
			Morphs:    []Morph{{Name: "BrowUp", Deltas: []mathutil.Vec3{{}, {0, 0, 4}, {0, 4, 0}}}},
		},
	}
	followMorphs(parts, "Head", []string{"Brows"})

	if len(parts[1].Morphs) != 0 {
		t.Fatal("a part that is not a follower gained morphs")
	}
	want := []mathutil.Vec3{{0, 0, 1}, {0, 0, 0}, {0, 1, 1}} // edge, nearest corner, face
	for v, delta := range parts[0].Morphs[0].Deltas {
		for axis := range delta {
			if math.Abs(delta[axis]-want[v][axis]) > 1e-9 {
				t.Fatalf("vertex %d moved %v, want %v", v, delta, want[v])
			}
		}
	}
}
