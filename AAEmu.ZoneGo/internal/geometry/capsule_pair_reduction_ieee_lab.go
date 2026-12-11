package geometry

import (
	"errors"
	"math"
)

var ErrCapsulePairReductionIEEENonfiniteLab = errors.New("non-finite capsule pair reduction")

// ReduceSpawnCapsulePairContactIEEELab ports only350874b0's retained-distance
// and two containment stages for ONE already qualified, eligible capsule
// piece. Both primitives must already be expressed in the qualified frames
// used by their point predicates. The caller must first qualify materializing,
// bounds, masks, piece completeness and virtual50; this is not WorldClear.
// contactDistance is the final virtual50 double, NEVER a candidate point.
// Its value is not consumed when contactStatus==0. additionalFlag is0 in
// this spawn profile; it does not disable either containment predicate.
func ReduceSpawnCapsulePairContactIEEELab(query, body CapsuleGeometryPrimitiveIEEELab, contactStatus int32, contactDistance float64) (int32, error) {
	distance := math.Float32frombits(0x501502f9) // Original hit marker1e10.
	if contactStatus != 0 {
		if math.IsNaN(contactDistance) || math.IsInf(contactDistance, 0) {
			return 0, ErrCapsulePairReductionIEEENonfiniteLab
		}
		if contactDistance < float64(distance) {
			distance = float32(contactDistance)
			if !finite(distance) {
				return 0, ErrCapsulePairReductionIEEENonfiniteLab
			}
		}
	}
	inside, err := body.PointInsideStatus(query.ReferencePoint())
	if err != nil {
		return 0, err
	}
	if inside != 0 {
		return 1, nil
	}
	inside, err = query.PointInsideStatus(body.ReferencePoint())
	if err != nil {
		return 0, err
	}
	if inside != 0 {
		return 1, nil
	}
	delta := float32(distance - math.Float32frombits(0x4e6e6b28))
	if !finite(delta) {
		return 0, ErrCapsulePairReductionIEEENonfiniteLab
	}
	return int32(math.Float32bits(delta) >> 31), nil
}
