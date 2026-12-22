package esp

import (
	"fmt"

	"soulgem/internal/binread"
)

// merged keeps overrides in first-seen order: a later plugin replaces a
// record in place, and a deleted override removes it.
type merged[T any] struct {
	order []FormID
	items map[FormID]T
	known map[FormID]bool
}

func (m *merged[T]) put(id FormID, v T) {
	if m.items == nil {
		m.items, m.known = make(map[FormID]T), make(map[FormID]bool)
	}
	if !m.known[id] {
		m.known[id] = true
		m.order = append(m.order, id)
	}
	m.items[id] = v
}

func (m *merged[T]) remove(id FormID) { delete(m.items, id) }

func (m *merged[T]) list() []T {
	var out []T
	for _, id := range m.order {
		if v, ok := m.items[id]; ok {
			out = append(out, v)
		}
	}
	return out
}

type cellChildren struct {
	placed merged[Ref]
	navs   merged[Navmesh]
}

func (c *cellChildren) refs() []Ref          { return c.placed.list() }
func (c *cellChildren) navmeshes() []Navmesh { return c.navs.list() }

func mergeChildren(groups []location) (*cellChildren, error) {
	out := &cellChildren{}
	for _, g := range groups {
		if err := out.add(g.plugin, g.entry); err != nil {
			return nil, fmt.Errorf("%s: %w", g.plugin.name, err)
		}
	}
	return out, nil
}

// add walks a cell-children group and its persistent/temporary subgroups.
func (out *cellChildren) add(p *plugin, g entry) error {
	return walk(binread.New(p.name, p.data), g.body(), g.end(), func(e entry) error {
		if e.isGroup() {
			return out.add(p, e)
		}
		id := p.resolve(e.rawID())
		if e.flags()&flagDeleted != 0 {
			out.placed.remove(id)
			out.navs.remove(id)
			return nil
		}
		switch e.sig {
		case "REFR", "ACHR":
			return out.addRef(p, e, id)
		case "NAVM":
			return out.addNavmesh(p, e, id)
		}
		return nil
	})
}

func (out *cellChildren) addRef(p *plugin, e entry, id FormID) error {
	fs, err := recordFields(p, e)
	if err != nil {
		return err
	}
	ref := Ref{FormID: id, Sig: e.sig, Scale: 1, Disabled: e.flags()&flagDisabled != 0}
	for _, f := range fs {
		c := binread.New(e.sig+"."+f.sig, f.data)
		switch f.sig {
		case "NAME":
			ref.Base = p.resolve(c.U32())
		case "DATA":
			ref.Position = vec3(c)
			ref.Rotation = vec3(c)
		case "XSCL":
			ref.Scale = c.F32()
		}
		if err := c.Err(); err != nil {
			return fmt.Errorf("%s %s: %w", e.sig, id, err)
		}
	}
	out.placed.put(id, ref)
	return nil
}

func (out *cellChildren) addNavmesh(p *plugin, e entry, id FormID) error {
	fs, err := recordFields(p, e)
	if err != nil {
		return err
	}
	for _, f := range fs {
		if f.sig != "NVNM" {
			continue
		}
		nav, err := parseNVNM(f.data)
		if err != nil {
			return fmt.Errorf("NAVM %s: %w", id, err)
		}
		nav.FormID = id
		out.navs.put(id, nav)
	}
	return nil
}

func recordFields(p *plugin, e entry) ([]field, error) {
	data, err := recordData(p.data, e)
	if err != nil {
		return nil, err
	}
	fs, err := fields(fmt.Sprintf("%s %08X", e.sig, e.rawID()), data)
	if err != nil {
		return nil, err
	}
	return fs, nil
}

func vec3(c *binread.Cursor) [3]float64 { return [3]float64{c.F32(), c.F32(), c.F32()} }

// parseNVNM reads navmesh geometry and walks the rest of the structure only to
// prove the layout: it must end exactly at the subrecord's end.
func parseNVNM(data []byte) (Navmesh, error) {
	c := binread.New("NVNM", data)
	c.Skip(4) // version
	c.Skip(4) // pathing-cell CRC
	c.Skip(8) // parent worldspace; then parent cell, or grid Y/X when exterior
	var nav Navmesh
	nav.Verts = make([][3]float64, c.Count(int(c.U32()), 12, "vertex"))
	for i := range nav.Verts {
		nav.Verts[i] = vec3(c)
	}
	nav.Tris = make([][3]uint16, c.Count(int(c.U32()), 16, "triangle"))
	for i := range nav.Tris {
		nav.Tris[i] = [3]uint16{c.U16(), c.U16(), c.U16()}
		c.Skip(10) // three edge links, flags, cover flags
	}
	skipArray(c, 10, "edge link")     // type u32, navmesh formID, triangle i16
	skipArray(c, 10, "door triangle") // triangle i16, crc u32, door ref formID
	skipArray(c, 2, "cover triangle")
	skipGrid(c)
	if c.Failed() {
		return nav, c.Err()
	}
	if c.Remaining() != 0 {
		return nav, fmt.Errorf("NVNM has %d unparsed trailing bytes", c.Remaining())
	}
	return nav, nil
}

func skipArray(c *binread.Cursor, itemSize int, what string) {
	c.Skip(c.Count(int(c.U32()), itemSize, what) * itemSize)
}

// skipGrid passes the triangle lookup grid: a divisor, two max distances, the
// bounding box, then divisor^2 cells of triangle indices.
func skipGrid(c *binread.Cursor) {
	divisor := int(c.U32())
	c.Skip(4 * 8)
	for range c.Count(divisor*divisor, 4, "grid cell") {
		skipArray(c, 2, "grid triangle")
	}
}
