package lab

import (
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Controller glue only. This does not substitute a synthetic scene for source
// placement/navigation admission or for the actual World original3484 proof.
func holdControllerFixtureLab(t *testing.T) (*runtimeSceneOwner, [2]runtimeowner.NPCObservation, [2]entity.GoActorView, *runtimeSceneRun) {
	t.Helper()
	s, obs, actors := sceneControllerFixture(t)
	s.environment.config = &RuntimeSceneConfig{Policy: runtimeHoldPosition3484Policy}
	for i := range s.spawns {
		s.spawns[i].TemplateID, actors[i].NPC.TemplateID = 3484, 3484
	}
	state, err := s.bindObservation(obs[0], actors[0])
	if err != nil {
		t.Fatal(err)
	}
	return s, obs, actors, state
}

func holdAckLab(state *runtimeSceneRun, kind wire.ZoneActionKind, status wire.ZoneActionStatus) wire.ZoneActionAck {
	r := state.npc
	return wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ZoneID: r.ZoneID, ActorInstanceID: r.InstanceID, ActorEpoch: r.Epoch},
		Kind: kind, Life: wire.WorldThreatLife{ID: r.ID, Token: r.WorldToken, Kind: r.Kind, SnapshotSHA256: state.snapshotSHA},
		Status: status, BaselineRevision: 10}
}

func TestHoldPositionAnchorDirectionAndControllerBelongToExactLifeLab(t *testing.T) {
	s, observations, actors, state := holdControllerFixtureLab(t)
	defer s.close()
	if state.hold == nil || state.roaming != nil || state.phase != "hold_enter" || state.hold.postureKnown {
		t.Fatal("AI15 borrowed roaming or an unconfirmed posture")
	}
	home, direction := state.home, state.homeRotation
	observations[0].Observation.State.WorldPosition[0] += 20
	observations[0].Observation.State.WorldRotationRadians[2] += 1
	again, err := s.bindObservation(observations[0], actors[0])
	if err != nil || again != state || again.home != home || again.homeRotation != direction {
		t.Fatal("observation rewrote native idlePos/idleDir", err)
	}
	other, err := s.bindObservation(observations[1], actors[1])
	if err != nil || other.hold == state.hold || other.originalAttack() == state.originalAttack() {
		t.Fatal("per-life attack or idle state shared", err)
	}
	old := actors[0].Ref
	s.forget(old)
	if state.hold != nil || s.states[old] != nil {
		t.Fatal("retired life retained hold metadata")
	}
	actors[0].Ref.Generation++
	actors[0].Ref.WorldToken++
	observations[0].Ref = actors[0].Ref
	replacement, err := s.bindObservation(observations[0], actors[0])
	if err != nil || replacement == state || replacement.hold.postureKnown {
		t.Fatal("replacement inherited prior life posture", err)
	}
	s.close()
	if replacement.hold != nil || other.hold != nil || len(s.states) != 0 {
		t.Fatal("disconnect retained hold controllers")
	}
}

func TestHoldPostureNeedsFullLifeReceiptAndPostAckObservationLab(t *testing.T) {
	s, observations, _, state := holdControllerFixtureLab(t)
	defer s.close()
	h := state.hold
	h.postureKnown, h.postureEnabled = true, true
	h.posturePending, h.requestedPosture, h.afterPosture = true, false, "hold_acquire"
	state.phase, state.issuedRevision = "hold_posture", 10
	ack := holdAckLab(state, wire.SceneActionDefaultPosture, wire.ZoneActionApplied)
	current := observations[0].Observation
	current.WorldStateRevision = 20
	wrong := ack
	wrong.Life.SnapshotSHA256[31] ^= 1
	s.acknowledge(state.npc, wrong, current, time.Second)
	if !h.posturePending || !h.postureEnabled || state.phase != "hold_posture" {
		t.Fatal("another snapshot changed posture")
	}
	rejected := ack
	rejected.Status = wire.ZoneActionRejectedBeforeCommit
	s.acknowledge(state.npc, rejected, current, time.Second)
	if h.posturePending || !h.postureEnabled || state.phase != "hold_enter" {
		t.Fatal("rejected posture disabled the controller mirror")
	}
	h.posturePending, h.requestedPosture, h.afterPosture = true, false, "hold_acquire"
	state.phase = "hold_posture"
	s.acknowledge(state.npc, ack, current, time.Second)
	if !h.postureKnown || h.postureEnabled || h.posturePending || state.phase != "hold_acquire" || state.issuedRevision != 20 {
		t.Fatal("posture receipt/fresh observation fence missing")
	}
	old := observations[0]
	old.Observation = current
	if _, sent, _, err := state.stepObservation(nil, runtimeowner.Ticket{}, old, time.Second); err != nil || sent {
		t.Fatal("pre-ACK observation began attack", err)
	}
}

func TestHoldReturnRearmRetainsOriginalHomeDirectionAndDisabledPostureLab(t *testing.T) {
	s, observations, _, state := holdControllerFixtureLab(t)
	defer s.close()
	home, direction, ref := state.home, state.homeRotation, state.npc
	state.hold.postureKnown, state.hold.postureEnabled = true, false
	state.hold.combat, state.hold.backoffDue = true, true
	state.hold.backoff = &runtimeAttackBackoff{active: true}
	state.target, state.skillAck = entity.GoActorRef{ID: 300}, true
	state.encounter, state.completedEncounters = 2, 2
	state.lastSkillAttempt = 5 * time.Second
	state.resetEncounter()
	if state.home != home || state.homeRotation != direction || state.npc != ref || state.lastSkillAttempt != 5*time.Second ||
		state.hold.combat || state.hold.backoff != nil || state.hold.backoffDue || state.hold.postureEnabled || !state.hold.postureKnown ||
		state.phase != "hold_enter" || state.target != (entity.GoActorRef{}) || state.completedEncounters != 2 {
		t.Fatal("AI15 return invented a new home/life/posture/cooldown")
	}
	state.phase, state.issuedRevision = "hold_return_stopping", 10
	ack := holdAckLab(state, wire.ZoneActionMove, wire.ZoneActionApplied)
	current := observations[0].Observation
	current.WorldStateRevision = 30
	s.acknowledge(state.npc, ack, current, time.Second)
	if state.phase != "hold_confirming_home" || state.stopObservationFloor != 30 || state.hold.postureEnabled {
		t.Fatal("Stop ACK re-enabled posture or ignored consumed observations")
	}
}

func TestHoldAttackCannotBypassAimReadWithoutAStaticPartLab(t *testing.T) {
	s, _, _, state := holdControllerFixtureLab(t)
	defer s.close()
	state.staticPart = nil
	frame, sent, ready, blocked, err := state.prepareAim(nil, runtimeowner.Ticket{}, entity.GoActorRef{ID: 300, Kind: wire.GoActorCharacter}, time.Second)
	if err != nil || sent || ready || blocked || frame.Opcode != 0 || len(frame.Body) != 0 {
		t.Fatal("AI15 declared an absent exact pair/sphere binding ready", err)
	}
}
