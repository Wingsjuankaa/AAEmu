package lab

import (
	"fmt"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// One optional bounded read cache per aggressive NPC life. Levels remain World
// values fenced to the same pair/H4, never copied from a birth snapshot.
type runtimeSceneAggressiveAcquisition struct {
	requested runtimeowner.ScenePairWitnessLab
	read      runtimeowner.SceneLevelPairReadLab
}

func (s *runtimeSceneOwner) acceptLevelRead(read runtimeowner.SceneLevelPairReadLab) {
	if s == nil {
		return
	}
	for _, state := range s.states {
		if state.roaming != nil && state.roaming.acquisition != nil && state.roaming.acquisition.requested.Available && state.roaming.acquisition.requested == read.Witness {
			state.roaming.acquisition.read = read
			return
		}
	}
}

func (s *runtimeSceneRun) prepareAggressiveLevels(o *runtimeowner.Owner, ticket runtimeowner.Ticket, target entity.GoActorRef, now time.Duration) (wire.Frame, bool, bool, entity.ScenePerceptionLevelsLab, error) {
	var zero entity.ScenePerceptionLevelsLab
	pair, err := o.CaptureScenePairLab(ticket, s.npc, target)
	if err != nil {
		return wire.Frame{}, false, false, zero, nil
	}
	if s.roaming.acquisition == nil {
		s.roaming.acquisition = &runtimeSceneAggressiveAcquisition{}
	}
	c := s.roaming.acquisition
	w := pair.Witness()
	if c.requested == w {
		if c.read.Witness != w || !c.read.Available {
			return wire.Frame{}, false, false, zero, nil
		}
		current, err := o.CurrentSceneLevelPairLab(ticket, c.read.Binding)
		if err != nil {
			return wire.Frame{}, false, false, zero, nil
		}
		return wire.Frame{}, false, true, entity.ScenePerceptionLevelsLab{NPC: current.Value.Caster, Target: current.Value.Target}, nil
	}
	// Drain the exact prior read even if either life/revision changed. Never
	// overlap requests or replace a pending witness with a newer actor's ID.
	if c.requested.Available && c.read.Witness != c.requested {
		return wire.Frame{}, false, false, zero, nil
	}
	frame, err := o.RequestSceneLevelPairLab(ticket, pair, now)
	if err != nil {
		return wire.Frame{}, false, false, zero, err
	}
	c.requested, c.read = w, runtimeowner.SceneLevelPairReadLab{}
	return frame, true, false, zero, nil
}

// Native39345770's fresh near/hostile branch adds Direct+1 before any Damage.
// This first one-Player integration keeps the existing World61 AI-adapter
// proxy explicit; it is not closure of the retail external perception cache.
// Cones/rays are absent in that native near branch. Ground routing is still
// separately required, and World rechecks current levels/range before commit.
func (s *runtimeSceneRun) stepAggressiveRoaming(o *runtimeowner.Owner, ticket runtimeowner.Ticket, a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, bool, error) {
	event := s.event(obs.WorldStateRevision)
	result := func(f wire.Frame, sent, handled bool, err error) (wire.Frame, bool, *RuntimeSceneEvent, bool, error) {
		return f, sent, s.event(obs.WorldStateRevision), handled, err
	}
	r := s.roaming
	if r == nil || !aggressiveRoaming(s.env.config) || m.ObservationRevision != obs.WorldStateRevision {
		return wire.Frame{}, false, event, false, nil
	}
	if s.phase == "roaming_stopping" || s.phase == "roaming_confirming_stop" || s.phase == "roaming_stop_retry" {
		return wire.Frame{}, false, event, false, nil
	}
	facts, err := o.SceneThreatState(s.npc)
	_, hasTarget := o.SceneTarget(s.npc)
	if err != nil || hasTarget || facts.RowCount != 0 || facts.OwnerDead || facts.OperationallyPruned || m.Flags&wire.NPCMobilityInBattle != 0 || obs.State.Flags&wire.ActorObservationReturning != 0 {
		return wire.Frame{}, false, event, false, nil
	}
	ref, target, found := o.OnlyObservedScenePlayerLab()
	if !found || !sceneAliveVisible(target.State) {
		if r.suspended {
			s.resetEncounter()
		}
		return result(wire.Frame{}, false, false, nil)
	}
	frame, sent, ready, levels, err := s.prepareAggressiveLevels(o, ticket, ref, now)
	if err != nil || sent || !ready {
		return result(frame, sent, true, err)
	}
	parameters, err := s.planner.ScenePerceptionForLevelsLab(a.NPC.TemplateID, m.ModelID, m.AggroRangeGetterInt, levels)
	if err != nil {
		return result(wire.Frame{}, false, true, err)
	}
	near, err := entity.SceneNearAcquisitionLab(obs.State.WorldPosition, target.State.WorldPosition, parameters, parameters.AttackStartRange)
	if err != nil {
		return result(wire.Frame{}, false, true, err)
	}
	if !near.NearBranchConditions {
		if r.suspended {
			s.resetEncounter()
		}
		return result(wire.Frame{}, false, false, nil)
	}
	if r.moving {
		s.clearRouteState()
		r.active, r.suspended = false, true
		if m.Flags&wire.NPCMobilityMovementAllowed == 0 {
			s.phase = "roaming_stop_retry"
			return result(wire.Frame{}, false, true, nil)
		}
		f, out, e := s.requestRoamingStop(o, ticket, obs, m, now, false)
		return result(f, out, true, e)
	}
	if s.completedEncounters >= wire.GoActorMaxCounter {
		return result(wire.Frame{}, false, true, fmt.Errorf("aggressive roaming encounter exhausted"))
	}
	if ready, e := s.ensureRoute(a, obs, m, target.State.WorldPosition, ref); e != nil || !ready {
		return result(wire.Frame{}, false, true, e)
	}
	if f, out, ready, _, e := s.prepareAim(o, ticket, ref, now); e != nil || out || !ready {
		return result(f, out, true, e)
	}
	runGoal, err := entity.CompileOriginalRunGoalLab(2, 0, 0)
	if err != nil {
		return result(wire.Frame{}, false, true, err)
	}
	frame, err = o.RequestSceneTarget(ticket, s.npc, ref, now)
	if err != nil {
		return result(wire.Frame{}, false, true, err)
	}
	r.combat, r.runGoal, r.runGoalKnown = true, runGoal, true
	r.active, r.suspended = false, false
	s.target = ref
	s.home, s.homeRotation = obs.State.WorldPosition, obs.State.WorldRotationRadians
	s.issuedRevision, s.encounter, s.phase = obs.WorldStateRevision, s.completedEncounters+1, "acquiring"
	return result(frame, true, true, nil)
}
