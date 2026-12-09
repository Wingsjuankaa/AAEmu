package entity

import "fmt"

// ScenePerceptionParametersLab are original source parameters, not permission
// to see, select or attack a Player. Candidate validity, faction, LOS and the
// acquisition/retention state machine remain separate conditions.
type ScenePerceptionParametersLab struct {
	ModelID, ActorModelID                                  uint32
	SpeciesHostility                                       bool
	BaseAttackStartRange                                   float32
	AttackStartRange, SightRange, FOVPrimary, FOVSecondary float32
	AggroRangeGetter                                       int32
}

// ScenePerceptionLab reuses the existing shared npc/model/actor catalogs. It
// implements the original producer and FindNewTargetIfItNeed range modifier
// only for use_range_mod=false. The formula5 branch is explicitly unsupported.
// Raw61 is a captured, validated signed32 getter; zero is never inferred.
func (m *MotionModels) ScenePerceptionLab(template, currentModel uint32, raw61 int32) (ScenePerceptionParametersLab, error) {
	return m.scenePerceptionLab(template, currentModel, raw61, nil)
}

// ScenePerceptionForLevelsLab adds the original target-dependent server range
// modifier. Callers must qualify current levels from the exact actor pair.
// The existing runtime uses ScenePerceptionLab, which still rejects this
// branch when levels are unavailable; no stale snapshot fallback is provided.
func (m *MotionModels) ScenePerceptionForLevelsLab(template, currentModel uint32, raw61 int32, levels ScenePerceptionLevelsLab) (ScenePerceptionParametersLab, error) {
	return m.scenePerceptionLab(template, currentModel, raw61, &levels)
}

func (m *MotionModels) scenePerceptionLab(template, currentModel uint32, raw61 int32, levels *ScenePerceptionLevelsLab) (ScenePerceptionParametersLab, error) {
	fail := func() (ScenePerceptionParametersLab, error) {
		return ScenePerceptionParametersLab{}, fmt.Errorf("NPC %d lacks admitted scene perception parameters", template)
	}
	if m == nil || m.base == nil || m.models == nil || m.actors == nil {
		return fail()
	}
	n, ok := m.base.npcs.FindID(int64(template))
	if !ok {
		return fail()
	}
	model, err := integer(m.base.npcs, n, "model_id")
	if err != nil || model != currentModel {
		return fail()
	}
	row, ok := m.models.FindID(int64(model))
	if !ok {
		return fail()
	}
	kind, err := m.models.Get(row, "sub_type")
	if err != nil || !kind.Valid || kind.Text != "ActorModel" {
		return fail()
	}
	actor, err := integer(m.models, row, "sub_id")
	if err != nil {
		return fail()
	}
	a, ok := m.actors.FindID(int64(actor))
	if !ok {
		return fail()
	}
	useFormula, err := sourceBool(m.base.npcs, n, "use_range_mod")
	if err != nil || useFormula && levels == nil {
		return fail()
	}
	hostile, err := sourceBool(m.base.npcs, n, "aggression")
	if err != nil {
		return fail()
	}
	attack, err := number(m.actors, a, "attack_start_range")
	if err != nil {
		return fail()
	}
	sight, err := number(m.actors, a, "sight_range")
	if err != nil {
		return fail()
	}
	fov, err := number(m.actors, a, "sight_fov")
	if err != nil {
		return fail()
	}
	attackScale, err := number(m.base.npcs, n, "attack_start_range_scale")
	if err != nil {
		return fail()
	}
	sightScale, err := number(m.base.npcs, n, "sight_range_scale")
	if err != nil {
		return fail()
	}
	fovScale, err := number(m.base.npcs, n, "sight_fov_scale")
	if err != nil {
		return fail()
	}
	factor := float32(float32(float32(raw61)+float32(100)) / float32(100))
	baseAttack := float32(attack * attackScale)
	attack = float32(baseAttack * factor)
	sight = float32(float32(sight*sightScale) * factor)
	fov = float32(fov * fovScale)
	if useFormula {
		attack, err = OriginalNPCPerceptionRangeModLab(attack, levels.NPC, levels.Target)
		if err != nil {
			return fail()
		}
		sight, err = OriginalNPCPerceptionRangeModLab(sight, levels.NPC, levels.Target)
		if err != nil {
			return fail()
		}
	}
	// Reject unsupported negative/zero ranges rather than inventing a native
	// clamp or treating a negative squared radius as a grant.
	if !finiteNumber(baseAttack) || !finiteNumber(attack) || !finiteNumber(sight) || !finiteNumber(fov) || baseAttack <= 0 || attack <= 0 || sight <= 0 || fov <= 0 || factor <= 0 {
		return fail()
	}
	return ScenePerceptionParametersLab{
		ModelID: model, ActorModelID: actor, SpeciesHostility: hostile,
		BaseAttackStartRange: baseAttack, AttackStartRange: attack,
		SightRange: sight, FOVPrimary: fov, FOVSecondary: fov, AggroRangeGetter: raw61,
	}, nil
}
