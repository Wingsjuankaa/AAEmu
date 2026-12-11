package entity

import "fmt"

// SpawnCandidatePreparationLab is BEFORE39347a00. It must not be hidden in
// the admission callback, whose reason/persistent gates may omit that callback.
// The producer supplies a qualified source profile; only position may change.
type SpawnCandidatePreparationLab func(candidate Spawn, nowMS int64) ([3]float32, error)

// OriginalAreaSpawnGroundZLab preserves39349110's terrain+.1 and393495e3's
// solo packet+.4 as TWO f32 operations. It is only the ground/solo area profile;
// it proves neither terrain registration, spacing nor full spawn admission.
func OriginalAreaSpawnGroundZLab(height float32) (float32, error) {
	if !finiteNumber(height) {
		return 0, fmt.Errorf("finite original source terrain height required")
	}
	result := float32(height + float32(.1))
	result = float32(result + float32(.4))
	if !finiteNumber(result) {
		return 0, fmt.Errorf("source ground preparation overflow")
	}
	return result, nil
}

// SetAreaSpawnPreparationLab installs source preparation once before Start.
// Its scope is the original solo area path, independent of the reason gate.
func (p *PopulationRuntime) SetAreaSpawnPreparationLab(id uint32, prepare SpawnCandidatePreparationLab) error {
	if p == nil || p.started || prepare == nil {
		return ErrSignalCapability
	}
	index := p.signalPlacement(id)
	if index < 0 {
		return ErrSignalCapability
	}
	r := &p.placements[index]
	if r.preparation != nil || !r.sampler.placement.Area || r.sampler.hasGroups || r.sampler.MaxChildren() != 1 {
		return ErrSignalCapability
	}
	r.preparation = prepare
	return nil
}
