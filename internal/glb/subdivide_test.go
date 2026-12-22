package glb

import (
	"testing"

	"soulgem/internal/mathutil"
	"soulgem/internal/nif"
)

func TestSubdivideSharesEdgesAndCarriesVertexData(t *testing.T) {
	head := loading{
		Part: Part{
			Positions: []mathutil.Vec3{{0, 0, 0}, {2, 0, 0}, {0, 2, 0}, {2, 2, 0}},
			UVs:       [][2]float64{{0, 0}, {1, 0}, {0, 1}, {1, 1}},
			Triangles: [][3]uint16{{0, 1, 2}, {2, 1, 3}},
		},
		shape: &nif.Shape{SkinWeights: [][]nif.BoneWeight{
			{{Bone: "Head", Weight: 1}}, {{Bone: "Neck", Weight: 1}},
			{{Bone: "Head", Weight: 1}}, {{Bone: "Head", Weight: 1}},
		}},
	}
	head.subdivide()

	if len(head.Triangles) != 8 || len(head.Positions) != 9 {
		t.Fatalf("got %d triangles and %d vertices, want 8 and 9 (shared edge split once)",
			len(head.Triangles), len(head.Positions))
	}
	if head.Positions[4] != (mathutil.Vec3{1, 0, 0}) || head.UVs[4] != [2]float64{0.5, 0} {
		t.Fatalf("midpoint 0-1 = %v uv %v", head.Positions[4], head.UVs[4])
	}
	weights := head.shape.SkinWeights[4]
	if len(weights) != 2 || weights[0].Weight != 0.5 || weights[1].Weight != 0.5 {
		t.Fatalf("midpoint weights = %v, want half Head and half Neck", weights)
	}
	deltas := head.withMidpoints([]mathutil.Vec3{{0, 0, 4}, {}, {}, {}})
	if len(deltas) != 9 || deltas[4] != (mathutil.Vec3{0, 0, 2}) {
		t.Fatalf("extended deltas = %v", deltas)
	}
}
