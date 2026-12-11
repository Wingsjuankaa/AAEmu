package entity

import (
	"errors"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/bootstrap"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
	"math"
	"testing"
)

func TestOriginalAreaSpawnGroundPreparationKeepsTwoFloat32AddsLab(t *testing.T) {
	for _, v := range [][2]uint32{{0, 0x3f000000}, {0x3f800000, 0x3fc00000}, {0x4310698f, 0x4310e98f}, {0x3f000e6d, 0x3f800737}, {0x4b000000, 0x4b000000}} {
		got, err := OriginalAreaSpawnGroundZLab(math.Float32frombits(v[0]))
		if err != nil || math.Float32bits(got) != v[1] {
			t.Fatal(v, got, err)
		}
	}
	h := math.Float32frombits(0x3f000e6d)
	got, _ := OriginalAreaSpawnGroundZLab(h)
	if got == float32(h+.5) {
		t.Fatal("terrain+.1 and packet+.4 collapsed into+.5")
	}
	for _, h := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if _, err := OriginalAreaSpawnGroundZLab(h); err == nil {
			t.Fatal("unqualified source height")
		}
	}
}

func TestSoloPreparationRunsBeforeReasonGateAndPreservesRawLeaseLab(t *testing.T) {
	for _, reason := range []byte{0, 2} {
		s, oracle := soloAdmissionSamplerLab(t), soloAdmissionSamplerLab(t)
		var raw, seen Spawn
		prepared, admitted := 0, 0
		result, err := s.SampleSoloPreparedForContextLab(0, make([]Spawn, 0, 1), 7, SpawnContext{Reason: SpawnReason{Type: reason}}, func(v Spawn, now int64) ([3]float32, error) {
			raw = v
			prepared++
			if now != 7 {
				t.Fatal(now)
			}
			return [3]float32{v.X, v.Y, 123}, nil
		}, func(v Spawn, _ int64) ([3]float32, bool, error) {
			seen = v
			admitted++
			return [3]float32{v.X, v.Y, v.Z + .25}, true, nil
		})
		batch, lease, e := oracle.Sample(0, 0, make([]Spawn, 0, 1))
		if err != nil || e != nil || prepared != 1 || result.Source != batch[0] || raw != batch[0] || result.Lease != lease || s.pcg != oracle.pcg || s.Occupancy() != 1 {
			t.Fatal(result, err, e)
		}
		want := raw
		want.Z = 123
		if reason == 0 {
			if admitted != 1 || seen != want {
				t.Fatal("admission did not receive prepared position", seen)
			}
			want.Z += .25
		} else if admitted != 0 {
			t.Fatal("event reason called ValidateSpawn")
		}
		if result.Spawn != want || result.Lease.Unit.Anchor != lease.Unit.Anchor {
			t.Fatal("preparation changed raw sampler provenance", result)
		}
		if err = s.Release(result.Lease); err != nil {
			t.Fatal(err)
		}
		if err = oracle.Release(lease); err != nil {
			t.Fatal(err)
		}
	}
}

func TestSoloPreparationFailureCannotBypassOnNonzeroReasonLab(t *testing.T) {
	for _, invalid := range []bool{false, true} {
		s, oracle := soloAdmissionSamplerLab(t), soloAdmissionSamplerLab(t)
		cause := errors.New("terrain source unavailable")
		result, err := s.SampleSoloPreparedForContextLab(0, make([]Spawn, 0, 1), 0, SpawnContext{Reason: SpawnReason{Type: 2}}, func(v Spawn, _ int64) ([3]float32, error) {
			if invalid {
				return [3]float32{v.X, v.Y, float32(math.NaN())}, nil
			}
			return [3]float32{}, cause
		}, nil)
		_, lease, e := oracle.Sample(0, 0, make([]Spawn, 0, 1))
		if e != nil || !errors.Is(err, ErrSpawnAdmissionUnavailableLab) || !invalid && !errors.Is(err, cause) || result.Spawn != (Spawn{}) || s.Occupancy() != 0 || s.pcg != oracle.pcg || s.Release(result.Lease) == nil {
			t.Fatal("reason bypassed preparation failure or retained counts", result, err, e)
		}
		if err = oracle.Release(lease); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPopulationAreaPreparationIsFreshAndCannotManufactureAdmissionLab(t *testing.T) {
	p, _ := admissionFixtureLab(t)
	calls := 0
	prepare := func(v Spawn, _ int64) ([3]float32, error) { calls++; return [3]float32{v.X, v.Y, 100}, nil }
	if err := p.SetAreaSpawnPreparationLab(2, prepare); err != nil {
		t.Fatal(err)
	}
	if p.SetAreaSpawnPreparationLab(2, prepare) == nil {
		t.Fatal("preparation replaced")
	}
	if err := p.Start(0); err != nil {
		t.Fatal(err)
	}
	if p.SetAreaSpawnPreparationLab(2, prepare) == nil {
		t.Fatal("late installation")
	}
	f, _, err := p.Step(0)
	if !errors.Is(err, ErrSpawnAdmissionUnavailableLab) || len(f) != 0 || calls != 0 || p.registry.Summary().Requested != 0 || p.placements[0].sampler.Occupancy() != 0 {
		t.Fatal("missing validation producer turned preparation into admission", err, calls)
	}
	if _, _, err = p.Stop(1); err != nil || !p.Clean() {
		t.Fatal(err)
	}
	c := birthContent(t)
	point, err := NewPopulationRuntime(c, populationScene(t, birthGroupPoint(30, 17)), 179)
	if err != nil {
		t.Fatal(err)
	}
	if point.SetAreaSpawnPreparationLab(30, prepare) == nil {
		t.Fatal("area preparation admitted a point profile")
	}
}

func TestPopulationAreaPreparationSurvivesEventAndPersistentBypassLab(t *testing.T) {
	for _, persistent := range []bool{false, true} {
		c := birthContent(t)
		sourceType := 17
		if persistent {
			sourceType = 16
		}
		p, err := NewControlledPopulationRuntime(c, populationScene(t, birthArea(30, sourceType)), controlBindings(t, c), 179)
		if err != nil {
			t.Fatal(err)
		}
		calls := 0
		if err = p.SetAreaSpawnPreparationLab(30, func(v Spawn, _ int64) ([3]float32, error) { calls++; return [3]float32{v.X, v.Y, 100}, nil }); err != nil {
			t.Fatal(err)
		}
		if err = p.Start(0); err != nil {
			t.Fatal(err)
		}
		var f []wire.Frame
		var notices []PopulationNotice
		context := SpawnContext{Reason: SpawnReason{Type: 2}}
		if persistent {
			context = SpawnContext{}
			f, notices, _, err = p.RestorePersistent(persistentDefinition(t, "instance_hadir_farm"), 241, []bootstrap.Spawner{{ID: 30, Type: 701, State: 1}})
		} else {
			if _, _, _, err = p.ApplyHour(12, 0); err != nil {
				t.Fatal(err)
			}
			f, notices, _, err = p.ApplySpawnerSignal(immediateSignal(t, 30, 7, context), 1)
		}
		if err != nil || calls != 1 || len(f) != 1 || len(notices) != 1 || notices[0].Spawns[0].Z != 100 {
			t.Fatal("reason/mode bypass skipped unconditional preparation", persistent, err, calls, notices)
		}
		resolveImmediate(t, p, notices, context, 3000, 1)
		if _, _, err = p.Stop(2); err != nil || !p.Clean() {
			t.Fatal(err)
		}
	}
}
