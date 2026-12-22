package esp_test

import (
	"errors"
	"os"
	"path/filepath"
	"testing"

	"soulgem/internal/character"
	"soulgem/internal/esp"
)

func TestVanillaBreezehome(t *testing.T) {
	path := filepath.Join(character.Data, "Skyrim.esm")
	if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
		t.Skip("Game assets are not installed")
	}
	world, err := esp.Load(path)
	if err != nil {
		t.Fatal(err)
	}
	cell, err := world.Cell("WhiterunBreezehome")
	if err != nil {
		t.Fatal(err)
	}
	if cell.FormID != (esp.FormID{Plugin: "skyrim.esm", Local: 0x0165A8}) || len(cell.Refs) == 0 {
		t.Fatalf("Breezehome = %s with %d refs", cell.FormID, len(cell.Refs))
	}
	models := 0
	for _, ref := range cell.Refs {
		base, err := world.Base(ref.Base)
		if err != nil && !errors.Is(err, esp.ErrNotFound) {
			t.Fatal(err)
		}
		if base != nil && base.Model != "" {
			models++
		}
	}
	if models == 0 {
		t.Fatal("no Breezehome ref resolved to a model")
	}
	if len(cell.Navmeshes) == 0 {
		t.Fatal("Breezehome has no navmesh")
	}
	for _, nav := range cell.Navmeshes {
		for _, tri := range nav.Tris {
			for _, v := range tri {
				if int(v) >= len(nav.Verts) {
					t.Fatalf("navmesh %s triangle index %d of %d vertices", nav.FormID, v, len(nav.Verts))
				}
			}
		}
	}
}
