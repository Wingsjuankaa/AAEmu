package entity

import (
	"errors"
	"math"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

func admissionFixtureLab(t *testing.T) (*PopulationRuntime, *PlacementSampler) {
	t.Helper()
	c := birthContent(t)
	scene := populationScene(t, birthArea(2, 2))
	p, err := NewPopulationRuntime(c, scene, 179)
	if err != nil {
		t.Fatal(err)
	}
	oracle, reason, err := c.PlacementSampler(scene, 0, 179)
	if err != nil || reason != "eligible" {
		t.Fatal(reason, err)
	}
	return p, oracle
}

func TestPopulationAdmissionRejectsBeforeRegistryAndRetainsConsumedRNGLab(t *testing.T) {
	p, oracle := admissionFixtureLab(t)
	calls := 0
	var seen []Spawn
	if err := p.SetSpawnAdmissionLab(2, func(s Spawn, now int64) ([3]float32, bool, error) {
		calls++
		seen = append(seen, s)
		return [3]float32{s.X, s.Y, s.Z + .5}, calls > 1, nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := p.Start(0); err != nil {
		t.Fatal(err)
	}
	before := make([]SlotState, p.registry.Capacity())
	for i := range before {
		before[i], _ = p.registry.SlotState(i)
	}
	f, n, err := p.Step(0)
	if err != nil || len(f) != 0 || len(n) != 1 || n[0].Kind != "population_candidate_rejected" || n[0].Ref.Generation != 0 || calls != 1 {
		t.Fatal("known rejection", n, err)
	}
	r := &p.placements[0]
	if r.sampler.Occupancy() != 0 || r.controller.State().Reserved != 0 || r.controller.State().InFlight || p.registry.Summary().Requested != 0 {
		t.Fatal("rejected candidate retained ownership")
	}
	for i, old := range before {
		now, _ := p.registry.SlotState(i)
		if now != old {
			t.Fatal("rejection consumed actor slot identity", i, old, now)
		}
	}
	buffer := make([]Spawn, 0, oracle.MaxChildren())
	first, lease, err := oracle.Sample(n[0].Attempt.Key, 1, buffer)
	if err != nil || first[0] != seen[0] {
		t.Fatal("first sampler candidate", err)
	}
	if err := oracle.Release(lease); err != nil {
		t.Fatal(err)
	}
	if r.sampler.pcg != oracle.pcg {
		t.Fatal("RNG rolled back on known physical rejection")
	}
	if due, ok := p.NextWakeMS(); !ok || due != 1000 {
		t.Fatal("source rejection delay", due, ok)
	}
	if f, n, err := p.Step(999); err != nil || len(f)+len(n) != 0 || calls != 1 {
		t.Fatal("early retry", err)
	}
	expected, expectedLease, err := oracle.Sample(lease.Key, 1, buffer)
	if err != nil {
		t.Fatal(err)
	}
	f, n, err = p.Step(1000)
	if err != nil || len(f) != 1 || len(n) != 1 || calls != 2 || seen[1] != expected[0] || r.sampler.pcg != oracle.pcg {
		t.Fatal("retry must resample from consumed stream", n, err)
	}
	want := expected[0]
	want.Z += .5
	if n[0].Spawns[0] != want || n[0].Lease.Unit != expectedLease.Unit || n[0].Lease.Generation != 2 || p.registry.Summary().Requested != 1 || p.Summary().ReservedUnits != 1 {
		t.Fatal("adjustment changed source identity/lease or failed to reserve", n, p.Summary())
	}
	checkPopulation(t, p)
	if _, _, err := p.Stop(1001); err != nil {
		t.Fatal(err)
	}
	_, kind, err := p.registry.Apply(wire.Frame{Opcode: 3, Body: f[0].Body})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Observe(kind, 1002); err != nil || !p.Clean() {
		t.Fatal("pending cleanup", err)
	}
	checkPopulation(t, p)
}

func TestPopulationAdmissionRejectionPreservesLiveSiblingLab(t *testing.T) {
	p, _ := admissionFixtureLab(t)
	calls := 0
	p.SetSpawnAdmissionLab(2, func(s Spawn, _ int64) ([3]float32, bool, error) {
		calls++
		return [3]float32{s.X, s.Y, s.Z}, calls == 1, nil
	})
	p.Start(0)
	f, n, err := p.Step(0)
	if err != nil || len(f) != 1 {
		t.Fatal(err)
	}
	_, kind, err := p.registry.Apply(wire.Frame{Opcode: 2, Body: birthSnapshot(t, n[0].Spawns[0], 1000)})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := p.Observe(kind, 0); err != nil {
		t.Fatal(err)
	}
	slot := n[0].Slots[0]
	before, _ := p.registry.SlotState(slot)
	f, n, err = p.Step(1000)
	after, _ := p.registry.SlotState(slot)
	if err != nil || len(f) != 0 || len(n) != 1 || after != before || p.Summary().ReservedUnits != 1 || p.registry.Summary().Requested != 1 || p.registry.Summary().Live != 1 {
		t.Fatal("sibling changed on failed candidate", n, err)
	}
	checkPopulation(t, p)
	if _, _, err := p.Stop(1001); err != nil || !p.Clean() {
		t.Fatal("live sibling cleanup", err)
	}
	checkPopulation(t, p)
}

func TestPopulationAdmissionUnknownOrInvalidPositionFailsWithoutReservationLab(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		p, _ := admissionFixtureLab(t)
		cause := errors.New("incomplete source geometry")
		p.SetSpawnAdmissionLab(2, func(s Spawn, _ int64) ([3]float32, bool, error) {
			if invalid {
				return [3]float32{s.X, s.Y, float32(math.NaN())}, true, nil
			}
			return [3]float32{}, false, cause
		})
		p.Start(0)
		f, n, err := p.Step(0)
		if !errors.Is(err, ErrSpawnAdmissionUnavailableLab) || !invalid && !errors.Is(err, cause) || len(f)+len(n) != 0 || p.registry.Summary().Requested != 0 || p.placements[0].controller.State().InFlight {
			t.Fatal("unknown became an admitted/retried candidate", err)
		}
		checkPopulation(t, p)
		if _, _, err := p.Stop(1); err != nil || !p.Clean() {
			t.Fatal("unknown query left an in-flight controller", err)
		}
	}
}

func TestPopulationAdmissionInstallIsFreshSoloAndImmutableLab(t *testing.T) {
	admit := func(s Spawn, _ int64) ([3]float32, bool, error) { return [3]float32{s.X, s.Y, s.Z}, true, nil }
	var absent *PopulationRuntime
	if absent.SetSpawnAdmissionLab(2, admit) == nil {
		t.Fatal("nil runtime")
	}
	p, _ := admissionFixtureLab(t)
	if p.SetSpawnAdmissionLab(2, nil) == nil || p.SetSpawnAdmissionLab(999, admit) == nil {
		t.Fatal("invalid installation")
	}
	if err := p.SetSpawnAdmissionLab(2, admit); err != nil {
		t.Fatal(err)
	}
	if p.SetSpawnAdmissionLab(2, admit) == nil {
		t.Fatal("replaced callback")
	}
	p.Start(0)
	if p.SetSpawnAdmissionLab(2, admit) == nil {
		t.Fatal("late installation")
	}
	p.Stop(1)
	c := birthContent(t)
	group, err := NewPopulationRuntime(c, populationScene(t, birthGroupPoint(3, 3)), 179)
	if err != nil {
		t.Fatal(err)
	}
	if !errors.Is(group.SetSpawnAdmissionLab(3, admit), ErrSignalCapability) {
		t.Fatal("group leader masqueraded as a validated whole group")
	}
}

func TestPopulationAdmissionImmediateKeepsBoundedRetriesAndUnknownIsFatalLab(t *testing.T) {
	for _, unknown := range []bool{false, true} {
		c := birthContent(t)
		p, err := NewControlledPopulationRuntime(c, populationScene(t, birthArea(30, 17)), controlBindings(t, c), 179)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		p.SetSpawnAdmissionLab(30, func(_ Spawn, _ int64) ([3]float32, bool, error) {
			calls++
			if unknown {
				return [3]float32{}, false, errors.New("source unavailable")
			}
			return [3]float32{}, false, nil
		})
		p.Start(0)
		p.ApplyHour(12, 0)
		// Original ordinary template17 permits reason0; nonzero reasons bypass
		// ValidateSpawn and must not be used to exercise geometry retries.
		f, notices, signal, err := p.ApplySpawnerSignal(queueSignal(30, 7, 0), 1)
		if unknown {
			if !errors.Is(err, ErrSpawnAdmissionUnavailableLab) || calls != 1 {
				t.Fatal("unknown physics retried as an ordinary rejection", calls, err)
			}
		} else if err != nil || len(f) != 0 || calls != p.placements[0].rules.Max*10 || len(notices) != calls || signal.SynchronousAttempts != calls || signal.ImmediateUnitsAnnounced != 0 {
			t.Fatal("immediate retry budget/count", calls, len(notices), signal, err)
		}
		if p.registry.Summary().Requested != 0 || p.placements[0].controller.State().InFlight {
			t.Fatal("immediate rejection reserved actors")
		}
		checkPopulation(t, p)
		if _, _, err := p.Stop(2); err != nil || !p.Clean() {
			t.Fatal(err)
		}
	}
}

func TestPopulationAdmissionPersistentModeAndCanSaveBypassPhysicsLab(t *testing.T) {
	c := birthContent(t)
	p, err := NewControlledPopulationRuntime(c, populationScene(t, birthGroupPoint(30, 16)), controlBindings(t, c), 179)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err = p.SetSpawnAdmissionLab(30, func(Spawn, int64) ([3]float32, bool, error) {
		calls++
		return [3]float32{}, false, errors.New("must not query persistent source")
	}); err != nil {
		t.Fatal(err)
	}
	if err = p.Start(0); err != nil {
		t.Fatal(err)
	}
	f, n, summary, err := p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, []bootstrap.Spawner{{ID: 30, Type: 701, State: 1}})
	if err != nil || len(f) != 1 || len(n) != 1 || summary.Announced != 1 || calls != 0 || p.registry.Summary().Requested != 1 || n[0].Spawns[0].TemplateID != 701 {
		t.Fatal("mode2/CanSave did not bypass or lost selected member", err, summary, calls)
	}
	resolveImmediate(t, p, n, SpawnContext{}, 1000, 0)
	checkPopulation(t, p)
	if _, _, err = p.Stop(1); err != nil || !p.Clean() {
		t.Fatal(err)
	}
}

func TestPopulationAdmissionNonzeroEventReasonSkipsBothQueriesLab(t *testing.T) {
	c := birthContent(t)
	p, err := NewControlledPopulationRuntime(c, populationScene(t, birthArea(30, 2)), controlBindings(t, c), 179)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err = p.SetSpawnAdmissionLab(30, func(Spawn, int64) ([3]float32, bool, error) {
		calls++
		return [3]float32{}, false, errors.New("reason bypass must not consult physics")
	}); err != nil {
		t.Fatal(err)
	}
	if err = p.Start(0); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = p.ApplyHour(12, 0); err != nil {
		t.Fatal(err)
	}
	context := SpawnContext{Reason: SpawnReason{Type: 2, Scalar32: 23}, TrailingType: 0}
	f, n, signal, err := p.ApplySpawnerSignal(immediateSignal(t, 30, 7, context), 1)
	if err != nil || len(f) != p.placements[0].rules.Max || calls != 0 || signal.SynchronousAttempts != len(f) {
		t.Fatal("reason2 hit occupancy/area callback", err, calls, signal)
	}
	for _, notice := range n {
		if notice.Context == nil || *notice.Context != context {
			t.Fatal("reason context changed", notice)
		}
	}
	resolveImmediate(t, p, n, context, 2000, 1)
	checkPopulation(t, p)
	if _, _, err = p.Stop(2); err != nil || !p.Clean() {
		t.Fatal(err)
	}
}

func TestPopulationAdmissionMode2WithoutSavedRowsStillQualifiesCanSaveLab(t *testing.T) {
	for _, sourceType := range []int{16, 17} {
		c := birthContent(t)
		p, err := NewControlledPopulationRuntime(c, populationScene(t, birthGroupPoint(30, sourceType)), controlBindings(t, c), 179)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		if err = p.SetSpawnAdmissionLab(30, func(Spawn, int64) ([3]float32, bool, error) { calls++; return [3]float32{}, false, nil }); err != nil {
			t.Fatal(err)
		}
		if err = p.Start(0); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err = p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, nil); err != nil {
			t.Fatal(err)
		}
		if _, _, _, err = p.ApplyHour(12, 0); err != nil {
			t.Fatal(err)
		}
		f, n, err := p.Step(0)
		if err != nil {
			t.Fatal(err)
		}
		if sourceType == 16 {
			if calls != 0 || len(f) != 1 {
				t.Fatal("compatible mode2 missing-row bypass", calls, len(f))
			}
			for i := range n {
				n[i].Immediate = true
			}
			resolveImmediate(t, p, n, SpawnContext{}, 3000, 0)
		} else if calls != 1 || len(f) != 0 {
			t.Fatal("save_indun=false got mode-only bypass", calls, len(f))
		}
		checkPopulation(t, p)
		if _, _, err = p.Stop(1); err != nil || !p.Clean() {
			t.Fatal(err)
		}
	}
}

func TestPopulationAdmissionQueuedActivationDoesNotInheritReasonBypassLab(t *testing.T) {
	c := birthContent(t)
	p, err := NewControlledPopulationRuntime(c, populationScene(t, birthGroupPoint(30, 17)), controlBindings(t, c), 179)
	if err != nil {
		t.Fatal(err)
	}
	calls := 0
	if err = p.SetSpawnAdmissionLab(30, func(Spawn, int64) ([3]float32, bool, error) { calls++; return [3]float32{}, false, nil }); err != nil {
		t.Fatal(err)
	}
	if err = p.Start(0); err != nil {
		t.Fatal(err)
	}
	if _, _, _, err = p.ApplyHour(12, 0); err != nil {
		t.Fatal(err)
	}
	f, _, signal, err := p.ApplySpawnerSignal(queueSignal(30, 1, 2), 1)
	if err != nil || len(f) != 0 || signal.Plan.Disposition != "accepted" {
		t.Fatal(signal, err)
	}
	f, _, err = p.Step(1)
	if err != nil || len(f) != 0 || calls != 1 || p.registry.Summary().Requested != 0 {
		t.Fatal("activation reason leaked into future Update", err, calls)
	}
	if _, _, err = p.Stop(2); err != nil || !p.Clean() {
		t.Fatal(err)
	}
}
