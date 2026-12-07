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
