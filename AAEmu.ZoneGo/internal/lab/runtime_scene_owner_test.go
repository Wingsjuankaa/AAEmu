package lab

import (
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func sceneControllerFixture(t *testing.T) (*runtimeSceneOwner, [2]runtimeowner.NPCObservation, [2]entity.GoActorView) {
	t.Helper()
	s := &runtimeSceneOwner{environment: &runtimeSceneEnvironment{}, planner: &entity.GroundRoutePlannerLab{},
		spawns: []entity.Spawn{{SpawnerID: 100200, TemplateID: 8172}, {SpawnerID: 100203, TemplateID: 8172}},
		slots:  make([]entity.GoActorRef, 2), states: make(map[entity.GoActorRef]*runtimeSceneRun, 2)}
	var observations [2]runtimeowner.NPCObservation
	var actors [2]entity.GoActorView
	for i := range actors {
		ref := entity.GoActorRef{ID: uint32(268 + i), Kind: wire.GoActorNPC, Epoch: 77, InstanceID: 0,
			ZoneID: 179, WorldToken: uint64(1 + i), Generation: uint64(1 + i), LocalSession: 9}
		actors[i] = entity.GoActorView{Ref: ref, NPC: entity.GoNPCPresence{TemplateID: 8172},
			Context: wire.GoActorContext{SnapshotSHA256: [32]byte{byte(i + 1)}}}
		observations[i] = runtimeowner.NPCObservation{Slot: i, Ref: ref, HasObservation: true,
			Observation: entity.GoActorObservationView{WorldStateRevision: 1, State: wire.ActorObservationState{WorldPosition: [3]float32{float32(i * 140), 2, 3}}}}
	}
	return s, observations, actors
}

func TestSceneControllersAlternateWithoutResettingOtherLife(t *testing.T) {
	s, observations, actors := sceneControllerFixture(t)
	first, err := s.bindObservation(observations[0], actors[0])
	if err != nil {
		t.Fatal(err)
	}
	first.phase, first.issuedRevision, first.attempts = "chasing", 7, 3
	first.target = entity.GoActorRef{ID: 300, Kind: wire.GoActorCharacter, WorldToken: 8}
	first.route = &entity.GroundRouteCandidateLab{}
	anchor, route := first.home, first.route
	second, err := s.bindObservation(observations[1], actors[1])
	if err != nil || second == first || second.planner != first.planner || second.env != first.env {
		t.Fatal("controllers did not share immutable environment and one planner", err)
	}
	second.phase = "attacking"
	for i := 0; i < 20; i++ {
		slot := i % 2
		observations[slot].Observation.WorldStateRevision++
		observations[slot].Observation.State.WorldPosition[0]++
		if _, err = s.bindObservation(observations[slot], actors[slot]); err != nil {
			t.Fatal(err)
		}
	}
	if first.home != anchor || first.route != route || first.phase != "chasing" || first.issuedRevision != 7 || first.attempts != 3 || second.phase != "attacking" || len(s.states) != 2 {
		t.Fatal("interleaved observations reset another full-life controller")
	}
}

func TestSceneControllerACKRoutesFrozenLifeAndRejectsABA(t *testing.T) {
	s, observations, actors := sceneControllerFixture(t)
	first, _ := s.bindObservation(observations[0], actors[0])
	second, _ := s.bindObservation(observations[1], actors[1])
	first.phase, second.phase = "acquiring", "acquiring"
	ref := first.npc
	ack := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ZoneID: 179, ActorEpoch: 77}, Kind: wire.SceneActionSetTarget,
		Life: wire.WorldThreatLife{ID: ref.ID, Kind: ref.Kind, Token: ref.WorldToken, SnapshotSHA256: first.snapshotSHA}, Status: wire.ZoneActionApplied}
	event := s.acknowledge(ref, ack, observations[0].Observation, time.Second)
	if event == nil || event.NPC != ref || first.phase != "chasing" || second.phase != "acquiring" {
		t.Fatal("ACK affected the last visited actor rather than frozen full life")
	}
	s.forget(ref)
	actors[0].Ref.Generation++
	actors[0].Ref.WorldToken += 10
	actors[0].Context.SnapshotSHA256[0]++
	observations[0].Ref = actors[0].Ref
	newLife, err := s.bindObservation(observations[0], actors[0])
	if err != nil || newLife.phase != "idle" || s.acknowledge(ref, ack, observations[0].Observation, 2*time.Second) != nil || newLife.phase != "idle" || second.phase != "acquiring" || len(s.states) != 2 {
		t.Fatal("old ACK revived a retired controller or affected remaining life", err)
	}
	s.close()
	if len(s.states) != 0 || s.slots[0] != (entity.GoActorRef{}) || s.slots[1] != (entity.GoActorRef{}) || s.planner != nil || s.environment != nil {
		t.Fatal("controller close retained routes/lives/workspace")
	}
}

func TestSceneControllerStopACKRequiresNewerThanAlreadyConsumedH4(t *testing.T) {
	s, observations, actors := sceneControllerFixture(t)
	state, err := s.bindObservation(observations[0], actors[0])
	if err != nil {
		t.Fatal(err)
	}
	state.phase, state.issuedRevision = "stopping_home", 10
	current := observations[0].Observation
	current.WorldStateRevision = 20
	ref := state.npc
	ack := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ZoneID: ref.ZoneID, ActorEpoch: ref.Epoch}, Kind: wire.ZoneActionMove,
		Life:   wire.WorldThreatLife{ID: ref.ID, Token: ref.WorldToken, Kind: ref.Kind, SnapshotSHA256: state.snapshotSHA},
		Status: wire.ZoneActionApplied, Effects: wire.ZoneActionWorldPoseCommitted, BaselineRevision: 10}
	s.acknowledge(ref, ack, current, time.Second)
	if state.phase != "confirming_return" || state.stopObservationFloor != 20 || state.home != observations[0].Observation.State.WorldPosition {
		t.Fatal("Stop ACK used an earlier H4 baseline or replaced the life anchor")
	}
}
