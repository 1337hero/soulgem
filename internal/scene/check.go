package scene

import (
	"math"

	"soulgem/internal/esp"
	"soulgem/internal/mathutil"
)

// Check tolerances, in game units. A navmesh vertex is supported by a flat
// triangle within supportBelow under it or supportAbove over it, within
// supportXY sideways. A navmesh edge raised by waist crosses a wall when it
// passes through a steep triangle.
const (
	supportBelow = 12
	supportAbove = 4
	supportXY    = 8
	waist        = 40
	gridCell     = 64
	flatNormalZ  = 0.7
)

// Check scores one placement convention against the cell's navmesh, which the
// game generated around the geometry: floors should hold every vertex up, and
// walls should not cut through walkable edges.
type Check struct {
	Support   float64 // percent of navmesh vertices held up
	Crossings int     // navmesh edges passing through a wall
	Edges     int
}

func check(prims []*primitive, navmeshes []esp.Navmesh) Check {
	floors := newTriGrid(prims, flat)
	walls := newTriGrid(prims, func(t [3]mathutil.Vec3) bool { return !flat(t) })
	var out Check
	total, held := 0, 0
	for _, nav := range navmeshes {
		for _, v := range nav.Verts {
			total++
			if floors.supports(v) {
				held++
			}
		}
		for _, t := range nav.Tris {
			for k := range 3 {
				out.Edges++
				if walls.crosses(nav.Verts[t[k]], nav.Verts[t[(k+1)%3]]) {
					out.Crossings++
				}
			}
		}
	}
	if total != 0 {
		out.Support = 100 * float64(held) / float64(total)
	}
	return out
}

// triGrid buckets triangles by their XY bounds, padded one cell, so a query
// only tests triangles near it.
type triGrid struct {
	tris  [][3]mathutil.Vec3
	cells map[[2]int][]int
}

func newTriGrid(prims []*primitive, keep func([3]mathutil.Vec3) bool) *triGrid {
	g := &triGrid{cells: make(map[[2]int][]int)}
	for _, p := range prims {
		for _, t := range p.tris {
			tri := [3]mathutil.Vec3{p.positions[t[0]], p.positions[t[1]], p.positions[t[2]]}
			if keep(tri) {
				g.insert(tri)
			}
		}
	}
	return g
}

func (g *triGrid) insert(tri [3]mathutil.Vec3) {
	index := len(g.tris)
	g.tris = append(g.tris, tri)
	lo, hi := bounds(tri[0], tri[1], tri[2])
	for x := lo[0] - 1; x <= hi[0]+1; x++ {
		for y := lo[1] - 1; y <= hi[1]+1; y++ {
			g.cells[[2]int{x, y}] = append(g.cells[[2]int{x, y}], index)
		}
	}
}

// bounds returns the grid cells at the XY corners of the points' bounding box.
func bounds(points ...mathutil.Vec3) (lo, hi [2]int) {
	minX, minY, maxX, maxY := points[0][0], points[0][1], points[0][0], points[0][1]
	for _, p := range points[1:] {
		minX, minY, maxX, maxY = min(minX, p[0]), min(minY, p[1]), max(maxX, p[0]), max(maxY, p[1])
	}
	return cellOf(minX, minY), cellOf(maxX, maxY)
}

func cellOf(x, y float64) [2]int {
	return [2]int{int(math.Floor(x / gridCell)), int(math.Floor(y / gridCell))}
}

// supports reports whether a flat triangle under or just over v holds it up.
func (g *triGrid) supports(v [3]float64) bool {
	for _, index := range g.cells[cellOf(v[0], v[1])] {
		z, ok := heightAt(g.tris[index], v[0], v[1])
		if ok && z >= v[2]-supportBelow && z <= v[2]+supportAbove {
			return true
		}
	}
	return false
}

// crosses reports whether the edge a-b, raised by waist, passes through any
// triangle in the grid.
func (g *triGrid) crosses(a, b [3]float64) bool {
	from := mathutil.Vec3{a[0], a[1], a[2] + waist}
	along := mathutil.Vec3{b[0] - a[0], b[1] - a[1], b[2] - a[2]}
	lo, hi := bounds(mathutil.Vec3(a), mathutil.Vec3(b))
	for x := lo[0]; x <= hi[0]; x++ {
		for y := lo[1]; y <= hi[1]; y++ {
			for _, index := range g.cells[[2]int{x, y}] {
				if segmentHits(from, along, g.tris[index]) {
					return true
				}
			}
		}
	}
	return false
}

// segmentHits is Möller-Trumbore for the segment from + s·along, s in (0, 1),
// ignoring the ends so an edge touching a wall at a vertex does not count.
func segmentHits(from, along mathutil.Vec3, t [3]mathutil.Vec3) bool {
	e1, e2 := sub(t[1], t[0]), sub(t[2], t[0])
	p := cross(along, e2)
	det := dot(e1, p)
	if math.Abs(det) < 1e-9 {
		return false
	}
	s := sub(from, t[0])
	u := dot(s, p) / det
	q := cross(s, e1)
	v := dot(along, q) / det
	along01 := dot(e2, q) / det
	return u >= 0 && v >= 0 && u+v <= 1 && along01 > 0.02 && along01 < 0.98
}

// heightAt is the triangle plane's Z at (x, y) when the point is inside the
// triangle's XY footprint grown by supportXY.
func heightAt(t [3]mathutil.Vec3, x, y float64) (float64, bool) {
	area := cross2(t[0], t[1], t[2])
	p := mathutil.Vec3{x, y, 0}
	var weights [3]float64
	for i := range 3 {
		a, b := t[(i+1)%3], t[(i+2)%3]
		weights[i] = cross2(a, b, p) / area
		// weight * |2 area| / edge is the point's distance inside that edge.
		if weights[i]*math.Abs(area)/math.Hypot(b[0]-a[0], b[1]-a[1]) < -supportXY {
			return 0, false
		}
	}
	return weights[0]*t[0][2] + weights[1]*t[1][2] + weights[2]*t[2][2], true
}

// flat reports whether a triangle is within about 45 degrees of horizontal,
// which also keeps heightAt from extrapolating steep planes.
func flat(t [3]mathutil.Vec3) bool {
	n := cross(sub(t[1], t[0]), sub(t[2], t[0]))
	length := math.Sqrt(dot(n, n))
	return length > 0 && math.Abs(n[2])/length >= flatNormalZ
}

// cross2 is twice the signed XY area of triangle a, b, c.
func cross2(a, b, c mathutil.Vec3) float64 {
	return (b[0]-a[0])*(c[1]-a[1]) - (b[1]-a[1])*(c[0]-a[0])
}

func sub(a, b mathutil.Vec3) mathutil.Vec3 {
	return mathutil.Vec3{a[0] - b[0], a[1] - b[1], a[2] - b[2]}
}

func dot(a, b mathutil.Vec3) float64 { return a[0]*b[0] + a[1]*b[1] + a[2]*b[2] }

func cross(a, b mathutil.Vec3) mathutil.Vec3 {
	return mathutil.Vec3{a[1]*b[2] - a[2]*b[1], a[2]*b[0] - a[0]*b[2], a[0]*b[1] - a[1]*b[0]}
}
