package esp

import (
	"fmt"

	"soulgem/internal/binread"
)

// parseBase reads the fields every placeable record shares: EDID and MODL,
// plus light parameters when the record is a LIGH.
func parseBase(loc location, id FormID) (*Base, error) {
	fs, err := recordFields(loc.plugin, loc.entry)
	if err != nil {
		return nil, err
	}
	base := &Base{FormID: id, Sig: loc.entry.sig}
	if base.Sig == "LIGH" {
		base.Light = &Light{}
	}
	for _, f := range fs {
		switch f.sig {
		case "EDID":
			base.EditorID = zstring(f.data)
		case modelField(base.Sig):
			base.Model = zstring(f.data)
		case "DATA", "FNAM":
			if base.Light == nil {
				continue
			}
			if err := readLightField(base.Light, f); err != nil {
				return nil, fmt.Errorf("LIGH %s: %w", id, err)
			}
		}
	}
	return base, nil
}

// readLightField reads the leading part of LIGH DATA (48 bytes; the rest is
// flicker, value and weight) and the FNAM fade.
func readLightField(light *Light, f field) error {
	c := binread.New("LIGH."+f.sig, f.data)
	if f.sig == "FNAM" {
		light.Fade = c.F32()
		return c.Err()
	}
	light.Time = c.I32()
	light.Radius = c.U32()
	copy(light.Color[:], c.Bytes(4))
	light.Flags = c.U32()
	light.Falloff = c.F32()
	light.FOV = c.F32()
	return c.Err()
}

// modelField names the subrecord holding a record's world model. ARMO is the
// exception: its MODL fields are armature formIDs and MOD2 is the male
// ground model.
func modelField(sig string) string {
	if sig == "ARMO" {
		return "MOD2"
	}
	return "MODL"
}
