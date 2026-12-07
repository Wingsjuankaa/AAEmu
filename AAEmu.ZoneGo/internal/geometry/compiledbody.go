package geometry

import "io"

// CompiledPlacementBody is a temporary immutable view, not a per-record index
// entry. It retains its verified cell owner and exposes no backing byte slice.
// A caller can scan a variable-sized body without recomputing its extent on
// every chunk. In particular this avoids rescanning voxel block lengths once
// per ReadAt. The retained data and the 8B/record index are never duplicated.
type CompiledPlacementBody struct {
	cell        *CompiledObjectCell
	start, size uint32
}

func (p *CompiledPlacements) RawBody(row int) (CompiledPlacementBody, error) {
	m, e := p.Record(row)
	if e != nil {
		return CompiledPlacementBody{}, e
	}
	return p.bodyOfRecord(m), nil
}
func (p *CompiledPlacements) bodyOfRecord(m CompiledPlacementRecord) CompiledPlacementBody {
	return CompiledPlacementBody{p.cell, m.FileOffset + 4, m.Bytes - 4}
}
func (b CompiledPlacementBody) Bytes() uint32 { return b.size }
func (b CompiledPlacementBody) ReadAt(dst []byte, offset int64) (int, error) {
	if b.cell == nil || uint64(b.start)+uint64(b.size) > uint64(len(b.cell.data)) || offset < 0 || uint64(offset) > uint64(b.size) {
		return 0, ErrCompiledPlacements
	}
	n := copy(dst, b.cell.data[uint64(b.start)+uint64(offset):uint64(b.start)+uint64(b.size)])
	if n < len(dst) {
		return n, io.EOF
	}
	return n, nil
}
