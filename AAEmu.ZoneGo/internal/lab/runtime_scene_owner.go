package lab

import (
	"fmt"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// One owner loop shares one planner/search workspace. Only controller metadata
// and caller-owned route results belong to a life; current poses/HP stay in Owner.
type runtimeSceneOwner struct {
	environment *runtimeSceneEnvironment
	planner     *entity.GroundRoutePlannerLab
	spawns      []entity.Spawn
	slots       []entity.GoActorRef
	states      map[entity.GoActorRef]*runtimeSceneRun
	population  *runtimeScenePopulation
	staticPart  *runtimeSceneStaticPart
}

func newRuntimeSceneOwner(env *runtimeSceneEnvironment, z RuntimeAssignment) (*runtimeSceneOwner, error) {
	if env == nil {
		return nil, nil
	}
	if len(z.Spawns) == 0 || len(z.Spawns) >= z.Capacity || z.Capacity > 128 {
		return nil, fmt.Errorf("bounded scene slots and Player capacity required")
	}
	planner, err := env.config.Navigation.NewGroundRoutePlannerLab()
	if err != nil {
		return nil, err
	}
	s := &runtimeSceneOwner{environment: env, planner: planner,
		spawns: append([]entity.Spawn(nil), z.Spawns...), slots: make([]entity.GoActorRef, len(z.Spawns)),
		states: make(map[entity.GoActorRef]*runtimeSceneRun, len(z.Spawns))}
	if env.populationRules != nil {
		s.population, err = newRuntimeScenePopulation(*env.populationRules, len(z.Spawns))
		if err != nil {
			return nil, err
		}
	}
	return s, nil
}

func (s *runtimeSceneOwner) close() {
	if s != nil {
		if s.staticPart != nil {
			s.staticPart.close()
			s.staticPart = nil
		}
		clear(s.states)
		clear(s.slots)
		s.environment, s.planner, s.spawns = nil, nil, nil
		s.population = nil
	}
}

// Retirement arrives from the same validated Owner.Handle loop. Never sweep or
// sort the actor map on a tick, and never resolve a retired life through its ID.
func (s *runtimeSceneOwner) forget(ref entity.GoActorRef) {
	if s == nil {
		return
	}
	if state := s.states[ref]; state != nil {
		if s.slots[state.slot] == ref {
			s.slots[state.slot] = entity.GoActorRef{}
		}
		delete(s.states, ref)
	}
}

func (s *runtimeSceneOwner) acknowledge(ref entity.GoActorRef, ack wire.ZoneActionAck, current entity.GoActorObservationView, now time.Duration) *RuntimeSceneEvent {
	if s == nil {
		return nil
	}
	state := s.states[ref]
	if state == nil || state.npc != ref || state.snapshotSHA != ack.Life.SnapshotSHA256 ||
		ack.Life.ID != ref.ID || ack.Life.Token != ref.WorldToken || ack.Life.Kind != ref.Kind ||
		ack.Ticket.ActorEpoch != ref.Epoch || ack.Ticket.ActorInstanceID != ref.InstanceID || ack.Ticket.ZoneID != ref.ZoneID {
		return nil
	}
	// ref is frozen when Owner issues the request. ACK lacks Go's local session
	// and generation, so reconstructing ref from an ID after ABA is forbidden.
	wasStopping := state.phase == "stopping_home"
	state.acknowledge(ack, now)
	if wasStopping && state.phase == "confirming_return" {
		// Require a capture newer than ALL H4 already consumed at Stop ACK.
		// World increments observation revisions for every capture, including
		// unchanged state. A pre-commit capture arriving before ACK cannot rearm.
		state.stopObservationFloor = max(state.stopObservationFloor, current.WorldStateRevision)
	}
	return state.event(ack.BaselineRevision)
}

func (s *runtimeSceneOwner) step(o *runtimeowner.Owner, ticket runtimeowner.Ticket, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	if s == nil {
		return wire.Frame{}, false, nil, nil
	}
	var scratch [1]runtimeowner.NPCObservation
	_, count, err := o.ScanNPCObservations(ticket, now, 1, scratch[:])
	if err != nil || count == 0 || !scratch[0].HasObservation {
		return wire.Frame{}, false, nil, err
	}
	v := scratch[0]
	if v.Slot < 0 || v.Slot >= len(s.slots) || v.Ref.Kind != wire.GoActorNPC {
		return wire.Frame{}, false, nil, fmt.Errorf("scene observation slot/life outside configured cohort")
	}
	actor, present := o.Lookup(v.Ref.ID)
	if !present || actor.Ref != v.Ref || actor.NPC.TemplateID != s.spawns[v.Slot].TemplateID {
		return wire.Frame{}, false, nil, fmt.Errorf("scene observation does not identify current configured NPC")
	}
	state, err := s.bindObservation(v, actor)
	if err != nil {
		return wire.Frame{}, false, nil, err
	}
	return state.stepObservation(o, ticket, v, now)
}

// bindObservation retains one bounded controller per current full life. Repeated
// observations do not replace the anchor, acknowledged phase or existing route.
func (s *runtimeSceneOwner) bindObservation(v runtimeowner.NPCObservation, actor entity.GoActorView) (*runtimeSceneRun, error) {
	if s == nil || s.environment == nil || v.Slot < 0 || v.Slot >= len(s.slots) ||
		!v.HasObservation || actor.Ref != v.Ref || v.Ref.Kind != wire.GoActorNPC ||
		actor.NPC.TemplateID != s.spawns[v.Slot].TemplateID {
		return nil, fmt.Errorf("scene bind requires exact current configured observation")
	}
	if old := s.slots[v.Slot]; old != v.Ref {
		s.forget(old)
		s.slots[v.Slot] = v.Ref
	}
	state := s.states[v.Ref]
	if state == nil {
		state = &runtimeSceneRun{env: s.environment, planner: s.planner, spawn: s.spawns[v.Slot],
			slot: v.Slot, snapshotSHA: actor.Context.SnapshotSHA256, npc: v.Ref,
			home: v.Observation.State.WorldPosition, homeRotation: v.Observation.State.WorldRotationRadians, phase: "idle"}
		s.states[v.Ref] = state
	}
	return state, nil
}
