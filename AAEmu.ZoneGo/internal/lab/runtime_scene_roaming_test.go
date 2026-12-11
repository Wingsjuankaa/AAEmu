package lab

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/runtimeowner"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestRoamingIdleSourceIsExactNotAMissingListFallbackLab(t *testing.T) {
	path := filepath.Join("testdata", "roaming-idle-source3497.v1.json")
	data, e := asset.Read(path, runtimeRoaming3497IdleSourceSHA, 16384)
	if e != nil {
		t.Fatal(e)
	}
	corrupt := append([]byte(nil), data...)
	corrupt[len(corrupt)/2] ^= 1
	bad := filepath.Join(t.TempDir(), "changed-idle.json")
	if e = os.WriteFile(bad, corrupt, 0600); e != nil {
		t.Fatal(e)
	}
	if _, e = asset.Read(bad, runtimeRoaming3497IdleSourceSHA, 16384); e == nil {
		t.Fatal("changed source became empty idle")
	}
	seed := uint32(0)
	valid := &RuntimeSceneConfig{Policy: runtimeRoaming3497Policy, StaticSpec: geometry.StaticSceneSpecLab{PartSelectionProfile: geometry.StaticMotionAuxiliaryProfileLab}, Roaming: &RuntimeSceneRoamingConfig{LuaSeed: &seed, CrySeed: &seed, IdleSource: entity.NavigationAsset{Path: path, SHA256: runtimeRoaming3497IdleSourceSHA}}}
	if e = prepareRuntimeRoaming3497(valid, nil, nil); e != nil {
		t.Fatal("valid source-only stage", e)
	}
	// Missing/unknown source or caller rights fail BEFORE content/navigation use.
	for _, change := range []func(*RuntimeSceneConfig){
		func(c *RuntimeSceneConfig) { c.Roaming.LuaSeed = nil },
		func(c *RuntimeSceneConfig) { c.Roaming.CrySeed = nil },
		func(c *RuntimeSceneConfig) { c.Roaming.IdleSource.Path = bad },
		func(c *RuntimeSceneConfig) { c.Roaming.IdleSource.SHA256 = "" },
		func(c *RuntimeSceneConfig) { c.BasicSkillID = 2 },
		func(c *RuntimeSceneConfig) { c.DeathRespawn = true },
	} {
		c := *valid
		r := *valid.Roaming
		c.Roaming = &r
		change(&c)
		if e = prepareRuntimeRoaming3497(&c, nil, nil); e == nil {
			t.Fatal("unqualified roaming config admitted")
		}
	}
}

func TestRoamingStreamsOutliveRetiredLivesAndAreNotSharedAcrossOwnersLab(t *testing.T) {
	s, obs, actors := sceneControllerFixture(t)
	seed := uint32(1)
	config := &RuntimeSceneConfig{Roaming: &RuntimeSceneRoamingConfig{LuaSeed: &seed, CrySeed: &seed}}
	s.roaming = newRuntimeRoamingStreams(config)
	other := newRuntimeRoamingStreams(config)
	first, e := s.bindObservation(obs[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	second, e := s.bindObservation(obs[1], actors[1])
	if e != nil {
		t.Fatal(e)
	}
	if first.roaming == second.roaming || first.roaming.streams != second.roaming.streams || first.phase != "roaming_idle" {
		t.Fatal("per-life state or owner stream identity")
	}
	_, _ = first.roaming.streams.lua.NextLab()
	want, _ := other.lua.NextLab()
	_ = want
	old := actors[0].Ref
	s.forget(old)
	if first.roaming != nil {
		t.Fatal("retired life retained controller")
	}
	actors[0].Ref.Generation++
	actors[0].Ref.WorldToken++
	obs[0].Ref = actors[0].Ref
	replacement, e := s.bindObservation(obs[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	got, _ := replacement.roaming.streams.lua.NextLab()
	want, _ = other.lua.NextLab()
	if got != want || replacement.roaming == second.roaming || replacement.roaming.streams != second.roaming.streams {
		t.Fatal("life replacement reset or copied owner random stream")
	}
	independent := newRuntimeRoamingStreams(config)
	initial, _ := independent.lua.NextLab()
	if initial == got {
		t.Fatal("controlled consecutive native draws unexpectedly equal")
	}
	s.close()
	if replacement.roaming != nil || second.roaming != nil || s.roaming != nil || len(s.states) != 0 {
		t.Fatal("close retained life/stream controllers")
	}
}

func TestRoamingStopNeedsFreshH4AndRejectedReceiptRetriesLab(t *testing.T) {
	s, observations, actors := sceneControllerFixture(t)
	state, e := s.bindObservation(observations[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	state.roaming = &runtimeSceneRoamingRun{active: true, moving: true, stopToCycle: true}
	state.phase, state.issuedRevision = "roaming_stopping", 10
	ref := state.npc
	ack := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ZoneID: ref.ZoneID, ActorEpoch: ref.Epoch}, Kind: wire.ZoneActionMove,
		Life: wire.WorldThreatLife{ID: ref.ID, Token: ref.WorldToken, Kind: ref.Kind, SnapshotSHA256: state.snapshotSHA}, Status: wire.ZoneActionRejectedBeforeCommit, BaselineRevision: 10}
	current := observations[0].Observation
	current.WorldStateRevision = 20
	s.acknowledge(ref, ack, current, time.Second)
	if state.phase != "roaming_stop_retry" || !state.roaming.moving {
		t.Fatal("rejected stop advanced goal")
	}
	// Wrong-kind receipts cannot activate guard acquisition on this controller.
	ack.Kind, ack.Status = wire.SceneActionSetTarget, wire.ZoneActionApplied
	s.acknowledge(ref, ack, current, time.Second)
	if state.phase != "roaming_stop_retry" {
		t.Fatal("target receipt drove idle controller")
	}
	ack.Kind = wire.ZoneActionMove
	state.phase = "roaming_stopping"
	s.acknowledge(ref, ack, current, time.Second)
	if state.phase != "roaming_confirming_stop" || state.stopObservationFloor != 20 {
		t.Fatal("stop ignored already consumed H4")
	}
	mobility := wire.NPCMobility{ObservationRevision: 20}
	_, sent, _, e := state.stepRoamingObservation(nil, runtimeowner.Ticket{}, actors[0], current, mobility, time.Second)
	if e != nil || sent || state.phase != "roaming_confirming_stop" {
		t.Fatal("old H4 confirmed stop", e)
	}
	current.WorldStateRevision++
	mobility.ObservationRevision++
	_, sent, _, e = state.stepRoamingObservation(nil, runtimeowner.Ticket{}, actors[0], current, mobility, time.Second)
	if e != nil || sent || state.phase != "roaming_idle" || state.roaming.moving || state.roaming.active {
		t.Fatal("fresh stop did not complete cycle", e)
	}
}

func TestRoamingUnknownThreatsDoNotDrawOrMoveLab(t *testing.T) {
	seed := uint32(1)
	streams := newRuntimeRoamingStreams(&RuntimeSceneConfig{Roaming: &RuntimeSceneRoamingConfig{LuaSeed: &seed, CrySeed: &seed}})
	beforeLua, beforeCry := streams.lua, streams.cry
	state := &runtimeSceneRun{phase: "roaming_idle", roaming: &runtimeSceneRoamingRun{streams: streams}}
	obs := entity.GoActorObservationView{WorldStateRevision: 1}
	_, sent, _, e := state.stepRoamingObservation(nil, runtimeowner.Ticket{}, entity.GoActorView{}, obs, wire.NPCMobility{ObservationRevision: 1}, time.Second)
	if e != nil || sent || state.phase != "roaming_idle" || streams.lua != beforeLua || streams.cry != beforeCry {
		t.Fatal("unknown treated as empty source", e)
	}
}

func TestReactiveRetargetReceiptPreservesEncounterAndPriorAttentionLab(t *testing.T) {
	for _, status := range []wire.ZoneActionStatus{wire.ZoneActionApplied, wire.ZoneActionNoChange, wire.ZoneActionRejectedBeforeCommit} {
		controller, observations, actors := sceneControllerFixture(t)
		state, e := controller.bindObservation(observations[0], actors[0])
		if e != nil {
			t.Fatal(e)
		}
		prior := entity.GoActorRef{ID: 500, Kind: wire.GoActorCharacter, WorldToken: 3, Generation: 7}
		candidate := prior
		candidate.ID = 501
		candidate.WorldToken = 4
		candidate.Generation = 8
		state.roaming = &runtimeSceneRoamingRun{runtimeSceneAttackRun: runtimeSceneAttackRun{combat: true, backoffDue: true}}
		state.target, state.pendingRetarget = prior, candidate
		state.home, state.homeRotation = [3]float32{1, 2, 3}, [3]float32{4, 5, 6}
		state.encounter, state.completedEncounters, state.acceptedSkills, state.damageObservations = 3, 2, 4, 5
		state.phase = "retargeting"
		ref := state.npc
		ack := wire.ZoneActionAck{Ticket: wire.ZoneActionTicket{ActorEpoch: ref.Epoch, ActorInstanceID: ref.InstanceID},
			Life: wire.WorldThreatLife{ID: ref.ID, Token: ref.WorldToken, Kind: ref.Kind}, Kind: wire.SceneActionSetTarget, Status: status}
		wrong := ack
		wrong.Life.Token++
		state.acknowledge(wrong, 0)
		if state.target != prior || state.pendingRetarget != candidate {
			t.Fatal("wrong life changed pending attention")
		}
		state.acknowledge(ack, 0)
		want := candidate
		if status == wire.ZoneActionRejectedBeforeCommit {
			want = prior
		}
		if state.target != want || state.pendingRetarget != (entity.GoActorRef{}) || state.phase != "chasing" || !state.roaming.combat ||
			state.home != ([3]float32{1, 2, 3}) || state.homeRotation != ([3]float32{4, 5, 6}) || state.encounter != 3 ||
			state.completedEncounters != 2 || state.acceptedSkills != 4 || state.damageObservations != 5 {
			t.Fatal("retarget reset credit witness/home/encounter", status, state)
		}
		event := state.event(1)
		if event == nil || event.EncounterHome != state.home || event.Target != want {
			t.Fatal("diagnostic home/attention inconsistent")
		}
	}
}

// Data preflight only. Full prepareRuntimeSceneGroup still requires matching
// navigation/terrain/static source and population rules before owner creation.
func TestSharedSoloRoamingPreflightDoesNotGrantReactiveCombatLab(t *testing.T) {
	path := os.Getenv("ZONEGO_GUARD_CATALOG")
	if path == "" {
		t.Skip("explicit original catalog required")
	}
	cat, e := catalog.Load(path, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if e != nil {
		t.Fatal(e)
	}
	content, e := entity.NewContent(cat)
	if e != nil {
		t.Fatal(e)
	}
	seed := uint32(1)
	config := &RuntimeSceneConfig{Policy: runtimeRoaming3497Policy, StaticSpec: geometry.StaticSceneSpecLab{PartSelectionProfile: geometry.StaticMotionAuxiliaryProfileLab}, Roaming: &RuntimeSceneRoamingConfig{LuaSeed: &seed, CrySeed: &seed, IdleSource: entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "solo-roaming-model10-source.v1.json"), SHA256: entity.SharedSoloRoamingSourceSHA256Lab}}}
	zones := []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 178}, Spawns: []entity.Spawn{{SpawnerID: 4643, SpawnerType: 3523, TemplateID: 3626, Scale: 1, X: 922.739, Y: 334.468, Z: 106.969, Heading: -2.44346}}}}
	if e = prepareRuntimeRoaming3497(config, zones, content); e != nil {
		t.Fatal("data-qualified idle preflight", e)
	}
	config.StaticSpec = geometry.StaticSceneSpecLab{QueryEntityMask: geometry.StaticMotionEntityMaskLab}
	if e = prepareRuntimeRoaming3497(config, zones, content); e != nil {
		t.Fatal("shared idle cell without auxiliary binding cannot use strict v2 source", e)
	}
	for _, spec := range []geometry.StaticSceneSpecLab{
		{},
		{QueryEntityMask: geometry.StaticMotionEntityMaskLab ^ 1},
		{QueryEntityMask: geometry.StaticMotionEntityMaskLab, PartSelectionProfile: "unknown"},
	} {
		config.StaticSpec = spec
		if e = prepareRuntimeRoaming3497(config, zones, content); e == nil {
			t.Fatal("shared source accepted an unknown ground query profile", spec)
		}
	}
	config.StaticSpec = geometry.StaticSceneSpecLab{PartSelectionProfile: geometry.StaticMotionAuxiliaryProfileLab}
	config.Policy = runtimeReactiveRoaming3497Policy
	config.BasicSkillID = 2
	config.BasicMaxRange = 4
	if e = prepareRuntimeRoaming3497(config, zones, content); e == nil {
		t.Fatal("shared source expanded combat permission")
	}
	zones[0].ZoneID = 179
	if e = prepareRuntimeRoaming3497(config, zones, content); e == nil {
		t.Fatal("changing owner bypassed reactive descriptor guard")
	}
	zones[0].Spawns = []entity.Spawn{{SpawnerID: 27103, SpawnerType: 3394, TemplateID: 3497, Scale: 1, X: 815.012, Y: 1550.69, Z: 151.477, Heading: .959931}}
	config.StaticSpec = geometry.StaticSceneSpecLab{QueryEntityMask: geometry.StaticMotionEntityMaskLab}
	if e = prepareRuntimeRoaming3497(config, zones, content); e == nil {
		t.Fatal("shared idle v2 profile expanded reactive geometry permission")
	}
	config.StaticSpec = geometry.StaticSceneSpecLab{PartSelectionProfile: geometry.StaticMotionAuxiliaryProfileLab}
	if e = prepareRuntimeRoaming3497(config, zones, content); e != nil {
		t.Fatal("accepted reactive descriptor cannot consume shared source", e)
	}
	config.Roaming.IdleSource = entity.NavigationAsset{Path: filepath.Join("..", "entity", "testdata", "solo-roaming-model10-basic4-source.v1.json"), SHA256: entity.SharedSoloRoamingArmedSourceSHA256Lab}
	config.StaticSpec = geometry.StaticSceneSpecLab{QueryEntityMask: geometry.StaticMotionEntityMaskLab}
	zones[0].ZoneID = 149
	zones[0].Spawns = []entity.Spawn{{SpawnerID: 36555, SpawnerType: 1575, TemplateID: 1599, Scale: 1, X: 1700.55, Y: 2384.93, Z: 132.64, Heading: .837758}}
	if e = prepareRuntimeRoaming3497(config, zones, content); e != nil {
		t.Fatal("original armed shared source preflight", e)
	}
	config.BasicMaxRange = 3
	if e = prepareRuntimeRoaming3497(config, zones, content); e == nil {
		t.Fatal("armed Basic4 became a fist profile")
	}
	config.BasicMaxRange = 4
	zones[0].ZoneID = 178
	zones[0].Spawns = []entity.Spawn{{SpawnerID: 4643, SpawnerType: 3523, TemplateID: 3626, Scale: 1, X: 922.739, Y: 334.468, Z: 106.969, Heading: -2.44346}}
	if e = prepareRuntimeRoaming3497(config, zones, content); e == nil {
		t.Fatal("armed source admitted original unarmed template")
	}
}

func TestGroundRoamingArchiveCannotBorrowFreshOrUnknownPhysicsLab(t *testing.T) {
	original := func() *RuntimeSceneConfig {
		return &RuntimeSceneConfig{
			Roaming:      &RuntimeSceneRoamingConfig{IdleSource: entity.NavigationAsset{SHA256: entity.SharedGroundSoloRoamingSourceSHA256Lab}},
			StaticSource: entity.NavigationAsset{SHA256: "e7b9583ae2bc384950eaf7c3c8e886bb4ec2b3bd49f7651b2b00ba26cb567435"},
			StaticSpec:   geometry.StaticSceneSpecLab{SHA256: "e7b9583ae2bc384950eaf7c3c8e886bb4ec2b3bd49f7651b2b00ba26cb567435", Records: 580, Parts: 1024, WorldMin: geometry.Vec2{X: 15360, Y: 14336}, WorldMax: geometry.Vec2{X: 16384, Y: 15360}}}
	}
	if !qualifiedGroundArchivedPhysics(original()) {
		t.Fatal("exact retained archive rejected")
	}
	for _, change := range []func(*RuntimeSceneConfig){
		func(c *RuntimeSceneConfig) {
			c.StaticSource.SHA256 = "ded65d17dd3b0a7ecbdf5a87be9b0540078fdafc77bceaf09e7ed7e68f6fb04b"
		},
		func(c *RuntimeSceneConfig) { c.StaticSpec.SHA256 = "unknown" }, func(c *RuntimeSceneConfig) { c.StaticSpec.Parts-- },
		func(c *RuntimeSceneConfig) { c.StaticSpec.Records-- }, func(c *RuntimeSceneConfig) { c.StaticSpec.WorldMax.X++ },
		func(c *RuntimeSceneConfig) { c.StaticSpec.QueryEntityMask = geometry.StaticMotionEntityMaskLab },
		func(c *RuntimeSceneConfig) {
			c.StaticSpec.PartSelectionProfile = geometry.StaticMotionAuxiliaryProfileLab
		},
		func(c *RuntimeSceneConfig) {
			c.Roaming.IdleSource.SHA256 = entity.SharedSoloRoamingUnarmedSourceSHA256Lab
		},
	} {
		c := original()
		change(c)
		if qualifiedGroundArchivedPhysics(c) {
			t.Fatal("another source/query profile borrowed archive admission")
		}
	}
}
