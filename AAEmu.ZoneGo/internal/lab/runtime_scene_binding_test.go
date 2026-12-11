package lab

import (
	"encoding/json"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"testing"
)

func TestOnlyRngFreeHoldBindingsShareIdenticalEnvironmentWithinOwnerLab(t *testing.T) {
	for _, policy := range []string{runtimeHoldPositionBasic4Policy, runtimeHoldDefinedFist3Policy, runtimeReactiveRoaming3497Policy} {
		base := &RuntimeSceneConfig{Policy: "world-basic2-front-guard8172-lab-v1"}
		var scenes []*RuntimeSceneConfig
		for i := 0; i < 3; i++ {
			original := &RuntimeSceneConfig{Policy: policy, HoldPosition: &RuntimeSceneHoldPositionConfig{
				Definition: entity.NavigationAsset{Path: "shared.json", SHA256: entity.SharedHoldBasic4SourceSHA256Lab}}}
			b, e := json.Marshal(original)
			if e != nil {
				t.Fatal(e)
			}
			var parsed RuntimeSceneConfig
			if e = json.Unmarshal(b, &parsed); e != nil {
				t.Fatal(e)
			}
			scenes = append(scenes, &parsed)
		}
		c := RuntimeConfig{Scene: base, Zones: []RuntimeAssignment{{RuntimeMapping: RuntimeMapping{ZoneID: 179}, Capacity: 8,
			Spawns:      []entity.Spawn{{SpawnerID: 1}, {SpawnerID: 4795}, {SpawnerID: 15755}, {SpawnerID: 15821}},
			SpawnScenes: []RuntimeSpawnSceneBinding{{4795, scenes[0]}, {15755, scenes[1]}, {15821, scenes[2]}}}}}
		groups, order, bindings, e := partitionRuntimeSceneAssignments(&c)
		if e != nil {
			t.Fatal(e)
		}
		if policy == runtimeHoldPositionBasic4Policy || policy == runtimeHoldDefinedFist3Policy {
			if len(order) != 2 || len(groups[bindings[0][4795]]) != 1 || len(groups[bindings[0][4795]][0].Spawns) != 3 ||
				bindings[0][4795] != bindings[0][15755] || bindings[0][4795] != bindings[0][15821] {
				t.Fatal("identical hold data copied per spawn")
			}
		} else if len(order) != 4 || bindings[0][4795] == bindings[0][15755] || bindings[0][15755] == bindings[0][15821] {
			t.Fatal("roaming RNG stream identity was changed")
		}
		if c.Zones[0].SpawnScenes[1].Scene != scenes[1] || scenes[0] == scenes[1] {
			t.Fatal("partition mutated caller bindings")
		}
	}
}

func TestSceneSpawnSourcePartitionPreservesOwnerAndDefaultLab(t *testing.T) {
	guard, roaming := &RuntimeSceneConfig{}, &RuntimeSceneConfig{}
	c := RuntimeConfig{Scene: guard, Zones: []RuntimeAssignment{
		{RuntimeMapping: RuntimeMapping{ZoneID: 179}, Capacity: 8, Spawns: []entity.Spawn{{SpawnerID: 100200, TemplateID: 8172}, {SpawnerID: 27103, TemplateID: 3497}}, SpawnScenes: []RuntimeSpawnSceneBinding{{27103, roaming}}},
		{RuntimeMapping: RuntimeMapping{ZoneID: 142}, Capacity: 8, Spawns: []entity.Spawn{{SpawnerID: 100203, TemplateID: 8172}}},
	}}
	groups, order, bindings, e := partitionRuntimeSceneAssignments(&c)
	if e != nil || len(order) != 2 || order[0] != guard || order[1] != roaming || len(groups[guard]) != 2 || len(groups[roaming]) != 1 {
		t.Fatal("source partition", e)
	}
	if groups[roaming][0].ZoneID != 179 || groups[roaming][0].Capacity != 8 || len(groups[roaming][0].Spawns) != 1 || groups[roaming][0].Spawns[0].SpawnerID != 27103 {
		t.Fatal("spawn source changed owner/capacity")
	}
	if len(groups[guard][0].Spawns) != 1 || groups[guard][0].Spawns[0].SpawnerID != 100200 || len(c.Zones[0].Spawns) != 2 {
		t.Fatal("source partition changed caller descriptors")
	}
	if bindings[0][27103] != roaming || len(bindings[1]) != 0 {
		t.Fatal("source binding missing")
	}
}

func TestSceneSpawnSourceBindingRejectsAmbiguousAndUnusedLab(t *testing.T) {
	guard, roaming := &RuntimeSceneConfig{}, &RuntimeSceneConfig{}
	for _, bindings := range [][]RuntimeSpawnSceneBinding{
		{{0, roaming}}, {{27103, nil}}, {{27103, guard}}, {{999, roaming}}, {{27103, roaming}, {27103, roaming}},
	} {
		c := RuntimeConfig{Scene: guard, Zones: []RuntimeAssignment{{Capacity: 8, Spawns: []entity.Spawn{{SpawnerID: 100200}, {SpawnerID: 27103}}, SpawnScenes: bindings}}}
		if _, _, _, e := partitionRuntimeSceneAssignments(&c); e == nil {
			t.Fatal("invalid binding admitted", bindings)
		}
	}
	for _, z := range []RuntimeAssignment{
		{Capacity: 8, Spawns: []entity.Spawn{{SpawnerID: 27103}}, SpawnScenes: []RuntimeSpawnSceneBinding{{27103, roaming}}},
		{Capacity: 8, Spawns: []entity.Spawn{{SpawnerID: 27103}, {SpawnerID: 27103}, {SpawnerID: 100200}}, SpawnScenes: []RuntimeSpawnSceneBinding{{27103, roaming}}},
	} {
		c := RuntimeConfig{Scene: guard, Zones: []RuntimeAssignment{z}}
		if _, _, _, e := partitionRuntimeSceneAssignments(&c); e == nil {
			t.Fatal("missing default/ambiguous source admitted")
		}
	}
	c := RuntimeConfig{Zones: []RuntimeAssignment{{Capacity: 8, Spawns: []entity.Spawn{{SpawnerID: 27103}}, SpawnScenes: []RuntimeSpawnSceneBinding{{27103, roaming}}}}}
	if _, _, _, e := partitionRuntimeSceneAssignments(&c); e == nil {
		t.Fatal("binding without owner default admitted")
	}
}

func TestSceneSelfAreaRepeatedSpawnerPartitionKeepsOriginalSlotsAndRequiresExplicitProfileLab(t *testing.T) {
	base := &RuntimeSceneConfig{}
	area := &RuntimeSceneConfig{Roaming: &RuntimeSceneRoamingConfig{SelfArea: &RuntimeSelfRoamingAreaConfig{}}}
	spawns := []entity.Spawn{{SpawnerID: 100200}, {SpawnerID: 4905, Table: 24}, {SpawnerID: 4905, Table: 25}}
	c := RuntimeConfig{Scene: base, Zones: []RuntimeAssignment{{Capacity: 4, Spawns: spawns, SpawnScenes: []RuntimeSpawnSceneBinding{{4905, area}}}}}
	groups, _, bindings, e := partitionRuntimeSceneAssignments(&c)
	if e != nil || len(groups[area]) != 1 || len(groups[area][0].Spawns) != 2 || groups[area][0].Spawns[0] != spawns[1] || groups[area][0].Spawns[1] != spawns[2] || bindings[0][4905] != area {
		t.Fatal("same original spawner lost source slots", e)
	}
	area.Roaming.SelfArea = nil
	if _, _, _, e := partitionRuntimeSceneAssignments(&c); e == nil {
		t.Fatal("point profile gained repeated-spawner permission")
	}
	// Partitioning does not grant authority: actual preparation must still
	// authenticate the complete original descriptor multiset and source geometry.
}

func TestSceneSharedSpawnerKeepsIndependentFullLifeControllersAndRetirementLab(t *testing.T) {
	s, obs, actors := sceneControllerFixture(t)
	id := s.spawns[0].SpawnerID
	s.spawns[1].SpawnerID = id
	area := new(entity.SelfRoamingWorldAreaLab)
	env := &runtimeSceneEnvironment{roamingAreas: map[uint32]*entity.SelfRoamingWorldAreaLab{id: area}}
	planner := &entity.GroundRoutePlannerLab{}
	streams := &runtimeRoamingStreams{}
	s.spawnBindings = map[uint32]*runtimeSceneBinding{id: {environment: env, planner: planner, roaming: streams}}
	first, e := s.bindObservation(obs[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	second, e := s.bindObservation(obs[1], actors[1])
	if e != nil {
		t.Fatal(e)
	}
	if first == second || first.npc == second.npc || first.env != env || second.env != env || first.planner != planner || second.planner != planner || first.roaming == second.roaming || first.roaming.streams != streams || second.roaming.streams != streams {
		t.Fatal("shared source merged full-life controller state")
	}
	first.phase = "source_pending"
	anchor := second.home
	old := first.npc
	s.forget(old)
	if s.states[old] != nil || s.states[second.npc] != second || second.home != anchor || second.phase == "source_pending" || second.env.roamingAreas[id] != area {
		t.Fatal("one retirement changed another source life")
	}
	actors[0].Ref.Generation++
	actors[0].Ref.WorldToken++
	obs[0].Ref = actors[0].Ref
	replacement, e := s.bindObservation(obs[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	if replacement == first || replacement.npc == old || replacement.env != env || s.states[second.npc] != second {
		t.Fatal("replacement reused an old controller or changed survivor")
	}
	s.forget(old)
	if s.states[replacement.npc] != replacement || s.states[second.npc] != second {
		t.Fatal("stale retirement removed a current source life")
	}
	s.close()
	if len(s.states) != 0 || len(s.spawnBindings) != 0 || s.environment != nil {
		t.Fatal("cohort close retained lives/workspace")
	}
}

func TestSceneControllerBoundEnvironmentPersistsAcrossLifeLab(t *testing.T) {
	s, obs, actors := sceneControllerFixture(t)
	other := &runtimeSceneEnvironment{}
	otherPlanner := &entity.GroundRoutePlannerLab{}
	s.spawnBindings = map[uint32]*runtimeSceneBinding{100203: {environment: other, planner: otherPlanner}}
	first, e := s.bindObservation(obs[0], actors[0])
	if e != nil {
		t.Fatal(e)
	}
	second, e := s.bindObservation(obs[1], actors[1])
	if e != nil {
		t.Fatal(e)
	}
	if first.env != s.environment || first.planner != s.planner || second.env != other || second.planner != otherPlanner {
		t.Fatal("wrong per-spawn environment")
	}
	anchor := second.home
	second.phase = "source_pending"
	obs[1].Observation.State.WorldPosition[0]++
	again, e := s.bindObservation(obs[1], actors[1])
	if e != nil || again != second || second.home != anchor || second.phase != "source_pending" {
		t.Fatal("rebind replaced source/life state", e)
	}
	old := actors[1].Ref
	s.forget(old)
	actors[1].Ref.Generation++
	actors[1].Ref.WorldToken++
	obs[1].Ref = actors[1].Ref
	next, e := s.bindObservation(obs[1], actors[1])
	if e != nil || next == second || next.env != other || next.planner != otherPlanner || s.states[old] != nil {
		t.Fatal("replacement lost source or retained retired life", e)
	}
	s.close()
	if len(s.spawnBindings) != 0 || len(s.states) != 0 || s.planner != nil {
		t.Fatal("close retained source workspace/life")
	}
}
