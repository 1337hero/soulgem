package character

import "path/filepath"

func loadVera(root, home, staging string) Config {
	cfg := loadLydia(root, home, staging)
	cfg.Name = "Vera"
	cfg.DataRoots[0] = filepath.Join(root, "characters/vera")
	cfg.Out = filepath.Join(root, "characters/vera/vera.glb")
	cfg.ShapeOffsets = filepath.Join(root, "characters/vera/shape.json")
	cfg.Remap[`actors\character\bijin warmaidens 02\femalehead.dds`] = "actors/character/head/femalehead.dds"
	cfg.Remap[`actors\character\lydia\eyes\eyegreen.dds`] = "actors/character/eyes/vera_eyes.dds"
	cfg.Remap[`actors\character\lydia\femalebrows\femalebrow09.dds`] = "actors/character/brows/vera_brows.dds"
	return cfg
}
