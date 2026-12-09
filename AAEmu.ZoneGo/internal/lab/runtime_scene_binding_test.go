package lab

import (
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"testing"
)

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
