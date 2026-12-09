package lab

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/asset"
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
