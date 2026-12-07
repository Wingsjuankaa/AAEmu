package geometry

import "encoding/binary"

const CompiledPlacementVegetation uint32 = 2
const CompiledVegetationRecordBytes = 68

// The reference names a global object-manager group, not either260-byte name
// table in this cell. Raw words remain archived source values: no local/world
// translation, native scale clamp, orientation, model binding or collider is
// inferred. Uninterpreted header bytes remain available through ReadRawAt.
type CompiledVegetationPlacement struct {
	BoundsBits       [6]uint32
	PositionBits     [3]uint32
	ScaleBits        uint32
	GlobalGroupIndex int16
	TailRaw          [7]byte
}

// This explicit reference-only profile extends strict types1/9 with the native
// fixed64-byte CVegetation body. Unknown types/truncated records still reject
// the complete index; no byte resynchronization or guessed trailing width.
// Existing physics scene planners reject type2 rather than invent model keys.
func IndexCompiledPlacementsVegetationLab(cell *CompiledObjectCell) (*CompiledPlacements, error) {
	return indexCompiledPlacements(cell, true, false)
}
func (p *CompiledPlacements) Vegetation(row int) (CompiledVegetationPlacement, error) {
	m, e := p.Record(row)
	if e != nil || m.Kind != CompiledPlacementVegetation {
		return CompiledVegetationPlacement{}, ErrCompiledPlacements
	}
	raw := p.cell.data[m.FileOffset+4 : m.FileOffset+m.Bytes]
	var v CompiledVegetationPlacement
	for i := range v.BoundsBits {
		v.BoundsBits[i] = binary.LittleEndian.Uint32(raw[4*i:])
	}
	for i := range v.PositionBits {
		v.PositionBits[i] = binary.LittleEndian.Uint32(raw[0x27+4*i:])
	}
	v.ScaleBits = binary.LittleEndian.Uint32(raw[0x33:])
	v.GlobalGroupIndex = int16(binary.LittleEndian.Uint16(raw[0x37:]))
	copy(v.TailRaw[:], raw[0x39:0x40])
	return v, nil
}
