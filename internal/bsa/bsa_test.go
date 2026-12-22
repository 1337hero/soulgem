package bsa

import "testing"

func TestHasNormalizesPath(t *testing.T) {
	a := &Archive{Files: map[string]Entry{"meshes/clutter/bowl01.nif": {}}}
	if !a.Has(`Meshes\Clutter\Bowl01.NIF`) {
		t.Fatal("Has missed a path differing only in case and separators")
	}
	if a.Has("meshes/clutter/bowl02.nif") {
		t.Fatal("Has reported a path the archive does not hold")
	}
}
