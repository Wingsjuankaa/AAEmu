package lab

import (
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// A real original-App EOF exposed this: beyond the2m Stop radius, a returning
// NPC entered moveAlongRoute and waited forever for its already-cleared target.
func TestReactiveReturnFacingNeedsNoDepartedAttention(t *testing.T) {
	for _, canTurn := range []bool{true, false} {
		s := &runtimeSceneRun{clearConfirmed: true, phase: "returning",
			env:     &runtimeSceneEnvironment{config: &RuntimeSceneConfig{Policy: runtimeReactiveRoaming3497Policy}},
			roaming: &runtimeSceneRoamingRun{runtimeSceneAttackRun: runtimeSceneAttackRun{combat: true}},
			target:  entity.GoActorRef{ID: 700, WorldToken: 9, Generation: 3},
		}
		obs := entity.GoActorObservationView{State: wire.ActorObservationState{WorldRotationRadians: [3]float32{0, 0, 1}}}
		m := wire.NPCMobility{Flags: wire.NPCMobilityTurnFactsKnown}
		if canTurn {
			m.Flags |= wire.NPCMobilityCanTurn
		}
		pathRotation, velocity := [3]int8{0, 0, -30}, [3]int16{200, 300, 0}
		rotation, event, ready, err := s.attackMoveFacing(nil, obs, m, [3]float32{10, 20, 30}, pathRotation, velocity)
		want := pathRotation
		if !canTurn {
			want = entity.OriginalMovementRotationLab(obs.State.WorldRotationRadians)
		}
		if err != nil || !ready || rotation != want || event != (RuntimeAttackMoveEvent{}) {
			t.Fatalf("cleared return blocked or retained attack target: ready=%v rot=%v event=%+v err=%v", ready, rotation, event, err)
		}
		// No blanket permission: before World's clear, the active attack still
		// requires its initialized source goal and current exact attention life.
		s.clearConfirmed = false
		if _, _, ready, err := s.attackMoveFacing(nil, obs, m, [3]float32{10, 20, 30}, pathRotation, velocity); err == nil || ready {
			t.Fatal("return-only projection leaked into an uncleared attack")
		}
	}
}
