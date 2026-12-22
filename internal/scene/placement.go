package scene

import (
	"math"
	"strings"

	"soulgem/internal/esp"
	"soulgem/internal/mathutil"
)

// Euler turns a REFR's three rotation angles into a rotation matrix.
type Euler func(angles [3]float64) mathutil.Mat4

// Clockwise is the Creation Kit convention: angles are clockwise, applied X
// then Y then Z, so R = Rz(-z)·Ry(-y)·Rx(-x). Navmesh support cannot tell the
// two apart (floors are symmetric under their pivots); wall crossings can, and
// pick this one by about 3x on Breezehome (see Check).
func Clockwise(a [3]float64) mathutil.Mat4 {
	return mathutil.Multiply(rotZ(-a[2]), mathutil.Multiply(rotY(-a[1]), rotX(-a[0])))
}

// CounterClockwise is the rejected alternative, R = Rz(z)·Ry(y)·Rx(x), kept so
// --check can show why Clockwise won.
func CounterClockwise(a [3]float64) mathutil.Mat4 {
	return mathutil.Multiply(rotZ(a[2]), mathutil.Multiply(rotY(a[1]), rotX(a[0])))
}

func rotX(a float64) mathutil.Mat4 {
	s, c := math.Sincos(a)
	return mathutil.Mat4{{1, 0, 0, 0}, {0, c, -s, 0}, {0, s, c, 0}, {0, 0, 0, 1}}
}

func rotY(a float64) mathutil.Mat4 {
	s, c := math.Sincos(a)
	return mathutil.Mat4{{c, 0, s, 0}, {0, 1, 0, 0}, {-s, 0, c, 0}, {0, 0, 0, 1}}
}

func rotZ(a float64) mathutil.Mat4 {
	s, c := math.Sincos(a)
	return mathutil.Mat4{{c, -s, 0, 0}, {s, c, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
}

// refMatrix places a reference: T(position) · R · S(scale).
func refMatrix(ref esp.Ref, euler Euler) mathutil.Mat4 {
	m := euler(ref.Rotation)
	for row := range 3 {
		for col := range 3 {
			m[row][col] *= ref.Scale
		}
		m[row][3] = ref.Position[row]
	}
	return m
}

// editorOnly are substrings of editor IDs and model paths that mark geometry
// the game never draws.
var editorOnly = []string{
	"marker", "xmarker", "planemarker", "collisionmarker", "roombound", "portal", "trigger",
	"fxdust", "fxfog", "fxsmoke", "fxmist", "fxrays", "fxglow", "fxsteam",
}

// skipReason says why a reference contributes no geometry, or "" to keep it.
func skipReason(ref esp.Ref, base *esp.Base) string {
	switch {
	case ref.Disabled:
		return "disabled"
	case ref.Sig != "REFR":
		return "actor"
	case base == nil:
		return "base not found"
	case base.Model == "":
		return "no model"
	}
	for _, name := range []string{base.EditorID, base.Model} {
		lower := strings.ToLower(name)
		for _, word := range editorOnly {
			if strings.Contains(lower, word) {
				return "editor-only"
			}
		}
	}
	return ""
}
