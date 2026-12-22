package scene

import (
	"math"

	"soulgem/internal/mathutil"
)

// maxVertices keeps every merged primitive addressable by u16 indices.
const maxVertices = 65000

// materialKey is what shapes must share to be drawn as one primitive.
type materialKey struct {
	png         string // "" = untextured grey
	alphaMode   string
	alphaCutoff float64
	colored     bool // carries COLOR_0
}

// geometry is one shape's vertex data. In a meshShape it is NIF-root space; in
// a primitive it is cell space, still in game units and Z-up.
type geometry struct {
	positions []mathutil.Vec3
	normals   []mathutil.Vec3
	uvs       [][2]float64
	colors    [][4]float64 // nil, or one per vertex
	tris      [][3]uint16
}

type primitive struct {
	key materialKey
	geometry
}

// merger groups shapes by material, starting a new chunk whenever the next
// shape would overflow u16 indices.
type merger struct {
	prims   []*primitive
	current map[materialKey]*primitive
	shapes  int
}

func newMerger() *merger { return &merger{current: make(map[materialKey]*primitive)} }

// add appends one placed shape, transformed by m. key.colored must match
// whether the shape has colours, so a primitive's colours stay one per vertex. Normals take only m's
// rotation: m's scale is uniform, so renormalising undoes it.
func (g *merger) add(key materialKey, shape geometry, m mathutil.Mat4) {
	g.shapes++
	p := g.current[key]
	if p == nil || len(p.positions)+len(shape.positions) > maxVertices {
		p = &primitive{key: key}
		g.current[key] = p
		g.prims = append(g.prims, p)
	}
	base := uint16(len(p.positions))
	for i, position := range shape.positions {
		p.positions = append(p.positions, mathutil.TransformPosition(m, position))
		p.normals = append(p.normals, normalize(mathutil.TransformDirection(m, shape.normals[i])))
	}
	p.uvs = append(p.uvs, shape.uvs...)
	p.colors = append(p.colors, shape.colors...)
	for _, tri := range shape.tris {
		p.tris = append(p.tris, [3]uint16{tri[0] + base, tri[1] + base, tri[2] + base})
	}
}

func normalize(v mathutil.Vec3) mathutil.Vec3 {
	length := math.Sqrt(v[0]*v[0] + v[1]*v[1] + v[2]*v[2])
	if length == 0 {
		return mathutil.Vec3{0, 0, 1}
	}
	return mathutil.Vec3{v[0] / length, v[1] / length, v[2] / length}
}

func (g *merger) counts() (verts, tris int) {
	for _, p := range g.prims {
		verts += len(p.positions)
		tris += len(p.tris)
	}
	return verts, tris
}
