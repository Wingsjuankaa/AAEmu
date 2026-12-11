package entity

import (
	"errors"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var ErrSpawnCandidateRejectedLab = errors.New("source candidate rejected before announcement")
var ErrSpawnAdmissionUnavailableLab = errors.New("source candidate admission unavailable")

// SpawnCandidateAdmissionLab runs on the owner loop before slot allocation or
// World announcement. Inputs/results are values; only position may be adjusted.
// false,nil is a KNOWN rejection. Unknown/incomplete physics must return error.
// The producer must implement its declared source profile, including actor
// prechecks; installing a callback does not establish native equivalence.
type SpawnCandidateAdmissionLab func(candidate Spawn, nowMS int64) (position [3]float32, accepted bool, err error)

// SetSpawnAdmissionLab installs once, before Start, for an original solo
// placement. Group preparation has a different source consumer and is rejected
// here rather than silently validating only its leader or a subset of children.
// Sources/geometry can be shared by callbacks; no per-actor geometry is retained.
func (p *PopulationRuntime) SetSpawnAdmissionLab(spawnerID uint32, admit SpawnCandidateAdmissionLab) error {
	if p == nil || p.started || admit == nil {
		return wire.ErrBody
	}
	index := p.signalPlacement(spawnerID)
	if index < 0 {
		return wire.ErrBody
	}
	r := &p.placements[index]
	if r.admission != nil || r.sampler.hasGroups || r.sampler.MaxChildren() != 1 {
		return ErrSignalCapability
	}
	r.admission = admit
	return nil
}
