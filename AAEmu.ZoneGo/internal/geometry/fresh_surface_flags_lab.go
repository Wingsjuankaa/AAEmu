package geometry

import (
	"encoding/hex"
	"encoding/xml"
	"errors"
	"fmt"
	"strconv"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

var ErrFreshSurfaceFlagsLab = errors.New("fresh source surface flags lab profile")

// FreshSurfaceFlagsLab describes a first successful load, not a snapshot of a
// retail singleton. Type flags come from301cd7f0/301cc130; PhysicsFlags is the
// word passed to35077020 only when the source has a Physics child. Without
// that child the World table entry is UNKNOWN, not a fabricated zero default.
type FreshSurfaceFlagsLab struct {
	Name              string
	NativeID          uint16
	TypeFlags         uint32
	PhysicsFlags      uint32
	PhysicsFlagsKnown bool
}

// One immutable catalog is shared by materials/parts/actors. Lookups return
// values and never expose the slices/map. Source XML bytes are not retained.
type FreshSurfaceCatalogLab struct {
	sha    [32]byte
	rows   []FreshSurfaceFlagsLab
	byName map[string]uint16
	byID   [256]uint16 // index+1, zero means absent
}

type surfacePhysicsXMLLab struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
}

type surfaceXMLLab struct {
	XMLName xml.Name
	Attrs   []xml.Attr             `xml:",any,attr"`
	Physics []surfacePhysicsXMLLab `xml:"Physics"`
}

func sourceInt32Lab(attrs map[string]string, name string, fallback int32) (int32, error) {
	s, ok := attrs[name]
	if !ok {
		return fallback, nil
	}
	v, err := strconv.ParseInt(s, 10, 32)
	if err != nil {
		return 0, fmt.Errorf("%w: %s integer", ErrFreshSurfaceFlagsLab, name)
	}
	return int32(v), nil
}

// The admitted XML profile uses literal0/1 for these booleans. Other spellings
// remain unsupported rather than being interpreted by a guessed Cry XML parser.
func sourceBool01Lab(attrs map[string]string, name string) (bool, error) {
	s, ok := attrs[name]
	if !ok || s == "0" {
		return false, nil
	}
	if s != "1" {
		return false, fmt.Errorf("%w: %s boolean", ErrFreshSurfaceFlagsLab, name)
	}
	return true, nil
}

// LoadFreshSurfaceCatalogLab models301cc130's cleared registry: existing
// mat_default atID0, other unique source names allocated from100 in XML order.
// The safe ID lookup profile stops at254 (301cb750 returns default for255).
// It requires successful allocation/registration and no reload or mutation.
// It establishes source facts, not NativeEligibility/World readiness.
func LoadFreshSurfaceCatalogLab(path, expectedSHA string) (*FreshSurfaceCatalogLab, error) {
	body, err := asset.Read(path, expectedSHA, 256<<10)
	if err != nil {
		return nil, err
	}
	var document struct {
		XMLName xml.Name        `xml:"SurfaceTypes"`
		Rows    []surfaceXMLLab `xml:"SurfaceType"`
	}
	if err := xml.Unmarshal(body, &document); err != nil || document.XMLName.Space != "" || len(document.Rows) < 1 || len(document.Rows) > 156 {
		return nil, fmt.Errorf("%w: XML/count", ErrFreshSurfaceFlagsLab)
	}
	c := &FreshSurfaceCatalogLab{rows: make([]FreshSurfaceFlagsLab, 0, len(document.Rows)), byName: make(map[string]uint16, len(document.Rows))}
	digest, _ := hex.DecodeString(expectedSHA) // asset.Read verified exact SHA encoding.
	copy(c.sha[:], digest)
	nextID := uint16(100)
	for _, row := range document.Rows {
		if row.XMLName.Space != "" || len(row.Physics) > 1 {
			return nil, fmt.Errorf("%w: surface name/Physics", ErrFreshSurfaceFlagsLab)
		}
		seenAttrs := make(map[string]bool, len(row.Attrs)+1)
		name := ""
		for _, a := range row.Attrs {
			if a.Name.Space != "" || seenAttrs[a.Name.Local] {
				return nil, fmt.Errorf("%w: surface attributes", ErrFreshSurfaceFlagsLab)
			}
			seenAttrs[a.Name.Local] = true
			if a.Name.Local == "name" {
				name = a.Value
			}
		}
		if name == "" || len(name) > 128 {
			return nil, fmt.Errorf("%w: surface name", ErrFreshSurfaceFlagsLab)
		}
		if _, found := c.byName[name]; found {
			return nil, fmt.Errorf("%w: duplicate surface", ErrFreshSurfaceFlagsLab)
		}
		value := FreshSurfaceFlagsLab{Name: name}
		if name != "mat_default" {
			if nextID > 254 {
				return nil, fmt.Errorf("%w: ID budget", ErrFreshSurfaceFlagsLab)
			}
			value.NativeID = nextID
			nextID++
		}
		if len(row.Physics) == 1 {
			physics := row.Physics[0]
			if physics.XMLName.Space != "" {
				return nil, ErrFreshSurfaceFlagsLab
			}
			attrs := make(map[string]string, len(physics.Attrs))
			for _, a := range physics.Attrs {
				if _, duplicate := attrs[a.Name.Local]; duplicate || a.Name.Space != "" {
					return nil, fmt.Errorf("%w: ambiguous Physics attribute", ErrFreshSurfaceFlagsLab)
				}
				attrs[a.Name.Local] = a.Value
			}
			for _, flag := range []struct {
				name string
				bit  uint32
			}{{"no_collide", 4}, {"vehicle_only_collisions", 8}, {"can_shatter", 0x10}} {
				on, err := sourceBool01Lab(attrs, flag.name)
				if err != nil {
					return nil, err
				}
				if on {
					value.TypeFlags |= flag.bit
				}
			}
			pierce, err := sourceInt32Lab(attrs, "pierceability", 0)
			if err != nil {
				return nil, err
			}
			breakID, err := sourceInt32Lab(attrs, "breakable_id", -1)
			if err != nil {
				return nil, err
			}
			energy, err := sourceInt32Lab(attrs, "break_energy", 0)
			if err != nil {
				return nil, err
			}
			value.PhysicsFlags = uint32((int64(breakID)+1)*0x10000) | uint32(pierce)
			if energy != 0 {
				value.PhysicsFlags |= 0x400
			}
			value.PhysicsFlagsKnown = true
		}
		index := uint16(len(c.rows))
		c.byName[value.Name], c.byID[value.NativeID] = index, index+1
		c.rows = append(c.rows, value)
	}
	if _, found := c.byName["mat_default"]; !found {
		return nil, fmt.Errorf("%w: explicit default source missing", ErrFreshSurfaceFlagsLab)
	}
	return c, nil
}

func (c *FreshSurfaceCatalogLab) SourceSHA256() [32]byte {
	if c == nil {
		return [32]byte{}
	}
	return c.sha
}

func (c *FreshSurfaceCatalogLab) Count() int {
	if c == nil {
		return 0
	}
	return len(c.rows)
}

// LookupExact does not silently qualify the native unknown-name fallback.
func (c *FreshSurfaceCatalogLab) LookupExact(name string) (FreshSurfaceFlagsLab, bool) {
	if c == nil {
		return FreshSurfaceFlagsLab{}, false
	}
	i, found := c.byName[name]
	if !found {
		return FreshSurfaceFlagsLab{}, false
	}
	return c.rows[i], true
}

func (c *FreshSurfaceCatalogLab) LookupID(id uint16) (FreshSurfaceFlagsLab, bool) {
	if c == nil || id > 254 || c.byID[id] == 0 {
		return FreshSurfaceFlagsLab{}, false
	}
	return c.rows[c.byID[id]-1], true
}
