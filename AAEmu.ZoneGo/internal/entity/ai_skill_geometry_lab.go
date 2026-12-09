package entity

import (
	"fmt"
	"math"
)

// AIAimSphereLab contains qualified WORLD-space AimSphere words, not a model
// radius plus an assumed unit position. Native39ce6650 rounds the transformed
// center to f32 before storing it as f64; radius is an f32 scale product.
// The World producer must still qualify pose/scale/model and exact actor lives.
// No helper here creates a shape from a model name or grants skill permission.
type AIAimSphereLab struct {
	Center [3]float32
	Radius float32
}

func validAIAimSphereLab(s AIAimSphereLab) bool {
	for _, x := range s.Center {
		if math.IsNaN(float64(x)) || math.IsInf(float64(x), 0) {
			return false
		}
	}
	return s.Radius >= 0 && !math.IsNaN(float64(s.Radius)) && !math.IsInf(float64(s.Radius), 0)
}

// DistanceAIAimSpheresLab ports server8936ce89 RVA d464f0, the original0->0
// dispatch. Negative overlap is preserved. Radius addition rounds to f32 BEFORE
// promotion; center differences, squares, ordered sum, sqrt and subtraction use
// f64, with only the final distance rounded to f32. Explicit f64 conversions
// prevent fused multiply/add from changing the original SSE rounding boundaries.
func DistanceAIAimSpheresLab(source, target AIAimSphereLab) (float32, error) {
	if !validAIAimSphereLab(source) || !validAIAimSphereLab(target) {
		return 0, fmt.Errorf("%w: invalid aim sphere words", ErrAISequenceUnsupportedLab)
	}
	radius := float32(source.Radius + target.Radius)
	if math.IsInf(float64(radius), 0) {
		return 0, fmt.Errorf("%w: aim sphere radius sum", ErrAISequenceUnsupportedLab)
	}
	dx := float64(float64(source.Center[0]) - float64(target.Center[0]))
	dy := float64(float64(source.Center[1]) - float64(target.Center[1]))
	dz := float64(float64(source.Center[2]) - float64(target.Center[2]))
	xx, yy, zz := float64(dx*dx), float64(dy*dy), float64(dz*dz)
	squared := float64(float64(xx+yy) + zz)
	distance := float32(float64(math.Sqrt(squared) - float64(radius)))
	if math.IsInf(float64(distance), 0) || math.IsNaN(float64(distance)) {
		return 0, fmt.Errorf("%w: aim sphere distance overflow", ErrAISequenceUnsupportedLab)
	}
	return distance, nil
}

// DistanceAIAimSphereSetLab preserves39ce6aa0's ordered scan: initialFLT_MAX,
// strict minimum update, stop only when minimum<stopBelow (equality continues).
// The bounded profile accepts at most50 already-qualified sphere targets; the
// original warning above50 was NOT a universal native cap. Other shape kinds,
// pose production, raycast/height/angle and the final pretest are still external.
// No slice or actor is retained. Empty targets return originalFLT_MAX.
func DistanceAIAimSphereSetLab(source AIAimSphereLab, targets []AIAimSphereLab, stopBelow float32) (float32, int, error) {
	if !validAIAimSphereLab(source) || len(targets) > 50 || math.IsNaN(float64(stopBelow)) || math.IsInf(float64(stopBelow), 0) {
		return 0, 0, fmt.Errorf("%w: aim sphere set profile", ErrAISequenceUnsupportedLab)
	}
	minimum := float32(math.MaxFloat32)
	for i, target := range targets {
		distance, err := DistanceAIAimSpheresLab(source, target)
		if err != nil {
			return 0, i + 1, err
		}
		if distance < minimum {
			minimum = distance
		}
		if minimum < stopBelow {
			return minimum, i + 1, nil
		}
	}
	return minimum, len(targets), nil
}
