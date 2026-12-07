package geometry

import (
	"encoding/binary"
	"math"
)

const CompiledVoxelMatrixBodyOffset = CompiledVoxelHeaderBytes - 48

// A detached numerical candidate for a fresh archived voxel. Neither this
// value nor a successful conversion admits a collider into a native World.
// Cell coordinates are explicit inputs, never inferred from node bounds.
type CompiledVoxelPoseIEEEResult struct {
	SourceCellSHA256          [32]byte
	PlacementRow              uint32
	Record                    CompiledPlacementRecord
	CellX, CellY              int32
	RawMatrixBits, MatrixBits [12]uint32
	Pose                      PhysicalMatrixPoseIEEEResult
}

// CompiledVoxelPoseIEEELab reads the final48 header bytes and models the fresh
// LoadVoxelObject path: signed32 wrapping SHL10, signed-to-f32 conversion,
// ADDSS to T3/T7 and +0 to T11, exactly once. Physics35135ab0 then extracts
// the entity pose. It does not use the Engine brush conversion, postprocess
// mutable native state, add geometry, resolve surfaces or choose a block.
// RNE/gradual underflow and finite restrictions are explicit lab assumptions.
func CompiledVoxelPoseIEEELab(p *CompiledPlacements, row int, cellX, cellY int32) (CompiledVoxelPoseIEEEResult, error) {
	var zero CompiledVoxelPoseIEEEResult
	if p == nil || p.cell == nil {
		return zero, ErrCompiledPlacements
	}
	r, err := p.Record(row)
	if err != nil || r.Kind != CompiledPlacementVoxel {
		return zero, ErrCompiledPlacements
	}
	out := CompiledVoxelPoseIEEEResult{SourceCellSHA256: p.cell.inputSHA, PlacementRow: uint32(row), Record: r, CellX: cellX, CellY: cellY}
	at := r.FileOffset + 4 + CompiledVoxelMatrixBodyOffset
	var m [12]float32
	for i := range m {
		out.RawMatrixBits[i] = binary.LittleEndian.Uint32(p.cell.data[at+uint32(4*i):])
		m[i] = math.Float32frombits(out.RawMatrixBits[i])
		if !triangleNormalIEEEFinite(m[i]) {
			return zero, ErrPhysicalMatrixPoseIEEENonFiniteInput
		}
	}
	var op triangleNormalIEEEOps
	m[3] = op.add(m[3], float32(int32(uint32(cellX)<<10)))
	m[7] = op.add(m[7], float32(int32(uint32(cellY)<<10)))
	m[11] = op.add(m[11], 0)
	if op.bad {
		return zero, ErrPhysicalMatrixPoseIEEENonFiniteIntermediate
	}
	for i, v := range m {
		out.MatrixBits[i] = math.Float32bits(v)
	}
	out.Pose, err = PhysicalMatrix34PoseIEEELab(m)
	if err != nil {
		return zero, err
	}
	return out, nil
}
