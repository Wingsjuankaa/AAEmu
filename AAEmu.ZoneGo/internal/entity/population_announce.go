package entity

import (
	"errors"
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worlddef"
	"math"
)

var errAnnouncementCommitted = errors.New("population announcement committed before controller failure")

// announceUnit is the common occupancy/World ownership commit for queued and
// immediate attempts. One batch context is shared by its children; observers
// receive a detached value. World replies are asynchronous, not synchronous
// preparation failures, and therefore never retry the same announcement here.
func (p *PopulationRuntime) announceUnit(index int, a spawn.Attempt, now int64, context *SpawnContext, immediate bool) ([]wire.Frame, PopulationNotice, error) {
	r := &p.placements[index]
	u := &r.units[a.Key]
	if u.owned || p.nextGroup == math.MaxUint32 {
		return nil, PopulationNotice{}, wire.ErrBody
	}
	var batch []Spawn
	var lease SampleLease
	var err error
	required := r.admission != nil || r.preparation != nil
	if required {
		required, err = spawnReasonValidationRequiredLab(context)
		if err != nil {
			return nil, PopulationNotice{}, err
		}
		if required && p.worldMode == worlddef.DedicatedLocal {
			compatible, e := p.registry.content.persistentCompatible(r.sampler.placement.SpawnerType)
			if e != nil {
				return nil, PopulationNotice{}, e
			}
			required = !compatible
		}
	}
	if required && r.admission == nil {
		return nil, PopulationNotice{}, fmt.Errorf("%w: original ValidateSpawn producer missing after source preparation installation", ErrSpawnAdmissionUnavailableLab)
	}
	if !required && r.preparation == nil {
		batch, lease, err = r.sampler.sample(a.Key, p.nextGroup, u.spawns, r.persistentNPC)
		if err != nil {
			return nil, PopulationNotice{}, err
		}
	} else {
		prepared, admissionErr := r.sampler.sampleSoloPreparationPolicyLab(a.Key, u.spawns, now, r.preparation, r.admission, r.persistentNPC, required)
		if admissionErr != nil {
			if !errors.Is(admissionErr, ErrSpawnCandidateRejectedLab) && !errors.Is(admissionErr, ErrSpawnAdmissionUnavailableLab) {
				return nil, PopulationNotice{}, admissionErr
			}
			candidate := prepared.Source
			n := PopulationNotice{Kind: "population_candidate_rejected", NowMS: now,
				Ref:   RuntimeUnitRef{SpawnerID: candidate.SpawnerID, Key: a.Key},
				Lease: prepared.Lease, Spawns: []Spawn{candidate}, Attempt: &a, Immediate: immediate}
			if context != nil {
				copy := *context
				n.Context = &copy
			}
			return nil, n, admissionErr
		}
		lease = prepared.Lease
		batch = u.spawns[:1]
		batch[0] = prepared.Spawn
	}
	slots, err := p.registry.AvailableSlots(len(batch), u.slots)
	if err != nil {
		r.sampler.Release(lease)
		return nil, PopulationNotice{}, err
	}
	requests := make([]SlotSpawn, len(batch))
	for i, s := range batch {
		requests[i] = SlotSpawn{slots[i], s}
	}
	var frames []wire.Frame
	if context == nil {
		frames, err = p.registry.Rearm(requests)
	} else {
		frames, err = p.registry.RearmWithContext(requests, *context)
	}
	if err != nil {
		r.sampler.Release(lease)
		return nil, PopulationNotice{}, err
	}
	u.lease, u.slots, u.spawns, u.owned = lease, slots, batch, true
	if lease.Unit.GroupID != 0 {
		p.nextGroup++
	}
	for _, slot := range slots {
		state, _ := p.registry.SlotState(slot)
		p.owners[slot] = slotOwner{index, a.Key, state.Generation}
	}
	if err = r.controller.Finish(a, spawn.Announced); err != nil {
		return nil, PopulationNotice{}, fmt.Errorf("%w: %v", errAnnouncementCommitted, err)
	}
	p.summary.ReservedUnits++
	p.summary.AnnouncedUnits++
	n := p.notice(index, a.Key, "population_unit_announced", now, true)
	n.Attempt = &a
	n.Immediate = immediate
	if context != nil {
		copy := *context
		n.Context = &copy
	}
	return frames, n, nil
}

// retirePlacement closes known actors synchronously and retains canceled pending
// generations until World resolves them. The caller controls active/queue flags
// and decides whether this retirement belongs to a one-shot or ordinary stop.
func (p *PopulationRuntime) retirePlacement(index int, now int64, kind string) ([]wire.Frame, []PopulationNotice, error) {
	r := &p.placements[index]
	var slots []int
	for _, u := range r.units {
		if u.owned {
			slots = append(slots, u.slots...)
		}
	}
	var frames []wire.Frame
	var err error
	if len(slots) != 0 {
		frames, err = p.registry.RetireSlots(slots)
		if err != nil {
			return nil, nil, err
		}
	}
	var notices []PopulationNotice
	for key := range r.units {
		if !r.units[key].owned {
			continue
		}
		closed, err := p.closeIfEmpty(index, key, kind, now)
		if err != nil {
			return nil, nil, err
		}
		if closed != nil {
			notices = append(notices, *closed)
		}
	}
	return frames, notices, nil
}
