package entity

import (
	"fmt"
	"math"
)

// OriginalNPCPerceptionRangeModLab reproduces the finite RNE/gradual-underflow
// profile of r575 8936ce89, 39d3b840 formula5 (VA39d3b9b6). The native wrapper
// 39b1b950 reads unsigned level bytes, not heir/effective levels, and stores
// float32 operands. SUBSS, MULSS, ADDSS and final MULSS round separately.
//
// Inputs alone do not establish their life, revision or freshness. A runtime
// caller must obtain current levels for its exact NPC/target pair; birth-time
// UnitState levels cannot silently stand in for current levels. No new actor
// profile, target permission or runtime AI family is admitted by this function.
func OriginalNPCPerceptionRangeModLab(baseRange float32, npcLevel, targetLevel byte) (float32, error) {
	if !finiteNumber(baseRange) {
		return 0, fmt.Errorf("finite original perception range required")
	}
	difference := float32(float32(npcLevel) - float32(targetLevel))
	scaled := float32(difference * math.Float32frombits(0x3cf5c28f))
	factor := float32(scaled + float32(1))
	if factor < float32(0.5) {
		factor = float32(0.5)
	} else if factor >= float32(1) {
		factor = float32(1)
	}
	return float32(factor * baseRange), nil
}

// ScenePerceptionLevelsLab supplies the two original unsigned level bytes.
// It is arithmetic input, not evidence of a live/current World observation.
type ScenePerceptionLevelsLab struct{ NPC, Target byte }
