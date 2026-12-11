package entity

import (
	"fmt"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// SoloAdmissionSampleLab keeps source provenance separate from the adjusted
// descriptor. Spawn is usable only on success. On rejection/unavailable physics,
// Source/Lease are diagnostic values: the temporary lease is already released.
// This object grants no actor identity, physics readiness or World authority.
type SoloAdmissionSampleLab struct {
	Source, Spawn Spawn
	Lease         SampleLease
}

// SampleSoloAdmittedLab is the shared preparation boundary for owners that must
// sample/admit before requesting a birth. It never constructs or calls Registry,
// a GoActorPool, a transport, a controller, or a second simulation loop.
// The owner retains a successful source lease until announcement failure or
// lifecycle closure; failed admission releases counts but keeps consumed RNG.
func (s *PlacementSampler) SampleSoloAdmittedLab(key int, dst []Spawn, nowMS int64, admit SpawnCandidateAdmissionLab) (SoloAdmissionSampleLab, error) {
	return s.sampleSoloAdmittedLab(key, dst, nowMS, admit, 0)
}

// SampleSoloAdmittedForContextLab preserves39347a00's reason discriminator:
// a canonical nonzero reason bypasses BOTH occupancy and the later area gate.
// This is not inferred from event.Code, faction/TrailingType or a force flag.
func (s *PlacementSampler) SampleSoloAdmittedForContextLab(key int, dst []Spawn, nowMS int64, context SpawnContext, admit SpawnCandidateAdmissionLab) (SoloAdmissionSampleLab, error) {
	return s.SampleSoloPreparedForContextLab(key, dst, nowMS, context, nil, admit)
}

// SampleSoloPreparedForContextLab executes unconditional source preparation
// before the reason-gated ValidateSpawn callback. Source/lease retain the raw
// sampled provenance; neither callback can change the identity or sampler RNG.
func (s *PlacementSampler) SampleSoloPreparedForContextLab(key int, dst []Spawn, nowMS int64, context SpawnContext, prepare SpawnCandidatePreparationLab, admit SpawnCandidateAdmissionLab) (SoloAdmissionSampleLab, error) {
	required, err := spawnReasonValidationRequiredLab(&context)
	if err != nil {
		return SoloAdmissionSampleLab{}, err
	}
	return s.sampleSoloPreparationPolicyLab(key, dst, nowMS, prepare, admit, 0, required)
}

func spawnReasonValidationRequiredLab(context *SpawnContext) (bool, error) {
	if context == nil {
		return true, nil // Native Update passes NULL; Spawn writes reason0.
	}
	if err := context.validate(); err != nil {
		return false, err
	}
	return context.Reason.Type == 0, nil
}

func (s *PlacementSampler) sampleSoloAdmittedLab(key int, dst []Spawn, nowMS int64, admit SpawnCandidateAdmissionLab, preferredNPC uint32) (SoloAdmissionSampleLab, error) {
	return s.sampleSoloAdmissionPolicyLab(key, dst, nowMS, admit, preferredNPC, true)
}

func (s *PlacementSampler) sampleSoloAdmissionPolicyLab(key int, dst []Spawn, nowMS int64, admit SpawnCandidateAdmissionLab, preferredNPC uint32, required bool) (SoloAdmissionSampleLab, error) {
	return s.sampleSoloPreparationPolicyLab(key, dst, nowMS, nil, admit, preferredNPC, required)
}

func (s *PlacementSampler) sampleSoloPreparationPolicyLab(key int, dst []Spawn, nowMS int64, prepare SpawnCandidatePreparationLab, admit SpawnCandidateAdmissionLab, preferredNPC uint32, required bool) (SoloAdmissionSampleLab, error) {
	if s == nil || required && admit == nil || nowMS < 0 || s.hasGroups || s.MaxChildren() != 1 {
		return SoloAdmissionSampleLab{}, wire.ErrBody
	}
	batch, lease, err := s.sample(key, 0, dst, preferredNPC)
	if err != nil {
		return SoloAdmissionSampleLab{}, err
	}
	result := SoloAdmissionSampleLab{Source: batch[0], Lease: lease}
	adjusted := result.Source
	position, accepted := [3]float32{adjusted.X, adjusted.Y, adjusted.Z}, true
	var admissionErr error
	if prepare != nil {
		position, admissionErr = prepare(result.Source, nowMS)
		if admissionErr == nil {
			adjusted.X, adjusted.Y, adjusted.Z = position[0], position[1], position[2]
			admissionErr = s.content.ValidateSpawn(adjusted)
		}
	}
	if admissionErr == nil && required {
		position, accepted, admissionErr = admit(adjusted, nowMS)
	}
	if admissionErr == nil && accepted {
		adjusted.X, adjusted.Y, adjusted.Z = position[0], position[1], position[2]
		admissionErr = s.content.ValidateSpawn(adjusted)
	}
	if admissionErr != nil || !accepted {
		if err := s.Release(lease); err != nil {
			return result, fmt.Errorf("%w: %w", ErrSpawnAdmissionUnavailableLab, err)
		}
		if admissionErr != nil {
			return result, fmt.Errorf("%w: %w", ErrSpawnAdmissionUnavailableLab, admissionErr)
		}
		return result, ErrSpawnCandidateRejectedLab
	}
	result.Spawn = adjusted
	return result, nil
}
