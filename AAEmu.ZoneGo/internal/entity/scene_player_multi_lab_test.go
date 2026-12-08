package entity

import (
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestScenePlayerSelectionSupportsIndependentNPCsAndDeterministicTies(t *testing.T) {
	parameters := ScenePerceptionParametersLab{BaseAttackStartRange: 25, AttackStartRange: 25, SpeciesHostility: true}
	s := &GoActorSession{live: make(map[uint32]GoActorView), players: 2}
	for i, x := range []float32{2, 142} {
		id := uint32(300 + i)
		s.live[id] = GoActorView{Ref: GoActorRef{ID: id, Kind: wire.GoActorCharacter, WorldToken: uint64(i + 1)},
			Observation: GoActorObservationView{WorldStateRevision: 1, State: wire.ActorObservationState{HP: 100,
				Flags: wire.ActorObservationVisible, WorldPosition: [3]float32{x, 0, 0}}}}
	}
	for i, x := range []float32{0, 140} {
		ref, _, found, err := s.NearestObservedScenePlayerLab([3]float32{x, 0, 0}, parameters)
		if err != nil || !found || ref.ID != uint32(300+i) {
			t.Fatal("second Player suppressed both NPC candidates or selected distant counterpart", ref, found, err)
		}
	}
	other := s.live[301]
	other.Observation.State.WorldPosition[0] = -2
	s.live[301] = other
	for i := 0; i < 30; i++ {
		ref, _, found, err := s.NearestObservedScenePlayerLab([3]float32{}, parameters)
		if err != nil || !found || ref.ID != 300 {
			t.Fatal("map iteration changed equal-distance choice", ref, err)
		}
	}
	for id, actor := range s.live {
		actor.Observation.State.HP = 0
		s.live[id] = actor
	}
	if _, _, found, err := s.NearestObservedScenePlayerLab([3]float32{}, parameters); err != nil || found {
		t.Fatal("dead counterpart remained a candidate", err)
	}
}
