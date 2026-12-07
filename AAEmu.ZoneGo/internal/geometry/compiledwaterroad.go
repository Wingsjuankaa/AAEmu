package geometry

import "encoding/binary"

const (
	CompiledPlacementWaterVolume   uint32 = 11
	CompiledPlacementRoad          uint32 = 13
	CompiledWaterVolumeHeaderBytes        = 119 // Raw body, excluding the type word.
	CompiledRoadHeaderBytes               = 63
)

// A detached raw point-stream descriptor. BodyOffset excludes the type word;
// count and coordinates never imply triangulation, translation or collision.
type CompiledPlacementPointStream struct{ BodyOffset, Count uint32 }

type CompiledWaterVolumeReference struct {
	BoundsBits    [6]uint32
	VolumeTypeRaw byte
	Field2BRaw    uint64
	MaterialIndex int32
	Field47Words  [4]uint32
	PointStreams  [2]CompiledPlacementPointStream
}

type CompiledRoadReference struct {
	BoundsBits                  [6]uint32
	PointCountRaw               int32
	Field2BWords                [4]uint32
	MaterialWord, MaterialIndex uint32
	MaterialHighByte            byte
	PointStream                 CompiledPlacementPointStream
}

// Explicit archival profile: types1/2/9/11/13 only. Other kinds and partial
// records reject the whole index. Existing strict profiles are not widened.
// The same 8-byte/record index refers to immutable cell storage; sizes and
// point spans are derived from the archived header, without expanded vectors.
func IndexCompiledPlacementsWaterRoadLab(cell *CompiledObjectCell) (*CompiledPlacements, error) {
	return indexCompiledPlacements(cell, true, true)
}

// Both native normal-return paths advance by these exact widths. The raw
// water counts use unsigned loops, road uses signed >0. Native activation can
// allocate, reproject/mutate points, register physics or throw; none is done
// by this framing function. In particular negative road counts do not prove
// native allocation/load success, although their archived tail is empty.
func compiledWaterRoadRecordBytes(kind uint32, record []byte) (uint32, error) {
	var header int
	var points uint64
	switch kind {
	case CompiledPlacementWaterVolume:
		header = 4 + CompiledWaterVolumeHeaderBytes
		if len(record) < header {
			return 0, ErrCompiledPlacements
		}
		points = uint64(binary.LittleEndian.Uint32(record[4+0x67:])) + uint64(binary.LittleEndian.Uint32(record[4+0x73:]))
	case CompiledPlacementRoad:
		header = 4 + CompiledRoadHeaderBytes
		if len(record) < header {
			return 0, ErrCompiledPlacements
		}
		count := int32(binary.LittleEndian.Uint32(record[4+0x27:]))
		if count > 0 {
			points = uint64(count)
		}
	default:
		return 0, ErrCompiledPlacements
	}
	total := uint64(header) + 12*points
	if total > uint64(len(record)) || total > MaxCompiledCellBytes {
		return 0, ErrCompiledPlacements
	}
	return uint32(total), nil
}

func (p *CompiledPlacements) WaterVolume(row int) (CompiledWaterVolumeReference, error) {
	m, e := p.Record(row)
	if e != nil || m.Kind != CompiledPlacementWaterVolume {
		return CompiledWaterVolumeReference{}, ErrCompiledPlacements
	}
	raw := p.cell.data[m.FileOffset+4 : m.FileOffset+m.Bytes]
	var v CompiledWaterVolumeReference
	for i := range v.BoundsBits {
		v.BoundsBits[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	v.VolumeTypeRaw = raw[0x27]
	v.Field2BRaw = binary.LittleEndian.Uint64(raw[0x2b:])
	v.MaterialIndex = int32(binary.LittleEndian.Uint32(raw[0x33:]))
	for i := range v.Field47Words {
		v.Field47Words[i] = binary.LittleEndian.Uint32(raw[0x47+4*i:])
	}
	a, b := binary.LittleEndian.Uint32(raw[0x67:]), binary.LittleEndian.Uint32(raw[0x73:])
	v.PointStreams = [2]CompiledPlacementPointStream{{CompiledWaterVolumeHeaderBytes, a}, {CompiledWaterVolumeHeaderBytes + 12*a, b}}
	return v, nil
}

func (p *CompiledPlacements) Road(row int) (CompiledRoadReference, error) {
	m, e := p.Record(row)
	if e != nil || m.Kind != CompiledPlacementRoad {
		return CompiledRoadReference{}, ErrCompiledPlacements
	}
	raw := p.cell.data[m.FileOffset+4 : m.FileOffset+m.Bytes]
	var v CompiledRoadReference
	for i := range v.BoundsBits {
		v.BoundsBits[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	v.PointCountRaw = int32(binary.LittleEndian.Uint32(raw[0x27:]))
	for i := range v.Field2BWords {
		v.Field2BWords[i] = binary.LittleEndian.Uint32(raw[0x2b+4*i:])
	}
	v.MaterialWord = binary.LittleEndian.Uint32(raw[0x3b:])
	v.MaterialIndex = v.MaterialWord & 0x00ffffff
	v.MaterialHighByte = byte(v.MaterialWord >> 24)
	v.PointStream.BodyOffset = CompiledRoadHeaderBytes
	if v.PointCountRaw > 0 {
		v.PointStream.Count = uint32(v.PointCountRaw)
	}
	return v, nil
}

func (p *CompiledPlacements) WaterVolumePointBits(row, stream, point int) ([3]uint32, error) {
	v, e := p.WaterVolume(row)
	if e != nil || stream < 0 || stream >= len(v.PointStreams) {
		return [3]uint32{}, ErrCompiledPlacements
	}
	return p.referencePointBits(row, v.PointStreams[stream], point)
}
func (p *CompiledPlacements) RoadPointBits(row, point int) ([3]uint32, error) {
	v, e := p.Road(row)
	if e != nil {
		return [3]uint32{}, ErrCompiledPlacements
	}
	return p.referencePointBits(row, v.PointStream, point)
}
func (p *CompiledPlacements) referencePointBits(row int, stream CompiledPlacementPointStream, point int) ([3]uint32, error) {
	var out [3]uint32
	if point < 0 || uint64(point) >= uint64(stream.Count) {
		return out, ErrCompiledPlacements
	}
	m, e := p.Record(row)
	if e != nil {
		return out, e
	}
	off := uint64(m.FileOffset) + 4 + uint64(stream.BodyOffset) + uint64(point)*12
	if off+12 > uint64(m.FileOffset)+uint64(m.Bytes) {
		return out, ErrCompiledPlacements
	}
	for i := range out {
		out[i] = binary.LittleEndian.Uint32(p.cell.data[off+uint64(i)*4:])
	}
	return out, nil
}
