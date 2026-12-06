package entity

import (
	"errors"
	"reflect"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/worlddef"
)

func persistentDefinition(t testing.TB, name string) *worlddef.Definition {
	t.Helper()
	d, err := worlddef.Decode([]byte(`<World name="` + name + `" isInstance="0"><ZoneList><Zone id="241"/></ZoneList></World>`))
	if err != nil {
		t.Fatal(err)
	}
	return d
}

func TestPersistentEmptyListConsumesOnlyTheBootstrapPhase(t *testing.T) {
	p := persistentRuntime(t, birthGroupPoint(30, 16))
	frames, notices, summary, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, nil)
	if err != nil || len(frames) != 0 || len(notices) != 0 || summary.Rows != 0 || p.registry.Summary().Requested != 0 {
		t.Fatal(summary, err)
	}
	if _, _, _, err = p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, nil); !errors.Is(err, ErrPersistentPhase) {
		t.Fatal("empty list was applied twice", err)
	}
}

func TestPersistentPendingSnapshotAfterStopReleasesLeaseAndDoesNotRearm(t *testing.T) {
	p := persistentRuntime(t, birthGroupPoint(30, 16))
	_, notices, _, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, []bootstrap.Spawner{{ID: 30, Type: 701, State: 1}})
	if err != nil {
		t.Fatal(err)
	}
	if frames, _, err := p.Stop(1); err != nil || len(frames) != 0 || p.Clean() {
		t.Fatal("pending ownership was discarded before response", err)
	}
	frames, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, notices[0].Spawns[0], 999)})
	if err != nil || kind != "npc_late_snapshot_retired" || len(frames) != 1 {
		t.Fatal("late saved actor escaped retirement", kind, err)
	}
	if _, err = p.Observe(kind, 2); err != nil || !p.Clean() {
		t.Fatal("late saved actor retained its slot or lease", p.Summary(), err)
	}
	if frames, _, err = p.Step(100000); err != nil || len(frames) != 0 {
		t.Fatal("persistent one-shot rearmed after removal", err)
	}
	checkPopulation(t, p)
}

func TestPersistentDisabledGatePreservesSchedulerAndWritesOnlyActiveOverride(t *testing.T) {
	for _, state := range []byte{0, 1, 2} {
		p := persistentRuntime(t, birthGroupPoint(30, 16))
		index := p.signalPlacement(30)
		p.placements[index].eventsEnabled = false
		before := p.placements[index].controller.State()
		policy, _ := p.ControlPolicy(30)
		frames, _, summary, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, []bootstrap.Spawner{{ID: 30, Type: 701, State: state}})
		after, _ := p.ControlPolicy(30)
		if err != nil || len(frames) != 0 || summary.Gated != 1 || summary.Announced != 0 || p.placements[index].controller.State() != before || after != policy {
			t.Fatal("restoration bypassed disabled gate or changed scheduler", state, summary, err)
		}
		want := uint32(0)
		if state == 1 {
			want = 701
		}
		if p.placements[index].persistentNPC != want {
			t.Fatal("override order differs from native gated application", state)
		}
	}
}

func TestPersistentColdTowerBindingRejectsNullReasonWithoutDisablingHandler(t *testing.T) {
	for _, state := range []byte{0, 1, 2} {
		// Template 1 selects tower 100; its program binds the compatible,
		// source-inactive max-one NPC descriptor 4 as an event target.
		p := persistentRuntime(t, birthGroupPoint(1, 1)+birthGroupPoint(4, 4))
		index := p.signalPlacement(4)
		before := p.placements[index].controller.State()
		policy, _ := p.ControlPolicy(4)
		if !policy.TowerDefense || !policy.Enabled || policy.Active {
			t.Fatal("fixture did not select the native cold tower binding", policy)
		}
		frames, _, summary, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, []bootstrap.Spawner{{ID: 4, Type: 701, State: state}})
		after, _ := p.ControlPolicy(4)
		if err != nil || len(frames) != 0 || summary.Gated != 1 || after != policy || p.placements[index].controller.State() != before {
			t.Fatal("persistent null reason bypassed source tower gate", state, summary, err)
		}
		want := uint32(0)
		if state == 1 {
			want = 701
		}
		if p.placements[index].persistentNPC != want {
			t.Fatal("gated tower override order differs from native", state)
		}
	}
}

func FuzzPersistentPopulationOwnership(f *testing.F) {
	f.Add([]byte{1, 1, 1, 0, 3})
	f.Add([]byte{0, 2, 0, 1, 1})
	f.Fuzz(func(t *testing.T, data []byte) {
		if len(data) < 2 || len(data) > 32 {
			return
		}
		p := persistentRuntime(t, birthGroupPoint(30, 16)+birthGroupPoint(31, 14))
		rows := []bootstrap.Spawner{{ID: 30, Type: 700 + uint32(data[0]%3), State: data[0] % 3}, {ID: 31, Type: 700 + uint32(data[1]%3), State: data[1] % 3}}
		_, notices, _, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, rows)
		if err != nil {
			t.Fatal(err)
		}
		checkPopulation(t, p)
		if _, _, err = p.Stop(1); err != nil {
			t.Fatal(err)
		}
		for i, n := range notices {
			s := n.Spawns[0]
			response, _ := s.AmbientFrame()
			response.Opcode = 3
			if data[i]%2 != 0 {
				response = wire.Frame{Opcode: 2, Body: birthSnapshot(t, s, uint32(900+i))}
			}
			_, kind, err := p.registry.Apply(response)
			if err != nil {
				t.Fatal(err)
			}
			if _, err = p.Observe(kind, 2); err != nil {
				t.Fatal(err)
			}
			checkPopulation(t, p)
		}
		if !p.Clean() {
			t.Fatal("persistent ownership retained after drain", p.Summary())
		}
	})
}

func persistentRuntime(t *testing.T, raw string) *PopulationRuntime {
	t.Helper()
	c := birthContent(t)
	p, err := NewControlledPopulationRuntime(c, populationScene(t, raw), controlBindings(t, c), 179)
	if err != nil {
		t.Fatal(err)
	}
	if err = p.Start(0); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestPersistentRestorationSelectsSavedNPCAndClosesSuccessfulAndInactiveHandlers(t *testing.T) {
	p := persistentRuntime(t, birthGroupPoint(30, 16)+birthGroupPoint(31, 4)+birthGroupPoint(32, 14))
	frames, notices, summary, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, []bootstrap.Spawner{{ID: 30, Type: 701, State: 1}, {ID: 31, Type: 700, State: 1}, {ID: 32, Type: 701, State: 2}})
	if err != nil || len(frames) != 2 || len(notices) != 2 || summary.Announced != 2 || summary.Inactive != 1 || summary.SavedNPCMatches != 2 || summary.World.Mode != worlddef.DedicatedLocal {
		t.Fatal(frames, notices, summary, err)
	}
	if notices[0].Spawns[0].TemplateID != 701 || notices[0].Spawns[0].Member != 1 || notices[0].Context != nil || !notices[0].Immediate || len(frames[0].Body) != 78 {
		t.Fatal("saved member/context differs", notices[0])
	}
	for _, id := range []uint32{30, 31, 32} {
		policy, _ := p.ControlPolicy(id)
		state := p.placements[p.signalPlacement(id)].controller.State()
		if policy.Enabled || state.Active || state.Queued != 0 {
			t.Fatal("one-shot/clear handler remained armed", id, policy, state)
		}
	}
	if p.placements[p.signalPlacement(32)].persistentNPC != 0 {
		t.Fatal("inactive native event copied an unused override")
	}
	if f, _, err := p.Step(100000); err != nil || len(f) != 0 {
		t.Fatal("unseeded normal population/closed handlers spawned", err)
	}
	if _, _, _, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, nil); !errors.Is(err, ErrPersistentPhase) {
		t.Fatal("restoration repeated", err)
	}
}

func TestPersistentPreflightRejectsLateMixedUnsupportedAndDuplicateInputWithoutMutation(t *testing.T) {
	for _, kind := range []string{"duplicate", "unsupported", "main", "wrong-zone", "after-tick", "after-clock"} {
		p := persistentRuntime(t, birthGroupPoint(30, 16)+birthGroupPoint(31, 8))
		rows := []bootstrap.Spawner{{ID: 30, Type: 701, State: 1}}
		def, zone := persistentDefinition(t, "instance_hadir_farm"), uint32(241)
		switch kind {
		case "duplicate":
			rows = append(rows, rows[0])
		case "unsupported":
			rows = append(rows, bootstrap.Spawner{ID: 31, State: 1})
		case "main":
			def = persistentDefinition(t, "main_world")
		case "wrong-zone":
			zone = 242
		case "after-tick":
			p.Step(0)
		case "after-clock":
			p.ApplyHour(12, 0)
		}
		before, registry := p.Summary(), p.Registry().Summary()
		state := p.placements[p.signalPlacement(30)].controller.State()
		frames, notices, _, err := p.RestorePersistent(def, zone, rows)
		if err == nil || len(frames) != 0 || len(notices) != 0 || p.Summary() != before || p.Registry().Summary() != registry || p.placements[p.signalPlacement(30)].controller.State() != state {
			t.Fatal("rejected batch partially mutated runtime", kind, err)
		}
		if p.placements[p.signalPlacement(30)].persistentNPC != 0 {
			t.Fatal("rejected batch changed override", kind)
		}
	}
}

func TestPersistentIncompatibleAndMissingRowsDoNotHideUnsupportedCapabilities(t *testing.T) {
	p := persistentRuntime(t, birthGroupPoint(30, 17)+birthGroupPoint(31, 18)+birthGroupPoint(32, 1)+birthGroupPoint(33, 19)+birthGroupPoint(34, 16))
	_, _, summary, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, []bootstrap.Spawner{{ID: 30, State: 1}, {ID: 31, State: 1}, {ID: 32, State: 1}, {ID: 33, State: 1}, {ID: 999, State: 1}, {ID: 34, Type: 999, State: 1}})
	if err != nil || summary.Incompatible != 4 || summary.MissingPlacements != 1 || summary.Announced != 1 || summary.SavedNPCFallbacks != 1 {
		t.Fatal(summary, err)
	}
	r := p.placements[p.signalPlacement(34)]
	if r.units[0].spawns[0].TemplateID != 700 && r.units[0].spawns[0].TemplateID != 701 {
		t.Fatal("unknown saved NPC did not use ordinary selection")
	}
}

func TestPreferredSamplerLeaseUsesCorrectMemberCountsAndPreservesUnknownFallback(t *testing.T) {
	c := birthContent(t)
	scene := populationScene(t, birthGroupPoint(30, 16))
	a, _, err := c.ScheduledPlacementSampler(scene, 0, 179)
	if err != nil {
		t.Fatal(err)
	}
	b, _, err := c.ScheduledPlacementSampler(scene, 0, 179)
	if err != nil {
		t.Fatal(err)
	}
	first, lease, err := a.sample(0, 1, make([]Spawn, 0, 1), 701)
	if err != nil || first[0].TemplateID != 701 || a.memberCounts[1] != 1 || a.memberCounts[0] != 0 {
		t.Fatal(first, lease, err)
	}
	if err = a.Release(lease); err != nil || a.Occupancy() != 0 || a.memberCounts[1] != 0 {
		t.Fatal(err)
	}
	if err = a.Release(lease); err == nil {
		t.Fatal("double release accepted")
	}
	ordinary, _, err := b.Sample(0, 1, make([]Spawn, 0, 1))
	if err != nil {
		t.Fatal(err)
	}
	candidate, _, _ := c.ScheduledPlacementSampler(scene, 0, 179)
	fallback, _, err := candidate.sample(0, 1, make([]Spawn, 0, 1), 999)
	if err != nil || !reflect.DeepEqual(ordinary, fallback) {
		t.Fatal("unknown preference changed ordinary RNG path", ordinary, fallback, err)
	}
}
