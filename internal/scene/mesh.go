package scene

import (
	"strings"

	"soulgem/internal/glb"
	"soulgem/internal/mathutil"
	"soulgem/internal/nif"
)

// meshShape is one drawable shape of a NIF, already in the NIF root's space.
type meshShape struct {
	geometry
	texture     string // diffuse game path
	alphaMode   string
	alphaCutoff float64
}

// mesh is a parsed model; err is set when it could not be read or parsed.
type mesh struct {
	shapes []meshShape
	// nonDiffuse lists the texture of each shape dropped by nonDiffuse.
	nonDiffuse []string
	err        error
}

// Shader flags the scene reads: SLSF1_Refraction marks heat haze and warp
// shells, SLSF2_Vertex_Colors says the engine multiplies vertex colours in.
const (
	flagRefraction   = 1 << 15
	flagVertexColors = 1 << 5
)

// loadMesh parses a NIF and keeps the shapes a static scene can draw: those
// with triangles and a real diffuse texture.
func loadMesh(data []byte) mesh {
	file, err := nif.Parse(data, nil)
	if err != nil {
		return mesh{err: err}
	}
	var out mesh
	for _, shape := range file.Shapes {
		if len(shape.Triangles) == 0 || len(shape.Positions) == 0 ||
			len(shape.Textures) == 0 || strings.TrimSpace(shape.Textures[0]) == "" {
			continue
		}
		if nonDiffuse(shape) {
			out.nonDiffuse = append(out.nonDiffuse, shape.Textures[0])
			continue
		}
		mode, cutoff := glb.AlphaMode(shape)
		out.shapes = append(out.shapes, meshShape{
			geometry:    shapeGeometry(shape),
			texture:     shape.Textures[0],
			alphaMode:   mode,
			alphaCutoff: cutoff,
		})
	}
	return out
}

// nonDiffuse catches shapes whose first texture slot is not a colour map:
// refraction shells (fire heat haze, jar warps) put a normal map there, and
// drawn as diffuse it renders as a rainbow.
func nonDiffuse(shape *nif.Shape) bool {
	if shape.ShaderFlags1&flagRefraction != 0 {
		return true
	}
	path := strings.ToLower(strings.ReplaceAll(shape.Textures[0], `\`, "/"))
	if strings.Contains(path, "cubemaps/") {
		return true
	}
	stem := strings.TrimSuffix(path, ".dds")
	for _, suffix := range []string{"_n", "_msn", "_e", "_m", "_g", "_s"} {
		if strings.HasSuffix(stem, suffix) {
			return true
		}
	}
	return false
}

// shapeGeometry applies the shape's node-global transform and fills in the
// attributes a merged primitive needs every vertex to have.
func shapeGeometry(shape *nif.Shape) geometry {
	m := identity
	if shape.Transform != nil {
		m = *shape.Transform
	}
	normals := shape.Normals
	if len(normals) != len(shape.Positions) {
		tris := make([][3]int, len(shape.Triangles))
		for i, t := range shape.Triangles {
			tris[i] = [3]int{int(t[0]), int(t[1]), int(t[2])}
		}
		normals = mathutil.SmoothNormals(shape.Positions, tris)
	}
	uvs := shape.UVs
	if len(uvs) != len(shape.Positions) {
		uvs = make([][2]float64, len(shape.Positions))
	}
	g := geometry{uvs: uvs, tris: shape.Triangles}
	if shape.ShaderFlags2&flagVertexColors != 0 && len(shape.Colors) == len(shape.Positions) {
		// Alpha is dropped: it only means transparency under flags the scene
		// does not model, and would punch holes in MASK materials.
		for _, c := range shape.Colors {
			g.colors = append(g.colors, [4]float64{c[0], c[1], c[2], 1})
		}
	}
	for i, position := range shape.Positions {
		g.positions = append(g.positions, mathutil.TransformPosition(m, position))
		g.normals = append(g.normals, normalize(mathutil.TransformDirection(m, normals[i])))
	}
	return g
}

var identity = mathutil.Mat4{{1, 0, 0, 0}, {0, 1, 0, 0}, {0, 0, 1, 0}, {0, 0, 0, 1}}
