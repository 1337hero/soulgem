package glb

import (
	"math"
	"slices"

	"soulgem/internal/mathutil"
)

// followMorphs gives parts that lie on the head, such as brows, the head's
// morph targets: each vertex moves with the closest point on the head's surface.
func followMorphs(parts []Part, headShape string, followers []string) {
	i := slices.IndexFunc(parts, func(p Part) bool { return p.Name == headShape })
	if i < 0 {
		return
	}
	head := parts[i]
	for i := range parts {
		part := &parts[i]
		if !slices.Contains(followers, part.Name) {
			continue
		}
		anchors := make([]anchor, len(part.Positions))
		for v, position := range part.Positions {
			anchors[v] = closestAnchor(position, head)
		}
		for _, morph := range head.Morphs {
			deltas := make([]mathutil.Vec3, len(anchors))
			for v, a := range anchors {
				for corner, vertex := range a.triangle {
					for axis := range deltas[v] {
						deltas[v][axis] += a.weights[corner] * morph.Deltas[vertex][axis]
					}
				}
			}
			part.Morphs = append(part.Morphs, Morph{Name: morph.Name, Deltas: deltas})
		}
	}
}

// anchor is a point on a triangle, as barycentric weights of its corners.
type anchor struct {
	triangle [3]uint16
	weights  [3]float64
}

func closestAnchor(point mathutil.Vec3, head Part) anchor {
	var best anchor
	nearest := math.Inf(1)
	for _, triangle := range head.Triangles {
		a, b, c := head.Positions[triangle[0]], head.Positions[triangle[1]], head.Positions[triangle[2]]
		weights := closestOnTriangle(point, a, b, c)
		distance := 0.0
		for axis := range point {
			d := point[axis] - weights[0]*a[axis] - weights[1]*b[axis] - weights[2]*c[axis]
			distance += d * d
		}
		if distance < nearest {
			nearest = distance
			best = anchor{triangle, weights}
		}
	}
	return best
}

// closestOnTriangle returns the barycentric weights of the point on abc nearest
// to p, testing vertex, edge and face regions (Ericson, Real-Time Collision
// Detection, 5.1.5).
func closestOnTriangle(p, a, b, c mathutil.Vec3) [3]float64 {
	ab, ac := minus(b, a), minus(c, a)
	d1, d2 := dot(ab, minus(p, a)), dot(ac, minus(p, a))
	if d1 <= 0 && d2 <= 0 {
		return [3]float64{1, 0, 0}
	}
	d3, d4 := dot(ab, minus(p, b)), dot(ac, minus(p, b))
	if d3 >= 0 && d4 <= d3 {
		return [3]float64{0, 1, 0}
	}
	vc := d1*d4 - d3*d2
	if vc <= 0 && d1 >= 0 && d3 <= 0 {
		t := d1 / (d1 - d3)
		return [3]float64{1 - t, t, 0}
	}
	d5, d6 := dot(ab, minus(p, c)), dot(ac, minus(p, c))
	if d6 >= 0 && d5 <= d6 {
		return [3]float64{0, 0, 1}
	}
	vb := d5*d2 - d1*d6
	if vb <= 0 && d2 >= 0 && d6 <= 0 {
		t := d2 / (d2 - d6)
		return [3]float64{1 - t, 0, t}
	}
	va := d3*d6 - d5*d4
	if va <= 0 && d4 >= d3 && d5 >= d6 {
		t := (d4 - d3) / ((d4 - d3) + (d5 - d6))
		return [3]float64{0, 1 - t, t}
	}
	sum := va + vb + vc
	return [3]float64{va / sum, vb / sum, vc / sum}
}

func minus(a, b mathutil.Vec3) mathutil.Vec3 {
	return mathutil.Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dot(a, b mathutil.Vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }
