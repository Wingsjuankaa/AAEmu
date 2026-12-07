package lab

import (
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func TestRuntimeSceneRejectsOldLifeReceiptBeforePhaseMutation(t *testing.T) {
	s := runtimeSceneRun{npc: entity.GoActorRef{ID: 256, Kind: wire.GoActorNPC, Epoch: 77, InstanceID: 7, WorldToken: 4}, phase: "idle"}
	a := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ActorEpoch: 77, ActorInstanceID: 7}, Kind: wire.SceneActionSetTarget, Life: wire.WorldThreatLife{Token: 3, ID: 256, Kind: wire.GoActorNPC}, Status: wire.ZoneActionApplied, Effects: wire.SceneActionTargetCommitted}
	s.acknowledge(a, 0)
	if s.phase != "idle" {
		t.Fatal("old NPC life advanced scene phase")
	}
	a.Life.Token = 4
	a.Ticket.ActorEpoch = 76
	s.acknowledge(a, 0)
	if s.phase != "idle" {
		t.Fatal("old epoch advanced scene phase")
	}
	a.Ticket.ActorEpoch = 77
	s.acknowledge(a, 0)
	if s.phase != "chasing" {
		t.Fatal("current World target receipt missing")
	}
	a.Kind = wire.SceneActionUseBasicSkill
	a.Effects = wire.SceneActionSkillAccepted
	s.acknowledge(a, time.Second)
	if s.phase != "waiting_damage" || s.damage {
		t.Fatal("skill accepted is not observed damage")
	}
}

func TestRuntimeSceneWaitsThroughStaleCaptureAndSeesDeferredFatalDamage(t *testing.T) {
	s := runtimeSceneRun{phase: "waiting_damage", skillAck: true, beforeHP: 1000,
		skillTargetRevision: 10, skillReceiptAt: time.Second, acceptedSkills: 1}
	p := entity.GoActorObservationView{WorldStateRevision: 11, State: wire.ActorObservationState{HP: 1000}}
	if err := s.observeSkillDamage(p, 1100*time.Millisecond); err != nil || s.phase != "waiting_damage" {
		t.Fatal("pre-application capture arriving after receipt ended impact wait", err, s.phase)
	}
	p.WorldStateRevision = 12
	p.State.HP = 0
	if err := s.observeSkillDamage(p, 1200*time.Millisecond); err != nil || !s.damage || s.phase != "damage_observed" || s.beforeHP != 1000 {
		t.Fatal("actual deferred fatal HP delta was lost", err, s.phase)
	}
}

func TestRuntimeSceneBoundsObservationWaitWithoutTreatingCooldownAsAcceptedUse(t *testing.T) {
	ref := entity.GoActorRef{ID: 256, Kind: wire.GoActorNPC, Epoch: 77, InstanceID: 7, WorldToken: 4}
	s := runtimeSceneRun{npc: ref, phase: "attacking", attempts: 16}
	a := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ActorEpoch: 77, ActorInstanceID: 7},
		Kind: wire.SceneActionUseBasicSkill, Life: wire.WorldThreatLife{Token: 4, ID: 256, Kind: wire.GoActorNPC}, Status: wire.ZoneActionNoChange}
	s.acknowledge(a, time.Second)
	if s.phase != "chasing" || s.acceptedSkills != 0 || s.skillAck {
		t.Fatal("cooldown consumed accepted-use or impact budget")
	}
	a.Status, a.Effects = wire.ZoneActionApplied, wire.SceneActionSkillAccepted
	s.acknowledge(a, time.Second)
	s.beforeHP, s.skillTargetRevision = 1000, 10
	p := entity.GoActorObservationView{WorldStateRevision: 11, State: wire.ActorObservationState{HP: 1000}}
	if err := s.observeSkillDamage(p, 3*time.Second); err != nil || s.phase != "chasing" || s.acceptedSkills != 1 {
		t.Fatal("bounded no-damage observation did not permit original retry", err)
	}
	s.phase, s.acceptedSkills = "waiting_damage", 16
	if err := s.observeSkillDamage(p, 3*time.Second); err == nil {
		t.Fatal("accepted-use budget was unbounded")
	}
}

func TestRuntimeSceneStopPausesUnderCCWithoutTouchingOwner(t *testing.T) {
	s := runtimeSceneRun{phase: "returning"}
	// Nil owner is deliberate: a fresh CC condition must prevent any proposal.
	_, emitted, err := s.stop(nil, runtimeowner.Ticket{}, entity.GoActorObservationView{}, wire.NPCMobility{}, [3]int8{}, 0)
	if err != nil || emitted || s.phase != "returning" {
		t.Fatal("CC stop attempted owner mutation", err)
	}
}
