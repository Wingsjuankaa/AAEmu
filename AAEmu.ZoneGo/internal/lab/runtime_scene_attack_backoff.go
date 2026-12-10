package lab

import (
	"errors"
	"fmt"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"time"
)

type runtimeAttackBackoff struct {
	target            entity.GoActorRef
	Reference         [3]float32
	Distance, Radius  float32
	clock             entity.OriginalAttackBackoffClockLab
	active, completed bool
	Stage             string
	Result            uint8
}
type RuntimeAttackBackoffEvent struct {
	Reference [3]float32 `json:"reference"`
	Distance  float32    `json:"distance"`
	Radius    float32    `json:"pass_radius"`
	Stage     string     `json:"stage"`
	Result    uint8      `json:"goal_result"`
}

func (s *runtimeSceneRun) backoffEvent() *RuntimeAttackBackoffEvent {
	r := s.originalAttack()
	if r == nil || r.backoff == nil {
		return nil
	}
	b := r.backoff
	return &RuntimeAttackBackoffEvent{b.Reference, b.Distance, b.Radius, b.Stage, b.Result}
}
func (s *runtimeSceneRun) finishAttackBackoff(result uint8, stage string) {
	r := s.originalAttack()
	b := r.backoff
	b.active, b.completed, b.Result, b.Stage = false, true, result, stage
	r.backoffDue = false
	s.clearRouteState()
	s.phase = "chasing"
}
func (s *runtimeSceneRun) stopAttackBackoff(o *runtimeowner.Owner, t runtimeowner.Ticket, obs entity.GoActorObservationView, m wire.NPCMobility, now time.Duration) (wire.Frame, bool, error) {
	f, sent, e := s.stop(o, t, obs, m, entity.OriginalMovementRotationLab(obs.State.WorldRotationRadians), now)
	if sent && e == nil {
		s.phase = "attack_backoff_stopping"
	} else if e == nil {
		s.phase = "attack_backoff_stop_retry"
	}
	return f, sent, e
}

// Bounded per-life metadata in the existing Handle/Expire loop. No separate
// actor/physics store, worker, ticker, target mutation or HP prediction.
func (s *runtimeSceneRun) stepAttackBackoff(o *runtimeowner.Owner, t runtimeowner.Ticket, a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, target entity.GoActorRef, now time.Duration) (wire.Frame, bool, *RuntimeSceneEvent, bool, error) {
	result := func(f wire.Frame, sent, handled bool, e error) (wire.Frame, bool, *RuntimeSceneEvent, bool, error) {
		return f, sent, s.event(obs.WorldStateRevision), handled, e
	}
	r := s.originalAttack()
	if r == nil || !r.combat || !reactiveOriginalScene(s.env.config) {
		return result(wire.Frame{}, false, false, nil)
	}
	if m.ObservationRevision != obs.WorldStateRevision {
		return result(wire.Frame{}, false, true, nil)
	}
	if !r.backoffDue && (r.backoff == nil || r.backoff.completed) {
		return result(wire.Frame{}, false, false, nil)
	}
	if r.backoff != nil && r.backoff.active {
		b := r.backoff
		if b.target != target {
			return result(wire.Frame{}, false, true, fmt.Errorf("backoff exact target changed"))
		}
		if s.phase == "attack_backoff_confirming_stop" {
			if obs.WorldStateRevision > s.stopObservationFloor && obs.WorldStateRevision > s.issuedRevision {
				s.finishAttackBackoff(b.Result, b.Stage)
			}
			return result(wire.Frame{}, false, true, nil)
		}
		if s.phase == "attack_backoff_stopping" {
			return result(wire.Frame{}, false, true, nil)
		}
		if s.phase == "attack_backoff_stop_retry" {
			f, sent, e := s.stopAttackBackoff(o, t, obs, m, now)
			return result(f, sent, true, e)
		}
		expired, e := b.clock.ExpiredLab(now.Microseconds())
		if e != nil {
			return result(wire.Frame{}, false, true, e)
		}
		if expired {
			b.Result, b.Stage = 2, "duration"
			f, sent, e := s.stopAttackBackoff(o, t, obs, m, now)
			return result(f, sent, true, e)
		}
	}
	f, sent, ready, _, e := s.prepareAim(o, t, target, now)
	if e != nil || sent || !ready {
		return result(f, sent, true, e)
	}
	snapshot, e := o.CurrentSceneAimPairLab(t, s.aimRead.Binding)
	if e != nil {
		s.clearAimRead()
		return result(wire.Frame{}, false, true, nil)
	}
	distance, e := entity.OriginalAIUnitDistanceLab(snapshot.Pair.CasterObservation.State.WorldPosition,
		snapshot.Pair.TargetObservation.State.WorldPosition, snapshot.Source, snapshot.Target)
	if e != nil {
		return result(wire.Frame{}, false, true, e)
	}
	if r.backoffDue {
		r.backoffDue = false
		b := &runtimeAttackBackoff{target: target, Distance: distance, Stage: "branch"}
		r.backoff = b
		if distance > entity.OriginalAttackBranchThresholdLab {
			s.finishAttackBackoff(0, "branch_taken")
			return result(wire.Frame{}, false, true, nil)
		}
		agent, e := s.planner.CurrentGroundAgentLab(a.NPC.TemplateID, m.ModelID, obs.State.Scale, byte(m.Stance))
		if e != nil {
			return result(wire.Frame{}, false, true, e)
		}
		b.Radius = agent.Radius
		b.Reference, e = entity.OriginalAttackBackoffReferenceLab(obs.State.WorldPosition,
			snapshot.Pair.TargetObservation.State.WorldPosition, distance, agent.Radius)
		if errors.Is(e, entity.ErrOriginalBackoffAnchorSeparatedLab) {
			s.finishAttackBackoff(2, "anchor_separation")
			return result(wire.Frame{}, false, true, nil)
		}
		if e != nil {
			return result(wire.Frame{}, false, true, e)
		}
		s.clearRouteState()
		ready, e := s.ensureRoute(a, obs, m, b.Reference, target)
		if e != nil {
			return result(wire.Frame{}, false, true, e)
		}
		if !ready {
			// One default direction, min-path-distance0, no random retry:
			// unknown/blocked source geometry cannot become a straight fallback.
			s.finishAttackBackoff(3, "route_unsupported")
			return result(wire.Frame{}, false, true, nil)
		}
		b.clock = entity.OriginalAttackBackoffClockLab{StartedMicros: now.Microseconds()}
		b.active, b.Stage = true, "moving"
		s.phase = "attack_backoff_move"
	}
	b := r.backoff
	b.Distance = distance
	if distance > entity.OriginalAttackBackoffMinimumLab {
		b.Result, b.Stage = 2, "separation"
		f, sent, e := s.stopAttackBackoff(o, t, obs, m, now)
		return result(f, sent, true, e)
	}
	if s.route == nil || s.route.Agent().ModelID != m.ModelID || s.route.Agent().WireStance != byte(m.Stance) || s.routeScale != obs.State.Scale {
		b.Result, b.Stage = 3, "agent_changed"
		f, sent, e := s.stopAttackBackoff(o, t, obs, m, now)
		return result(f, sent, true, e)
	}
	f, sent, arrived, e := s.moveAlongRoute(o, t, obs, m, now)
	if e != nil || sent || !arrived {
		return result(f, sent, true, e)
	}
	b.Result, b.Stage = 2, "arrived"
	f, sent, e = s.stopAttackBackoff(o, t, obs, m, now)
	return result(f, sent, true, e)
}
