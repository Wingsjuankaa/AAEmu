package geometry

import (
	"errors"
	"fmt"
	"math"
)

var ErrSpawnCapsuleRejectionUnqualifiedLab = errors.New("unqualified spawn capsule rejection projection")

// SpawnCapsuleRejectionProofLab contains only019's qualified scalar outputs.
// A successful proof has EAX1. It carries NO contact point or normal.
type SpawnCapsuleRejectionProofLab struct {
	EAX            int32
	Time           float64
	Direction      Vec3
	StoredDistance float32
}

// ProveOriginalSpawnCapsuleRejectionIEEELab handles the original r1.5/h.1
// query, explicit zero relative velocity and surviving-core band. It supports
// either valid Aux state under the source caller's separate, coherent buffers.
// onlyEligiblePair must qualify a complete single-pair reducer traversal;
// multiple/unknown remaining pairs are not inferred finite. Materialization,
// dispatch, frames, bit1, broadphase and actor-domain remain caller obligations.
// A failure is Unknown, NEVER a miss/Clear. Complete-contact APIs keep their
// existing unsupported-band error; no Aux normal is constructed here.
func ProveOriginalSpawnCapsuleRejectionIEEELab(a, b CapsuleGeometryPrimitiveIEEELab, frameA, frameB CapsulePairMotionFrameLab, onlyEligiblePair bool) (SpawnCapsuleRejectionProofLab, error) {
	fail := func(err error) (SpawnCapsuleRejectionProofLab, error) {
		if err == nil {
			return SpawnCapsuleRejectionProofLab{}, ErrSpawnCapsuleRejectionUnqualifiedLab
		}
		return SpawnCapsuleRejectionProofLab{}, fmt.Errorf("%w: %w", ErrSpawnCapsuleRejectionUnqualifiedLab, err)
	}
	if !onlyEligiblePair || math.Float32bits(a.Radius) != 0x3fc00000 || math.Float32bits(a.HalfHeight) != 0x3dcccccd {
		return fail(nil)
	}
	candidates, err := ParallelCapsuleCandidatesIEEELab(a, b)
	if err != nil {
		return fail(err)
	}
	if candidates.CandidateCount == 0 {
		return fail(nil)
	}
	_, r2, err := CapsulePairRelativeMotionIEEELab(candidates.Candidates[0], frameA, frameB)
	if err != nil {
		return fail(err)
	}
	if r2 != 0 {
		return fail(ErrCapsuleLateralUnprojectionProfileLab)
	}
	r, hit, err := unprojectLateralCapsulesIEEELab(a, b, true)
	if err != nil {
		return fail(err)
	}
	if !hit || math.IsNaN(r.distance) || math.IsInf(r.distance, 0) || !(r.distance < float64(math.Float32frombits(0x501502f9))) {
		return fail(nil)
	}
	stored := float32(r.distance)
	if !finite(stored) {
		return fail(nil)
	}
	delta := float32(stored - math.Float32frombits(0x4e6e6b28))
	if !finite(delta) || math.Float32bits(delta)>>31 != 1 {
		return fail(nil)
	}
	return SpawnCapsuleRejectionProofLab{EAX: 1, Time: r.distance, Direction: r.direction, StoredDistance: stored}, nil
}
