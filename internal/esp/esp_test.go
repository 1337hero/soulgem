package esp

import (
	"bytes"
	"compress/zlib"
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

// The builders below write plugin bytes the way the Creation Kit lays them
// out, so the reader is pinned without shipping a game file.

func u32(v uint32) []byte { return binary.LittleEndian.AppendUint32(nil, v) }

func f32s(values ...float64) []byte {
	var out []byte
	for _, v := range values {
		out = binary.LittleEndian.AppendUint32(out, math.Float32bits(float32(v)))
	}
	return out
}

func zs(s string) []byte { return append([]byte(s), 0) }

func sub(sig string, data []byte) []byte {
	out := append([]byte(sig), binary.LittleEndian.AppendUint16(nil, uint16(len(data)))...)
	return append(out, data...)
}

func header(sig string, size, word1, word2 uint32) []byte {
	out := []byte(sig)
	for _, v := range []uint32{size, word1, word2, 0, 0} {
		out = binary.LittleEndian.AppendUint32(out, v)
	}
	return out
}

func rec(sig string, flags, id uint32, fields ...[]byte) []byte {
	data := bytes.Join(fields, nil)
	return append(header(sig, uint32(len(data)), flags, id), data...)
}

func compressedRec(sig string, flags, id uint32, fields ...[]byte) []byte {
	data := bytes.Join(fields, nil)
	var z bytes.Buffer
	w := zlib.NewWriter(&z)
	w.Write(data)
	w.Close()
	body := append(u32(uint32(len(data))), z.Bytes()...)
	return append(header(sig, uint32(len(body)), flags|flagCompressed, id), body...)
}

func grup(label uint32, groupType uint32, children ...[]byte) []byte {
	body := bytes.Join(children, nil)
	return append(header("GRUP", uint32(headerSize+len(body)), label, groupType), body...)
}

func top(sig string, children ...[]byte) []byte {
	return grup(binary.LittleEndian.Uint32([]byte(sig)), groupTop, children...)
}

func tes4(masters ...string) []byte {
	var fields [][]byte
	for _, master := range masters {
		fields = append(fields, sub("MAST", zs(master)), sub("DATA", make([]byte, 8)))
	}
	return rec("TES4", 0, 0, fields...)
}

// interiorCell nests a CELL and its temporary children the way the CELL top
// group does: block, sub-block, record, then the children group.
func interiorCell(cell []byte, cellID uint32, refs ...[]byte) []byte {
	children := grup(cellID, groupCellChildren, grup(cellID, 9, refs...))
	return top("CELL", grup(0, groupCellBlock, grup(0, groupCellSubBlock, cell, children)))
}

func refr(flags, id, base uint32, pos [3]float64, scale ...float64) []byte {
	fields := [][]byte{sub("NAME", u32(base)), sub("DATA", f32s(pos[0], pos[1], pos[2], 0, 0, 1.5))}
	for _, s := range scale {
		fields = append(fields, sub("XSCL", f32s(s)))
	}
	return rec("REFR", flags, id, fields...)
}

func writePlugin(t *testing.T, name string, parts ...[]byte) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, bytes.Join(parts, nil), 0o644); err != nil {
		t.Fatal(err)
	}
	return path
}

func masterFile(t *testing.T) string {
	lightData := append(u32(math.MaxUint32), u32(256)...)
	lightData = append(lightData, 255, 128, 0, 0)
	lightData = append(append(lightData, u32(0x400)...), f32s(1, 90)...)
	lightData = append(lightData, make([]byte, 48-len(lightData))...)
	return writePlugin(t, "Master.esm",
		tes4(),
		top("STAT", compressedRec("STAT", 0, 0x100,
			sub("EDID", zs("Bowl")), sub("MODL", zs(`Clutter\Bowl01.nif`)))),
		top("LIGH", rec("LIGH", 0, 0x101,
			sub("EDID", zs("Candle")), sub("DATA", lightData), sub("FNAM", f32s(2)))),
		interiorCell(compressedRec("CELL", 0, 0x200, sub("EDID", zs("TestHouse")), sub("FULL", zs("Test House"))), 0x200,
			refr(0, 0x300, 0x100, [3]float64{1, 2, 3}, 2),
			refr(flagDisabled, 0x301, 0x101, [3]float64{4, 5, 6}),
			refr(0, 0x302, 0x100, [3]float64{7, 8, 9}),
		),
	)
}

func TestLoadCellAndBases(t *testing.T) {
	w, err := Load(masterFile(t))
	if err != nil {
		t.Fatal(err)
	}
	cell, err := w.Cell("testhouse")
	if err != nil {
		t.Fatal(err)
	}
	if cell.EditorID != "TestHouse" || cell.Name != "Test House" || cell.FormID != (FormID{"master.esm", 0x200}) {
		t.Fatalf("cell = %+v", cell)
	}
	want := []Ref{
		{FormID: FormID{"master.esm", 0x300}, Sig: "REFR", Base: FormID{"master.esm", 0x100},
			Position: [3]float64{1, 2, 3}, Rotation: [3]float64{0, 0, 1.5}, Scale: 2},
		{FormID: FormID{"master.esm", 0x301}, Sig: "REFR", Base: FormID{"master.esm", 0x101},
			Position: [3]float64{4, 5, 6}, Rotation: [3]float64{0, 0, 1.5}, Scale: 1, Disabled: true},
		{FormID: FormID{"master.esm", 0x302}, Sig: "REFR", Base: FormID{"master.esm", 0x100},
			Position: [3]float64{7, 8, 9}, Rotation: [3]float64{0, 0, 1.5}, Scale: 1},
	}
	if !reflect.DeepEqual(cell.Refs, want) {
		t.Fatalf("refs = %+v", cell.Refs)
	}
	bowl, err := w.Base(FormID{"master.esm", 0x100})
	if err != nil || bowl.Sig != "STAT" || bowl.EditorID != "Bowl" || bowl.Model != `Clutter\Bowl01.nif` {
		t.Fatalf("bowl = %+v, %v", bowl, err)
	}
	candle, err := w.Base(FormID{"master.esm", 0x101})
	if err != nil {
		t.Fatal(err)
	}
	wantLight := Light{Time: -1, Radius: 256, Color: [4]uint8{255, 128, 0, 0}, Flags: 0x400, Falloff: 1, FOV: 90, Fade: 2}
	if *candle.Light != wantLight {
		t.Fatalf("light = %+v", *candle.Light)
	}
	if _, err := w.Base(FormID{"master.esm", 0x999}); !errors.Is(err, ErrNotFound) {
		t.Fatalf("missing base error = %v", err)
	}
}

// An overriding plugin repeats the CELL and contributes its own children:
// its version of a ref wins, a deleted override drops it, and a new ref's
// formID resolves to the plugin itself.
func TestOverrideMerging(t *testing.T) {
	master := masterFile(t)
	plugin := writePlugin(t, "Mod.esp",
		tes4("Master.esm"),
		interiorCell(rec("CELL", 0, 0x200, sub("EDID", zs("TestHouse"))), 0x200,
			refr(0, 0x300, 0x100, [3]float64{10, 20, 30}),
			refr(flagDeleted, 0x301, 0, [3]float64{}),
			refr(0, 0x01000400, 0x100, [3]float64{0, 0, 0}),
		),
	)
	w, err := Load(master, plugin)
	if err != nil {
		t.Fatal(err)
	}
	cell, err := w.Cell("TestHouse")
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	for _, ref := range cell.Refs {
		got = append(got, ref.FormID.String())
	}
	if strings.Join(got, " ") != "master.esm:000300 master.esm:000302 mod.esp:000400" {
		t.Fatalf("merged refs = %v", got)
	}
	if cell.Refs[0].Position != [3]float64{10, 20, 30} || cell.Refs[2].Base != (FormID{"master.esm", 0x100}) {
		t.Fatalf("override did not win: %+v", cell.Refs)
	}
	masters, err := Masters(plugin)
	if err != nil || !reflect.DeepEqual(masters, []string{"Master.esm"}) {
		t.Fatalf("Masters = %v, %v", masters, err)
	}
}

func TestFieldsExtendedSize(t *testing.T) {
	big := bytes.Repeat([]byte{7}, 70000)
	data := bytes.Join([][]byte{
		sub("XXXX", u32(uint32(len(big)))),
		append([]byte("NVNM\x00\x00"), big...),
		sub("EDID", zs("After")),
	}, nil)
	fs, err := fields("test", data)
	if err != nil {
		t.Fatal(err)
	}
	if len(fs) != 2 || fs[0].sig != "NVNM" || len(fs[0].data) != len(big) || zstring(fs[1].data) != "After" {
		t.Fatalf("fields = %d, first %s %d bytes", len(fs), fs[0].sig, len(fs[0].data))
	}
}

func nvnm(trailing int) []byte {
	parts := [][]byte{
		u32(12), u32(0xA5E9A03C), u32(0), u32(0x200), // version, CRC, no worldspace, parent cell
		u32(3), f32s(0, 0, 0, 1, 0, 0, 0, 1, 0),
		u32(1), {0, 0, 1, 0, 2, 0}, make([]byte, 10),
		u32(1), make([]byte, 10), // edge link
		u32(0),                  // door triangles
		u32(1), make([]byte, 2), // cover triangle
		u32(1), f32s(1, 1, 0, 0, 0, 1, 1, 0), // grid divisor, max distances, bounds
		u32(1), {0, 0}, // the one grid cell
		make([]byte, trailing),
	}
	return bytes.Join(parts, nil)
}

func TestParseNVNM(t *testing.T) {
	nav, err := parseNVNM(nvnm(0))
	if err != nil {
		t.Fatal(err)
	}
	if len(nav.Verts) != 3 || nav.Verts[1] != [3]float64{1, 0, 0} || !reflect.DeepEqual(nav.Tris, [][3]uint16{{0, 1, 2}}) {
		t.Fatalf("navmesh = %+v", nav)
	}
	if _, err := parseNVNM(nvnm(2)); err == nil {
		t.Fatal("trailing bytes were not reported")
	}
}
