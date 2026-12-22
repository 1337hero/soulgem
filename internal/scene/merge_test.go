package scene

import (
	"testing"

	"soulgem/internal/mathutil"
)

// strip is a shape of n vertices and n-2 triangles.
func strip(n int) geometry {
	g := geometry{
		positions: make([]mathutil.Vec3, n),
		normals:   make([]mathutil.Vec3, n),
		uvs:       make([][2]float64, n),
	}
	for i := range n {
		g.positions[i] = mathutil.Vec3{float64(i), 0, 0}
		g.normals[i] = mathutil.Vec3{0, 0, 2}
	}
	for i := range n - 2 {
		g.tris = append(g.tris, [3]uint16{uint16(i), uint16(i + 1), uint16(i + 2)})
	}
	return g
}

func TestMergeGroupsAndChunks(t *testing.T) {
	wood := materialKey{png: "wood.png"}
	glass := materialKey{png: "wood.png", alphaMode: "BLEND"}
	shift := identity
	shift[0][3] = 100

	g := newMerger()
	g.add(wood, strip(30000), identity)
	g.add(glass, strip(10), identity)
	g.add(wood, strip(30000), shift) // 60000: still fits
	g.add(wood, strip(30000), identity)

	if len(g.prims) != 3 || g.shapes != 4 {
		t.Fatalf("got %d primitives from %d shapes, want 3 from 4", len(g.prims), g.shapes)
	}
	first := g.prims[0]
	if first.key != wood || len(first.positions) != 60000 || g.prims[1].key != glass || len(g.prims[2].positions) != 30000 {
		t.Fatalf("unexpected grouping: %+v %d, %+v, %d", first.key, len(first.positions), g.prims[1].key, len(g.prims[2].positions))
	}
	if tri := first.tris[29998]; tri != [3]uint16{30000, 30001, 30002} {
		t.Fatalf("second shape's first triangle = %v, want offset by 30000", tri)
	}
	if p := first.positions[30000]; p != (mathutil.Vec3{100, 0, 0}) {
		t.Fatalf("second shape not transformed: %v", p)
	}
	if n := first.normals[0]; n != (mathutil.Vec3{0, 0, 1}) {
		t.Fatalf("normal not renormalised: %v", n)
	}
	if verts, tris := g.counts(); verts != 90010 || tris != 3*29998+8 {
		t.Fatalf("counts = %d verts, %d tris", verts, tris)
	}
}

func TestMergeKeepsColoursPerVertex(t *testing.T) {
	painted := strip(4)
	painted.colors = [][4]float64{{1, 0, 0, 1}, {0, 1, 0, 1}, {0, 0, 1, 1}, {1, 1, 1, 1}}
	g := newMerger()
	g.add(materialKey{png: "a.jpg", colored: true}, painted, identity)
	g.add(materialKey{png: "a.jpg"}, strip(4), identity)
	g.add(materialKey{png: "a.jpg", colored: true}, painted, identity)
	if len(g.prims) != 2 || len(g.prims[0].colors) != len(g.prims[0].positions) || g.prims[1].colors != nil {
		t.Fatalf("colours not grouped per vertex: %d prims, %d colours for %d verts",
			len(g.prims), len(g.prims[0].colors), len(g.prims[0].positions))
	}
}
