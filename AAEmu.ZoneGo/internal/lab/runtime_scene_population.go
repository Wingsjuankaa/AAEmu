package lab

import (
	"fmt"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// These are detached scheduling diagnostics, never a new actor snapshot or
// permission. The native anchor is the first committed H4 Dead handled by this
// owner, before its ACK write, not the later operational RETIRE or corpse Delete.
type RuntimeScenePopulationEvent struct {
	Event    string            `json:"event"`
	Slot     int               `json:"slot"`
	Ref      entity.GoActorRef `json:"actor_ref"`
	DeathMS  int64             `json:"death_mono_ms"`
	AnchorMS int64             `json:"anchor_mono_ms"`
	DueMS    int64             `json:"due_mono_ms"`
	ActualMS int64             `json:"actual_mono_ms"`
	Reserved int               `json:"reserved"`
	Queued   int               `json:"queued"`
}

// One native solo placement has one population unit. Controllers reuse the
// existing indexed queue; the Zone's existing loop/ticker drives all of them.
// This metadata contains no pose/HP, Unit, second NPC registry or per-life timer.
type runtimeScenePopulationSlot struct {
	controller               *spawn.Controller
	activeRef, releasedRef   entity.GoActorRef
	pendingBirth, released   bool
	deathMS, anchorMS, dueMS int64
}
type runtimeScenePopulation struct {
	slots  []runtimeScenePopulationSlot
	cursor int
}

func qualifiedScenePopulationRules(r spawn.Rules, clock entity.SpawnerTime, descriptors []entity.Spawn) error {
	if r.Validate() != nil || r.Min != 0 || r.Max != 1 || r.DelayMin != 10 || r.DelayMax != 10 ||
		!clock.InitiallyActive || clock.Start != 0 || clock.End != 0 || clock.Destroy != 0 || len(descriptors) == 0 {
		return fmt.Errorf("death_respawn requires active all-day solo9075 fixed source delay10/max1/min0")
	}
	for _, s := range descriptors {
		if s.SpawnerID == 0 || s.SpawnerType != 9075 || s.TemplateID != 8172 || s.Member != 0 || s.Part != 0 || s.Table != 0 ||
			s.GroupType != 0 || s.GroupID != 0 || s.GroupMember != 0 {
			return fmt.Errorf("death_respawn requires exact ordinary8172/9075 descriptors without groups")
		}
	}
	return nil
}

// Read source rules once, retaining only this immutable value shared by owners.
// The ordinary scene/default path performs no new catalog lookup or scheduling.
func prepareScenePopulationRules(c *RuntimeConfig, content *entity.Content) (*spawn.Rules, error) {
	if c.Scene == nil || !c.Scene.DeathRespawn {
		return nil, nil
	}
	r, err := content.SpawnerRules(9075)
	if err != nil {
		return nil, err
	}
	clock, err := content.SpawnerTime(9075)
	if err != nil {
		return nil, err
	}
	for _, z := range c.Zones {
		if err = qualifiedScenePopulationRules(r, clock, z.Spawns); err != nil {
			return nil, err
		}
		for _, descriptor := range z.Spawns {
			if err = content.ValidateSpawn(descriptor); err != nil {
				return nil, err
			}
		}
	}
	return &r, nil
}

func newRuntimeScenePopulation(r spawn.Rules, count int) (*runtimeScenePopulation, error) {
	if count < 1 || count > 128 || r.Validate() != nil || r.Min != 0 || r.Max != 1 || r.DelayMin != 10 || r.DelayMax != 10 {
		return nil, fmt.Errorf("bounded death_respawn placements required")
	}
	p := &runtimeScenePopulation{slots: make([]runtimeScenePopulationSlot, count)}
	for i := range p.slots {
		controller, err := spawn.NewController(r)
		if err != nil {
			return nil, err
		}
		// SetActive deliberately does NOT Activate/rebuild a queue. The first
		// birth remains an explicit host request, never an automatic initial A.
		if err = controller.SetActive(0, true); err != nil {
			return nil, err
		}
		p.slots[i].controller = controller
	}
	return p, nil
}

func (s *runtimeScenePopulationSlot) event(kind string, slot int, ref entity.GoActorRef, now int64) *RuntimeScenePopulationEvent {
	state := s.controller.State()
	return &RuntimeScenePopulationEvent{Event: kind, Slot: slot, Ref: ref, DeathMS: s.deathMS, AnchorMS: s.anchorMS,
		DueMS: s.dueMS, ActualMS: now, Reserved: state.Reserved, Queued: state.Queued}
}
func (s *runtimeScenePopulationSlot) release(now int64) error {
	// Fixed10/10 makes the uniform irrelevant; this does not claim RNG parity.
	if err := s.controller.Release(0, now, 0); err != nil {
		return err
	}
	job, ok := s.controller.NextJob()
	if !ok {
		return fmt.Errorf("death_respawn release lost its source queue job")
	}
	s.anchorMS, s.dueMS = now, job.DueMS
	return nil
}

func (p *runtimeScenePopulation) committed(slot int, ref entity.GoActorRef, now int64) (*RuntimeScenePopulationEvent, error) {
	if slot < 0 || slot >= len(p.slots) || ref.Kind != wire.GoActorNPC || ref.ID == 0 || ref.WorldToken == 0 || ref.Generation == 0 {
		return nil, fmt.Errorf("death_respawn commit requires exact full NPC life and slot")
	}
	s := &p.slots[slot]
	if !s.pendingBirth && s.activeRef == ref {
		return nil, nil
	}
	if !s.pendingBirth || s.activeRef != (entity.GoActorRef{}) || s.controller.State().Reserved != 1 {
		return nil, fmt.Errorf("death_respawn commit has no announced reservation")
	}
	s.activeRef, s.releasedRef = ref, entity.GoActorRef{}
	s.pendingBirth, s.released = false, false
	s.deathMS, s.anchorMS, s.dueMS = 0, 0, 0
	return s.event("birth_committed", slot, ref, now), nil
}

func (p *runtimeScenePopulation) observed(ref entity.GoActorRef, observation entity.GoActorObservationView, now int64) (*RuntimeScenePopulationEvent, error) {
	if ref.Kind != wire.GoActorNPC || observation.WorldStateRevision == 0 || observation.State.Flags&wire.ActorObservationDead == 0 {
		return nil, nil
	}
	for slot := range p.slots {
		s := &p.slots[slot]
		if s.activeRef != ref || s.released {
			continue
		}
		if err := s.release(now); err != nil {
			return nil, err
		}
		s.released, s.releasedRef, s.deathMS = true, ref, now
		return s.event("death_release", slot, ref, now), nil
	}
	return nil, nil
}

func (p *runtimeScenePopulation) retired(ref entity.GoActorRef, now int64) (*RuntimeScenePopulationEvent, error) {
	for slot := range p.slots {
		s := &p.slots[slot]
		if s.activeRef != ref || ref == (entity.GoActorRef{}) {
			continue
		}
		var event *RuntimeScenePopulationEvent
		if !s.released {
			// Explicit live retirement follows normal population release. A
			// later explicit recreation may ClearQueue/force its own new birth.
			if err := s.release(now); err != nil {
				return nil, err
			}
			s.released, s.releasedRef = true, ref
			event = s.event("alive_retire_release", slot, ref, now)
		}
		s.activeRef = entity.GoActorRef{}
		// Dead+10 remains intact even when corpse/operational RETIRE is late.
		return event, nil
	}
	return nil, nil
}

func (p *runtimeScenePopulation) rejected(slot int, now int64) (*RuntimeScenePopulationEvent, error) {
	if slot < 0 || slot >= len(p.slots) || !p.slots[slot].pendingBirth {
		return nil, fmt.Errorf("death_respawn rejection has no pending slot")
	}
	s := &p.slots[slot]
	if err := s.release(now); err != nil {
		return nil, err
	}
	s.pendingBirth = false
	// Unknown World rejection closes this announced reservation. Reusing the
	// source delay is an explicit Go adapter recovery policy, NOT a native
	// negative-World-reply retry rule or an invented placement/descriptor reason.
	return s.event("birth_rejected", slot, s.releasedRef, now), nil
}

func (s *runtimeSceneOwner) requestBirth(o *runtimeowner.Owner, ticket runtimeowner.Ticket, slot int, now time.Duration) (wire.Frame, *RuntimeScenePopulationEvent, error) {
	if s == nil || s.population == nil {
		frame, err := o.RequestBirth(ticket, slot, now)
		return frame, nil, err
	}
	p := s.population
	summary := o.Summary()
	if ticket != summary.Ticket {
		return wire.Frame{}, nil, runtimeowner.ErrStaleTicket
	}
	if summary.Closed || now < 0 || slot < 0 || slot >= len(p.slots) || p.slots[slot].activeRef != (entity.GoActorRef{}) || p.slots[slot].pendingBirth || summary.PendingBirths != 0 {
		return wire.Frame{}, nil, runtimeowner.ErrOwner
	}
	if _, pending := o.ActionDeadline(); pending {
		return wire.Frame{}, nil, runtimeowner.ErrOwner
	}
	state, ms := &p.slots[slot], now.Milliseconds()
	if err := state.controller.ClearQueue(ms); err != nil {
		return wire.Frame{}, nil, err
	}
	attempt, ok, err := state.controller.BeginImmediate(ms)
	if err != nil || !ok {
		return wire.Frame{}, nil, fmt.Errorf("death_respawn explicit reservation: %w", runtimeowner.ErrOwner)
	}
	frame, err := o.RequestBirth(ticket, slot, now)
	if err != nil {
		if finishErr := state.controller.Finish(attempt, spawn.RetryShort); finishErr != nil {
			return wire.Frame{}, nil, finishErr
		}
		return wire.Frame{}, nil, err
	}
	if err = state.controller.Finish(attempt, spawn.Announced); err != nil {
		return wire.Frame{}, nil, err
	}
	state.pendingBirth = true
	state.dueMS = 0 // An explicit force request cleared the old queued deadline.
	return frame, state.event("explicit_birth_requested", slot, state.releasedRef, ms), nil
}

func (s *runtimeSceneOwner) populationStep(o *runtimeowner.Owner, step runtimeowner.Step, now time.Duration) (*RuntimeScenePopulationEvent, error) {
	if s == nil || s.population == nil {
		return nil, nil
	}
	p, ms := s.population, now.Milliseconds()
	if step.HasBirth {
		if step.Birth.Slot < 0 || step.Birth.Slot >= len(s.spawns) || step.Birth.Descriptor != s.spawns[step.Birth.Slot] {
			return nil, fmt.Errorf("death_respawn commit descriptor mismatch")
		}
		current, present := o.Lookup(step.BirthRef.ID)
		if !present || current.Ref != step.BirthRef {
			return nil, fmt.Errorf("death_respawn commit does not resolve exact current full life")
		}
		return p.committed(step.Birth.Slot, step.BirthRef, ms)
	}
	if step.HasRejectedBirth {
		return p.rejected(step.RejectedBirthSlot, ms)
	}
	if step.HasRetiredRef {
		return p.retired(step.RetiredRef, ms)
	}
	if step.HasObservation {
		observation, ok := o.SceneObservation(step.ObservedRef)
		if !ok {
			return nil, fmt.Errorf("death_respawn lost verified H4 current life")
		}
		return p.observed(step.ObservedRef, observation, ms)
	}
	return nil, nil
}

func (s *runtimeSceneOwner) nextPopulationBirth(o *runtimeowner.Owner, ticket runtimeowner.Ticket, now time.Duration) (wire.Frame, bool, *RuntimeScenePopulationEvent, error) {
	if s == nil || s.population == nil {
		return wire.Frame{}, false, nil, nil
	}
	summary := o.Summary()
	if ticket != summary.Ticket {
		return wire.Frame{}, false, nil, runtimeowner.ErrStaleTicket
	}
	if summary.Closed || now < 0 {
		return wire.Frame{}, false, nil, runtimeowner.ErrOwner
	}
	if summary.PendingBirths != 0 {
		return wire.Frame{}, false, nil, nil
	}
	if _, pending := o.ActionDeadline(); pending {
		return wire.Frame{}, false, nil, nil
	}
	p, ms := s.population, now.Milliseconds()
	for visited := 0; visited < len(p.slots); visited++ {
		slot := p.cursor
		p.cursor = (p.cursor + 1) % len(p.slots)
		state := &p.slots[slot]
		if state.activeRef != (entity.GoActorRef{}) || state.pendingBirth {
			continue
		}
		attempt, ok, err := state.controller.Begin(ms, true) // Qualified all-day source window.
		if err != nil {
			return wire.Frame{}, false, nil, err
		}
		if !ok {
			continue
		}
		frame, err := o.RequestBirth(ticket, slot, now)
		if err != nil {
			if finishErr := state.controller.Finish(attempt, spawn.RetryShort); finishErr != nil {
				return wire.Frame{}, false, nil, finishErr
			}
			return wire.Frame{}, false, nil, err
		}
		if err = state.controller.Finish(attempt, spawn.Announced); err != nil {
			return wire.Frame{}, false, nil, err
		}
		state.pendingBirth = true
		return frame, true, state.event("respawn_requested", slot, state.releasedRef, ms), nil
	}
	return wire.Frame{}, false, nil, nil
}
