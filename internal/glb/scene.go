package glb

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"

	"soulgem/internal/character"
	"soulgem/internal/mathutil"
	"soulgem/internal/nif"
	"soulgem/internal/tri"
)

// Scene is the typed model that sits between the game's assets and the glTF
// writer: a resolved skeleton, a list of drawable parts, and nothing that still
// needs a file opened or an index looked up.
type Scene struct {
	Name string
	// Joints are in topological order, so a joint's parent always precedes it.
	Joints []Joint
	Roots  []int
	Parts  []Part
}

type Joint struct {
	Name        string
	Children    []int
	Translation mathutil.Vec3
	Rotation    [4]float64
	Scale       float64
	// InverseBind is the joint's inverse bind matrix, flattened column-major
	// the way glTF wants it.
	InverseBind [16]float64
}

type Part struct {
	// Source is the mesh file this part came from, for reporting only.
	Source    string
	Name      string
	Positions []mathutil.Vec3
	Normals   []mathutil.Vec3
	UVs       [][2]float64
	Triangles [][3]uint16
	Joints    [][4]uint16
	Weights   [][4]float64
	Material  Material
	Morphs    []Morph
}

type Material struct {
	Name string
	// BaseColorFactor is nil unless the part is tinted rather than textured.
	BaseColorFactor []float64
	// PNG is the path to the embedded image (a JPEG for opaque scene
	// materials), empty when the part is untextured.
	PNG string
	// Texture is the resolved DDS this PNG came from, for reporting only.
	Texture string
	// AlphaMode is "", "BLEND" or "MASK"; AlphaCutoff only applies to MASK.
	AlphaMode   string
	AlphaCutoff float64
}

type Morph struct {
	Name   string
	Deltas []mathutil.Vec3
}

const defaultSkeleton = "meshes/actors/character/character assets female/skeleton_female.nif"

// Resolve loads a character's assets and turns them into a Scene.
func Resolve(assets *Assets, cfg character.Config) (*Scene, error) {
	skeletonPath := cfg.Skeleton
	if skeletonPath == "" {
		skeletonPath = defaultSkeleton
	}
	skeletonNIF, err := nif.Open(resolve(cfg.Data, skeletonPath), nil)
	if err != nil {
		return nil, err
	}
	scene := &Scene{Name: cfg.Name}
	jointIndex, err := scene.addJoints(skeletonNIF)
	if err != nil {
		return nil, err
	}
	parts, err := loadParts(cfg, skeletonNIF.NodeGlobals)
	if err != nil {
		return nil, err
	}
	for i := range parts {
		onHead := parts[i].Name == cfg.HeadShape || slices.Contains(cfg.MorphFollowers, parts[i].Name)
		if cfg.SubdivideHead && onHead {
			parts[i].subdivide()
		}
	}
	if err := reshape(parts, cfg.ShapeOffsets); err != nil {
		return nil, err
	}
	smoothNormals(parts)
	for i := range parts {
		if err := parts[i].finish(assets, cfg, jointIndex); err != nil {
			return nil, err
		}
		scene.Parts = append(scene.Parts, parts[i].Part)
	}
	followMorphs(scene.Parts, cfg.HeadShape, cfg.MorphFollowers)
	scene.pruneJoints()
	return scene, nil
}

// pruneJoints drops joints no part references and their ancestors-only chains,
// then remaps every joint index. Game skeletons (XPMSSE, skirt-bone builds)
// carry bones no worn mesh weights to; Bevy supports 256 joints per skin, and
// physics bones must stay under that cap.
func (s *Scene) pruneJoints() {
	used := make([]bool, len(s.Joints))
	parent := make([]int, len(s.Joints))
	for i := range parent {
		parent[i] = -1
	}
	for i, joint := range s.Joints {
		for _, child := range joint.Children {
			parent[child] = i
		}
	}
	for _, part := range s.Parts {
		for _, joints := range part.Joints {
			for _, joint := range joints {
				used[joint] = true
			}
		}
	}
	for i, keep := range used {
		for p := parent[i]; keep && p >= 0; p = parent[p] {
			used[p] = true
		}
	}
	reindex := make([]int, len(s.Joints))
	kept := make([]Joint, 0, len(s.Joints))
	for i, joint := range s.Joints {
		if !used[i] {
			reindex[i] = -1
			continue
		}
		reindex[i] = len(kept)
		joint.Children = nil
		kept = append(kept, joint)
	}
	var roots []int
	for i := range s.Joints {
		if !used[i] {
			continue
		}
		if p := parent[i]; p >= 0 {
			kept[reindex[p]].Children = append(kept[reindex[p]].Children, reindex[i])
		} else {
			roots = append(roots, reindex[i])
		}
	}
	for _, part := range s.Parts {
		for v := range part.Joints {
			for k, joint := range part.Joints[v] {
				part.Joints[v][k] = uint16(reindex[joint])
			}
		}
	}
	s.Joints, s.Roots = kept, roots
}

// addJoints flattens the skeleton into topological order: a joint is emitted
// once its parent has been, so the glTF node list never forward-references.
func (s *Scene) addJoints(skeleton *nif.File) (map[string]int, error) {
	jointIndex := make(map[string]int, len(skeleton.NodeOrder))
	remaining := make(map[string]bool, len(skeleton.NodeOrder))
	for _, name := range skeleton.NodeOrder {
		remaining[name] = true
	}
	for len(remaining) != 0 {
		progress := false
		for _, name := range skeleton.NodeOrder {
			if !remaining[name] {
				continue
			}
			node := skeleton.NodeTree[name]
			if node.Parent != "" {
				if _, ok := jointIndex[node.Parent]; !ok {
					continue
				}
			}
			jointIndex[name] = len(s.Joints)
			s.Joints = append(s.Joints, Joint{
				Name:        name,
				Translation: node.Transform.Translation,
				Rotation:    mathutil.QuaternionFromMatrix(node.Transform.Rotation),
				Scale:       node.Transform.Scale,
				InverseBind: columnMajor(mathutil.AffineInverse(skeleton.NodeGlobals[name])),
			})
			delete(remaining, name)
			progress = true
		}
		if !progress {
			return nil, fmt.Errorf("skeleton contains an unresolved parent cycle")
		}
	}
	for _, joint := range s.Joints {
		parent := skeleton.NodeTree[joint.Name].Parent
		if parent == "" {
			s.Roots = append(s.Roots, jointIndex[joint.Name])
			continue
		}
		s.Joints[jointIndex[parent]].Children = append(
			s.Joints[jointIndex[parent]].Children, jointIndex[joint.Name])
	}
	return jointIndex, nil
}

func columnMajor(m mathutil.Mat4) [16]float64 {
	var out [16]float64
	for column := range 4 {
		for row := range 4 {
			out[column*4+row] = m[row][column]
		}
	}
	return out
}

// loading pairs a Part with the NIF shape it came from, which the later stages
// still need for skin weights and shader data.
type loading struct {
	Part
	shape   *nif.Shape
	options character.MeshOptions
	// midpoints lists the edge each subdivided vertex came from, in order.
	midpoints [][2]uint16
}

// geometryKey identifies duplicate geometry. Outfit meshes ship several
// variants of the same body under different files; the first one wins.
type geometryKey struct {
	vertices, triangles int
	texture             string
}

func loadParts(cfg character.Config, skeleton map[string]mathutil.Mat4) ([]loading, error) {
	var parts []loading
	seen := make(map[geometryKey]bool)
	for _, mesh := range cfg.Meshes {
		model, err := nif.Open(resolve(cfg.Data, mesh.Path), skeleton)
		if err != nil {
			return nil, err
		}
		for _, shape := range model.Shapes {
			if len(shape.Positions) == 0 || len(shape.Triangles) == 0 || mesh.Options.Skip[shape.Name] {
				continue
			}
			texture := ""
			if len(shape.Textures) != 0 {
				texture = shape.Textures[0]
			}
			key := geometryKey{len(shape.Positions), len(shape.Triangles), texture}
			if seen[key] {
				continue
			}
			seen[key] = true
			name, normals, triangles := shape.Name, shape.Normals, shape.Triangles
			if mesh.Options.HairName != "" {
				name = mesh.Options.HairName
				normals, triangles = singleLayer(shape, mesh.Options.HairTrim)
			}
			parts = append(parts, loading{
				Part: Part{
					Source:    mesh.Path,
					Name:      name,
					Positions: worldPositions(shape),
					UVs:       shape.UVs,
					Normals:   normals,
					Triangles: triangles,
				},
				shape:   shape,
				options: mesh.Options,
			})
		}
	}
	return parts, nil
}

// worldPositions applies a shape's own transform. Skinned shapes have already
// been baked into bind pose and carry no transform.
func worldPositions(shape *nif.Shape) []mathutil.Vec3 {
	if shape.Transform == nil {
		return shape.Positions
	}
	out := make([]mathutil.Vec3, len(shape.Positions))
	for i, position := range shape.Positions {
		out[i] = mathutil.TransformPosition(*shape.Transform, position)
	}
	return out
}

// reshape moves vertices by the offsets in path, before normals are computed.
// Vertex order is untouched, so UVs, skinning and morph deltas still apply.
func reshape(parts []loading, path string) error {
	if path == "" {
		return nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	var offsets map[string][]mathutil.Vec3
	if err := json.Unmarshal(data, &offsets); err != nil {
		return fmt.Errorf("%s: %w", path, err)
	}
	for i := range parts {
		part := &parts[i]
		moves, ok := offsets[part.Name]
		if !ok {
			continue
		}
		if len(moves) != len(part.Positions) {
			return fmt.Errorf("%s: %d offsets for %s, which has %d vertices",
				path, len(moves), part.Name, len(part.Positions))
		}
		moved := make([]mathutil.Vec3, len(moves))
		for v, position := range part.Positions {
			for axis := range moved[v] {
				moved[v][axis] = position[axis] + moves[v][axis]
			}
		}
		part.Positions = moved
		delete(offsets, part.Name)
	}
	for name := range offsets {
		return fmt.Errorf("%s: no shape named %s", path, name)
	}
	return nil
}

// smoothNormals recomputes normals across the whole body at once, welding
// coincident vertices so seams between separate meshes disappear. Hair and eyes
// keep their authored normals: they are meant to look separate.
func smoothNormals(parts []loading) {
	var positions []mathutil.Vec3
	var triangles [][3]int
	type span struct{ part, base, count int }
	var spans []span
	for i := range parts {
		part := &parts[i]
		lower := strings.ToLower(part.Name)
		if len(part.Normals) != 0 &&
			(strings.Contains(lower, "hair") || strings.Contains(lower, "eyes")) {
			continue
		}
		base := len(positions)
		positions = append(positions, part.Positions...)
		for _, triangle := range part.Triangles {
			triangles = append(triangles, [3]int{
				int(triangle[0]) + base, int(triangle[1]) + base, int(triangle[2]) + base,
			})
		}
		spans = append(spans, span{i, base, len(part.Positions)})
	}
	smoothed := mathutil.SmoothNormals(positions, triangles)
	for _, span := range spans {
		parts[span.part].Normals = smoothed[span.base : span.base+span.count]
	}
}

// finish fills in the parts of a Part that need the skeleton or the texture
// cache: skin bindings, the material, and the head's morph targets.
func (l *loading) finish(assets *Assets, cfg character.Config, jointIndex map[string]int) error {
	l.bindSkin(jointIndex)
	if err := l.resolveMaterial(assets, cfg); err != nil {
		return err
	}
	if l.Name != cfg.HeadShape {
		return nil
	}
	return l.loadMorphs(assets, cfg)
}

// bindSkin reduces each vertex to the four heaviest bones glTF allows, dropping
// bones the skeleton does not have and renormalising what is left.
func (l *loading) bindSkin(jointIndex map[string]int) {
	for _, vertexWeights := range l.shape.SkinWeights {
		top := make([]nif.BoneWeight, 0, len(vertexWeights))
		for _, weight := range vertexWeights {
			if _, ok := jointIndex[weight.Bone]; ok && weight.Weight > 0 {
				top = append(top, weight)
			}
		}
		// Heaviest first, ties broken by reverse bone name, which is what the
		// original exporter's sort key produced.
		slices.SortFunc(top, func(a, b nif.BoneWeight) int {
			switch {
			case a.Weight < b.Weight:
				return 1
			case a.Weight > b.Weight:
				return -1
			default:
				return strings.Compare(b.Bone, a.Bone)
			}
		})
		if len(top) > 4 {
			top = top[:4]
		}
		total := 0.0
		for _, weight := range top {
			total += weight.Weight
		}
		if total == 0 {
			total = 1
		}
		var joints [4]uint16
		var weights [4]float64
		for i, weight := range top {
			joints[i] = uint16(jointIndex[weight.Bone])
			weights[i] = weight.Weight / total
		}
		l.Joints = append(l.Joints, joints)
		l.Weights = append(l.Weights, weights)
	}
}

var cacheTag = regexp.MustCompile(`\.[0-9a-f]{8}\.(png|jpg)$`)

// ImageName is the name the embedded image carries in the glTF, with the cache
// tag stripped back off.
func (m Material) ImageName() string {
	return cacheTag.ReplaceAllString(filepath.Base(m.PNG), ".$1")
}

func (l *loading) resolveMaterial(assets *Assets, cfg character.Config) error {
	shape := l.shape
	material := Material{Name: l.Name}
	tint := l.options.Tint
	if tint == nil && strings.Contains(strings.ToLower(l.Name), "hair") {
		tint = cfg.HairTint
	}
	if tint != nil {
		material.BaseColorFactor = []float64{(*tint)[0], (*tint)[1], (*tint)[2], 1}
	}
	if len(shape.Textures) != 0 {
		diffuse, err := assets.FindTexture(cfg, shape.Textures[0])
		if err != nil {
			return err
		}
		material.Texture = diffuse
	}
	switch {
	case material.Texture != "":
		png, err := assets.ToPNG(cfg, material.Texture, 1024)
		if err != nil {
			return err
		}
		material.PNG = png
	case strings.Contains(strings.ToLower(shape.Name), "mouth"):
		// The vanilla mouth has no diffuse of its own; without this it renders
		// as untinted white behind the lips.
		material.BaseColorFactor = []float64{0.23, 0.12, 0.10, 1}
	}
	material.AlphaMode, material.AlphaCutoff = AlphaMode(shape)
	l.Material = material
	return nil
}

// AlphaMode maps a shape's NiAlphaProperty to glTF: blending wins over
// testing, and the cutoff only applies to MASK.
func AlphaMode(shape *nif.Shape) (string, float64) {
	if shape.AlphaFlags == nil {
		return "", 0
	}
	switch {
	case *shape.AlphaFlags&1 != 0:
		return "BLEND", 0
	case *shape.AlphaFlags&0x200 != 0:
		return "MASK", float64(shape.AlphaThreshold) / 255
	}
	return "", 0
}

// loadMorphs attaches the FaceGen visemes and expressions to the head, rotated
// out of the head bone's space into the mesh's.
func (l *loading) loadMorphs(assets *Assets, cfg character.Config) error {
	data, err := readHeadTri(assets, cfg)
	if err != nil {
		return err
	}
	morphs, err := tri.Parse(data)
	if err != nil {
		return err
	}
	if authored := len(l.Positions) - len(l.midpoints); morphs.NumVerts != authored {
		return fmt.Errorf("TRI vertices %d != head vertices %d", morphs.NumVerts, authored)
	}
	headMatrix := l.shape.BoneMatrices["NPC Head [Head]"]
	for _, name := range cfg.MorphNames {
		deltas := morphs.Morphs[name]
		world := make([]mathutil.Vec3, len(deltas))
		for i, delta := range deltas {
			world[i] = mathutil.TransformDirection(headMatrix, delta)
		}
		l.Morphs = append(l.Morphs, Morph{Name: name, Deltas: l.withMidpoints(world)})
	}
	return nil
}

func readHeadTri(assets *Assets, cfg character.Config) ([]byte, error) {
	if cfg.HeadTriBSA == "" {
		return os.ReadFile(cfg.HeadTri)
	}
	archive, err := assets.Archive(cfg.Data, cfg.HeadTriBSA)
	if err != nil {
		return nil, err
	}
	return archive.Read(cfg.HeadTri)
}

func resolve(data, path string) string {
	if filepath.IsAbs(path) {
		return path
	}
	return filepath.Join(data, filepath.FromSlash(path))
}
