package lab

import (
	"fmt"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/spawn"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// One owner loop shares one planner/search workspace. Only controller metadata
// and caller-owned route results belong to a life; current poses/HP stay in Owner.
type runtimeSceneBinding struct {
	roaming     *runtimeRoamingStreams
	environment *runtimeSceneEnvironment
	planner     *entity.GroundRoutePlannerLab
}

type runtimeSceneOwner struct {
	roaming       *runtimeRoamingStreams
	environment   *runtimeSceneEnvironment
	planner       *entity.GroundRoutePlannerLab
	spawns        []entity.Spawn
	slots         []entity.GoActorRef
	states        map[entity.GoActorRef]*runtimeSceneRun
	population    *runtimeScenePopulation
	staticPart    *runtimeSceneStaticPart
	spawnBindings map[uint32]*runtimeSceneBinding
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
	s := &runtimeSceneOwner{roaming: newRuntimeRoamingStreams(env.config), environment: env, planner: planner,
		spawns: append([]entity.Spawn(nil), z.Spawns...), slots: make([]entity.GoActorRef, len(z.Spawns)),
		states: make(map[entity.GoActorRef]*runtimeSceneRun, len(z.Spawns))}
	hasPopulation := env.populationRules != nil
	if len(z.spawnEnvironments) > 0 {
		byEnvironment := map[*runtimeSceneEnvironment]*runtimeSceneBinding{env: {environment: env, planner: planner, roaming: s.roaming}}
		s.spawnBindings = make(map[uint32]*runtimeSceneBinding, len(z.spawnEnvironments))
		for id, other := range z.spawnEnvironments {
			if other == nil || other.staticRaySource != nil {
				return nil, fmt.Errorf("unprepared or unsupported bound scene source; fresh Aim source requires its own activation")
			}
			binding := byEnvironment[other]
			if binding == nil {
				p, e := other.config.Navigation.NewGroundRoutePlannerLab()
				if e != nil {
					return nil, e
				}
				binding = &runtimeSceneBinding{environment: other, planner: p, roaming: newRuntimeRoamingStreams(other.config)}
				byEnvironment[other] = binding
			}
			hasPopulation = hasPopulation || other.populationRules != nil
			s.spawnBindings[id] = binding
		}
	}
	if hasPopulation {
		rules := make([]*spawn.Rules, len(z.Spawns))
		for i, descriptor := range z.Spawns {
			selected := env
			if binding := s.spawnBindings[descriptor.SpawnerID]; binding != nil {
				selected = binding.environment
			}
			if selected.populationRules != nil {
				rules[i] = selected.populationRules[descriptor.SpawnerType]
				if rules[i] == nil {
					return nil, fmt.Errorf("prepared population lacks the descriptor's original source rule")
				}
			}
		}
		s.population, err = newRuntimeScenePopulationSlots(rules)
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
		for _, state := range s.states {
			state.clearAimRead()
			state.clearRouteState()
			state.staticPart = nil
			state.roaming = nil
			state.hold = nil
		}
		clear(s.states)
		clear(s.spawnBindings)
		clear(s.slots)
		s.environment, s.planner, s.spawns = nil, nil, nil
		s.population = nil
		s.roaming = nil
	}
}

// Retirement arrives from the same validated Owner.Handle loop. Never sweep or
// sort the actor map on a tick, and never resolve a retired life through its ID.
func (s *runtimeSceneOwner) forget(ref entity.GoActorRef) {
	if s == nil || ref == (entity.GoActorRef{}) {
		return
	}
	if state := s.states[ref]; state != nil {
		state.clearAimRead()
		state.clearRouteState()
		state.roaming = nil
		state.hold = nil
		if s.slots[state.slot] == ref {
			s.slots[state.slot] = entity.GoActorRef{}
		}
		delete(s.states, ref)
	}
	for _, state := range s.states {
		if state.target == ref || state.aimTarget == ref || state.routeKeyKnown && state.routeKey.target == ref {
			state.clearAimRead()
			state.clearRouteState()
		}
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
	wasStopping := state.phase == "stopping_home" || state.phase == "roaming_stopping" || state.phase == "attack_backoff_stopping" || state.phase == "hold_facing" || state.phase == "hold_return_stopping"
	state.acknowledge(ack, now)
	if wasStopping && (state.phase == "confirming_return" || state.phase == "roaming_confirming_stop" || state.phase == "attack_backoff_confirming_stop" || state.phase == "hold_confirming_face" || state.phase == "hold_confirming_home") {
		// Require a capture newer than ALL H4 already consumed at Stop ACK.
		// World increments observation revisions for every capture, including
		// unchanged state. A pre-commit capture arriving before ACK cannot rearm.
		state.stopObservationFloor = max(state.stopObservationFloor, current.WorldStateRevision)
	}
	if state.hold != nil && ack.Kind == wire.SceneActionDefaultPosture && (ack.Status == wire.ZoneActionApplied || ack.Status == wire.ZoneActionNoChange) {
		// No pre-ACK observation may trigger the next idle/attack transition.
		state.issuedRevision = max(state.issuedRevision, current.WorldStateRevision)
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
	return s.stepCaptured(o, ticket, scratch[0], now)
}

// The producer's mobility fence names an exact life, independent of the fair
// scanner cursor. Do not defer that life behind another NPC and ACK early.
func (s *runtimeSceneOwner) stepCaptured(o *runtimeowner.Owner, ticket runtimeowner.Ticket, v runtimeowner.NPCObservation, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	if s == nil {
		return wire.Frame{}, false, nil, nil
	}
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
		env, planner, staticPart, streams := s.environment, s.planner, s.staticPart, s.roaming
		if binding := s.spawnBindings[s.spawns[v.Slot].SpawnerID]; binding != nil {
			env, planner, staticPart, streams = binding.environment, binding.planner, nil, binding.roaming
		}
		state = &runtimeSceneRun{env: env, staticPart: staticPart, planner: planner, spawn: s.spawns[v.Slot],
			slot: v.Slot, snapshotSHA: actor.Context.SnapshotSHA256, npc: v.Ref,
			home: v.Observation.State.WorldPosition, homeRotation: v.Observation.State.WorldRotationRadians, phase: "idle"}
		if streams != nil {
			state.roaming = &runtimeSceneRoamingRun{streams: streams, idleHome: state.home, idleRotation: state.homeRotation}
			state.phase = "roaming_idle"
		}
		if holdPositionScene(env.config) {
			state.hold = &runtimeSceneHoldRun{}
			state.phase = "hold_enter"
		}
		s.states[v.Ref] = state
	}
	return state, nil
}

// A response is delivered inside the same Owner.Handle loop. Match the frozen
// full witness already requested by a controller, never rebuild a life by ID.
func (s *runtimeSceneOwner) acceptAimRead(read runtimeowner.SceneAimPairReadLab) {
	if s == nil {
		return
	}
	for _, state := range s.states {
		if state.aimRequested.Available && state.aimRequested == read.Witness {
			state.aimRead = read
			state.aimChecked, state.aimBlocked = false, false
			return
		}
	}
}

func (s *runtimeSceneRun) clearAimRead() {
	s.aimTarget = entity.GoActorRef{}
	s.aimRead = runtimeowner.SceneAimPairReadLab{}
	s.aimRequested = runtimeowner.ScenePairWitnessLab{}
	s.aimChecked, s.aimBlocked = false, false
}

// Read at acquisition and before a nearby attack proposal, not on every move.
// One bounded cache per life is revalidated on EVERY use, including identical
// poses with newer H4. An unavailable read waits for a new pair revision; it
// never retries the same failed witness forever or supplies zeroed shapes.
func (s *runtimeSceneRun) prepareAim(o *runtimeowner.Owner, ticket runtimeowner.Ticket, target entity.GoActorRef, now time.Duration) (wire.Frame, bool, bool, bool, error) {
	if s.staticPart == nil && s.roaming == nil && s.hold == nil {
		return wire.Frame{}, false, true, false, nil
	}
	pair, err := o.CaptureScenePairLab(ticket, s.npc, target)
	if err != nil {
		s.clearAimRead()
		return wire.Frame{}, false, false, false, nil
	}
	w := pair.Witness()
	if s.aimRequested == w {
		if s.aimRead.Witness != w || !s.aimRead.Available {
			return wire.Frame{}, false, false, false, nil
		}
		if _, err := o.CurrentSceneAimPairLab(ticket, s.aimRead.Binding); err != nil {
			s.clearAimRead()
			return wire.Frame{}, false, false, false, nil
		}
		if !s.aimChecked {
			s.aimBlocked = false
			if s.staticPart != nil {
				result, err := s.staticPart.aimSurfaceCandidate(o, ticket, s.aimRead.Binding)
				if err != nil {
					return wire.Frame{}, false, false, false, err
				}
				s.aimBlocked = result.Outcome == entity.AISkillRayBlockedLab
			}
			s.aimChecked = true
		}
		return wire.Frame{}, false, true, s.aimBlocked, nil
	}
	s.clearAimRead()
	frame, err := o.RequestSceneAimPairLab(ticket, pair, now)
	if err != nil {
		return wire.Frame{}, false, false, false, err
	}
	s.aimRequested, s.aimTarget = w, target
	return frame, true, false, false, nil
}
