package geometry

const (
	// 302225c0 passes body+0x27 to301b4620, which reads names at+0x10020.
	CompiledVoxelMaterialNamesBodyOffset uint32 = 0x27 + 0x10020
	CompiledVoxelMaterialNameBytes              = 64
	CompiledVoxelMaterialNameCount              = 32
)

// VoxelMaterialNameRawLab copies one archived name slot by value. It preserves
// every byte, including a missing NUL or nonzero suffix. It does not construct
// a string, resolve a material/surface or emulate CRT_stricmp/defaults.
// The existing immutable cell owner and8B/record index are shared; no dense
// voxel header is copied. Record extent validation can walk block lengths.
func (p *CompiledPlacements) VoxelMaterialNameRawLab(row, index int) ([64]byte, error) {
	var value [64]byte
	if p == nil || p.cell == nil || index < 0 || index >= CompiledVoxelMaterialNameCount {
		return value, ErrCompiledPlacements
	}
	m, e := p.Record(row)
	if e != nil || m.Kind != CompiledPlacementVoxel || m.Bytes < 4+CompiledVoxelHeaderBytes {
		return value, ErrCompiledPlacements
	}
	offset := uint64(m.FileOffset) + 4 + uint64(CompiledVoxelMaterialNamesBodyOffset) + uint64(index)*CompiledVoxelMaterialNameBytes
	end := offset + CompiledVoxelMaterialNameBytes
	if end > uint64(m.FileOffset)+uint64(m.Bytes) || end > uint64(len(p.cell.data)) {
		return value, ErrCompiledPlacements
	}
	copy(value[:], p.cell.data[offset:end])
	return value, nil
}
