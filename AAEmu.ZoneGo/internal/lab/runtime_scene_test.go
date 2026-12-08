package lab

import (
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/aggro"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func returnReadyFixture() (*runtimeSceneRun, entity.GoActorObservationView, wire.NPCMobility, aggro.WorldThreatFactsOwnerStateLab) {
	ref := entity.GoActorRef{ID: 268, Kind: wire.GoActorNPC, WorldToken: 11, Generation: 7, Epoch: 77, LocalSession: 4, ZoneID: 179}
	s := &runtimeSceneRun{npc: ref, home: [3]float32{10, 20, 30}, phase: "returned", clearConfirmed: true,
		issuedRevision: 10, stopObservationFloor: 12, clearFactsFloor: 5, encounter: 2, completedEncounters: 2}
	obs := entity.GoActorObservationView{WorldStateRevision: 13, State: wire.ActorObservationState{HP: 100, Flags: wire.ActorObservationVisible, WorldPosition: s.home}}
	m := wire.NPCMobility{ObservationRevision: 13}
	f := aggro.WorldThreatFactsOwnerStateLab{Owner: aggro.WorldThreatFactsLifeKey{ID: ref.ID, Kind: uint8(ref.Kind), Token: ref.WorldToken, Generation: ref.Generation}, WorldRevision: 6}
	return s, obs, m, f
}

func TestRuntimeSceneRearmRequiresCanonicalEmptyAndPostStopCapture(t *testing.T) {
	s, obs, m, f := returnReadyFixture()
	if !s.readyAfterReturn(obs, m, f, true, false) {
		t.Fatal("confirmed same-life return cannot rearm")
	}
	if s.readyAfterReturn(obs, m, f, false, false) || s.readyAfterReturn(obs, m, f, true, true) {
		t.Fatal("missing facts or known target became empty")
	}
	for _, change := range []func(*runtimeSceneRun, *entity.GoActorObservationView, *wire.NPCMobility, *aggro.WorldThreatFactsOwnerStateLab){
		func(s *runtimeSceneRun, _ *entity.GoActorObservationView, _ *wire.NPCMobility, _ *aggro.WorldThreatFactsOwnerStateLab) {
			s.clearConfirmed = false
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, _ *wire.NPCMobility, f *aggro.WorldThreatFactsOwnerStateLab) {
			f.OperationallyPruned = true
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, _ *wire.NPCMobility, f *aggro.WorldThreatFactsOwnerStateLab) {
			f.RowCount = 1
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, _ *wire.NPCMobility, f *aggro.WorldThreatFactsOwnerStateLab) {
			f.OwnerDead = true
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, _ *wire.NPCMobility, f *aggro.WorldThreatFactsOwnerStateLab) {
			f.WorldRevision = 4
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, _ *wire.NPCMobility, f *aggro.WorldThreatFactsOwnerStateLab) {
			f.Owner.Generation++
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, _ *wire.NPCMobility, f *aggro.WorldThreatFactsOwnerStateLab) {
			f.Owner.Token++
		},
		func(_ *runtimeSceneRun, o *entity.GoActorObservationView, m *wire.NPCMobility, _ *aggro.WorldThreatFactsOwnerStateLab) {
			o.WorldStateRevision = 12
			m.ObservationRevision = 12
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, m *wire.NPCMobility, _ *aggro.WorldThreatFactsOwnerStateLab) {
			m.ObservationRevision--
		},
		func(_ *runtimeSceneRun, _ *entity.GoActorObservationView, m *wire.NPCMobility, _ *aggro.WorldThreatFactsOwnerStateLab) {
			m.Flags |= wire.NPCMobilityInBattle
		},
		func(_ *runtimeSceneRun, o *entity.GoActorObservationView, _ *wire.NPCMobility, _ *aggro.WorldThreatFactsOwnerStateLab) {
			o.State.HP = 0
		},
		func(_ *runtimeSceneRun, o *entity.GoActorObservationView, _ *wire.NPCMobility, _ *aggro.WorldThreatFactsOwnerStateLab) {
			o.State.Flags |= wire.ActorObservationReturning
		},
		func(_ *runtimeSceneRun, o *entity.GoActorObservationView, _ *wire.NPCMobility, _ *aggro.WorldThreatFactsOwnerStateLab) {
			o.State.WorldPosition[0] += 3
		},
	} {
		s, obs, m, f := returnReadyFixture()
		change(s, &obs, &m, &f)
		if s.readyAfterReturn(obs, m, f, true, false) {
			t.Fatal("unknown, stale, dirty or non-returned state rearmed")
		}
	}
}

func TestRuntimeSceneEncounterResetPreservesLifeAnchorAndClock(t *testing.T) {
	s, _, _, _ := returnReadyFixture()
	s.homeRotation, s.snapshotSHA, s.spawn.SpawnerID, s.slot = [3]float32{1, 2, 3}, [32]byte{19}, 100200, 3
	s.target, s.route, s.attempts, s.acceptedSkills, s.segments = entity.GoActorRef{ID: 300}, &entity.GroundRouteCandidateLab{}, 128, 16, 100
	s.damage, s.skillAck, s.lastSkillAttempt = true, true, 5*time.Second
	prior := *s
	s.resetEncounter()
	if s.npc != prior.npc || s.home != prior.home || s.homeRotation != prior.homeRotation || s.snapshotSHA != prior.snapshotSHA || s.spawn != prior.spawn || s.slot != prior.slot || s.issuedRevision != prior.issuedRevision || s.lastSkillAttempt != prior.lastSkillAttempt || s.encounter != 2 || s.completedEncounters != 2 {
		t.Fatal("new encounter changed current life, immutable anchor, revision or original cooldown clock")
	}
	if s.phase != "idle" || s.route != nil || s.target != (entity.GoActorRef{}) || s.attempts != 0 || s.acceptedSkills != 0 || s.segments != 0 || s.damage || s.skillAck || s.clearConfirmed {
		t.Fatal("prior encounter budget/target/route survived rearm")
	}
	e := s.event(14)
	if e == nil || e.Encounter != 2 || e.CompletedEncounters != 2 || e.Phase != "idle" {
		t.Fatal("rearmed controller lost local encounter correlation")
	}
}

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
