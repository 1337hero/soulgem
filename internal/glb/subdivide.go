package glb

import (
	"slices"
	"strings"

	"soulgem/internal/mathutil"
	"soulgem/internal/nif"
)

// subdivide splits every triangle into four. Original vertices keep their
// indices and each edge gains one midpoint vertex after them, so data authored
// per original vertex (morph deltas) can be extended the same way.
func (l *loading) subdivide() {
	original := len(l.Positions)
	index := make(map[[2]uint16]uint16)
	midpoint := func(a, b uint16) uint16 {
		edge := [2]uint16{min(a, b), max(a, b)}
		if i, ok := index[edge]; ok {
			return i
		}
		i := uint16(original + len(l.midpoints))
		index[edge] = i
		l.midpoints = append(l.midpoints, edge)
		return i
	}
	triangles := make([][3]uint16, 0, 4*len(l.Triangles))
	for _, t := range l.Triangles {
		ab, bc, ca := midpoint(t[0], t[1]), midpoint(t[1], t[2]), midpoint(t[2], t[0])
		triangles = append(triangles,
			[3]uint16{t[0], ab, ca}, [3]uint16{ab, t[1], bc},
			[3]uint16{ca, bc, t[2]}, [3]uint16{ab, bc, ca})
	}
	l.Triangles = triangles
	l.Positions = l.withMidpoints(l.Positions)

	uvs := slices.Clone(l.UVs)
	shape := *l.shape
	shape.SkinWeights = slices.Clone(shape.SkinWeights)
	for _, edge := range l.midpoints {
		if len(l.UVs) != 0 {
			a, b := l.UVs[edge[0]], l.UVs[edge[1]]
			uvs = append(uvs, [2]float64{(a[0] + b[0]) / 2, (a[1] + b[1]) / 2})
		}
		if len(l.shape.SkinWeights) != 0 {
			shape.SkinWeights = append(shape.SkinWeights,
				averageWeights(l.shape.SkinWeights[edge[0]], l.shape.SkinWeights[edge[1]]))
		}
	}
	l.UVs = uvs
	l.shape = &shape
}

// withMidpoints extends per-original-vertex vectors to the subdivided mesh.
func (l *loading) withMidpoints(values []mathutil.Vec3) []mathutil.Vec3 {
	out := slices.Clone(values)
	for _, edge := range l.midpoints {
		var mid mathutil.Vec3
		for axis := range mid {
			mid[axis] = (values[edge[0]][axis] + values[edge[1]][axis]) / 2
		}
		out = append(out, mid)
	}
	return out
}

func averageWeights(a, b []nif.BoneWeight) []nif.BoneWeight {
	total := make(map[string]float64)
	for _, weight := range slices.Concat(a, b) {
		total[weight.Bone] += weight.Weight / 2
	}
	out := make([]nif.BoneWeight, 0, len(total))
	for bone, weight := range total {
		out = append(out, nif.BoneWeight{Bone: bone, Weight: weight})
	}
	slices.SortFunc(out, func(x, y nif.BoneWeight) int { return strings.Compare(x.Bone, y.Bone) })
	return out
}
