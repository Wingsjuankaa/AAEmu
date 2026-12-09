package lab

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"time"
)

// Original character roaming.OnAggroTargetChanged -> attack and the roaming
// handler fixes RefPoint to its CURRENT pose. The fresh qualified Damage profile
// does not acquire by proximity, add Direct, infer native ranking or use
// perception formula5 as permission to retaliate. All combat actions reuse the
// existing World/Game lease and current pair checks.
func (s *runtimeSceneRun) acquireReactiveRoaming(o *runtimeowner.Owner, t runtimeowner.Ticket, a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	event := s.event(obs.WorldStateRevision)
	if s.roaming == nil || !reactiveRoaming3497(s.env.config) {
		return wire.Frame{}, false, event, nil
	}
	facts, err := o.SceneThreatState(s.npc)
	if err != nil || facts.OwnerDead || facts.OperationallyPruned {
		return wire.Frame{}, false, event, nil
	}
	if facts.RowCount == 0 {
		// A rejected candidate may have ended before World commit. Never
		// resume its old timed pipe: restart idle from the retained idlePos.
		s.resetEncounter()
		return wire.Frame{}, false, s.event(obs.WorldStateRevision), nil
	}
	ref, target, found := o.QualifiedDamageScenePlayerLab(s.npc, entity.GoActorRef{})
	if !found {
		return wire.Frame{}, false, event, nil
	}
	if s.completedEncounters >= wire.GoActorMaxCounter {
		return wire.Frame{}, false, event, fmt.Errorf("roaming encounter exhausted")
	}
	if ready, e := s.ensureRoute(a, obs, m, target.State.WorldPosition, ref); e != nil || !ready {
		return wire.Frame{}, false, s.event(obs.WorldStateRevision), e
	}
	if frame, out, ready, _, e := s.prepareAim(o, t, ref, now); e != nil || out || !ready {
		return frame, out, event, e
	}
	runGoal, e := entity.CompileOriginalRunGoalLab(2, 0, 0)
	if e != nil {
		return wire.Frame{}, false, event, e
	}
	frame, e := o.RequestSceneTarget(t, s.npc, ref, now)
	if e != nil {
		return wire.Frame{}, false, event, e
	}
	s.roaming.combat, s.roaming.active = true, false
	s.roaming.runGoal, s.roaming.runGoalKnown = runGoal, true
	s.target, s.home, s.homeRotation = ref, obs.State.WorldPosition, obs.State.WorldRotationRadians
	s.issuedRevision, s.encounter, s.phase = obs.WorldStateRevision, s.completedEncounters+1, "acquiring"
	return frame, true, s.event(obs.WorldStateRevision), nil
}

// Continue the existing encounter. A proposal never changes its refpoint,
// ordinal or acknowledged attention. No new relation/credit table is created.
func (s *runtimeSceneRun) retargetReactiveRoaming(o *runtimeowner.Owner, t runtimeowner.Ticket, a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, current entity.GoActorRef, hasTarget bool, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, bool, error) {
	if s.roaming == nil || !s.roaming.combat || !reactiveRoaming3497(s.env.config) || s.skillAck || s.phase == "acquiring" || s.phase == "clearing" || s.phase == "retargeting" {
		return wire.Frame{}, false, nil, false, nil
	}
	ref, target, found := o.QualifiedDamageScenePlayerLab(s.npc, current)
	if !found || hasTarget && ref == current {
		return wire.Frame{}, false, nil, false, nil
	}
	if ready, err := s.ensureRoute(a, obs, m, target.State.WorldPosition, ref); err != nil || !ready {
		return wire.Frame{}, false, s.event(obs.WorldStateRevision), true, err
	}
	if frame, out, ready, _, err := s.prepareAim(o, t, ref, now); err != nil || out || !ready {
		return frame, out, s.event(obs.WorldStateRevision), true, err
	}
	frame, err := o.RequestSceneTarget(t, s.npc, ref, now)
	if err != nil {
		return wire.Frame{}, false, nil, true, err
	}
	s.pendingRetarget = ref
	s.issuedRevision, s.phase = obs.WorldStateRevision, "retargeting"
	return frame, true, s.event(obs.WorldStateRevision), true, nil
}
