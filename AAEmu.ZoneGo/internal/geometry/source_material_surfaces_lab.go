package geometry

import (
	"encoding/hex"
	"encoding/xml"
	"fmt"
	"strconv"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
)

type sourceMaterialXMLLab struct {
	XMLName xml.Name
	Attrs   []xml.Attr `xml:",any,attr"`
	Groups  []struct {
		XMLName   xml.Name
		Materials []sourceMaterialXMLLab `xml:"Material"`
	} `xml:"SubMaterials"`
}

func sourceMaterialAttrsLab(row sourceMaterialXMLLab) (uint64, string, error) {
	attrs := make(map[string]string, len(row.Attrs))
	for _, a := range row.Attrs {
		if _, duplicate := attrs[a.Name.Local]; duplicate || a.Name.Space != "" {
			return 0, "", fmt.Errorf("%w: material attributes", ErrFreshSurfaceFlagsLab)
		}
		attrs[a.Name.Local] = a.Value
	}
	flags, err := strconv.ParseUint(attrs["MtlFlags"], 10, 32)
	if err != nil {
		return 0, "", fmt.Errorf("%w: material flags", ErrFreshSurfaceFlagsLab)
	}
	return flags, attrs["SurfaceType"], nil
}

// A source table for the fresh, flat material profile, using301c6200's source
// references and301c05c0's direct child/root table rule. It retains ONE shared
// catalog reference, source identities and up to32 IDs, not copies per triangle
// or actor. It is not an observed/installed CMatInfo or part material override.
type SourceMaterialSurfacesLab struct {
	sha     [32]byte
	catalog *FreshSurfaceCatalogLab
	ids     [32]uint16
	count   uint8
	flags   uint32
}

func LoadSourceMaterialSurfacesLab(path, expectedSHA string, catalog *FreshSurfaceCatalogLab) (*SourceMaterialSurfacesLab, error) {
	if catalog == nil || catalog.Count() == 0 {
		return nil, fmt.Errorf("%w: surface catalog required", ErrFreshSurfaceFlagsLab)
	}
	body, err := asset.Read(path, expectedSHA, 256<<10)
	if err != nil {
		return nil, err
	}
	var root sourceMaterialXMLLab
	if err := xml.Unmarshal(body, &root); err != nil || root.XMLName.Local != "Material" || root.XMLName.Space != "" || len(root.Groups) > 1 {
		return nil, fmt.Errorf("%w: material XML", ErrFreshSurfaceFlagsLab)
	}
	flags, _, err := sourceMaterialAttrsLab(root)
	if err != nil {
		return nil, fmt.Errorf("%w: material flags", ErrFreshSurfaceFlagsLab)
	}
	rows := []sourceMaterialXMLLab{root}
	children := false
	if len(root.Groups) == 1 && root.Groups[0].XMLName.Space != "" {
		return nil, ErrFreshSurfaceFlagsLab
	}
	if len(root.Groups) != 0 && len(root.Groups[0].Materials) != 0 {
		if flags&0x100 == 0 {
			return nil, fmt.Errorf("%w: children without multi-material flag", ErrFreshSurfaceFlagsLab)
		}
		rows = root.Groups[0].Materials
		children = true
	}
	if len(rows) > 32 {
		return nil, fmt.Errorf("%w: material table budget", ErrFreshSurfaceFlagsLab)
	}
	result := &SourceMaterialSurfacesLab{catalog: catalog, count: uint8(len(rows)), flags: uint32(flags)}
	digest, _ := hex.DecodeString(expectedSHA)
	copy(result.sha[:], digest)
	for i, row := range rows {
		if row.XMLName.Space != "" || (children && len(row.Groups) != 0) {
			return nil, fmt.Errorf("%w: nested material outside flat profile", ErrFreshSurfaceFlagsLab)
		}
		rowFlags, name, err := sourceMaterialAttrsLab(row)
		if err != nil {
			return nil, err
		}
		if children {
			if rowFlags&0x100 != 0 {
				return nil, fmt.Errorf("%w: child material flags", ErrFreshSurfaceFlagsLab)
			}
		}
		if name == "" || (!children && flags&0x100 != 0) {
			name = "mat_default" //301c35d0 initializes+28=0; empty name selects default.
		}
		surface, found := catalog.LookupExact(name)
		if !found {
			return nil, fmt.Errorf("%w: unresolved surface %q", ErrFreshSurfaceFlagsLab, name)
		}
		result.ids[i] = surface.NativeID
	}
	return result, nil
}

func (m *SourceMaterialSurfacesLab) SourceSHA256() [32]byte {
	if m == nil {
		return [32]byte{}
	}
	return m.sha
}

func (m *SourceMaterialSurfacesLab) SurfaceSourceSHA256() [32]byte {
	if m == nil {
		return [32]byte{}
	}
	return m.catalog.SourceSHA256()
}

func (m *SourceMaterialSurfacesLab) Count() int {
	if m == nil {
		return 0
	}
	return int(m.count)
}

// RootFlagsRaw returns the validated source MtlFlags word. Additional runtime
// creation flags, reloads and overrides are not inferred from this source word.
func (m *SourceMaterialSurfacesLab) RootFlagsRaw() (uint32, bool) {
	if m == nil || m.count == 0 {
		return 0, false
	}
	return m.flags, true
}

func (m *SourceMaterialSurfacesLab) Surface(slot int) (FreshSurfaceFlagsLab, bool) {
	if m == nil || slot < 0 || slot >= int(m.count) {
		return FreshSurfaceFlagsLab{}, false
	}
	return m.catalog.LookupID(m.ids[slot])
}

// ResolveMeshByte models300400d0's signed source-byte lookup for a mesh with
// material bytes: nonnegative out-of-table values select entry0. High-bit
// bytes would index negatively in the original; this safe profile rejects them.
// Missing bytes are not replaced with0. Other GetData/primitive paths differ.
func (m *SourceMaterialSurfacesLab) ResolveMeshByte(raw byte, present bool) (FreshSurfaceFlagsLab, error) {
	if m == nil || m.count == 0 || !present || raw >= 128 {
		return FreshSurfaceFlagsLab{}, fmt.Errorf("%w: mesh material byte", ErrFreshSurfaceFlagsLab)
	}
	slot := int(raw)
	if slot >= int(m.count) {
		slot = 0
	}
	value, found := m.Surface(slot)
	if !found {
		return FreshSurfaceFlagsLab{}, ErrFreshSurfaceFlagsLab
	}
	return value, nil
}
