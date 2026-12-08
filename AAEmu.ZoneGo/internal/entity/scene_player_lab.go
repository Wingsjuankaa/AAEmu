package entity

import "github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"

// OnlyObservedScenePlayerLab is deliberately restricted to the one-Player
// scene. It reads the SAME live map, retaining neither a roster nor a snapshot.
func (s *GoActorSession) OnlyObservedScenePlayerLab() (GoActorRef, GoActorObservationView, bool) {
	if s == nil || s.closed || s.players != 1 {
		return GoActorRef{}, GoActorObservationView{}, false
	}
	for _, a := range s.live {
		if a.Ref.Kind == wire.GoActorCharacter && a.Observation.WorldStateRevision != 0 {
			return a.Ref, a.Observation, true
		}
	}
	return GoActorRef{}, GoActorObservationView{}, false
}

// NearestObservedScenePlayerLab reads the same bounded live map. Selection is
// explicit integration policy, not native hostility/LOS authority: World still
// validates the exact target before acknowledging any mutation.
func (s *GoActorSession) NearestObservedScenePlayerLab(position [3]float32, parameters ScenePerceptionParametersLab) (GoActorRef, GoActorObservationView, bool, error) {
	var ref GoActorRef
	var observation GoActorObservationView
	var distance float32
	if s == nil || s.closed {
		return ref, observation, false, nil
	}
	found := false
	for _, actor := range s.live {
		v := actor.Observation
		if actor.Ref.Kind != wire.GoActorCharacter || v.WorldStateRevision == 0 || v.State.HP <= 0 ||
			v.State.Flags&wire.ActorObservationVisible == 0 || v.State.Flags&(wire.ActorObservationDead|wire.ActorObservationStealth|wire.ActorObservationNoFight) != 0 {
			continue
		}
		metrics, err := SceneNearAcquisitionLab(position, v.State.WorldPosition, parameters, parameters.AttackStartRange)
		if err != nil {
			return GoActorRef{}, GoActorObservationView{}, false, err
		}
		if metrics.NearBranchConditions && (!found || metrics.DistanceSquared < distance || metrics.DistanceSquared == distance && actor.Ref.ID < ref.ID) {
			ref, observation, distance, found = actor.Ref, v, metrics.DistanceSquared, true
		}
	}
	return ref, observation, found, nil
}
