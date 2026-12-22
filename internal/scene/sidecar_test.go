package scene

import (
	"math"
	"strconv"
	"testing"

	"soulgem/internal/esp"
	"soulgem/internal/glb"
	"soulgem/internal/mathutil"
)

// throughRootMatrix applies the GLB's root node matrix (column-major, as
// written) to a point, so the sidecar is checked against what the GLB does.
func throughRootMatrix(t *testing.T, v [3]float64) [3]float64 {
	t.Helper()
	var m [16]float64
	for i, number := range glb.AxisMatrix(glb.GameToGLTF) {
		text, _ := number.MarshalJSON()
		value, err := strconv.ParseFloat(string(text), 64)
		if err != nil {
			t.Fatal(err)
		}
		m[i] = value
	}
	var out [3]float64
	for row := range 3 {
		out[row] = m[row]*v[0] + m[4+row]*v[1] + m[8+row]*v[2] + m[12+row]
	}
	return out
}

func TestSidecarMatchesRootMatrix(t *testing.T) {
	ref := esp.Ref{Position: [3]float64{100, 200, 300}}
	light := clientLight(ref, &esp.Light{Radius: 512, Color: [4]uint8{255, 128, 0, 0}, Fade: 1.5})
	near(t, mathutil.Vec3(light.Position), mathutil.Vec3(throughRootMatrix(t, ref.Position)))
	if light.Color != [3]float64{1, 128.0 / 255, 0} || light.Radius != 512*glb.GameToGLTF || light.Fade != 1.5 {
		t.Fatalf("light = %+v", light)
	}

	nav := mergeNavmeshes([]esp.Navmesh{
		{Verts: [][3]float64{{0, 0, 0}}, Tris: [][3]uint16{{0, 0, 0}}},
		{Verts: [][3]float64{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}}, Tris: [][3]uint16{{0, 1, 2}}},
	})
	if nav.Tris[1] != [3]int{1, 2, 3} {
		t.Fatalf("second navmesh's triangle = %v, want offset by 1", nav.Tris[1])
	}
	for i, v := range [][3]float64{{1, 2, 3}, {4, 5, 6}, {7, 8, 9}} {
		near(t, mathutil.Vec3(nav.Verts[i+1]), mathutil.Vec3(throughRootMatrix(t, v)))
	}
}

func TestSpawnYaw(t *testing.T) {
	for _, c := range []struct{ z, yaw float64 }{{0, 0}, {math.Pi / 2, -math.Pi / 2}} {
		ref := esp.Ref{Position: [3]float64{-384.5, -656.2, 63.0}, Rotation: [3]float64{0, 0, c.z}}
		spawn := clientSpawn(ref)
		if math.Abs(spawn.Yaw-c.yaw) > 1e-9 || math.Signbit(spawn.Yaw) != math.Signbit(c.yaw) {
			t.Errorf("z=%v: yaw %v, want %v", c.z, spawn.Yaw, c.yaw)
		}
		near(t, mathutil.Vec3(spawn.Position), mathutil.Vec3(throughRootMatrix(t, ref.Position)))
	}
}
