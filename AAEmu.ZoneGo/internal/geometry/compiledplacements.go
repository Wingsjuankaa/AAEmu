package geometry

import (
	"encoding/binary"
	"errors"
	"fmt"
	"io"
)

var ErrCompiledPlacements = errors.New("invalid or unsupported compiled placement records")

const (
	CompiledPlacementBrush   uint32 = 1
	CompiledPlacementDecal   uint32 = 9
	CompiledBrushRecordBytes        = 132
	CompiledDecalRecordBytes        = 115
)

// The index owns only two words per record. Offsets include the type word and
// are relative to the node payload, not to the file or the native raw body.
type compiledPlacementIndex struct{ node, offset uint32 }

// CompiledPlacements indexes an explicitly selected laboratory profile. The
// verified cell owns all payload and name bytes; this object never copies them.
// It publishes no runtime instances, resolved poses, materials or colliders.
type CompiledPlacements struct {
	cell    *CompiledObjectCell
	records []compiledPlacementIndex
}

// CompiledPlacementRecord is detached metadata. FileOffset and PayloadOffset
// point to the archived type word; native raw-body offsets start four bytes on.
type CompiledPlacementRecord struct {
	Node          uint32
	PayloadOffset uint32
	FileOffset    uint32
	Kind          uint32
	Bytes         uint32
}

// CompiledBrushPlacement preserves archived words, including non-finite bit
// patterns. TransformBits are raw+67..114, with no cell translation applied.
// Any negative reference is preserved as absence, not resolved to a default.
type CompiledBrushPlacement struct {
	BoundsBits      [6]uint32
	TransformBits   [12]uint32
	StatObjectIndex int32
	MaterialIndex   int32
}

// CompiledDecalPlacement separates the native 24-bit material index from the
// other high-byte bits without assigning those bits a new semantic meaning.
type CompiledDecalPlacement struct {
	MaterialWord     uint32
	MaterialIndex    uint32
	MaterialHighByte uint8
}

// IndexCompiledPlacements validates every payload before allocating the exact
// 8-byte/record index. Unknown types and partial records fail the whole profile;
// they are never skipped by a guessed size. Empty payloads are valid.
func IndexCompiledPlacements(cell *CompiledObjectCell) (*CompiledPlacements, error) {
	return indexCompiledPlacementsProfile(cell, false, false, false)
}

func indexCompiledPlacements(cell *CompiledObjectCell, permitVegetation, permitWaterRoad bool) (*CompiledPlacements, error) {
	return indexCompiledPlacementsProfile(cell, permitVegetation, permitWaterRoad, false)
}

func indexCompiledPlacementsProfile(cell *CompiledObjectCell, permitVegetation, permitWaterRoad, permitVoxelArchive bool) (*CompiledPlacements, error) {
	if cell == nil || len(cell.nodes) == 0 || len(cell.data) == 0 {
		return nil, ErrCompiledPlacements
	}
	walk := func(index []compiledPlacementIndex) (int, error) {
		count := 0
		for node, entry := range cell.nodes {
			start := entry.offset + 33
			length := binary.LittleEndian.Uint32(cell.data[entry.offset+28:])
			for offset := uint32(0); offset < length; {
				bad := func(reason string) (int, error) {
					return 0, fmt.Errorf("%w: node %d payload offset %d: %s", ErrCompiledPlacements, node, offset, reason)
				}
				if length-offset < 4 {
					return bad("truncated type")
				}
				body := cell.data[start+offset : start+length]
				kind := binary.LittleEndian.Uint32(body)
				var size uint32
				switch kind {
				case CompiledPlacementBrush:
					size = CompiledBrushRecordBytes
				case CompiledPlacementDecal:
					size = CompiledDecalRecordBytes
				case CompiledPlacementVegetation:
					if !permitVegetation {
						return bad("type2 requires explicit vegetation reference profile")
					}
					size = CompiledVegetationRecordBytes
				case CompiledPlacementWaterVolume, CompiledPlacementRoad:
					if !permitWaterRoad {
						return bad("unsupported type")
					}
					var err error
					size, err = compiledWaterRoadRecordBytes(kind, body)
					if err != nil {
						return bad("truncated water/road header or point streams")
					}
				case CompiledPlacementVoxel, CompiledPlacementDistanceCloud:
					if !permitVoxelArchive {
						return bad("unsupported type")
					}
					var err error
					size, err = compiledVoxelCloudRecordBytes(kind, body)
					if err != nil {
						return bad("invalid voxel/cloud archive version, header or block spans")
					}
				default:
					return bad("unsupported type")
				}
				if size > length-offset {
					return bad("truncated record")
				}
				raw := body[4:size]
				if kind == CompiledPlacementBrush {
					object := int32(binary.LittleEndian.Uint32(raw[123:127]))
					material := int32(binary.LittleEndian.Uint32(raw[115:119]))
					if object >= 0 && uint32(object) >= cell.names[CompiledCellStatObjects].count {
						return bad("StatObj reference out of range")
					}
					if material >= 0 && uint32(material) >= cell.names[CompiledCellMaterials].count {
						return bad("material reference out of range")
					}
				} else if kind == CompiledPlacementDecal {
					material := binary.LittleEndian.Uint32(raw[107:111]) & 0x00ffffff
					if material >= cell.names[CompiledCellMaterials].count {
						return bad("decal material reference out of range")
					}
				} else if kind == CompiledPlacementWaterVolume {
					material := int32(binary.LittleEndian.Uint32(raw[0x33:]))
					if material >= 0 && uint32(material) >= cell.names[CompiledCellMaterials].count {
						return bad("water material reference out of range")
					}
				} else if kind == CompiledPlacementRoad {
					material := binary.LittleEndian.Uint32(raw[0x3b:]) & 0x00ffffff
					if material >= cell.names[CompiledCellMaterials].count {
						return bad("road material reference out of range")
					}
				} else if kind == CompiledPlacementDistanceCloud {
					material := int32(binary.LittleEndian.Uint32(raw[0x4b:]))
					if material >= 0 && uint32(material) >= cell.names[CompiledCellMaterials].count {
						return bad("cloud material reference out of range")
					}
				}
				if index != nil {
					index[count] = compiledPlacementIndex{uint32(node), offset}
				}
				count++
				offset += size
			}
		}
		return count, nil
	}
	count, err := walk(nil)
	if err != nil {
		return nil, err
	}
	p := &CompiledPlacements{cell: cell, records: make([]compiledPlacementIndex, count)}
	if _, err := walk(p.records); err != nil {
		return nil, err
	}
	return p, nil
}

func (p *CompiledPlacements) RecordCount() int {
	if p == nil {
		return 0
	}
	return len(p.records)
}

// IndexBytes excludes the shared cell's buffer, name framing and node index.
func (p *CompiledPlacements) IndexBytes() int { return p.RecordCount() * 8 }

func (p *CompiledPlacements) Record(row int) (CompiledPlacementRecord, error) {
	if p == nil || row < 0 || row >= len(p.records) {
		return CompiledPlacementRecord{}, ErrCompiledPlacements
	}
	i := p.records[row]
	off := p.cell.nodes[i.node].offset + 33 + i.offset
	kind := binary.LittleEndian.Uint32(p.cell.data[off:])
	size := uint32(CompiledBrushRecordBytes)
	if kind == CompiledPlacementDecal {
		size = CompiledDecalRecordBytes
	} else if kind == CompiledPlacementVegetation {
		size = CompiledVegetationRecordBytes
	} else if kind == CompiledPlacementWaterVolume || kind == CompiledPlacementRoad || kind == CompiledPlacementVoxel || kind == CompiledPlacementDistanceCloud {
		node := p.cell.nodes[i.node].offset
		end := node + 33 + binary.LittleEndian.Uint32(p.cell.data[node+28:])
		var err error
		if kind == CompiledPlacementVoxel || kind == CompiledPlacementDistanceCloud {
			size, err = compiledVoxelCloudRecordBytes(kind, p.cell.data[off:end])
		} else {
			size, err = compiledWaterRoadRecordBytes(kind, p.cell.data[off:end])
		}
		if err != nil {
			return CompiledPlacementRecord{}, err
		}
	}
	return CompiledPlacementRecord{i.node, i.offset, off, kind, size}, nil
}

func (p *CompiledPlacements) Brush(row int) (CompiledBrushPlacement, error) {
	m, err := p.Record(row)
	if err != nil || m.Kind != CompiledPlacementBrush {
		return CompiledBrushPlacement{}, ErrCompiledPlacements
	}
	raw := p.cell.data[m.FileOffset+4 : m.FileOffset+m.Bytes]
	b := CompiledBrushPlacement{
		StatObjectIndex: int32(binary.LittleEndian.Uint32(raw[123:127])),
		MaterialIndex:   int32(binary.LittleEndian.Uint32(raw[115:119])),
	}
	for i := range b.BoundsBits {
		b.BoundsBits[i] = binary.LittleEndian.Uint32(raw[i*4:])
	}
	for i := range b.TransformBits {
		b.TransformBits[i] = binary.LittleEndian.Uint32(raw[67+i*4:])
	}
	return b, nil
}

func (p *CompiledPlacements) Decal(row int) (CompiledDecalPlacement, error) {
	m, err := p.Record(row)
	if err != nil || m.Kind != CompiledPlacementDecal {
		return CompiledDecalPlacement{}, ErrCompiledPlacements
	}
	word := binary.LittleEndian.Uint32(p.cell.data[m.FileOffset+4+107:])
	return CompiledDecalPlacement{word, word & 0x00ffffff, uint8(word >> 24)}, nil
}

// ReadRecordAt copies the complete archived record, including its type word.
// ReadRawAt instead uses the native raw-body offsets after that word. Both
// return io.EOF for short reads and reject negative or beyond-end offsets.
func (p *CompiledPlacements) ReadRecordAt(row int, dst []byte, offset int64) (int, error) {
	return p.readAt(row, dst, offset, false)
}

func (p *CompiledPlacements) ReadRawAt(row int, dst []byte, offset int64) (int, error) {
	return p.readAt(row, dst, offset, true)
}

func (p *CompiledPlacements) readAt(row int, dst []byte, offset int64, raw bool) (int, error) {
	m, err := p.Record(row)
	if err != nil {
		return 0, err
	}
	start, length := m.FileOffset, m.Bytes
	if raw {
		start += 4
		length -= 4
	}
	if offset < 0 || uint64(offset) > uint64(length) {
		return 0, ErrCompiledPlacements
	}
	n := copy(dst, p.cell.data[uint64(start)+uint64(offset):uint64(start)+uint64(length)])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
