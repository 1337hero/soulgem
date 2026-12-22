package character

import "path/filepath"

func loadSeranaNude(root, _, staging string) Config {
	cfg := loadSerana(root, "", staging)
	body := filepath.Join(staging, "Seranaholic SSE 1.8-13027-1-8-5-1642185840",
		"meshes/actors/character/Serana")
	head := cfg.Meshes[len(cfg.Meshes)-1]
	cfg.Out = filepath.Join(root, "characters/serana_nude/serana_nude.glb")
	cfg.Meshes = []Mesh{
		{Path: filepath.Join(body, "femalebody_1.nif")},
		{Path: filepath.Join(body, "femalehands_1.nif")},
		{Path: filepath.Join(body, "femalefeet_1.nif")},
		head,
	}
	return cfg
}
