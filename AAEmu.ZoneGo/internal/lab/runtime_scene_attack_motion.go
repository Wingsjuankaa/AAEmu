package lab

import (
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Last submitted candidate, not current permission or predicted actor state.
// All fields remain bounded per life and are discarded on clear/return/retire.
type RuntimeAttackMoveEvent struct {
	NPCRevision    uint64            `json:"npc_revision"`
	TargetRevision uint64            `json:"target_revision"`
	Target         entity.GoActorRef `json:"target"`
	CanTurn        bool              `json:"can_turn"`
	Strafe         bool              `json:"strafe"`
	RunUrgency     float32           `json:"run_urgency"`
	SpeedColumn    uint8             `json:"speed_column"`
	Position       [3]float32        `json:"proposed_World"`
	Rotation       [3]int8           `json:"proposed_rotation"`
	Velocity       [3]int16          `json:"movement_velocity"`
}

func (s *runtimeSceneRun) lastAttackMoveEvent() *RuntimeAttackMoveEvent {
	r := s.originalAttack()
	if r == nil || !r.lastAttackMoveKnown {
		return nil
	}
	v := r.lastAttackMove
	return &v
}

// The source boolean selects a body target separately from the route/velocity.
// This reuses the existing World current-root/yaw projection and SDK facing
// primitive. It does not claim native eye/character pose, angular smoothing,
// movement-table producer/turn slowdown, animation or physics equivalence.
func (s *runtimeSceneRun) attackMoveFacing(o *runtimeowner.Owner, obs entity.GoActorObservationView, m wire.NPCMobility, q [3]float32, routeRotation [3]int8, velocity [3]int16) ([3]int8, RuntimeAttackMoveEvent, bool, error) {
	var event RuntimeAttackMoveEvent
	r := s.originalAttack()
	if r != nil && m.Flags&wire.NPCMobilityTurnFactsKnown != 0 && m.Flags&wire.NPCMobilityCanTurn == 0 {
		routeRotation = entity.OriginalMovementRotationLab(obs.State.WorldRotationRadians)
	}
	// An encounter remains active until its return/Stop is confirmed. After
	// World's exact ClearTarget ACK, following the return route must not require
	// the departed attention target. Preserve current no-turn facts above.
	if r == nil || !r.combat || !reactiveOriginalScene(s.env.config) || s.clearConfirmed {
		return routeRotation, event, true, nil
	}
	if !r.runGoalKnown || r.runGoal.RampDistance != 0 {
		return routeRotation, event, false, fmt.Errorf("original attack run goal not initialized")
	}
	if m.ObservationRevision != obs.WorldStateRevision || m.Flags&wire.NPCMobilityTurnFactsKnown == 0 {
		return routeRotation, event, false, nil
	}
	target, hasTarget := o.SceneTarget(s.npc)
	if !hasTarget || target != s.target {
		return routeRotation, event, false, nil
	}
	attention, present := o.SceneObservation(target)
	if !present || !sceneAliveVisible(attention.State) {
		return routeRotation, event, false, nil
	}
	first, e := s.route.Point(0)
	if e != nil {
		return routeRotation, event, false, e
	}
	last, e := s.route.Point(s.route.PointCount() - 1)
	if e != nil {
		return routeRotation, event, false, e
	}
	canTurn := m.Flags&wire.NPCMobilityCanTurn != 0
	strafe, e := entity.OriginalAttackDirectStrafeLab(entity.OriginalAttackDirectStrafeInputLab{
		CanTurnKnown: true, CanTurn: canTurn, Position: obs.State.WorldPosition, Attention: attention.State.WorldPosition, AttentionPresent: true,
		PathActive: true, PathStart: first, PathEnd: last, PathEndPresent: true, DistanceToEnd: float32(sceneDistance(obs.State.WorldPosition, last)),
	})
	if e != nil {
		return routeRotation, event, false, e
	}
	rotation := routeRotation
	if !canTurn {
		rotation = entity.OriginalMovementRotationLab(obs.State.WorldRotationRadians)
	} else if strafe {
		rotation, _, e = entity.OriginalMoveFacingLab(q, attention.State.WorldPosition)
		if e != nil {
			return routeRotation, event, false, e
		}
	}
	column, e := entity.OriginalAISpeedColumnLab(r.runGoal.Urgency)
	if e != nil {
		return routeRotation, event, false, e
	}
	event = RuntimeAttackMoveEvent{NPCRevision: obs.WorldStateRevision, TargetRevision: attention.WorldStateRevision, Target: target, CanTurn: canTurn, Strafe: strafe,
		RunUrgency: r.runGoal.Urgency, SpeedColumn: column, Position: q, Rotation: rotation, Velocity: velocity}
	return rotation, event, true, nil
}
