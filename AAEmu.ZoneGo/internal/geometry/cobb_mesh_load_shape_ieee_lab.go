package geometry

import (
	"encoding/binary"
	"errors"
	"math"
)

var ErrCOBBMeshLoadShapeProfileLab = errors.New("loaded COBB mesh shape profile")

type COBBMeshLoadedShapeIEEELab struct {
	// Local Box64 is the tree getter's primitive, not a World enclosure or a
	// replacement geometry. Raw non-consumed words are preserved, including NaN.
	Box64    [64]byte
	Scalar10 float32
}

// COBBMeshLoadShapeIEEELab projects the observed mode0 COBB loader/getter path:
// 35192510 retains72-byte nodes,35194210 copies ROOT basis/center/half and sets
// the oriented word1,351d83b0 derives mesh+10 from half-extents. The root is not
// recomputed from vertices, replaced by metadata64 or projected through a frame.
// Finite errors apply only to the consumed scalar inputs/intermediates. This
// does not qualify current geometry mutation, install a part or query World.
func COBBMeshLoadShapeIEEELab(blob *PhysicalBlob) (COBBMeshLoadedShapeIEEELab, error) {
	if blob == nil || blob.Kind() != PhysicalTriMesh || blob.mesh.ModeRaw != 0 || blob.mesh.TreeKindRaw != 0 {
		return COBBMeshLoadedShapeIEEELab{}, ErrCOBBMeshLoadShapeProfileLab
	}
	root, err := blob.TreeNode(0)
	if err != nil {
		return COBBMeshLoadedShapeIEEELab{}, err
	}
	var out COBBMeshLoadedShapeIEEELab
	copy(out.Box64[:36], root[:36])
	binary.LittleEndian.PutUint32(out.Box64[36:], 1)
	copy(out.Box64[40:], root[36:60])
	half := Vec3{math.Float32frombits(binary.LittleEndian.Uint32(root[48:])), math.Float32frombits(binary.LittleEndian.Uint32(root[52:])), math.Float32frombits(binary.LittleEndian.Uint32(root[56:]))}
	out.Scalar10, err = MeshLoadScalarIEEELab(half)
	if err != nil {
		return COBBMeshLoadedShapeIEEELab{}, err
	}
	return out, nil
}

// MeshLoadScalarIEEELab ports351d8bc4..351d8c16. The max-like reductions execute
// their original rounded sum/difference/absolute/add/half graph, not math.Max.
// It takes LOCAL bbox half-extents; entity/part scale does not enter this field.
func MeshLoadScalarIEEELab(half Vec3) (float32, error) {
	if !physicalFrameVecFinite(half) {
		return 0, ErrPhysicalFrameIEEENonFiniteInput
	}
	var s physicalFrameArithmetic
	maxLike := func(a, b float32) float32 {
		sum := s.add32(a, b)
		difference := s.sub32(a, b)
		absolute := math.Float32frombits(math.Float32bits(difference) & 0x7fffffff)
		return s.mul32(s.add32(absolute, sum), .5)
	}
	xy := maxLike(half.X, half.Y)
	xyz := maxLike(xy, half.Z)
	scalar := s.mul32(xyz, math.Float32frombits(0x3951b717))
	if s.bad {
		return 0, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return scalar, nil
}
