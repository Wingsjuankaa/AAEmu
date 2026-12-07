package entity

import "errors"

// SceneNearAcquisitionMetricsLab contains detached numeric conditions only.
// It grants no target, attack, perception eligibility, life or World permission.
type SceneNearAcquisitionMetricsLab struct {
	// Delta is candidatePosition - npcPosition, with a float32 subtraction
	// per axis. Squared terms follow 39345570: (Y*Y + X*X) + Z*Z.
	Delta, AxisSquared                                 [3]float32
	YXSquared, DistanceSquared                         float32
	BaseRangeSquared, AIAdaptedRangeSquared            float32
	ServerEffectiveRangeSquared                        float32
	WithinBase, WithinAIAdapted, PerceptionNear        bool
	ServerNear, SpeciesHostility, ServerNearAndHostile bool
	NearBranchConditions                               bool
}

var errSceneNearAcquisitionLab = errors.New("scene near acquisition requires finite positions, positive finite ranges and finite intermediates (lab gate)")

// SceneNearAcquisitionLab evaluates the finite RNE/gradual-underflow numeric
// profile of 311679ec and 39345770 from World-position samples. Each explicit
// float32 conversion fixes a separate native SUBSS/MULSS/ADDSS rounding step.
// This does not establish the retail MXCSR mode or freshness/scope of samples.
//
// aiAdaptedRange is explicit: 311679ec obtains it through a Game adapter whose
// live mapping remains open. It is never inferred from AttackStartRange, which
// is the separately derived server effective range. Sight/FOV are not inputs
// to this near branch. Native code has no equivalent of these additional Lab
// finite/positive/error gates; in particular this is not its NaN behavior.
//
// PerceptionNear uses both inclusive limits; ServerNear is strictly less than
// the effective server limit. NearBranchConditions is their conjunction with
// species hostility, not the full native relation/39261710/state predicate.
func SceneNearAcquisitionLab(npcPosition, candidatePosition [3]float32, parameters ScenePerceptionParametersLab, aiAdaptedRange float32) (SceneNearAcquisitionMetricsLab, error) {
	var result SceneNearAcquisitionMetricsLab
	for i := range npcPosition {
		if !finiteNumber(npcPosition[i]) || !finiteNumber(candidatePosition[i]) {
			return SceneNearAcquisitionMetricsLab{}, errSceneNearAcquisitionLab
		}
	}
	if !finiteNumber(parameters.BaseAttackStartRange) || parameters.BaseAttackStartRange <= 0 ||
		!finiteNumber(aiAdaptedRange) || aiAdaptedRange <= 0 ||
		!finiteNumber(parameters.AttackStartRange) || parameters.AttackStartRange <= 0 {
		return SceneNearAcquisitionMetricsLab{}, errSceneNearAcquisitionLab
	}
	for i := range result.Delta {
		result.Delta[i] = float32(candidatePosition[i] - npcPosition[i])
		result.AxisSquared[i] = float32(result.Delta[i] * result.Delta[i])
		if !finiteNumber(result.Delta[i]) || !finiteNumber(result.AxisSquared[i]) {
			return SceneNearAcquisitionMetricsLab{}, errSceneNearAcquisitionLab
		}
	}
	result.YXSquared = float32(result.AxisSquared[1] + result.AxisSquared[0])
	result.DistanceSquared = float32(result.YXSquared + result.AxisSquared[2])
	result.BaseRangeSquared = float32(parameters.BaseAttackStartRange * parameters.BaseAttackStartRange)
	result.AIAdaptedRangeSquared = float32(aiAdaptedRange * aiAdaptedRange)
	result.ServerEffectiveRangeSquared = float32(parameters.AttackStartRange * parameters.AttackStartRange)
	if !finiteNumber(result.YXSquared) || !finiteNumber(result.DistanceSquared) ||
		!finiteNumber(result.BaseRangeSquared) || !finiteNumber(result.AIAdaptedRangeSquared) ||
		!finiteNumber(result.ServerEffectiveRangeSquared) {
		return SceneNearAcquisitionMetricsLab{}, errSceneNearAcquisitionLab
	}
	result.WithinBase = result.DistanceSquared <= result.BaseRangeSquared
	result.WithinAIAdapted = result.DistanceSquared <= result.AIAdaptedRangeSquared
	result.PerceptionNear = result.WithinBase && result.WithinAIAdapted
	result.ServerNear = result.DistanceSquared < result.ServerEffectiveRangeSquared
	result.SpeciesHostility = parameters.SpeciesHostility
	result.ServerNearAndHostile = result.ServerNear && result.SpeciesHostility
	result.NearBranchConditions = result.PerceptionNear && result.ServerNearAndHostile
	return result, nil
}
