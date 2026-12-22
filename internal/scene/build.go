package scene

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"soulgem/internal/character"
	"soulgem/internal/esp"
	"soulgem/internal/glb"
	"soulgem/internal/gltf"
)

type Options struct {
	Plugin, Cell string
	// Root is the project root; converted textures are cached under it.
	Root    string
	TexSize int
}

// Report describes what a build produced, for the command to print.
type Report struct {
	Refs, Placed        int
	Skipped             map[string]int
	ParseFailures       map[string]int // error text -> meshes
	UniqueMeshes        int
	ShapesPlaced, Prims int
	Verts, Tris         int
	ColoredShapes       int
	NonDiffuse          []string // "model: texture" per dropped shape, per unique mesh
	Textures, TexBytes  int
	JPEGs, PNGs         int
	MissingTextures     []string
	GLBSize             int
	Lights, NavTris     int
	// Clockwise is the convention the GLB uses; CounterClockwise is scored
	// only to show it loses.
	Clockwise, CounterClockwise Check
}

type Result struct {
	GLB     []byte
	Sidecar Sidecar
	Report  Report
}

// placed is a reference that draws a mesh.
type placed struct {
	ref  esp.Ref
	mesh *mesh
}

type builder struct {
	opts    Options
	world   *esp.World
	sources Sources
	assets  *glb.Assets
	cfg     character.Config
	meshes  map[string]*mesh
	images  map[string]string // imageKey -> PNG or JPEG, "" when unresolved
	report  Report
}

// Build turns one interior cell into a GLB and its sidecar.
func Build(opts Options) (*Result, error) {
	b, err := newBuilder(opts)
	if err != nil {
		return nil, err
	}
	cell, err := b.world.Cell(opts.Cell)
	if err != nil {
		return nil, err
	}
	sidecar := Sidecar{Cell: cell.EditorID, Navmesh: mergeNavmeshes(cell.Navmeshes)}
	refs, err := b.classify(cell.Refs, &sidecar)
	if err != nil {
		return nil, err
	}
	b.resolveTextures()
	merged := b.place(refs, Clockwise)
	b.report.Clockwise = check(merged.prims, cell.Navmeshes)
	b.report.CounterClockwise = check(b.place(refs, CounterClockwise).prims, cell.Navmeshes)
	data, err := b.write(cell.EditorID, merged)
	if err != nil {
		return nil, err
	}
	b.report.Lights, b.report.NavTris = len(sidecar.Lights), len(sidecar.Navmesh.Tris)
	return &Result{GLB: data, Sidecar: sidecar, Report: b.report}, nil
}

func newBuilder(opts Options) (*builder, error) {
	world, err := LoadWorld(opts.Plugin)
	if err != nil {
		return nil, err
	}
	sources, err := MeshSources(opts.Plugin)
	if err != nil {
		return nil, err
	}
	assets, err := glb.NewAssets(opts.Root)
	if err != nil {
		return nil, err
	}
	cfg, err := textureConfig(opts)
	if err != nil {
		return nil, err
	}
	return &builder{
		opts: opts, world: world, sources: sources, assets: assets, cfg: cfg,
		meshes: make(map[string]*mesh), images: make(map[string]string),
		report: Report{Skipped: map[string]int{}, ParseFailures: map[string]int{}},
	}, nil
}

// textureConfig searches the plugin's loose textures, then the game's, then
// the mod's texture archives before vanilla's.
func textureConfig(opts Options) (character.Config, error) {
	mod, err := filepath.Glob(filepath.Join(filepath.Dir(opts.Plugin), "* - Textures*.bsa"))
	if err != nil {
		return character.Config{}, err
	}
	return character.Config{
		Name: opts.Cell, Data: character.Data,
		DataRoots:   []string{filepath.Dir(opts.Plugin)},
		TextureBSAs: append(mod, character.TextureBSAs...),
	}, nil
}

// classify sorts refs into lights, skips and placements, loading each mesh
// once.
func (b *builder) classify(refs []esp.Ref, sidecar *Sidecar) ([]placed, error) {
	var out []placed
	for _, ref := range refs {
		b.report.Refs++
		base, err := b.world.Base(ref.Base)
		if err != nil && !errors.Is(err, esp.ErrNotFound) {
			return nil, err
		}
		b.sidecarRef(ref, base, sidecar)
		reason := skipReason(ref, base)
		var m *mesh
		if reason == "" {
			m = b.mesh(base.Model)
			reason = meshSkipReason(m)
		}
		if reason != "" {
			b.report.Skipped[reason]++
			continue
		}
		out = append(out, placed{ref, m})
	}
	b.report.Placed = len(out)
	return out, nil
}

// sidecarRef records the lights and the first COC heading marker.
func (b *builder) sidecarRef(ref esp.Ref, base *esp.Base, sidecar *Sidecar) {
	if base == nil || ref.Disabled {
		return
	}
	if base.Light != nil {
		sidecar.Lights = append(sidecar.Lights, clientLight(ref, base.Light))
	}
	if sidecar.Spawn == nil && strings.EqualFold(base.EditorID, "COCMarkerHeading") {
		spawn := clientSpawn(ref)
		sidecar.Spawn = &spawn
	}
}

func meshSkipReason(m *mesh) string {
	switch {
	case errors.Is(m.err, ErrMissing):
		return "mesh missing"
	case m.err != nil:
		return "nif parse failed"
	case len(m.shapes) == 0:
		return "no drawable shapes"
	}
	return ""
}

func (b *builder) mesh(model string) *mesh {
	key := strings.ToLower(model)
	if m, ok := b.meshes[key]; ok {
		return m
	}
	m := &mesh{}
	data, err := b.sources.Read(model)
	if err != nil {
		m.err = err
	} else {
		*m = loadMesh(data)
	}
	if m.err != nil && !errors.Is(m.err, ErrMissing) {
		b.report.ParseFailures[m.err.Error()]++
	}
	for _, texture := range m.nonDiffuse {
		b.report.NonDiffuse = append(b.report.NonDiffuse, model+": "+texture)
	}
	b.meshes[key] = m
	b.report.UniqueMeshes = len(b.meshes)
	return m
}

// imageKey names one converted image: opaque shapes get a JPEG, alpha-tested
// ones a palettised PNG per cutoff, blended ones a full PNG.
func imageKey(shape meshShape) string {
	return fmt.Sprintf("%s|%s|%g", strings.ToLower(shape.texture), shape.alphaMode, shape.alphaCutoff)
}

// resolveTextures converts every diffuse a loaded mesh uses to a cached image.
// One that cannot be found or converted leaves its shapes grey.
func (b *builder) resolveTextures() {
	for _, m := range b.meshes {
		for _, shape := range m.shapes {
			key := imageKey(shape)
			if _, done := b.images[key]; done {
				continue
			}
			png, err := b.toImage(shape)
			b.images[key] = png
			switch {
			case err != nil:
				// Most often a BC7 DDS, which ImageMagick cannot decode.
				b.report.MissingTextures = append(b.report.MissingTextures, shape.texture+" (unconvertible)")
			case png == "":
				b.report.MissingTextures = append(b.report.MissingTextures, shape.texture)
			}
		}
	}
}

func (b *builder) toImage(shape meshShape) (string, error) {
	dds, err := b.assets.FindTexture(b.cfg, shape.texture)
	if err != nil || dds == "" {
		return "", err
	}
	var image string
	switch shape.alphaMode {
	case "":
		image, err = b.assets.ToJPEG(dds, b.opts.TexSize)
	case "MASK":
		image, err = b.assets.ToMaskPNG(dds, b.opts.TexSize, shape.alphaCutoff)
	default:
		image, err = b.assets.ToPNG(b.cfg, dds, b.opts.TexSize)
	}
	if err != nil {
		return "", fmt.Errorf("%s: %w", dds, err)
	}
	return image, nil
}

// place merges every placed shape into per-material primitives in cell space.
func (b *builder) place(refs []placed, euler Euler) *merger {
	merged := newMerger()
	colored := 0
	for _, p := range refs {
		m := refMatrix(p.ref, euler)
		for _, shape := range p.mesh.shapes {
			colors := shape.colors != nil
			key := materialKey{b.images[imageKey(shape)], shape.alphaMode, shape.alphaCutoff, colors}
			merged.add(key, shape.geometry, m)
			if colors {
				colored++
			}
		}
	}
	b.report.ColoredShapes = colored
	return merged
}

// write serialises the merged primitives under the characters' root matrix.
func (b *builder) write(name string, merged *merger) ([]byte, error) {
	writer := gltf.NewWriter("soulgem build-scene")
	materials := make(map[materialKey]int)
	mesh := gltf.Mesh{Name: name}
	for _, p := range merged.prims {
		index, ok := materials[p.key]
		if !ok {
			material, err := glb.WriteMaterial(writer, sceneMaterial(p.key))
			if err != nil {
				return nil, err
			}
			index = writer.AddMaterial(material)
			materials[p.key] = index
		}
		uvs := writer.AddVec2(p.uvs)
		attributes := gltf.Attributes{
			Position: writer.AddPositions(p.positions), Normal: writer.AddVec3(p.normals), TexCoord0: &uvs,
		}
		if p.key.colored {
			colors := writer.AddColors(p.colors)
			attributes.Color0 = &colors
		}
		mesh.Primitives = append(mesh.Primitives, gltf.Primitive{
			Attributes: attributes, Indices: writer.AddTriangles(p.tris), Material: index,
		})
	}
	meshIndex := writer.AddMesh(mesh)
	root := writer.AddNode(gltf.Node{Name: name, Mesh: &meshIndex, Matrix: glb.AxisMatrix(glb.GameToGLTF)})
	writer.Document.Scenes = []gltf.Scene{{Nodes: []int{root}}}
	data, err := writer.Bytes()
	if err != nil {
		return nil, err
	}
	b.report.ShapesPlaced, b.report.Prims = merged.shapes, len(merged.prims)
	b.report.Verts, b.report.Tris = merged.counts()
	b.report.Textures = len(writer.Document.Images)
	for _, image := range writer.Document.Images {
		b.report.TexBytes += writer.Document.BufferViews[image.BufferView].ByteLength
		if image.MimeType == "image/jpeg" {
			b.report.JPEGs++
		} else {
			b.report.PNGs++
		}
	}
	b.report.GLBSize = len(data)
	return data, nil
}

func sceneMaterial(key materialKey) glb.Material {
	material := glb.Material{PNG: key.png, AlphaMode: key.alphaMode, AlphaCutoff: key.alphaCutoff, Name: "untextured"}
	if key.png == "" {
		material.BaseColorFactor = []float64{0.5, 0.5, 0.5, 1}
		return material
	}
	material.Name = strings.TrimSuffix(material.ImageName(), filepath.Ext(key.png))
	return material
}

// WriteFiles writes <dir>/<cell>.glb and <dir>/<cell>.json.
func (r *Result) WriteFiles(dir string) (glbPath string, err error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", err
	}
	sidecar, err := gltf.Marshal(r.Sidecar)
	if err != nil {
		return "", err
	}
	base := filepath.Join(dir, r.Sidecar.Cell)
	if err := os.WriteFile(base+".json", sidecar, 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(base+".glb", r.GLB, 0o644); err != nil {
		return "", fmt.Errorf("write glb: %w", err)
	}
	return base + ".glb", nil
}
