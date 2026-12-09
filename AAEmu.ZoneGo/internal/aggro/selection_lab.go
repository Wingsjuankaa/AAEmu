package aggro

import (
	"fmt"
	"math"
)

// These are literal PE words used by server3931d6f0, not reciprocals computed
// from decimal percentages. This API neither obtains a group reference pose
// nor decides when a row's stored ratio must be refreshed.
const (
	SelectionNearRatioBitsLab uint32 = 0x3f68ba2e
	SelectionFarRatioBitsLab  uint32 = 0x3f555555
)

// SelectionRNELabRow is a transient scalar projection of a native 64-byte row.
// Components are raw unsigned words, FactorBits is row+10, SwitchRatioBits is
// row+14 and Priority is row+18. No actor, table order, flag or authority lives
// here. Native row metadata must be qualified by its producer before use.
type SelectionRNELabRow struct {
	Components      [3]uint32
	FactorBits      uint32
	SwitchRatioBits uint32
	Priority        uint32
}

// SelectionScoreRNELab follows3931ebad..3931ebfd: convert EACH unsigned word
// to binary32, MULSS its factor, CVTTSS2SI signed64, then sum low32 modulo2^32.
// It is deliberately different from scaling the sum, and from the APS pruning
// calculation in393204b0. MXCSR has not been observed; RNE is an explicit lab
// profile. Inputs outside finite products representable by signed64 are not
// admitted by this API; that is no claim about native invalid-conversion paths.
func SelectionScoreRNELab(components [3]uint32, factorBits uint32) (uint32, error) {
	factor := math.Float32frombits(factorBits)
	if math.IsNaN(float64(factor)) || math.IsInf(float64(factor), 0) {
		return 0, fmt.Errorf("unsupported aggro selection factor")
	}
	var total uint32
	for _, value := range components {
		converted := float32(uint64(value))
		product := float32(converted * factor)
		if math.IsNaN(float64(product)) || math.IsInf(float64(product), 0) ||
			float64(product) < -0x1p63 || float64(product) >= 0x1p63 {
			return 0, fmt.Errorf("unsupported aggro selection conversion")
		}
		total += uint32(int64(product))
	}
	return total, nil
}

// PromoteSelectionHeadRNELab is ONE candidate comparison at3931ec60..3931ec7f,
// not a global maximum, sort or target change. Greater unsigned priority wins;
// score may replace only a zero-priority head, using the candidate's STORED
// ratio and a strict binary32 comparison. Equal scores never invent an ID tie
// break. The caller must preserve native row order and stop at the first win.
func PromoteSelectionHeadRNELab(head, candidate SelectionRNELabRow) (bool, error) {
	headScore, err := SelectionScoreRNELab(head.Components, head.FactorBits)
	if err != nil {
		return false, err
	}
	candidateScore, err := SelectionScoreRNELab(candidate.Components, candidate.FactorBits)
	if err != nil {
		return false, err
	}
	if head.Priority < candidate.Priority {
		return true, nil
	}
	if head.Priority != 0 {
		return false, nil
	}
	if candidate.SwitchRatioBits != SelectionNearRatioBitsLab && candidate.SwitchRatioBits != SelectionFarRatioBitsLab {
		return false, fmt.Errorf("unqualified aggro selection switch ratio")
	}
	current := float32(uint64(headScore))
	challenger := float32(uint64(candidateScore))
	thresholded := float32(challenger * math.Float32frombits(candidate.SwitchRatioBits))
	return thresholded > current, nil
}

// SelectionSwitchRatioRNELab ports3931d78b..3931d7d1 for explicitly supplied
// qualified reference/target root poses. The reference may be a native group
// average, not necessarily the owner. Distance is three-dimensional, squared,
// with separate binary32 operations and a strict <100 boundary. Native ctor
// and nonzero raw-input AddAggro store this result in the ROW; recomputing it
// from a later observation while selecting would change native behavior.
func SelectionSwitchRatioRNELab(reference, target [3]float32) (uint32, error) {
	for _, pose := range [2][3]float32{reference, target} {
		for _, v := range pose {
			if math.IsNaN(float64(v)) || math.IsInf(float64(v), 0) {
				return 0, fmt.Errorf("unqualified aggro selection root pose")
			}
		}
	}
	dx := float32(target[0] - reference[0])
	dy := float32(target[1] - reference[1])
	dz := float32(target[2] - reference[2])
	x2, y2, z2 := float32(dx*dx), float32(dy*dy), float32(dz*dz)
	xy := float32(x2 + y2)
	distanceSquared := float32(xy + z2)
	if distanceSquared < float32(100) {
		return SelectionNearRatioBitsLab, nil
	}
	return SelectionFarRatioBitsLab, nil
}
