package lab

import (
	"errors"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

var errSceneRouteClearance = errors.New("scene route static source clearance unknown/overlap")

// Values only. H4 sequence/HP changes cannot wake an identical geometry query.
// Exact lives prevent a new Player with reused numeric ID inheriting a failure.
// Geometry/configuration are immutable for this controller's owner lifetime.
type runtimeSceneRouteKey struct {
	target      entity.GoActorRef
	start, goal [3]float32
	scale       float32
	model       uint32
	stance      byte
}

type RuntimeSceneRouteBlockEvent struct {
	Reason string            `json:"reason"`
	Target entity.GoActorRef `json:"target"`
	Start  [3]float32        `json:"start"`
	Goal   [3]float32        `json:"goal"`
}

func sceneRouteUnavailableReason(err error) string {
	switch {
	case errors.Is(err, geometry.ErrNoRoute):
		return "no_route"
	case errors.Is(err, geometry.ErrSearchLimit):
		return "search_limit"
	case errors.Is(err, errSceneRouteClearance):
		return "static_clearance"
	default:
		return ""
	}
}

func (s *runtimeSceneRun) clearRouteState() {
	s.route = nil
	s.next = 0
	s.routeScale = 0
	s.routeKey = runtimeSceneRouteKey{}
	s.routeKeyKnown = false
	s.routeBlockReason = ""
}

// ensureRoute changes only local planning metadata. A blocked query never
// issues a World action, changes target/phase/life or keeps a previous path.
// Reattempt only after actual geometry inputs/life change, not every H4 tick.
func (s *runtimeSceneRun) ensureRoute(a entity.GoActorView, obs entity.GoActorObservationView, m wire.NPCMobility, goal [3]float32, target entity.GoActorRef) (bool, error) {
	key := runtimeSceneRouteKey{target: target, start: obs.State.WorldPosition, goal: goal, scale: obs.State.Scale, model: m.ModelID, stance: byte(m.Stance)}
	if s.routeKeyKnown && s.routeKey == key {
		if s.routeBlockReason != "" {
			return false, nil
		}
		if s.route != nil {
			return true, nil
		}
	}
	// Invalidate first, including fatal paths. Never continue toward an older
	// Player goal if the new goal is unsupported or source validation fails.
	s.route = nil
	s.next = 0
	s.routeScale = 0
	s.routeKey, s.routeKeyKnown = key, true
	s.routeBlockReason = ""
	err := s.plan(a, obs, m, goal)
	if err != nil {
		if reason := sceneRouteUnavailableReason(err); reason != "" {
			s.routeBlockReason = reason
			return false, nil
		}
		s.routeKeyKnown = false
		return false, err
	}
	return true, nil
}
