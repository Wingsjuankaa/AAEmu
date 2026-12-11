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

// An accepted World Use can miss or be absorbed. The original attack pipeline
// must continue through backoff without waiting for a damage delta, including
// the aggressive acquisition family. Controlled receipts are not World proof.
func TestAggressiveAcceptedBasicContinuesOriginalAttackWithoutDamageLab(t *testing.T) {
	group, observations, actors := sceneControllerFixture(t)
	state, err := group.bindObservation(observations[0], actors[0])
	if err != nil {
		t.Fatal(err)
	}
	state.env.config = &RuntimeSceneConfig{Policy: runtimeAggressiveRoamingPolicy}
	target := entity.GoActorRef{ID: 300, Kind: wire.GoActorCharacter, Generation: 1, WorldToken: 3}
	state.roaming = &runtimeSceneRoamingRun{runtimeSceneAttackRun: runtimeSceneAttackRun{combat: true}}
	state.phase, state.beforeHP, state.skillTargetRevision = "attacking", 100, 10
	ref := state.npc
	ack := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ZoneID: ref.ZoneID, ActorEpoch: ref.Epoch}, Kind: wire.SceneActionUseBasicSkill,
		Life: wire.WorldThreatLife{ID: ref.ID, Token: ref.WorldToken, Kind: ref.Kind, SnapshotSHA256: state.snapshotSHA}, Status: wire.ZoneActionApplied, Effects: wire.SceneActionSkillAccepted}
	current := observations[0].Observation
	current.WorldStateRevision = 20
	group.acknowledge(ref, ack, current, time.Second)
	if state.phase != "waiting_damage" || !state.roaming.backoffDue {
		t.Fatal("accepted Use lost original continuation")
	}
	unchanged := entity.GoActorObservationView{WorldStateRevision: 11}
	unchanged.State.HP = 100
	if err := state.observeSkillDamage(unchanged, 4*time.Second); err != nil || state.skillAck || state.damage {
		t.Fatal("missing damage was fabricated or retained", err)
	}
	// Until fresh mobility arrives, the original backoff owns the continuation.
	_, sent, _, handled, err := state.stepAttackBackoff(nil, runtimeowner.Ticket{}, actors[0], current, wire.NPCMobility{ObservationRevision: 19}, target, 4*time.Second)
	if err != nil || sent || !handled {
		t.Fatal("aggressive accepted Use bypassed original backoff", err)
	}
	// A completed stop requires an actual newer observation before chasing.
	state.roaming.backoffDue = false
	state.roaming.backoff = &runtimeAttackBackoff{target: target, active: true, Result: 2, Stage: "duration"}
	state.phase, state.stopObservationFloor, state.issuedRevision = "attack_backoff_confirming_stop", 19, 19
	_, sent, _, handled, err = state.stepAttackBackoff(nil, runtimeowner.Ticket{}, actors[0], current, wire.NPCMobility{ObservationRevision: 20}, target, 4*time.Second)
	if err != nil || sent || !handled || state.phase != "chasing" {
		t.Fatal("confirmed backoff did not resume chase", err)
	}
}
