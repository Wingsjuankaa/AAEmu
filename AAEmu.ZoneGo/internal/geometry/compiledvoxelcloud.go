package geometry

import "encoding/binary"

const (
	CompiledPlacementVoxel         uint32 = 6
	CompiledPlacementDistanceCloud uint32 = 14
	CompiledVoxelHeaderBytes              = 198775
	CompiledDistanceCloudBodyBytes        = 79
)

// Byte spans are relative to the archived body, after the four-byte type word.
// They describe retained opaque bytes, not decoded voxel grids or colliders.
type CompiledPlacementByteSpan struct{ BodyOffset, Bytes uint32 }
type CompiledVoxelReference struct {
	BoundsBits    [6]uint32
	VersionRaw    int32
	FlagsRaw      byte
	FixedHeader   CompiledPlacementByteSpan
	HasBlockCount bool
	BlockCountRaw int32
	BlockCount    uint32
}
type CompiledVoxelBlockReference struct {
	Index                uint32
	LengthWordBodyOffset uint32
	Data                 CompiledPlacementByteSpan
}
type CompiledDistanceCloudReference struct {
	BoundsBits    [6]uint32
	PositionBits  [3]uint32
	Field33Words  [6]uint32
	MaterialIndex int32
}

// The voxel component uses the native archived skip-v5 grammar, not a claim
// that active postprocessing preserves the native block vector or that a load
// succeeds. Existing type subsets continue to reject kinds6/14. No voxel grid,
// mesh, material or World query is materialized by this profile.
func IndexCompiledPlacementsVoxelArchiveLab(cell *CompiledObjectCell) (*CompiledPlacements, error) {
	return indexCompiledPlacementsProfile(cell, true, true, true)
}

func compiledVoxelCloudRecordBytes(kind uint32, record []byte) (uint32, error) {
	if kind == CompiledPlacementDistanceCloud {
		if len(record) < 4+CompiledDistanceCloudBodyBytes {
			return 0, ErrCompiledPlacements
		}
		return 4 + CompiledDistanceCloudBodyBytes, nil
	}
	if kind != CompiledPlacementVoxel || len(record) < 4+CompiledVoxelHeaderBytes {
		return 0, ErrCompiledPlacements
	}
	if int32(binary.LittleEndian.Uint32(record[4+0x27:])) != 5 {
		return 0, ErrCompiledPlacements
	}
	cursor := uint64(4 + CompiledVoxelHeaderBytes)
	if record[4+0x43]&0x20 == 0 {
		return uint32(cursor), nil
	}
	if cursor+4 > uint64(len(record)) {
		return 0, ErrCompiledPlacements
	}
	count := int32(binary.LittleEndian.Uint32(record[cursor:]))
	cursor += 4
	if count > 0 {
		// Every block needs at least its length word. This structural bound
		// rejects hostile counts before any loop; there is no per-block array.
		if uint64(count) > (uint64(len(record))-cursor)/4 {
			return 0, ErrCompiledPlacements
		}
		for i := int32(0); i < count; i++ {
			if cursor+4 > uint64(len(record)) {
				return 0, ErrCompiledPlacements
			}
			n := int32(binary.LittleEndian.Uint32(record[cursor:]))
			cursor += 4
			if n < 0 || uint64(n) > uint64(len(record))-cursor {
				return 0, ErrCompiledPlacements
			}
			cursor += uint64(n)
		}
	}
	if cursor > MaxCompiledCellBytes {
		return 0, ErrCompiledPlacements
	}
	return uint32(cursor), nil
}

func (p *CompiledPlacements) Voxel(row int) (CompiledVoxelReference, error) {
	m, e := p.Record(row)
	if e != nil || m.Kind != CompiledPlacementVoxel {
		return CompiledVoxelReference{}, ErrCompiledPlacements
	}
	b := p.bodyOfRecord(m)
	raw := b.cell.data[b.start : b.start+b.size]
	v := CompiledVoxelReference{VersionRaw: int32(binary.LittleEndian.Uint32(raw[0x27:])), FlagsRaw: raw[0x43], FixedHeader: CompiledPlacementByteSpan{0, CompiledVoxelHeaderBytes}}
	for i := range v.BoundsBits {
		v.BoundsBits[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	v.HasBlockCount = v.FlagsRaw&0x20 != 0
	if v.HasBlockCount {
		v.BlockCountRaw = int32(binary.LittleEndian.Uint32(raw[CompiledVoxelHeaderBytes:]))
		if v.BlockCountRaw > 0 {
			v.BlockCount = uint32(v.BlockCountRaw)
		}
	}
	return v, nil
}

func (p *CompiledPlacements) DistanceCloud(row int) (CompiledDistanceCloudReference, error) {
	m, e := p.Record(row)
	if e != nil || m.Kind != CompiledPlacementDistanceCloud {
		return CompiledDistanceCloudReference{}, ErrCompiledPlacements
	}
	raw := p.cell.data[m.FileOffset+4 : m.FileOffset+m.Bytes]
	var v CompiledDistanceCloudReference
	for i := range v.BoundsBits {
		v.BoundsBits[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	for i := range v.PositionBits {
		v.PositionBits[i] = binary.LittleEndian.Uint32(raw[0x27+4*i:])
	}
	for i := range v.Field33Words {
		v.Field33Words[i] = binary.LittleEndian.Uint32(raw[0x33+4*i:])
	}
	v.MaterialIndex = int32(binary.LittleEndian.Uint32(raw[0x4b:]))
	return v, nil
}

// Each iterator owns its cursor; cloning it gives an independent scan of the
// shared immutable owner. Construction validates the record once. Next walks
// length words once, without an O(blocks) extent rescan or copied dense header.
type CompiledVoxelBlockIterator struct {
	body                CompiledPlacementBody
	cursor, count, next uint32
}

func (p *CompiledPlacements) VoxelBlocks(row int) (CompiledVoxelBlockIterator, error) {
	m, e := p.Record(row)
	if e != nil || m.Kind != CompiledPlacementVoxel {
		return CompiledVoxelBlockIterator{}, ErrCompiledPlacements
	}
	body := p.bodyOfRecord(m)
	it := CompiledVoxelBlockIterator{body: body, cursor: CompiledVoxelHeaderBytes}
	if body.cell.data[body.start+0x43]&0x20 != 0 {
		n := int32(binary.LittleEndian.Uint32(body.cell.data[body.start+CompiledVoxelHeaderBytes:]))
		it.cursor += 4
		if n > 0 {
			it.count = uint32(n)
		}
	}
	return it, nil
}
func (it *CompiledVoxelBlockIterator) Next() (CompiledVoxelBlockReference, bool, error) {
	var out CompiledVoxelBlockReference
	if it == nil || it.body.cell == nil {
		return out, false, ErrCompiledPlacements
	}
	if it.next >= it.count {
		return out, false, nil
	}
	if uint64(it.cursor)+4 > uint64(it.body.size) {
		return out, false, ErrCompiledPlacements
	}
	start := it.cursor
	raw := it.body.cell.data[it.body.start : it.body.start+it.body.size]
	n := int32(binary.LittleEndian.Uint32(raw[start:]))
	if n < 0 || uint64(start)+4+uint64(n) > uint64(it.body.size) {
		return out, false, ErrCompiledPlacements
	}
	out = CompiledVoxelBlockReference{it.next, start, CompiledPlacementByteSpan{start + 4, uint32(n)}}
	it.cursor = start + 4 + uint32(n)
	it.next++
	return out, true, nil
}
func (p *CompiledPlacements) VoxelBlockSpan(row, index int) (CompiledVoxelBlockReference, error) {
	it, e := p.VoxelBlocks(row)
	if e != nil || index < 0 || uint64(index) >= uint64(it.count) {
		return CompiledVoxelBlockReference{}, ErrCompiledPlacements
	}
	for i := 0; i <= index; i++ {
		v, ok, e := it.Next()
		if e != nil || !ok {
			return CompiledVoxelBlockReference{}, ErrCompiledPlacements
		}
		if i == index {
			return v, nil
		}
	}
	return CompiledVoxelBlockReference{}, ErrCompiledPlacements
}
