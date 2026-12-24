package character

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"soulgem/internal/mathutil"
)

// Data is the Skyrim SE install used by the offline asset pipeline. Commands
// that need it fail with a clear path when it is absent, and tests skip.
// SKYRIM_DATA overrides it for an install outside the default Steam library.
var Data = skyrimData()

func skyrimData() string {
	if path := os.Getenv("SKYRIM_DATA"); path != "" {
		return path
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".local/share/Steam/steamapps/common/Skyrim Special Edition/Data")
}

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
	// HeadTri is a path inside HeadTriBSA, or a file on disk when that is empty.
	HeadTriBSA string
	HeadTri    string
	MorphNames []string
	Remap      map[string]string
}

type loader func(root, home, staging string) Config

var loaders = map[string]loader{}

// register is called from each character file's init, so a character exists
// exactly when its source file does: no roster to edit when one is added or
// kept out of the tree.
func register(name string, l loader) { loaders[name] = l }

func Names() []string {
	names := make([]string, 0, len(loaders))
	for name := range loaders {
		names = append(names, name)
	}
	slices.Sort(names)
	return names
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
