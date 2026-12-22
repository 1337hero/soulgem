package character

import "path/filepath"

func loadLydiaNude(root, home, staging string) Config {
	cfg := loadLydia(root, home, staging)
	cbbe := filepath.Join(staging, "Caliente's Beautiful Bodies Enhancer CBBE - v2.0.2-198-2-0-2-1698759611")
	body := filepath.Join(cbbe, "01 Curvy/meshes/actors/character/character assets")
	required := filepath.Join(cbbe, "00 Required (Slim)/meshes/actors/character/character assets")
	head := cfg.Meshes[len(cfg.Meshes)-1]
	cfg.Name = "Lydia"
	cfg.DataRoots = append(cfg.DataRoots, cbbe)
	cfg.Out = filepath.Join(root, "characters/lydia_nude/lydia_nude.glb")
	cfg.Meshes = []Mesh{
		{Path: filepath.Join(body, "femalebody_1.nif")},
		{Path: filepath.Join(required, "femalehands_1.nif")},
		{Path: filepath.Join(required, "femalefeet_1.nif")},
		head,
	}
	cfg.Remap[`actors\character\female\femalefeet_1.dds`] = "actors/character/skin/femalebody_1.dds"
	return cfg
}
