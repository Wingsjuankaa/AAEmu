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
	s.damageObservations = 3
	prior := *s
	s.resetEncounter()
	if s.npc != prior.npc || s.home != prior.home || s.homeRotation != prior.homeRotation || s.snapshotSHA != prior.snapshotSHA || s.spawn != prior.spawn || s.slot != prior.slot || s.issuedRevision != prior.issuedRevision || s.lastSkillAttempt != prior.lastSkillAttempt || s.encounter != 2 || s.completedEncounters != 2 {
		t.Fatal("new encounter changed current life, immutable anchor, revision or original cooldown clock")
	}
	if s.phase != "idle" || s.route != nil || s.target != (entity.GoActorRef{}) || s.attempts != 0 || s.acceptedSkills != 0 || s.segments != 0 || s.damageObservations != 0 || s.damage || s.skillAck || s.clearConfirmed {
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

// A pure FSM regression using synthetic confirmed H4 values. This does not
// claim a World damage execution: it exposes the existing first-hit pause.
func TestRuntimeSceneContinuesAfterObservedNonfatalDamage(t *testing.T) {
	npc := entity.GoActorRef{ID: 268, Kind: wire.GoActorNPC, WorldToken: 11, Generation: 7, Epoch: 77, LocalSession: 4, ZoneID: 179}
	player := entity.GoActorRef{ID: 269, Kind: wire.GoActorCharacter, WorldToken: 12, Generation: 8, Epoch: 77, LocalSession: 4, ZoneID: 179}
	s := runtimeSceneRun{npc: npc, target: player, home: [3]float32{10, 20, 30}, phase: "waiting_damage", skillAck: true,
		beforeHP: 1000, skillTargetRevision: 10, skillReceiptAt: time.Second, acceptedSkills: 1}
	p := entity.GoActorObservationView{WorldStateRevision: 11, State: wire.ActorObservationState{HP: 900, Flags: wire.ActorObservationVisible}}
	if err := s.observeSkillDamage(p, 1100*time.Millisecond); err != nil {
		t.Fatal(err)
	}
	e := s.event(12)
	if e == nil || e.Phase != "damage_observed" || !e.DamageObserved || e.NPC != npc || e.Target != player {
		t.Fatal("first original-damage observation must remain visible to existing consumers", e)
	}
	if err := s.observeSkillDamage(p, 1200*time.Millisecond); err != nil || s.phase != "chasing" {
		t.Fatal("same living target must resume combat after the first observable damage event", err, s.phase)
	}
	if s.npc != npc || s.target != player || s.home != ([3]float32{10, 20, 30}) || s.beforeHP != 1000 || s.skillTargetRevision != 10 {
		t.Fatal("continuation must not replace either life, anchor, or captured HP baseline")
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
	s.phase, s.skillAck, s.acceptedSkills, s.attempts = "waiting_damage", true, 16, 128
	if err := s.observeSkillDamage(p, 3*time.Second); err != nil || s.phase != "chasing" || s.skillAck || !s.basicProposalReady(3*time.Second) {
		t.Fatal("immune/no-damage encounter was terminated by former lifetime budgets", err)
	}
}

func TestRuntimeSceneContinuousDamageUsesNewBaselineAndEmitsEveryHit(t *testing.T) {
	npc := entity.GoActorRef{ID: 268, Kind: wire.GoActorNPC, WorldToken: 11, Generation: 7, Epoch: 77, LocalSession: 4, ZoneID: 179}
	player := entity.GoActorRef{ID: 269, Kind: wire.GoActorCharacter, WorldToken: 12, Generation: 8, Epoch: 77, LocalSession: 4, ZoneID: 179}
	s := runtimeSceneRun{npc: npc, target: player, phase: "chasing", attempts: 127, acceptedSkills: 15, home: [3]float32{10, 20, 30}}
	p := entity.GoActorObservationView{WorldStateRevision: 1, State: wire.ActorObservationState{HP: 1000, Flags: wire.ActorObservationVisible}}
	ack := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ActorEpoch: 77}, Kind: wire.SceneActionUseBasicSkill,
		Life: wire.WorldThreatLife{Token: 11, ID: 268, Kind: wire.GoActorNPC}, Status: wire.ZoneActionApplied, Effects: wire.SceneActionSkillAccepted}
	for i := 0; i < 170; i++ {
		now := time.Duration(i+1) * time.Second
		if !s.basicProposalReady(now) {
			t.Fatal("elapsed lab throttle did not permit a bounded proposal")
		}
		before := p
		s.recordBasicProposal(p, now)
		if s.beforeHP != before.State.HP || s.skillTargetRevision != before.WorldStateRevision || s.skillAck {
			t.Fatal("new proposal retained an earlier damage baseline")
		}
		s.phase = "attacking"
		s.event(uint64(i + 1))
		ack.Sequence = uint64(i + 1)
		s.acknowledge(ack, now+10*time.Millisecond)
		s.event(uint64(i + 1))
		if s.phase != "waiting_damage" || !s.skillAck || s.acceptedSkills != 16+i {
			t.Fatal("accepted original use did not enter its bounded observation wait")
		}
		p.WorldStateRevision++
		p.State.HP--
		if err := s.observeSkillDamage(p, now+20*time.Millisecond); err != nil {
			t.Fatal(err)
		}
		e := s.event(uint64(i + 2))
		if e == nil || e.Phase != "damage_observed" || !e.DamageObserved || e.DamageObservations != i+1 || s.skillAck {
			t.Fatal("sticky first-hit flag swallowed a later observation or counted it twice", e)
		}
		if err := s.observeSkillDamage(p, now+30*time.Millisecond); err != nil || s.phase != "chasing" || s.damageObservations != i+1 {
			t.Fatal("living same-life combat stopped or replayed an HP decrease", err)
		}
	}
	if s.npc != npc || s.target != player || s.home != ([3]float32{10, 20, 30}) || s.attempts != 297 || s.acceptedSkills != 185 || s.damageObservations != 170 {
		t.Fatal("long encounter reset identities, anchors or counters")
	}
}

func TestRuntimeSceneCooldownReplyBacksOffWithoutCountingAcceptedDamage(t *testing.T) {
	ref := entity.GoActorRef{ID: 268, Kind: wire.GoActorNPC, WorldToken: 11, Epoch: 77}
	s := runtimeSceneRun{npc: ref, phase: "attacking", attempts: 128, acceptedSkills: 16, damage: true, damageObservations: 2, lastSkillAttempt: time.Second}
	a := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ActorEpoch: 77}, Kind: wire.SceneActionUseBasicSkill,
		Life: wire.WorldThreatLife{ID: 268, Token: 11, Kind: wire.GoActorNPC}, Status: wire.ZoneActionNoChange}
	s.acknowledge(a, 2*time.Second)
	if s.phase != "chasing" || s.skillAck || s.acceptedSkills != 16 || s.damageObservations != 2 ||
		s.basicProposalReady(2299*time.Millisecond) || !s.basicProposalReady(2300*time.Millisecond) {
		t.Fatal("NoChange created an accepted use or a cooldown retry hot loop")
	}
	// A backwards clock is not accrued credit; World still decides permission.
	if s.basicProposalReady(time.Second) {
		t.Fatal("backwards time authorized a proposal")
	}
}

func TestRuntimeSceneNoDamageWaitIsBoundedWithoutInventingAHit(t *testing.T) {
	s := runtimeSceneRun{phase: "waiting_damage", skillAck: true, beforeHP: 1000, skillTargetRevision: 10,
		skillReceiptAt: time.Second, acceptedSkills: 16, attempts: 128}
	p := entity.GoActorObservationView{WorldStateRevision: 10, State: wire.ActorObservationState{HP: 900, Flags: wire.ActorObservationVisible}}
	if err := s.observeSkillDamage(p, 1100*time.Millisecond); err != nil || s.phase != "waiting_damage" || s.damage {
		t.Fatal("same revision with changed HP was treated as a new damage observation", err)
	}
	p.WorldStateRevision, p.State.HP = 11, 1000
	for i := 0; i < 1000; i++ {
		if err := s.observeSkillDamage(p, 1100*time.Millisecond+time.Duration(i)*time.Millisecond); err != nil || s.phase != "waiting_damage" {
			t.Fatal("early/stale post-ACK capture abandoned the bounded wait", err)
		}
	}
	if err := s.observeSkillDamage(p, 3*time.Second); err != nil || s.phase != "chasing" || s.skillAck || s.damage || s.damageObservations != 0 {
		t.Fatal("no HP decrease either hung combat or manufactured damage", err)
	}
}

func TestRuntimeSceneContinuityPreservesOwnerPendingAndTimeout(t *testing.T) {
	o, frame := actionWriteOwner(t)
	request, err := wire.DecodeZoneActionRequest(frame.Body)
	if err != nil {
		t.Fatal(err)
	}
	a, ok := o.Lookup(request.Life.ID)
	if !ok {
		t.Fatal("real semantic pending owner lost fixture life")
	}
	s := runtimeSceneRun{npc: a.Ref, phase: "damage_observed", damage: true, damageObservations: 1, attempts: 128, acceptedSkills: 16}
	v := runtimeowner.NPCObservation{Ref: a.Ref, HasObservation: true, Observation: entity.GoActorObservationView{WorldStateRevision: 10}}
	deadline, pending := o.ActionDeadline()
	_, emitted, _, err := s.stepObservation(o, o.Summary().Ticket, v, 0)
	if err != nil || emitted || !pending || s.phase != "damage_observed" || s.damageObservations != 1 {
		t.Fatal("continuation bypassed the existing pending action", err)
	}
	if _, err := o.RequestRemove(o.Summary().Ticket, a.Ref, 0, 0); err == nil {
		t.Fatal("one pending action was overwritten")
	}
	if current, ok := o.ActionDeadline(); !ok || current != deadline {
		t.Fatal("combat continuation extended the pending deadline")
	}
	if err := o.Expire(o.Summary().Ticket, 31*time.Millisecond); err == nil || !o.Summary().Closed {
		t.Fatal("continuous combat disabled the real owner's action timeout")
	}
}

func TestRuntimeSceneDiagnosticCountsSaturateWithoutEndingCombat(t *testing.T) {
	const limit = 1<<31 - 1
	for _, value := range []int{16, 128, limit - 1, limit} {
		got := incrementSceneCount(value)
		if got < value || got > limit || got == value && value != limit {
			t.Fatal("diagnostic count wrapped or stopped early", value, got)
		}
	}
	s := runtimeSceneRun{attempts: limit, acceptedSkills: limit, damageObservations: limit, phase: "chasing"}
	p := entity.GoActorObservationView{WorldStateRevision: 11, State: wire.ActorObservationState{HP: 1000, Flags: wire.ActorObservationVisible}}
	if !s.basicProposalReady(time.Second) {
		t.Fatal("diagnostic saturation became a combat permission gate")
	}
	s.recordBasicProposal(p, time.Second)
	if s.attempts != limit || s.beforeHP != 1000 || s.skillTargetRevision != 11 {
		t.Fatal("saturated count prevented a fresh proposal baseline")
	}
	s.phase, s.skillAck = "waiting_damage", true
	p.WorldStateRevision, p.State.HP = 12, 900
	if err := s.observeSkillDamage(p, 1100*time.Millisecond); err != nil || s.phase != "damage_observed" || s.damageObservations != limit {
		t.Fatal("saturated diagnostic counter ended valid combat", err)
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
