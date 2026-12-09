package lab

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"time"
)

// Only bounded controller metadata. Actual pose, HP, mobility, threats and
// actions remain in the existing Owner/World, with the same full-life fencing.
type runtimeSceneRoamingRun struct {
	backoffDue          bool
	backoff             *runtimeAttackBackoff
	runGoal             entity.OriginalRunGoalLab
	runGoalKnown        bool
	lastAttackMove      RuntimeAttackMoveEvent
	lastAttackMoveKnown bool

	streams                                         *runtimeRoamingStreams
	pipe                                            entity.OriginalRoamingPipeLab
	reference                                       [3]float32
	cycle                                           uint64
	active, stopped, stopToCycle, moving, suspended bool
	combat                                          bool
	idleHome, idleRotation                          [3]float32
}
type RuntimeSceneRoamingEvent struct {
	Cycle                             uint64     `json:"cycle"`
	Reference                         [3]float32 `json:"reference"`
	PreWaitBounds, MovementWaitBounds [2]float32
	IdleSkillGoalResult               uint8   `json:"idle_skill_goal_result"`
	RunUrgency                        float32 `json:"run_urgency"`
	SpeedColumn                       uint8   `json:"speed_column"`
}

func (r *runtimeSceneRoamingRun) event() *RuntimeSceneRoamingEvent {
	if r == nil {
		return nil
	}
	column, _ := entity.OriginalAISpeedColumnLab(r.runGoal.Urgency)
	return &RuntimeSceneRoamingEvent{Cycle: r.cycle, Reference: r.reference, PreWaitBounds: r.pipe.PreWaitBounds,
		MovementWaitBounds: r.pipe.MovementWaitBounds, IdleSkillGoalResult: 3, RunUrgency: r.runGoal.Urgency, SpeedColumn: column}
}
func (s *runtimeSceneRun) beginRoamingCycle() error {
	r := s.roaming
	if r == nil || r.streams == nil || r.cycle >= wire.GoActorMaxCounter {
		return fmt.Errorf("qualified roaming cycle/source exhausted")
	}
	draws, err := entity.NextOriginalRoamingDrawsLab(&r.streams.lua, &r.streams.cry)
	if err != nil {
		return err
	}
	reference, err := s.planner.OriginalGroundRoamingReferenceLab(s.home, [2]float64{1, 6}, draws.XY)
	if err != nil {
		return err
	}
	pipe, err := entity.BuildOriginalRoamingPipeLab([2]float64{1, 6}, draws.Branch, draws.Timeouts)
	if err != nil {
		return err
	}
	// roaming_Base writes run0 before the empty idle useskill/UpdateRoaming.
	// Native urgency .4 selects Walk, not the attack_Base run2/Sprint column.
	runGoal, err := entity.CompileOriginalRunGoalLab(0, 0, 0)
	if err != nil {
		return err
	}
	s.clearRouteState()
	r.reference, r.pipe = reference, pipe
	r.runGoal, r.runGoalKnown = runGoal, true
	r.cycle++
	r.active, r.stopped, r.stopToCycle, r.moving = true, false, false, false
	s.phase = "roaming_wait"
	return nil
}

func (s *runtimeSceneRun) finishRoamingCycle() {
	s.clearRouteState()
	s.roaming.active = false
	s.phase = "roaming_idle"
}
func (s *runtimeSceneRun) requestRoamingStop(o *runtimeowner.Owner, t runtimeowner.Ticket, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration, toCycle bool) (wire.Frame, bool, error) {
	// Encode the CURRENT confirmed pose/rotation, never the reference, a proposed
	// endpoint or the pose from a movement ACK. World checks it again at commit.
	frame, sent, err := s.stop(o, t, obs, m, entity.OriginalMovementRotationLab(obs.State.WorldRotationRadians), now)
	if err == nil && sent {
		s.roaming.stopToCycle = toCycle
		s.phase = "roaming_stopping"
	}
	return frame, sent, err
}
func (s *runtimeSceneRun) stepRoamingObservation(o *runtimeowner.Owner, t runtimeowner.Ticket, a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	result := func(f wire.Frame, sent bool, e error) (wire.Frame, bool, *RuntimeSceneEvent, error) {
		return f, sent, s.event(obs.WorldStateRevision), e
	}
	r := s.roaming
	if now < 0 {
		return result(wire.Frame{}, false, fmt.Errorf("monotonic roaming clock required"))
	}
	if m.ObservationRevision != obs.WorldStateRevision {
		return result(wire.Frame{}, false, nil)
	}

	// A completed Stop still needs an H4 newer than every observation already
	// consumed at its receipt, even if a threat arrived meanwhile.
	if s.phase == "roaming_confirming_stop" {
		if obs.WorldStateRevision <= s.stopObservationFloor || obs.WorldStateRevision <= s.issuedRevision {
			return result(wire.Frame{}, false, nil)
		}
		r.stopped, r.moving = true, false
		if r.suspended {
			s.phase = "roaming_suspended"
		} else if r.stopToCycle {
			s.finishRoamingCycle()
		} else {
			s.phase = "roaming_wait_end"
		}
		return result(wire.Frame{}, false, nil)
	}
	if s.phase == "roaming_stopping" {
		return result(wire.Frame{}, false, nil)
	}
	if s.phase == "roaming_suspended" {
		if reactiveRoaming3497(s.env.config) {
			return s.acquireReactiveRoaming(o, t, a, obs, m, now)
		}
		return result(wire.Frame{}, false, nil)
	}
	if s.phase == "roaming_stop_retry" {
		if m.Flags&wire.NPCMobilityMovementAllowed == 0 {
			return result(wire.Frame{}, false, nil)
		}
		f, sent, e := s.requestRoamingStop(o, t, obs, m, now, r.stopToCycle)
		return result(f, sent, e)
	}
	facts, err := o.SceneThreatState(s.npc)
	if err != nil {
		return result(wire.Frame{}, false, nil)
	}
	_, hasTarget := o.SceneTarget(s.npc)
	if hasTarget || facts.RowCount != 0 || facts.OwnerDead || facts.OperationallyPruned ||
		m.Flags&wire.NPCMobilityInBattle != 0 || obs.State.Flags&wire.ActorObservationReturning != 0 {
		// Reactive AI is outside this fresh idle capability. Stop the current path
		// when World permits; never manufacture/clear another relationship or resume
		// an obsolete idle cycle after a combat transition.
		s.clearRouteState()
		r.active, r.suspended = false, true
		if r.moving {
			s.phase = "roaming_stop_retry"
			if m.Flags&wire.NPCMobilityMovementAllowed == 0 {
				return result(wire.Frame{}, false, nil)
			}
			f, sent, e := s.requestRoamingStop(o, t, obs, m, now, false)
			return result(f, sent, e)
		}
		s.phase = "roaming_suspended"
		return result(wire.Frame{}, false, nil)
	}
	if s.phase == "roaming_idle" {
		// Source-bound empty/ready/fresh-phase useskill flags4 returns3 without
		// Basic fallback or a missing-response delay, then UpdateRoaming builds.
		return result(wire.Frame{}, false, s.beginRoamingCycle())
	}

	micros := now.Microseconds()
	if s.phase == "roaming_wait" {
		value, e := r.pipe.PreWait.Execute(micros)
		if e != nil || value == 1 {
			return result(wire.Frame{}, false, e)
		}
		if value != 4 {
			return result(wire.Frame{}, false, fmt.Errorf("unsupported original pre-wait result"))
		}
		// Locate/approach starts AFTER the blocking wait. Plan from current H4, using
		// the retained original refpoint. Movement timeout was sampled at creation.
		if _, e = r.pipe.MovementWait.Execute(micros); e != nil {
			return result(wire.Frame{}, false, e)
		}
		s.phase = "roaming_move"
	}
	if s.phase != "roaming_move" && s.phase != "roaming_wait_end" {
		return result(wire.Frame{}, false, fmt.Errorf("unsupported roaming goal phase %s", s.phase))
	}
	value, e := r.pipe.MovementWait.Execute(micros)
	if e != nil {
		return result(wire.Frame{}, false, e)
	}
	if value == 4 {
		if r.stopped || !r.moving {
			s.finishRoamingCycle()
			return result(wire.Frame{}, false, nil)
		}
		f, sent, e := s.requestRoamingStop(o, t, obs, m, now, true)
		return result(f, sent, e)
	}
	if value != 1 {
		return result(wire.Frame{}, false, fmt.Errorf("unsupported original movement-wait result"))
	}
	if s.phase == "roaming_wait_end" {
		return result(wire.Frame{}, false, nil)
	}
	if s.route == nil || s.route.Agent().WireStance != byte(m.Stance) || s.route.Agent().ModelID != m.ModelID || s.routeScale != obs.State.Scale {
		ready, e := s.ensureRoute(a, obs, m, r.reference, entity.GoActorRef{})
		if e != nil {
			return result(wire.Frame{}, false, e)
		}
		if !ready {
			if r.moving && m.Flags&wire.NPCMobilityMovementAllowed != 0 {
				f, sent, e := s.requestRoamingStop(o, t, obs, m, now, false)
				return result(f, sent, e)
			}
			return result(wire.Frame{}, false, nil)
		}
	}
	f, sent, arrived, e := s.moveAlongRoute(o, t, obs, m, now)
	if sent && e == nil {
		r.moving = true
	}
	if e != nil || sent || !arrived {
		return result(f, sent, e)
	}
	// The approach is nonblocking: reaching the reference does not skip its
	// already sampled timeout. Stop on the current pose, then wait out that goal.
	f, sent, e = s.requestRoamingStop(o, t, obs, m, now, false)
	return result(f, sent, e)
}
