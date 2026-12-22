package character

import (
	"path/filepath"

	"soulgem/internal/mathutil"
)

func loadVera(root, _, staging string) Config {
	own := filepath.Join(root, "characters/vera")
	gto := filepath.Join(staging, "Girl's Travel Outfit CBBE-125910-1-1-2-1727489948")
	hair := mathutil.Vec3{0.040, 0.034, 0.032}
	return Config{
		Name: "Vera", Data: Data,
		DataRoots: []string{own, gto},
		Out:       filepath.Join(own, "vera.glb"),
		Skeleton:  filepath.Join(root, ExtractedSkeleton),
		Meshes: []Mesh{
			{Path: filepath.Join(gto, "Meshes/Girl's Travel Outfit/torso_1.nif")},
			{Path: filepath.Join(gto, "Meshes/Girl's Travel Outfit/gloves_1.nif")},
			{Path: filepath.Join(gto, "Meshes/Girl's Travel Outfit/boots_1.nif")},
			{Path: filepath.Join(gto, "Meshes/Girl's Travel Outfit/choker.nif")},
			{Path: filepath.Join(own, "source/head.nif")},
		},
		BodyMatch: "character/skin/female", BodyFactors: mathutil.Vec3{1.889, 1.644, 1.547},
		HairTint: &hair, FaceTint: "actors/character/facetint/vera.dds",
		// Her head started as Bijin's Lydia, so the shapes inside head.nif keep those names.
		HeadShape: "LydiaHeadHP", MorphFollowers: []string{"LydiaBrowsHP"}, SubdivideHead: true,
		ShapeOffsets: filepath.Join(own, "shape.json"),
		HeadTriBSA:   HeadTriBSA, HeadTri: HeadTri,
		MorphNames: append([]string(nil), MorphNames...),
		Remap: map[string]string{
			`actors\character\bijin warmaidens 02\femalehead.dds`: "actors/character/head/femalehead.dds",
			`actors\character\lydia\eyes\eyegreen.dds`:            "actors/character/eyes/vera_eyes.dds",
			`actors\character\lydia\femalebrows\femalebrow09.dds`: "actors/character/brows/vera_brows.dds",
			`actors\character\lydia\hair\dawn.dds`:                "actors/character/hair/vera_hair.dds",
			`actors\character\lydia\hair\long.dds`:                "actors/character/hair/vera_hairline.dds",
			`actors\character\female\femalebody_1.dds`:            "actors/character/skin/femalebody_1.dds",
			`actors\character\female\femalehands_1.dds`:           "actors/character/skin/femalehands_1.dds",
			`actors\character\female\astridbody.dds`:              "actors/character/skin/femalebody_1.dds",
		},
	}
}
