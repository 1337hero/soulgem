package character

import "path/filepath"

// loadLydia3BA is the CBBE 3BA physics-body spike: the Amazing body skinned
// to Breast/Butt joints from the XPMSSE skeleton, matching
// 3BA's hdtSkinnedMeshConfigs XML by bone name.
func loadLydia3BA(root, home, staging string) Config {
	cfg := loadLydiaNude(root, home, staging)
	ba := filepath.Join(staging, "CBBE 3BA (3BBB)-30174-2-48-1740765899")
	xpmsse := filepath.Join(staging, "XP32 Maximum Skeleton Special Extended-1988-5-06-1707663131")
	cbbe := filepath.Join(staging, "Caliente's Beautiful Bodies Enhancer CBBE - v2.0.2-198-2-0-2-1698759611")
	required := filepath.Join(cbbe, "00 Required (Slim)/meshes/actors/character/character assets")
	head := cfg.Meshes[len(cfg.Meshes)-1]
	cfg.Name = "Lydia"
	cfg.DataRoots = append(cfg.DataRoots, ba)
	cfg.Out = filepath.Join(root, "characters/lydia_3ba/lydia_3ba.glb")
	cfg.Skeleton = filepath.Join(xpmsse, "meshes/actors/character/character assets female/skeleton_female.nif")
	cfg.Meshes = []Mesh{
		// BodySlide build of the 3BA Amazing reference, Lydia's own preset,
		// kept in-repo beside this config's output.
		{Path: filepath.Join(root, "characters/lydia_3ba/source/meshes/actors/character/character assets/femalebody_1.nif"),
			Options: MeshOptions{Skip: map[string]bool{"3BA_Vagina": true, "3BA_Anus": true}}},
		{Path: filepath.Join(required, "femalehands_1.nif")},
		{Path: filepath.Join(required, "femalefeet_1.nif")},
		head,
	}
	cfg.Remap[`actors\character\female\femalefeet_1.dds`] = "actors/character/skin/femalebody_1.dds"
	return cfg
}
