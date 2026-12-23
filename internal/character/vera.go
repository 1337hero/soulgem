package character

import (
	"path/filepath"

	"soulgem/internal/mathutil"
)

func loadVera(root, _, _ string) Config {
	own := filepath.Join(root, "characters/vera")
	outfit := filepath.Join(own, "source/outfit")
	hair := mathutil.Vec3{0.040, 0.034, 0.032}
	return Config{
		Name: "Vera", Data: own,
		DataRoots: []string{own, outfit},
		Out:       filepath.Join(own, "vera.glb"),
		Skeleton:  filepath.Join(root, ExtractedSkeleton),
		Meshes: []Mesh{
			{Path: filepath.Join(outfit, "meshes/Girl's Travel Outfit/torso_1.nif")},
			{Path: filepath.Join(outfit, "meshes/Girl's Travel Outfit/gloves_1.nif")},
			{Path: filepath.Join(outfit, "meshes/Girl's Travel Outfit/boots_1.nif")},
			{Path: filepath.Join(outfit, "meshes/Girl's Travel Outfit/choker.nif")},
			{Path: filepath.Join(own, "source/hair.nif"), Options: MeshOptions{
				HairName: "VeraHairHP",
				// a ragged tuft in front of each ear
				HairTrim: &MirroredBox{Min: mathutil.Vec3{4.2, -0.2, 121.8}, Max: mathutil.Vec3{6.4, 3.6, 124.5}},
			}},
			// Other code expects the head to stay last.
			{Path: filepath.Join(own, "source/head.nif"), Options: MeshOptions{Skip: map[string]bool{
				"LydiaHairHP": true, "LydiaHairlineHP": true, "LydiaHairlineHP2": true,
			}}},
		},
		BodyMatch: "character/skin/female", BodyFactors: mathutil.Vec3{1.889, 1.644, 1.547},
		HairTint: &hair, FaceTint: "actors/character/facetint/vera.dds",
		// Her head started as Bijin's Lydia, so the shapes inside head.nif keep those names.
		HeadShape: "LydiaHeadHP", MorphFollowers: []string{"LydiaBrowsHP"}, SubdivideHead: true,
		ShapeOffsets: filepath.Join(own, "shape.json"),
		HeadTri:      filepath.Join(own, "source/femalehead.tri"),
		MorphNames:   append([]string(nil), MorphNames...),
		Remap: map[string]string{
			`actors\character\bijin warmaidens 02\femalehead.dds`: "actors/character/head/femalehead.dds",
			`actors\character\lydia\eyes\eyegreen.dds`:            "actors/character/eyes/vera_eyes.dds",
			`actors\character\lydia\femalebrows\femalebrow09.dds`: "actors/character/brows/vera_brows.dds",
			`ks hairdo's\lenore.dds`:                              "actors/character/hair/lenore.dds",
			`actors\character\female\femalebody_1.dds`:            "actors/character/skin/femalebody_1.dds",
			`actors\character\female\femalehands_1.dds`:           "actors/character/skin/femalehands_1.dds",
			`actors\character\female\astridbody.dds`:              "actors/character/skin/femalebody_1.dds",
		},
	}
}
