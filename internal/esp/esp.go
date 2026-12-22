// Package esp reads Skyrim SE plugins (ESM/ESP) far enough to rebuild an
// interior cell: what is placed in it, where, and which mesh each placement
// draws.
//
// A plugin is a TES4 header record followed by top-level GRUPs, one per record
// type. Load walks each plugin once and only indexes: it records where every
// top-level record lives and which cell-children groups belong to which
// interior cell, reading no record contents except the CELL records it needs
// for editor IDs. Skyrim.esm is 250 MB, so everything else is parsed on demand
// by Cell and Base, which is also where compressed records get inflated.
//
// Units and axes are left as the game stores them: Z-up, 1 unit ~ 1.428 cm,
// rotations in radians.
package esp

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"

	"soulgem/internal/binread"
)

// ErrNotFound is returned by Cell and Base for an unknown editor ID or formID.
var ErrNotFound = errors.New("not found")

// FormID is a load-order-independent record key: the plugin that first
// defined the record (lowercased filename) plus its 24-bit local id.
type FormID struct {
	Plugin string
	Local  uint32
}

func (id FormID) String() string { return fmt.Sprintf("%s:%06X", id.Plugin, id.Local) }

type Ref struct {
	FormID FormID
	Sig    string // REFR or ACHR
	Base   FormID
	// Position is in game units; Rotation is Euler X, Y, Z in radians.
	Position, Rotation [3]float64
	Scale              float64
	Disabled           bool
}

type Navmesh struct {
	FormID FormID
	Verts  [][3]float64
	Tris   [][3]uint16
}

type Cell struct {
	FormID    FormID
	EditorID  string
	Name      string
	Refs      []Ref
	Navmeshes []Navmesh
}

type Base struct {
	FormID   FormID
	Sig      string
	EditorID string
	// Model is relative to meshes\, as the plugin stores it.
	Model string
	Light *Light
}

type Light struct {
	Time    int32 // -1 = infinite
	Radius  uint32
	Color   [4]uint8 // R, G, B, unused
	Flags   uint32
	Falloff float64
	FOV     float64
	Fade    float64
}

type plugin struct {
	name      string   // lowercased filename
	masters   []string // lowercased, in MAST order
	localized bool
	data      []byte
}

// resolve maps a plugin-relative formID to its global key. The top byte
// indexes this plugin's own master list; one past the end means the plugin
// itself.
// ponytail: ESL (0xFE) space is not decoded; no plugin we read is light.
func (p *plugin) resolve(raw uint32) FormID {
	index := int(raw >> 24)
	owner := p.name
	if index < len(p.masters) {
		owner = p.masters[index]
	}
	return FormID{owner, raw & 0xFFFFFF}
}

type location struct {
	plugin *plugin
	entry  entry
}

type cellEntry struct {
	editorID, name string
	children       []location // one cell-children GRUP per plugin, in load order
}

// World is a set of plugins merged in load order; later plugins win.
type World struct {
	records    map[FormID]location
	cells      map[FormID]*cellEntry
	cellByEDID map[string]FormID
}

// Load reads plugins in load order, masters first.
func Load(paths ...string) (*World, error) {
	w := &World{
		records:    make(map[FormID]location),
		cells:      make(map[FormID]*cellEntry),
		cellByEDID: make(map[string]FormID),
	}
	for _, path := range paths {
		p, err := openPlugin(path)
		if err != nil {
			return nil, err
		}
		if err := w.index(p); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	return w, nil
}

// Masters lists a plugin's masters in order, reading only its header.
func Masters(path string) ([]string, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	head := make([]byte, headerSize)
	if _, err := f.ReadAt(head, 0); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	size := binread.New(path, head[4:8]).U32()
	data := make([]byte, headerSize+int(size))
	if _, err := f.ReadAt(data, 0); err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	_, masters, err := readHeader(filepath.Base(path), data)
	return masters, err
}

func openPlugin(path string) (*plugin, error) {
	// ponytail: whole file in memory (~410 MB for vanilla masters); mmap if
	// that ever matters.
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	p, _, err := readHeader(filepath.Base(path), data)
	if err != nil {
		return nil, err
	}
	p.data = data
	return p, nil
}

// readHeader parses the TES4 record. Master names come back as written;
// plugin.masters holds the lowercased keys.
func readHeader(name string, data []byte) (*plugin, []string, error) {
	c := binread.New(name, data)
	e := readEntry(c)
	if c.Failed() || e.sig != "TES4" || e.end() > len(data) {
		return nil, nil, fmt.Errorf("%s: not a plugin (first record %q)", name, e.sig)
	}
	fs, err := fields(name, data[e.body():e.end()])
	if err != nil {
		return nil, nil, err
	}
	p := &plugin{name: lower(name), localized: e.flags()&flagLocalized != 0}
	var masters []string
	for _, f := range fs {
		if f.sig == "MAST" {
			masters = append(masters, zstring(f.data))
			p.masters = append(p.masters, lower(zstring(f.data)))
		}
	}
	return p, masters, nil
}

// index registers a plugin's top-level records and interior cells.
func (w *World) index(p *plugin) error {
	c := binread.New(p.name, p.data)
	first := readEntry(c)
	return walk(c, first.end(), len(p.data), func(top entry) error {
		if !top.isGroup() || top.groupType() != groupTop {
			return fmt.Errorf("top-level %s at %d is not a top GRUP", top.sig, top.off)
		}
		switch top.labelSig() {
		case "CELL":
			return w.indexCells(p, top)
		case "WRLD":
			return nil // exterior worldspaces are out of scope
		}
		return w.indexRecords(p, top)
	})
}

// indexRecords remembers where each record directly in a top group lives.
// Nested groups (DIAL's topic children) are skipped.
func (w *World) indexRecords(p *plugin, top entry) error {
	return walk(binread.New(p.name, p.data), top.body(), top.end(), func(e entry) error {
		if !e.isGroup() {
			w.records[p.resolve(e.rawID())] = location{p, e}
		}
		return nil
	})
}

// indexCells walks the interior CELL tree: blocks, sub-blocks, then each CELL
// record followed by its children group.
func (w *World) indexCells(p *plugin, g entry) error {
	c := binread.New(p.name, p.data)
	return walk(c, g.body(), g.end(), func(e entry) error {
		switch {
		case e.isGroup() && (e.groupType() == groupCellBlock || e.groupType() == groupCellSubBlock):
			return w.indexCells(p, e)
		case e.isGroup() && e.groupType() == groupCellChildren:
			cell := w.cell(p.resolve(e.label()))
			cell.children = append(cell.children, location{p, e})
		case e.sig == "CELL":
			return w.indexCell(p, e)
		}
		return nil
	})
}

func (w *World) cell(id FormID) *cellEntry {
	cell := w.cells[id]
	if cell == nil {
		cell = &cellEntry{}
		w.cells[id] = cell
	}
	return cell
}

func (w *World) indexCell(p *plugin, e entry) error {
	if e.flags()&flagDeleted != 0 {
		return nil
	}
	id := p.resolve(e.rawID())
	w.records[id] = location{p, e}
	data, err := recordData(p.data, e)
	if err != nil {
		return err
	}
	fs, err := fields(p.name, data)
	if err != nil {
		return fmt.Errorf("CELL %s: %w", id, err)
	}
	cell := w.cell(id)
	for _, f := range fs {
		switch {
		case f.sig == "EDID":
			cell.editorID = zstring(f.data)
		case f.sig == "FULL" && !p.localized:
			cell.name = zstring(f.data)
		}
	}
	if cell.editorID != "" {
		w.cellByEDID[lower(cell.editorID)] = id
	}
	return nil
}

// CellEditorIDs lists the editor IDs of every interior cell, sorted.
func (w *World) CellEditorIDs() []string {
	var out []string
	for _, cell := range w.cells {
		if cell.editorID != "" {
			out = append(out, cell.editorID)
		}
	}
	sort.Strings(out)
	return out
}

// Cell parses an interior cell's placed references and navmeshes, merged
// across every plugin that touches it.
func (w *World) Cell(editorID string) (*Cell, error) {
	id, ok := w.cellByEDID[lower(editorID)]
	if !ok {
		return nil, fmt.Errorf("cell %q: %w", editorID, ErrNotFound)
	}
	entry := w.cells[id]
	children, err := mergeChildren(entry.children)
	if err != nil {
		return nil, fmt.Errorf("cell %s: %w", editorID, err)
	}
	return &Cell{
		FormID: id, EditorID: entry.editorID, Name: entry.name,
		Refs: children.refs(), Navmeshes: children.navmeshes(),
	}, nil
}

// Base parses the record a reference places.
func (w *World) Base(id FormID) (*Base, error) {
	loc, ok := w.records[id]
	if !ok {
		return nil, fmt.Errorf("base %s: %w", id, ErrNotFound)
	}
	return parseBase(loc, id)
}
