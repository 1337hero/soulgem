package character

import (
	"fmt"
	"math"
	"os"
	"path/filepath"

	"soulgem/internal/mathutil"
)

// Data is the Skyrim SE install used by the offline asset pipeline. Commands
// that need it fail with a clear path when it is absent, and tests skip.
const Data = "/home/mikekey/.local/share/Steam/steamapps/common/Skyrim Special Edition/Data"

var (
	TextureBSAs = []string{
		"Skyrim - Textures0.bsa", "Skyrim - Textures1.bsa", "Skyrim - Textures2.bsa",
		"Skyrim - Textures3.bsa", "Skyrim - Textures4.bsa", "Skyrim - Textures5.bsa",
		"Skyrim - Textures6.bsa", "Skyrim - Textures7.bsa", "Skyrim - Textures8.bsa",
	}
	MorphNames = []string{
		"Aah", "BigAah", "BMP", "ChJSh", "DST", "Eee", "Eh", "FV", "I", "K", "N",
		"Oh", "OohQ", "R", "Th", "W", "BlinkLeft", "BlinkRight", "SquintLeft",
		"SquintRight", "LookDown", "BrowDownLeft", "BrowDownRight", "BrowInLeft",
		"BrowInRight", "BrowUpLeft", "BrowUpRight", "MoodHappy", "MoodSad",
		"MoodAnger", "MoodFear", "MoodSurprise", "MoodPuzzled", "MoodDisgusted",
	}
)

const (
	HeadTriBSA = "Skyrim - Meshes0.bsa"
	HeadTri    = "meshes/actors/character/character assets/femalehead.tri"
	// ExtractedSkeleton is the vanilla female skeleton, extracted from the
	// game BSA with cmd/bsa: the loose copy under Data only existed while a
	// mod deployment put it there.
	ExtractedSkeleton = "extracted/skeleton_female.nif"
)

type MeshOptions struct {
	Skip map[string]bool
	Tint *mathutil.Vec3
	// HairName renames a hairstyle mesh and strips its doubled strand layer.
	// Hairstyle mods leave generic shape names that nothing recognises as hair.
	HairName string
	// HairTrim cuts strands lying entirely inside it. Needs HairName.
	HairTrim *MirroredBox
}

// MirroredBox covers both sides of the head: X bounds apply to |x|.
type MirroredBox struct{ Min, Max mathutil.Vec3 }

func (b MirroredBox) Contains(p mathutil.Vec3) bool {
	p[0] = math.Abs(p[0])
	for axis := range p {
		if p[axis] <= b.Min[axis] || p[axis] >= b.Max[axis] {
			return false
		}
	}
	return true
}

type Mesh struct {
	Path    string
	Options MeshOptions
}

type Config struct {
	Name        string
	Data        string
	DataRoots   []string
	TextureBSAs []string
	Out         string
	Skeleton    string
	Meshes      []Mesh
	BodyMatch   string
	BodyFactors mathutil.Vec3
	HairTint    *mathutil.Vec3
	FaceTint    string
	HeadShape   string
	// ShapeOffsets is a JSON file of per-vertex position offsets keyed by NIF
	// shape name, in game units. Empty leaves the authored geometry alone.
	ShapeOffsets string
	// MorphFollowers are shapes lying on the head, such as brows, that should
	// move with its expressions. They have no morph data of their own.
	MorphFollowers []string
	// SubdivideHead splits each HeadShape and follower triangle into four before
	// ShapeOffsets apply, giving the offsets more vertices to work with.
	SubdivideHead bool
	// HeadTri is a path inside HeadTriBSA, or a file on disk when that is empty.
	HeadTriBSA string
	HeadTri    string
	MorphNames []string
	Remap      map[string]string
}

type loader func(root, home, staging string) Config

var loaders = map[string]loader{
	"aster":       loadAster,
	"lydia":       loadLydia,
	"lydia_3ba":   loadLydia3BA,
	"lydia_nude":  loadLydiaNude,
	"serana":      loadSerana,
	"serana_nude": loadSeranaNude,
	"vera":        loadVera,
	"vera_nude":   loadVeraNude,
}

func Names() []string {
	return []string{"aster", "lydia", "lydia_3ba", "lydia_nude", "serana", "serana_nude", "vera", "vera_nude"}
}

func Load(name, root string) (Config, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return Config{}, err
	}
	load, ok := loaders[name]
	if !ok {
		return Config{}, fmt.Errorf("unknown character %q", name)
	}
	staging := filepath.Join(home, ".config/Vortex/skyrimse/mods")
	return load(root, home, staging), nil
}
