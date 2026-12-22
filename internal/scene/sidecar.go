package scene

import (
	"math"

	"soulgem/internal/esp"
	"soulgem/internal/glb"
	"soulgem/internal/mathutil"
)

// Sidecar is the cell's non-mesh data, already in the client's frame (Y-up
// metres) so the client does no conversion.
type Sidecar struct {
	Cell    string  `json:"cell"`
	Spawn   *Spawn  `json:"spawn,omitempty"`
	Lights  []Light `json:"lights"`
	Navmesh Navmesh `json:"navmesh"`
}

// Spawn is where the cell's COC marker stands. Yaw is what the client assigns
// to model.rotation.y so the character faces the marker's forward.
type Spawn struct {
	Position [3]float64 `json:"position"`
	Yaw      float64    `json:"yaw"`
}

type Light struct {
	Position [3]float64 `json:"position"`
	Color    [3]float64 `json:"color"`
	Radius   float64    `json:"radius"`
	Fade     float64    `json:"fade"`
}

type Navmesh struct {
	Verts [][3]float64 `json:"verts"`
	Tris  [][3]int     `json:"tris"`
}

func toClient(v [3]float64) [3]float64 { return glb.ToGLTF(mathutil.Vec3(v)) }

// clientSpawn converts a marker: Skyrim's forward for heading z is
// (sin z, cos z, 0), taken through the axis rotation to the client frame.
func clientSpawn(ref esp.Ref) Spawn {
	z := ref.Rotation[2]
	forward := glb.ToGLTF(mathutil.Vec3{math.Sin(z), math.Cos(z), 0})
	// Adding zero turns the -0 that heading 0 produces into a plain 0 in JSON.
	return Spawn{Position: toClient(ref.Position), Yaw: math.Atan2(forward[0], forward[2]) + 0}
}

func clientLight(ref esp.Ref, light *esp.Light) Light {
	return Light{
		Position: toClient(ref.Position),
		Color:    [3]float64{float64(light.Color[0]) / 255, float64(light.Color[1]) / 255, float64(light.Color[2]) / 255},
		Radius:   float64(light.Radius) * glb.GameToGLTF,
		Fade:     light.Fade,
	}
}

// mergeNavmeshes joins every navmesh of the cell into one vertex/triangle list.
func mergeNavmeshes(navmeshes []esp.Navmesh) Navmesh {
	out := Navmesh{Verts: [][3]float64{}, Tris: [][3]int{}}
	for _, nav := range navmeshes {
		base := len(out.Verts)
		for _, v := range nav.Verts {
			out.Verts = append(out.Verts, toClient(v))
		}
		for _, t := range nav.Tris {
			out.Tris = append(out.Tris, [3]int{int(t[0]) + base, int(t[1]) + base, int(t[2]) + base})
		}
	}
	return out
}
