package runtimeowner

import (
	"fmt"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// BirthSamplingSlotLab transfers exclusive use of one sampler key to this
// owner's semantic loop. Several keys can share one source sampler. The callback
// must qualify its inputs; this option does not supply native physics authority.
// It may be absent only when the canonical configured reason bypasses validation.
// Absence preserves the existing fixed-descriptor request path.
type BirthSamplingSlotLab struct {
	Slot, Key int
	Sampler   *entity.PlacementSampler
	Prepare   entity.SpawnCandidatePreparationLab
	Admit     entity.SpawnCandidateAdmissionLab
}

type birthSamplingSlotLab struct {
	config   BirthSamplingSlotLab
	lease    entity.SampleLease
	ref      entity.GoActorRef
	hasLease bool
}

func (o *Owner) prepareBirthSamplingLab(config []BirthSamplingSlotLab) error {
	if len(config) == 0 {
		return nil
	}
	if len(config) > 128 || len(o.births) > 128 {
		return ErrOwner
	}
	o.birthSampling = make([]*birthSamplingSlotLab, len(o.births))
	for _, c := range config {
		if c.Slot < 0 || c.Slot >= len(o.births) || o.birthSampling[c.Slot] != nil || c.Sampler == nil || c.Key < 0 || c.Key >= c.Sampler.Capacity() || c.Sampler.MaxChildren() != 1 {
			return ErrOwner
		}
		p := c.Sampler.Placement()
		if c.Prepare != nil && !p.Area {
			return ErrOwner
		}
		d, context, _ := o.pool.NPCSlotExpectation(c.Slot)
		if context.Reason.Type == 0 && c.Admit == nil {
			return ErrOwner
		}
		if d.SpawnerID != p.ID || d.SpawnerType != p.SpawnerType || d.GroupType != 0 || d.GroupID != 0 || d.GroupMember != 0 {
			return ErrOwner
		}
		for _, existing := range o.birthSampling {
			if existing != nil && existing.config.Sampler == c.Sampler && existing.config.Key == c.Key {
				return ErrOwner
			}
		}
		o.birthSampling[c.Slot] = &birthSamplingSlotLab{config: c}
	}
	return nil
}

func (o *Owner) releaseBirthSampleLab(slot int) error {
	if slot < 0 || slot >= len(o.birthSampling) || o.birthSampling[slot] == nil || !o.birthSampling[slot].hasLease {
		return nil
	}
	s := o.birthSampling[slot]
	if err := s.config.Sampler.Release(s.lease); err != nil {
		return fmt.Errorf("%w: sampled birth lease: %w", ErrOwner, err)
	}
	s.hasLease, s.lease, s.ref = false, entity.SampleLease{}, entity.GoActorRef{}
	return nil
}

// RequestBirth samples/admit/rebinds before the ordinary WZ2 request reservation.
// Rejections consume original RNG but create no pending birth or actor life.
// An accepted source lease stays owned until rejection, exact RETIRE or Close.
func (o *Owner) RequestBirth(t Ticket, slot int, now time.Duration) (wire.Frame, error) {
	if o == nil || len(o.birthSampling) == 0 || slot < 0 || slot >= len(o.birthSampling) || o.birthSampling[slot] == nil {
		return o.requestBirth(t, slot, now)
	}
	if err := o.check(t, now); err != nil {
		return wire.Frame{}, err
	}
	s := o.birthSampling[slot]
	if !o.boot.Complete() || o.births[slot].active || !o.pool.NPCSlotAvailable(slot) || s.hasLease {
		return wire.Frame{}, ErrOwner
	}
	var scratch [1]entity.Spawn
	old, context, _ := o.pool.NPCSlotExpectation(slot)
	sample, err := s.config.Sampler.SampleSoloPreparedForContextLab(s.config.Key, scratch[:0], now.Milliseconds(), context, s.config.Prepare, s.config.Admit)
	if err != nil {
		return wire.Frame{}, err
	}
	s.lease, s.hasLease = sample.Lease, true
	if err = o.pool.RebindVacantNPCSlotLab(slot, sample.Spawn); err == nil {
		var frame wire.Frame
		frame, err = o.requestBirth(t, slot, now)
		if err == nil {
			return frame, nil
		}
		if restoreErr := o.pool.RebindVacantNPCSlotLab(slot, old); restoreErr != nil {
			o.Close()
			return wire.Frame{}, restoreErr
		}
	}
	if releaseErr := o.releaseBirthSampleLab(slot); releaseErr != nil {
		o.Close()
		return wire.Frame{}, releaseErr
	}
	return wire.Frame{}, err
}
