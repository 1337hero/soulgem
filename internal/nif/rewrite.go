package nif

import (
	"encoding/binary"
	"fmt"
	"math"
	"slices"

	"soulgem/internal/mathutil"
)

// Edit describes changes Rewrite makes to a copy of a file. Nil fields leave
// that part alone.
type Edit struct {
	// Name and Texture map each string-table entry and texture path.
	Name, Texture func(string) string
	// Move holds bind-pose offsets per vertex, keyed by the shape's own name.
	// Only LE shapes (NiTriShape) can be moved.
	Move     map[string][]mathutil.Vec3
	HairTint *mathutil.Vec3
}

// Rewrite returns the file with edit applied. Block order, topology, weights
// and everything else it does not name are carried over byte for byte.
func (f *File) Rewrite(edit Edit) ([]byte, error) {
	data := slices.Clone(f.data)
	replaced := make(map[int][]byte)
	for _, shape := range f.Shapes {
		if moves, ok := edit.Move[shape.Name]; ok {
			if err := shape.move(data, moves); err != nil {
				return nil, err
			}
		}
		if edit.HairTint != nil && shape.hairTintAt != 0 {
			putVec3(data[shape.hairTintAt:], *edit.HairTint)
		}
		if edit.Texture != nil && shape.textureBlock >= 0 {
			replaced[shape.textureBlock] = textureSet(shape.Textures, edit.Texture)
		}
	}

	out := slices.Clone(data[:f.stringsAt])
	names := slices.Clone(f.strings)
	longest := int(binary.LittleEndian.Uint32(data[f.stringsAt+4:]))
	for i := range names {
		if edit.Name != nil {
			names[i] = edit.Name(names[i])
		}
		longest = max(longest, len(names[i]))
	}
	out = binary.LittleEndian.AppendUint32(out, uint32(len(names)))
	out = binary.LittleEndian.AppendUint32(out, uint32(longest))
	for _, name := range names {
		out = appendSized(out, name)
	}
	out = append(out, data[f.stringsEnd:f.stringsEnd+4]...)
	for i, start := range f.blockOffsets {
		sizeAt := f.sizesAt + 4*i
		size := int(binary.LittleEndian.Uint32(data[sizeAt:]))
		if start+size > len(data) {
			return nil, fmt.Errorf("block %d runs past the end of the file", i)
		}
		block := data[start : start+size]
		if replacement, ok := replaced[i]; ok {
			block = replacement
			binary.LittleEndian.PutUint32(out[sizeAt:], uint32(len(block)))
		}
		out = append(out, block...)
	}
	last := len(f.blockOffsets) - 1
	footer := f.blockOffsets[last] + int(binary.LittleEndian.Uint32(data[f.sizesAt+4*last:]))
	return append(out, data[footer:]...), nil
}

// move shifts stored vertices so their skinned bind pose moves by offsets.
func (s *Shape) move(data []byte, offsets []mathutil.Vec3) error {
	if s.positionsAt == 0 || len(s.SkinWeights) != len(offsets) {
		return fmt.Errorf("%s: cannot move %d vertices of a shape with %d weighted ones",
			s.Name, len(offsets), len(s.SkinWeights))
	}
	for v, offset := range offsets {
		var blend mathutil.Mat4
		total := 0.0
		for _, influence := range s.SkinWeights[v] {
			matrix := s.BoneMatrices[influence.Bone]
			for row := range 3 {
				for col := range 3 {
					blend[row][col] += matrix[row][col] * influence.Weight
				}
			}
			total += influence.Weight
		}
		if total == 0 {
			return fmt.Errorf("%s: vertex %d has no weights", s.Name, v)
		}
		for row := range 3 {
			for col := range 3 {
				blend[row][col] /= total
			}
		}
		blend[3][3] = 1
		local := mathutil.TransformDirection(mathutil.AffineInverse(blend), offset)
		at := data[s.positionsAt+12*v:]
		for axis := range local {
			stored := math.Float32frombits(binary.LittleEndian.Uint32(at[4*axis:]))
			local[axis] += float64(stored)
		}
		putVec3(at, local)
	}
	return nil
}

func putVec3(out []byte, value mathutil.Vec3) {
	for axis, v := range value {
		binary.LittleEndian.PutUint32(out[4*axis:], math.Float32bits(float32(v)))
	}
}

func appendSized(out []byte, value string) []byte {
	out = binary.LittleEndian.AppendUint32(out, uint32(len(value)))
	return append(out, value...)
}

func textureSet(paths []string, rename func(string) string) []byte {
	out := binary.LittleEndian.AppendUint32(nil, uint32(len(paths)))
	for _, path := range paths {
		if path != "" {
			path = rename(path)
		}
		out = appendSized(out, path)
	}
	return out
}
