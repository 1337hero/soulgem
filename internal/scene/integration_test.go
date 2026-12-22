package scene

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"testing"

	"soulgem/internal/character"
	"soulgem/internal/project"
)

const breezehomePlugin = "/home/mikekey/Downloads/Elianora's Breezehome Overhaul (EBO-3X)-2829-3-4-1752129944/" +
	"000.00 Eli's Breezehome Assets (ESP+BSA)/Eli_Breezehome.esp"

func TestBuildBreezehome(t *testing.T) {
	for _, path := range []string{breezehomePlugin, filepath.Join(character.Data, "Skyrim.esm")} {
		if _, err := os.Stat(path); errors.Is(err, os.ErrNotExist) {
			t.Skip("game data or the EBO plugin is not installed")
		}
	}
	root, err := project.Root()
	if err != nil {
		t.Fatal(err)
	}
	// The project root shares the texture cache with build-scene.
	result, err := Build(Options{Plugin: breezehomePlugin, Cell: "WhiterunBreezehome", Root: root, TexSize: 512})
	if err != nil {
		t.Fatal(err)
	}
	glbPath, err := result.WriteFiles(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(glbPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(data[:4]) != "glTF" || string(data[16:20]) != "JSON" {
		t.Fatalf("not a GLB: header %q", data[:20])
	}
	var doc struct {
		Asset  struct{ Version string }
		Meshes []struct{ Primitives []json.RawMessage }
	}
	chunk := binary.LittleEndian.Uint32(data[12:16])
	if err := json.Unmarshal(data[20:20+chunk], &doc); err != nil {
		t.Fatal(err)
	}
	if doc.Asset.Version != "2.0" || len(doc.Meshes) != 1 || len(doc.Meshes[0].Primitives) == 0 {
		t.Fatalf("unexpected document: %+v", doc)
	}
	cw, ccw := result.Report.Clockwise, result.Report.CounterClockwise
	if cw.Support <= 80 {
		t.Fatalf("navmesh support %.1f%%, want > 80%%", cw.Support)
	}
	if cw.Crossings >= ccw.Crossings {
		t.Fatalf("clockwise Euler crosses %d walls, counter-clockwise %d: sign is wrong", cw.Crossings, ccw.Crossings)
	}
}
