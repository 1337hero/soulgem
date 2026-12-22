package character

import (
	"path/filepath"

	"soulgem/internal/mathutil"
)

func loadVera(root, home, staging string) Config {
	cfg := loadLydia(root, home, staging)
	hair := mathutil.Vec3{0.040, 0.034, 0.032}
	cfg.Name = "Vera"
	cfg.HairTint = &hair
	cfg.BodyFactors = mathutil.Vec3{1.889, 1.644, 1.547}
	cfg.DataRoots[0] = filepath.Join(root, "characters/vera")
	cfg.Out = filepath.Join(root, "characters/vera/vera.glb")
	cfg.SubdivideHead = true
	cfg.MorphFollowers = []string{"LydiaBrowsHP"}
	cfg.ShapeOffsets = filepath.Join(root, "characters/vera/shape.json")
	cfg.Remap[`actors\character\bijin warmaidens 02\femalehead.dds`] = "actors/character/head/femalehead.dds"
	cfg.Remap[`actors\character\lydia\eyes\eyegreen.dds`] = "actors/character/eyes/vera_eyes.dds"
	cfg.Remap[`actors\character\lydia\femalebrows\femalebrow09.dds`] = "actors/character/brows/vera_brows.dds"
	cfg.Remap[`actors\character\lydia\hair\dawn.dds`] = "actors/character/hair/vera_hair.dds"
	cfg.Remap[`actors\character\lydia\hair\long.dds`] = "actors/character/hair/vera_hairline.dds"
	return cfg
}
