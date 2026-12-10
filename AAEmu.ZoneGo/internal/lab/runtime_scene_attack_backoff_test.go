package lab

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"testing"
	"time"
)

func TestBackoffStopRequiresAppliedReceiptAndNewerH4Lab(t *testing.T) {
	s, observations, actors := sceneControllerFixture(t)
	state, e := s.bindObservation(observations[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	state.env.config = &RuntimeSceneConfig{Policy: runtimeReactiveRoaming3497Policy}
	target := entity.GoActorRef{ID: 300, Kind: wire.GoActorCharacter, Generation: 1, WorldToken: 3}
	state.roaming = &runtimeSceneRoamingRun{runtimeSceneAttackRun: runtimeSceneAttackRun{combat: true, backoff: &runtimeAttackBackoff{target: target, active: true, Result: 2, Stage: "duration"}}}
	state.phase, state.issuedRevision = "attack_backoff_stopping", 10
	ref := state.npc
	ack := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ZoneID: ref.ZoneID, ActorEpoch: ref.Epoch}, Kind: wire.ZoneActionMove,
		Life: wire.WorldThreatLife{ID: ref.ID, Token: ref.WorldToken, Kind: ref.Kind, SnapshotSHA256: state.snapshotSHA}, Status: wire.ZoneActionRejectedBeforeCommit, BaselineRevision: 10}
	current := observations[0].Observation
	current.WorldStateRevision = 20
	s.acknowledge(ref, ack, current, time.Second)
	if state.phase != "attack_backoff_stop_retry" || !state.roaming.backoff.active {
		t.Fatal("rejected stop completed backoff")
	}
	state.phase = "attack_backoff_stopping"
	ack.Status = wire.ZoneActionApplied
	s.acknowledge(ref, ack, current, time.Second)
	if state.phase != "attack_backoff_confirming_stop" || state.stopObservationFloor != 20 {
		t.Fatal("ACK ignored consumed capture")
	}
	m := wire.NPCMobility{ObservationRevision: 20}
	_, sent, _, handled, e := state.stepAttackBackoff(nil, runtimeowner.Ticket{}, actors[0], current, m, target, time.Second)
	if e != nil || sent || !handled || state.phase != "attack_backoff_confirming_stop" {
		t.Fatal("old capture completed stop", e)
	}
	current.WorldStateRevision++
	m.ObservationRevision++
	_, sent, _, handled, e = state.stepAttackBackoff(nil, runtimeowner.Ticket{}, actors[0], current, m, target, time.Second)
	if e != nil || sent || !handled || state.phase != "chasing" || state.roaming.backoff.active || !state.roaming.backoff.completed {
		t.Fatal("new confirmed stop did not resume attack pipe", e)
	}
	state.resetEncounter()
	if state.roaming.backoff != nil || state.roaming.backoffDue {
		t.Fatal("return retained old goal")
	}
}

func TestBackoffMetadataIsDiscardedOnRetirementAndCannotReachReplacementLab(t *testing.T) {
	s, obs, actors := sceneControllerFixture(t)
	old, e := s.bindObservation(obs[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	old.roaming = &runtimeSceneRoamingRun{runtimeSceneAttackRun: runtimeSceneAttackRun{combat: true, backoffDue: true, backoff: &runtimeAttackBackoff{active: true}}}
	s.forget(old.npc)
	if old.roaming != nil {
		t.Fatal("retirement retained backoff")
	}
	actors[0].Ref.Generation++
	actors[0].Ref.WorldToken++
	obs[0].Ref = actors[0].Ref
	replacement, e := s.bindObservation(obs[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	if replacement == old || replacement.backoffEvent() != nil {
		t.Fatal("ABA reused old goal")
	}
}
