package lab

import (
	"fmt"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Nongroup AI15 has no roaming stream. The common attack keeps its initial
// idlePos/idleDir in home/homeRotation, rather than AI13's current refpoint.
type runtimeSceneHoldRun struct {
	runtimeSceneAttackRun
	wait                             entity.OriginalGoalTimeoutLab
	waitActive                       bool
	postureKnown, postureEnabled     bool
	posturePending, requestedPosture bool
	afterPosture                     string
}

type RuntimeSceneHoldEvent struct {
	DefaultPostureDefined bool       `json:"default_posture_defined"`
	PostureKnown          bool       `json:"posture_known"`
	PostureEnabled        bool       `json:"posture_enabled"`
	IdleDirection         [3]float32 `json:"idle_direction"`
	IdleSkillResult       uint8      `json:"idle_skill_result"`
	WaitSeconds           float32    `json:"wait_seconds"`
}

func (s *runtimeSceneRun) holdEvent() *RuntimeSceneHoldEvent {
	if s == nil || s.hold == nil {
		return nil
	}
	h := s.hold
	return &RuntimeSceneHoldEvent{!holdNoPostureScene(s.env.config), h.postureKnown, h.postureEnabled, s.homeRotation, 3, 2}
}

func (s *runtimeSceneRun) requestHoldPosture(o *runtimeowner.Owner, t runtimeowner.Ticket, obs entity.GoActorObservationView, enabled bool, next string, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	if holdNoPostureScene(s.env.config) {
		// Native390b34d0 returns before emitting anything when selection is null.
		// Advance local goal state; never manufacture a World NoChange receipt.
		h := s.hold
		h.postureKnown, h.postureEnabled, h.posturePending, h.requestedPosture = true, false, false, false
		h.afterPosture = ""
		h.wait, h.waitActive = entity.OriginalGoalTimeoutLab{}, false
		s.phase = next
		return wire.Frame{}, false, s.event(obs.WorldStateRevision), nil
	}
	f, err := o.RequestSceneDefaultPostureLab(t, s.npc, enabled, now)
	if err != nil {
		return wire.Frame{}, false, s.event(obs.WorldStateRevision), err
	}
	h := s.hold
	h.posturePending, h.requestedPosture, h.afterPosture = true, enabled, next
	h.wait, h.waitActive = entity.OriginalGoalTimeoutLab{}, false
	s.issuedRevision, s.phase = obs.WorldStateRevision, "hold_posture"
	return f, true, s.event(obs.WorldStateRevision), nil
}

func (s *runtimeSceneRun) acknowledgeHold(a wire.ZoneActionAck, ok bool, _ time.Duration) bool {
	h := s.hold
	if h == nil {
		return false
	}
	if a.Kind == wire.SceneActionDefaultPosture {
		if !h.posturePending || s.phase != "hold_posture" {
			return true
		}
		if ok {
			h.postureKnown, h.postureEnabled = true, h.requestedPosture
			s.phase = h.afterPosture
		} else {
			s.phase = "hold_enter"
		}
		h.posturePending, h.afterPosture = false, ""
		return true
	}
	if a.Kind == wire.ZoneActionMove && !h.combat {
		switch s.phase {
		case "hold_facing":
			if ok {
				s.stopObservationFloor, s.phase = a.BaselineRevision, "hold_confirming_face"
			} else {
				s.phase = "hold_enter"
			}
			return true
		case "hold_return_stopping":
			if ok {
				s.stopObservationFloor, s.phase = a.BaselineRevision, "hold_confirming_home"
			} else {
				s.phase = "hold_returning"
			}
			return true
		}
	}
	return false
}

func (s *runtimeSceneRun) stepHoldObservation(o *runtimeowner.Owner, t runtimeowner.Ticket, a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	result := func(f wire.Frame, sent bool, err error) (wire.Frame, bool, *RuntimeSceneEvent, error) {
		return f, sent, s.event(obs.WorldStateRevision), err
	}
	h := s.hold
	if h == nil || !holdPositionScene(s.env.config) || now < 0 {
		return result(wire.Frame{}, false, fmt.Errorf("qualified original hold-position controller required"))
	}
	if m.ObservationRevision != obs.WorldStateRevision {
		return result(wire.Frame{}, false, nil)
	}
	if s.phase == "hold_posture" || s.phase == "hold_facing" || s.phase == "hold_return_stopping" {
		return result(wire.Frame{}, false, nil)
	}
	if s.phase == "hold_confirming_face" || s.phase == "hold_confirming_home" {
		if obs.WorldStateRevision <= s.stopObservationFloor {
			return result(wire.Frame{}, false, nil)
		}
		if s.phase == "hold_confirming_home" && sceneDistance(obs.State.WorldPosition, s.home) > 2 {
			s.phase = "hold_returning"
		} else {
			s.phase = "hold_enter"
		}
	}
	if s.phase == "hold_returning" {
		return s.stepHoldReturn(o, t, a, obs, m, now)
	}
	facts, err := o.SceneThreatState(s.npc)
	if err != nil || facts.OwnerDead || facts.OperationallyPruned {
		return result(wire.Frame{}, false, nil)
	}
	if _, _, damage := o.QualifiedDamageScenePlayerLab(s.npc, entity.GoActorRef{}); damage {
		// The original idle destructor disables posture BEFORE common attack.
		if !h.postureKnown || h.postureEnabled {
			return s.requestHoldPosture(o, t, obs, false, "hold_acquire", now)
		}
		h.wait, h.waitActive = entity.OriginalGoalTimeoutLab{}, false
		return s.acquireReactiveOriginal(o, t, a, obs, m, now)
	}
	_, hasTarget := o.SceneTarget(s.npc)
	if hasTarget || facts.RowCount != 0 || m.Flags&wire.NPCMobilityInBattle != 0 || obs.State.Flags&wire.ActorObservationReturning != 0 {
		// Unknown relationships grant neither Direct nor permission to remove
		// somebody else's credit or activate the idle animation.
		s.phase = "hold_suspended"
		return result(wire.Frame{}, false, nil)
	}
	if h.waitActive {
		value, err := h.wait.Execute(now.Microseconds())
		if err != nil || value == 1 {
			return result(wire.Frame{}, false, err)
		}
		if value != 4 {
			return result(wire.Frame{}, false, fmt.Errorf("unsupported hold timeout result"))
		}
		h.waitActive = false
	}
	// Base looks at saved idleDir and finishes the qualified empty idle list:
	// flags4, AllowBase=false, result3. This never casts Basic from idle.
	rotation := entity.OriginalMovementRotationLab(s.homeRotation)
	if entity.OriginalMovementRotationLab(obs.State.WorldRotationRadians) != rotation {
		if m.Flags&wire.NPCMobilityTurnFactsKnown == 0 || m.Flags&wire.NPCMobilityCanTurn == 0 {
			return result(wire.Frame{}, false, nil)
		}
		f, sent, err := s.stop(o, t, obs, m, rotation, now)
		if sent && err == nil {
			s.phase = "hold_facing"
		}
		return result(f, sent, err)
	}
	if !holdNoPostureScene(s.env.config) && (!h.postureKnown || !h.postureEnabled) {
		return s.requestHoldPosture(o, t, obs, true, "hold_enter", now)
	}
	if holdNoPostureScene(s.env.config) {
		h.postureKnown, h.postureEnabled = true, false
	}
	// IF_CAN_MOVE and distance LESS than3 skip return; the existing return
	// state has its own <=2 arrival/Stop. Do not create a straight fallback.
	if sceneDistance(obs.State.WorldPosition, s.home) >= 3 && m.Flags&wire.NPCMobilityMovementAllowed != 0 {
		s.clearAimRead()
		s.clearRouteState()
		return s.requestHoldPosture(o, t, obs, false, "hold_returning", now)
	}
	// Fixed2s reuses the verified float/microtick consumer, with no sampled
	// outcome or assertion of replaying a native process's shared RNG stream.
	h.wait, err = entity.NewOriginalGoalTimeoutLab(2, 0, 0)
	if err != nil {
		return result(wire.Frame{}, false, err)
	}
	if _, err = h.wait.Execute(now.Microseconds()); err != nil {
		return result(wire.Frame{}, false, err)
	}
	h.waitActive, s.phase = true, "hold_wait"
	return result(wire.Frame{}, false, nil)
}

// ReturnToIdlePos has no fabricated ClearTarget, credit or combat ordinal.
// It shares the existing productive route and World Move/Stop application.
func (s *runtimeSceneRun) stepHoldReturn(o *runtimeowner.Owner, t runtimeowner.Ticket, a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, error) {
	result := func(f wire.Frame, sent bool, err error) (wire.Frame, bool, *RuntimeSceneEvent, error) {
		return f, sent, s.event(obs.WorldStateRevision), err
	}
	if m.Flags&wire.NPCMobilityMovementAllowed == 0 {
		return result(wire.Frame{}, false, nil)
	}
	if sceneDistance(obs.State.WorldPosition, s.home) <= 2 {
		f, sent, err := s.stop(o, t, obs, m, entity.OriginalMovementRotationLab(s.homeRotation), now)
		if sent && err == nil {
			s.phase = "hold_return_stopping"
		}
		return result(f, sent, err)
	}
	if s.route == nil || s.route.Agent().WireStance != byte(m.Stance) || s.route.Agent().ModelID != m.ModelID || s.routeScale != obs.State.Scale {
		if ready, err := s.ensureRoute(a, obs, m, s.home, entity.GoActorRef{}); err != nil || !ready {
			return result(wire.Frame{}, false, err)
		}
	}
	f, sent, _, err := s.moveAlongRoute(o, t, obs, m, now)
	return result(f, sent, err)
}
