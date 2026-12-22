package scene

import (
	"math"
	"testing"

	"soulgem/internal/esp"
	"soulgem/internal/mathutil"
	"soulgem/internal/nif"
)

func near(t *testing.T, got, want mathutil.Vec3) {
	t.Helper()
	for i := range 3 {
		if math.Abs(got[i]-want[i]) > 1e-9 {
			t.Fatalf("got %v, want %v", got, want)
		}
	}
}

func TestClockwiseEuler(t *testing.T) {
	quarter := math.Pi / 2
	cases := []struct {
		name     string
		angles   [3]float64
		in, want mathutil.Vec3
	}{
		{"identity", [3]float64{}, mathutil.Vec3{1, 2, 3}, mathutil.Vec3{1, 2, 3}},
		// Heading: +Z turns north (+Y) to east (+X), clockwise seen from above.
		{"z", [3]float64{0, 0, quarter}, mathutil.Vec3{0, 1, 0}, mathutil.Vec3{1, 0, 0}},
		{"x", [3]float64{quarter, 0, 0}, mathutil.Vec3{0, 1, 0}, mathutil.Vec3{0, 0, -1}},
		{"y", [3]float64{0, quarter, 0}, mathutil.Vec3{1, 0, 0}, mathutil.Vec3{0, 0, 1}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			near(t, mathutil.TransformDirection(Clockwise(c.angles), c.in), c.want)
		})
	}
}

func TestRefMatrix(t *testing.T) {
	ref := esp.Ref{Position: [3]float64{10, 20, 30}, Rotation: [3]float64{0, 0, math.Pi / 2}, Scale: 2}
	near(t, mathutil.TransformPosition(refMatrix(ref, Clockwise), mathutil.Vec3{0, 1, 0}), mathutil.Vec3{12, 20, 30})
}

func TestSkipReason(t *testing.T) {
	chair := &esp.Base{EditorID: "Chair01", Model: `Furniture\Chair01.nif`}
	cases := []struct {
		name string
		ref  esp.Ref
		base *esp.Base
		want string
	}{
		{"kept", esp.Ref{Sig: "REFR"}, chair, ""},
		{"disabled", esp.Ref{Sig: "REFR", Disabled: true}, chair, "disabled"},
		{"actor", esp.Ref{Sig: "ACHR"}, chair, "actor"},
		{"unknown base", esp.Ref{Sig: "REFR"}, nil, "base not found"},
		{"no model", esp.Ref{Sig: "REFR"}, &esp.Base{EditorID: "Light"}, "no model"},
		{"marker by id", esp.Ref{Sig: "REFR"}, &esp.Base{EditorID: "XMarkerHeading", Model: "x.nif"}, "editor-only"},
		{"fx by model", esp.Ref{Sig: "REFR"}, &esp.Base{EditorID: "Dust", Model: `Effects\FXDustDrop01.nif`}, "editor-only"},
		{"roombound", esp.Ref{Sig: "REFR"}, &esp.Base{EditorID: "RoomBound", Model: "r.nif"}, "editor-only"},
	}
	for _, c := range cases {
		if got := skipReason(c.ref, c.base); got != c.want {
			t.Errorf("%s: got %q, want %q", c.name, got, c.want)
		}
	}
}

func TestNonDiffuse(t *testing.T) {
	cases := map[string]struct {
		texture string
		flags1  uint32
		want    bool
	}{
		"diffuse":    {`textures\clutter\bowl01.dds`, 0, false},
		"_d diffuse": {`textures\dlc02\heartstone1_d.dds`, 0, false},
		"normal":     {`textures\effects\VaporTileNormal_n.dds`, 0, true},
		"glow":       {`textures\x\soulgems01_g.dds`, 0, true},
		"cubemap":    {`textures\cubemaps\bronze_e.dds`, 0, true},
		"refraction": {`textures\clutter\glass.dds`, flagRefraction, true},
	}
	for name, c := range cases {
		shape := &nif.Shape{Textures: []string{c.texture}, ShaderFlags1: c.flags1}
		if got := nonDiffuse(shape); got != c.want {
			t.Errorf("%s: got %v, want %v", name, got, c.want)
		}
	}
}
