package glb

import (
	"os"
	"path/filepath"
	"testing"

	"soulgem/internal/mathutil"
)

func TestReshape(t *testing.T) {
	tests := []struct {
		name, json string
		want       mathutil.Vec3
		wantErr    bool
	}{
		{"moves named shape", `{"Head":[[1,0,-2]]}`, mathutil.Vec3{2, 1, -1}, false},
		{"rejects vertex count mismatch", `{"Head":[[1,0,0],[0,0,0]]}`, mathutil.Vec3{}, true},
		{"rejects unknown shape", `{"Haed":[[1,0,0]]}`, mathutil.Vec3{}, true},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "shape.json")
			if err := os.WriteFile(path, []byte(test.json), 0o644); err != nil {
				t.Fatal(err)
			}
			original := []mathutil.Vec3{{1, 1, 1}}
			parts := []loading{{Part: Part{Name: "Head", Positions: original}}}
			err := reshape(parts, path)
			if (err != nil) != test.wantErr {
				t.Fatalf("err = %v, wantErr %v", err, test.wantErr)
			}
			if !test.wantErr && parts[0].Positions[0] != test.want {
				t.Fatalf("got %v, want %v", parts[0].Positions[0], test.want)
			}
			if original[0] != (mathutil.Vec3{1, 1, 1}) {
				t.Fatal("source positions were mutated")
			}
		})
	}
}
