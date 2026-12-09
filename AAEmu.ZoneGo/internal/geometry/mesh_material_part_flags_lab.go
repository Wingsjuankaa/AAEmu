package geometry

import "fmt"

// MeshMaterialEffectsLab contains only the accumulation performed by300400d0
// for a primary mesh with explicit material bytes. These bits are ORed into a
// StatObj; they do not replace its other flags or certify its current state.
type MeshMaterialEffectsLab struct {
	StatObjFlagsOR uint32
	BreakableIndex int32
}

// ProjectMeshMaterialEffectsLab shares the existing blob and source catalog.
// It does not retain either, copy material arrays or allocate per triangle.
// The profile requires every consumed Physics word to be known. Missing bytes,
// signed-negative indices and unknown words fail atomically, never as absence.
func ProjectMeshMaterialEffectsLab(blob *PhysicalBlob, material *SourceMaterialSurfacesLab) (MeshMaterialEffectsLab, error) {
	if blob == nil || material == nil || material.Count() == 0 {
		return MeshMaterialEffectsLab{}, ErrFreshSurfaceFlagsLab
	}
	header, err := blob.MeshHeader()
	if err != nil || header.TriangleCount == 0 || !blob.HasMaterials() {
		return MeshMaterialEffectsLab{}, fmt.Errorf("%w: primary mesh material stream", ErrFreshSurfaceFlagsLab)
	}
	result := MeshMaterialEffectsLab{BreakableIndex: -1}
	for i := uint32(0); i < header.TriangleCount; i++ {
		raw, present, err := blob.Material(int(i))
		if err != nil {
			return MeshMaterialEffectsLab{}, err
		}
		surface, err := material.ResolveMeshByte(raw, present)
		if err != nil || !surface.PhysicsFlagsKnown {
			return MeshMaterialEffectsLab{}, fmt.Errorf("%w: triangle %d surface physics word", ErrFreshSurfaceFlagsLab, i)
		}
		word := surface.PhysicsFlags >> 16
		if surface.TypeFlags&8 != 0 {
			word |= 0x10000
		}
		if surface.PhysicsFlags&0x400 != 0 {
			word |= 0x20000
		}
		if word&0x10000 != 0 {
			result.StatObjFlagsOR |= 0x80
		}
		if word&0x20000 != 0 {
			result.StatObjFlagsOR |= 0x100
		}
		index := int32(word&0xffff) - 1
		if index > result.BreakableIndex {
			result.BreakableIndex = index
		}
	}
	return result, nil
}

// CompoundPrimaryFlagsInputLab supplies the explicit branch facts consumed by
// 300442f0. PriorRequestFlags matters when BreakageDisabled is true: the native
// loop can retain the previous request word, initially1fdff before that loop.
// HasPlayerCollisionChild is the earlier exact-name scan, not a CGF flag.
// StatObjFlags and ModelFlags are distinct words at1d8 and1d4, respectively.
type CompoundPrimaryFlagsInputLab struct {
	PriorRequestFlags       uint32
	StatObjFlags            uint32
	ModelFlags              uint32
	BreakageDisabled        bool
	HasPlayerCollisionChild bool
	ChildName               string
}

type PrimaryPartFlagsLab struct {
	Request uint32
	Stored  uint32
}

// ProjectCompoundPrimaryPartFlagsLab ports the integer stores before a child's
// group1000 AddGeometry and35055ff0's storage mask. This is a value projection,
// not an entity/part installer, accepted AddGeometry return or live World flag.
func ProjectCompoundPrimaryPartFlagsLab(in CompoundPrimaryFlagsInputLab) PrimaryPartFlagsLab {
	flags := in.PriorRequestFlags
	if in.StatObjFlags&0x80 != 0 {
		flags = 0x40
	} else if !in.BreakageDisabled {
		flags = 0x18fff
		if in.HasPlayerCollisionChild {
			flags = 0x18ffd
			if in.ChildName == "colltype_player" {
				flags = 2
			}
		}
	}
	if in.ModelFlags&0x400 != 0 {
		flags &^= 2
	}
	if in.StatObjFlags&0x100 != 0 {
		flags |= 0x800000
	}
	return PrimaryPartFlagsLab{Request: flags, Stored: flags & 0xfffdffff}
}

// ProjectBrushMaterialPartFlagsLab ports3010f9e0 for an explicit NONNULL flat
// override and3506ef20's selected bulk-part flag update. The caller supplies
// the current brush14 word AFTER30110b30 has considered runtime material flags.
// The first update uses AND0/OR0xa, before AND40/ffffffff:3010fa23 writes a
// QWORD, clearing the upper AND word as well as setting the lower OR word.
// All IDs in the override table take
// part in the vehicle-only test, even if no mesh triangle uses a given entry.
// It leaves table installation, selectors, call success and current lives to
// the owner. A nil/unknown override is not treated as an absent one.
func ProjectBrushMaterialPartFlagsLab(storedFlags, brushFlags uint32, override *SourceMaterialSurfacesLab) (uint32, error) {
	if override == nil || override.Count() == 0 {
		return 0, ErrFreshSurfaceFlagsLab
	}
	mask := ^uint32(0)
	for i := 0; i < override.Count(); i++ {
		surface, present := override.Surface(i)
		if !present {
			return 0, ErrFreshSurfaceFlagsLab
		}
		if surface.TypeFlags&8 != 0 {
			mask = 0x40
		}
	}
	if brushFlags&0x400000 != 0 {
		storedFlags = 0xa
	}
	return storedFlags & mask, nil
}
