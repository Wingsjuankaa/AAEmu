package runtimeowner

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/placement"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Synthetic transport fixture, explicitly not a retail clearance observation.
func sampledBirthFixtureLab(t *testing.T, admit entity.SpawnCandidateAdmissionLab, contexts ...entity.SpawnContext) (*Owner, *entity.PlacementSampler, []byte) {
	t.Helper()
	return sampledBirthPreparedFixtureLab(t, admit, nil, contexts...)
}

func sampledBirthPreparedFixtureLab(t *testing.T, admit entity.SpawnCandidateAdmissionLab, prepare entity.SpawnCandidatePreparationLab, contexts ...entity.SpawnContext) (*Owner, *entity.PlacementSampler, []byte) {
	o, sampler, body, _ := sampledBirthPreparedContentFixtureLab(t, admit, prepare, contexts...)
	return o, sampler, body
}

func sampledBirthPreparedContentFixtureLab(t *testing.T, admit entity.SpawnCandidateAdmissionLab, prepare entity.SpawnCandidatePreparationLab, contexts ...entity.SpawnContext) (*Owner, *entity.PlacementSampler, []byte, *entity.Content) {
	t.Helper()
	_, body := fixture(t)
	fixtureRaw, err := os.ReadFile("../entity/testdata/birth.zgpack")
	if err != nil {
		t.Fatal(err)
	}
	fixtureSHA := sha256.Sum256(fixtureRaw)
	pack, err := catalog.Load("../entity/testdata/birth.zgpack", hex.EncodeToString(fixtureSHA[:]))
	if err != nil {
		t.Fatal(err)
	}
	c, err := entity.NewContent(pack)
	if err != nil {
		t.Fatal(err)
	}
	decoder := wire.NewDecoder(body)
	decoder.Take(32)
	decoder.U24()
	decoder.Text()
	decoder.Take(4)
	decoder.U24()
	binary.LittleEndian.PutUint32(body[decoder.Pos():], 700)
	raw := []byte("spawner\n    spawnerId 100200\n    spawnAreaType area\n    spawnerType 17\n    points\n        point\n            pos ( x 0, y 0, z 10 )\n            zRot 0\n    triInfos\n        triInfo\n            v1 ( x 0, y 0, z 10 )\n            v2 ( x 4, y 0, z 10 )\n            v3 ( x 0, y 4, z 10 )\n            areaRate 0.5\n        triInfo\n            v1 ( x 10, y 0, z 10 )\n            v2 ( x 14, y 0, z 10 )\n            v3 ( x 10, y 4, z 10 )\n            areaRate 0.5\n")
	path := filepath.Join(t.TempDir(), "npc_spawners.g")
	if err := os.WriteFile(path, raw, 0600); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(raw)
	scene, err := placement.Load(path, hex.EncodeToString(sum[:]))
	if err != nil {
		t.Fatal(err)
	}
	sampler, reason, err := c.PlacementSampler(scene, 0, 179)
	if err != nil || reason != "eligible" {
		t.Fatal(reason, err)
	}
	options := opts(c, 1)
	if len(contexts) > 0 {
		options.SpawnContext = contexts[0]
	}
	options.Spawns[0].SpawnerType = 17
	options.Spawns[0].TemplateID = 700
	options.BirthSamplingLab = []BirthSamplingSlotLab{{Slot: 0, Key: 0, Sampler: sampler, Prepare: prepare, Admit: admit}}
	o, err := New(options)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(o.Close)
	boot(t, o)
	return o, sampler, body, c
}

func TestRuntimeOwnerSampledBirthRejectsBeforeRequestAndPreservesRNG(t *testing.T) {
	var seen []entity.Spawn
	cause := errors.New("unqualified actor-domain input")
	o, sampler, _ := sampledBirthFixtureLab(t, func(s entity.Spawn, now int64) ([3]float32, bool, error) {
		seen = append(seen, s)
		if now == 2 {
			return [3]float32{}, false, cause
		}
		return [3]float32{s.X, s.Y, s.Z}, false, nil
	})
	old, _, _ := o.pool.NPCSlotExpectation(0)
	for _, now := range []time.Duration{time.Millisecond, 2 * time.Millisecond} {
		frame, err := o.RequestBirth(o.ticket, 0, now)
		if len(frame.Body) != 0 || now == time.Millisecond && !errors.Is(err, entity.ErrSpawnCandidateRejectedLab) || now == 2*time.Millisecond && !errors.Is(err, cause) || sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 || o.Summary().Actors.NPCs != 0 {
			t.Fatal(frame, err, o.Summary(), sampler.Occupancy())
		}
	}
	current, _, _ := o.pool.NPCSlotExpectation(0)
	if len(seen) != 2 || seen[0] == seen[1] || old != current {
		t.Fatal("rejection rewound RNG or rebound the vacant expectation", seen)
	}
	stale := o.ticket
	stale.Generation++
	if _, err := o.RequestBirth(stale, 0, 3*time.Millisecond); !errors.Is(err, ErrStaleTicket) || len(seen) != 2 {
		t.Fatal("stale ticket reached source", err)
	}
}

func TestRuntimeOwnerSampledBirthKeepsLeaseThroughCommitAndExactRetire(t *testing.T) {
	var source entity.Spawn
	calls := 0
	o, sampler, body := sampledBirthFixtureLab(t, func(s entity.Spawn, _ int64) ([3]float32, bool, error) {
		source = s
		calls++
		return [3]float32{s.X, s.Y, s.Z + .5}, true, nil
	})
	var previous entity.GoActorRef
	for life := 1; life <= 2; life++ {
		now := time.Duration(life) * 10 * time.Millisecond
		frame, err := o.RequestBirth(o.ticket, 0, now)
		if err != nil || sampler.Occupancy() != 1 || o.Summary().PendingBirths != 1 {
			t.Fatal(err, o.Summary())
		}
		selected, _, _ := o.pool.NPCSlotExpectation(0)
		want := source
		want.Z += .5
		expected, err := want.AmbientFrame()
		if err != nil || selected != want || string(frame.Body) != string(expected.Body) {
			t.Fatal("not the exact admitted source descriptor", selected, want, err)
		}
		if _, err = o.RequestBirth(o.ticket, 0, now); err == nil || calls != life || sampler.Occupancy() != 1 {
			t.Fatal("pending request resampled", err, calls)
		}
		// Derive only the documented first8 bytes of the synthetic WZ2 fixture;
		// the production decoder validates all remaining fields and H4 digest.
		currentBody := append([]byte(nil), body...)
		binary.LittleEndian.PutUint32(currentBody, selected.SpawnerID)
		currentBody[4], currentBody[5] = selected.Member, selected.Part
		binary.LittleEndian.PutUint16(currentBody[6:], selected.Table)
		ctx := begin(t, currentBody, uint64(life))
		for _, input := range []struct {
			side  Side
			frame wire.Frame
		}{{SideActor, context(t, ctx)}, {SideActor, wire.Frame{Opcode: 2, Body: currentBody}}, {SideNormal, wire.Frame{Opcode: 2, Body: currentBody}}} {
			step, e := o.Handle(o.ticket, input.side, input.frame, now)
			if e != nil {
				t.Fatal(e)
			}
			if step.HasBirth && (step.Birth.Descriptor != selected || step.Birth.RequestSHA256 != sha256.Sum256(frame.Body)) {
				t.Fatal("receipt lost selected provenance", step.Birth)
			}
		}
		a, ok := o.Lookup(ctx.ID)
		if !ok || a.Ref == previous || sampler.Occupancy() != 1 || o.Summary().PendingBirths != 0 {
			t.Fatal("commit released source lease", o.Summary())
		}
		if _, err = o.RequestBirth(o.ticket, 0, now); err == nil || calls != life {
			t.Fatal("live slot resampled", err)
		}
		ctx.Operation = wire.GoActorRetire
		ctx.Stats = wire.GoActorStatContext{}
		ctx.Revision = 2
		if _, err = o.Handle(o.ticket, SideActor, context(t, ctx), now+time.Millisecond); err != nil || sampler.Occupancy() != 0 || o.Summary().Actors.NPCs != 0 {
			t.Fatal("retire retained source occupancy", err, o.Summary())
		}
		previous = a.Ref
	}
	o.Close()
	if sampler.Occupancy() != 0 || o.Summary().SamplingCleanupError {
		t.Fatal(o.Summary())
	}
}

func TestRuntimeOwnerSampledBirthRejectionTimeoutAndCloseReleaseLease(t *testing.T) {
	for _, mode := range []string{"world_rejection", "timeout", "close"} {
		t.Run(mode, func(t *testing.T) {
			o, sampler, _ := sampledBirthFixtureLab(t, func(s entity.Spawn, _ int64) ([3]float32, bool, error) { return [3]float32{s.X, s.Y, s.Z}, true, nil })
			frame, err := o.RequestBirth(o.ticket, 0, 0)
			if err != nil {
				t.Fatal(err)
			}
			switch mode {
			case "world_rejection":
				if _, err = o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 3, Body: frame.Body}, time.Millisecond); err != nil {
					t.Fatal(err)
				}
			case "timeout":
				if err = o.Expire(o.ticket, time.Second); err == nil {
					t.Fatal("birth timeout accepted")
				}
			case "close":
				o.Close()
			}
			if sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 || o.Summary().SamplingCleanupError {
				t.Fatal("source lease leaked", sampler.Occupancy(), o.Summary())
			}
		})
	}
}

func TestRuntimeOwnerSampledBirthInvalidSetupAndRollbackBeforeAnnouncement(t *testing.T) {
	o, sampler, _, sourceContent := sampledBirthPreparedContentFixtureLab(t, func(s entity.Spawn, _ int64) ([3]float32, bool, error) { return [3]float32{s.X, s.Y, s.Z}, true, nil }, nil)
	c, _ := fixture(t)
	options := opts(c, 2)
	options.BirthSamplingLab = []BirthSamplingSlotLab{{Slot: 0, Key: 0, Sampler: sampler, Admit: o.birthSampling[0].config.Admit}}
	// A different source type/placement is rejected at setup, before sampling.
	if bad, err := New(options); err == nil {
		bad.Close()
		t.Fatal("incompatible source accepted")
	}
	if sampler.Occupancy() != 0 {
		t.Fatal("invalid setup consumed source")
	}
	// Duplicate ownership of a sampler key is rejected even when both slots
	// match the same placement. No lease has been acquired during constructor.
	options.Spawns[0], _, _ = o.pool.NPCSlotExpectation(0)
	options.Spawns[1] = options.Spawns[0]
	fixtureRaw, err := os.ReadFile("../entity/testdata/birth.zgpack")
	if err != nil {
		t.Fatal(err)
	}
	fixtureSHA := sha256.Sum256(fixtureRaw)
	pack, err := catalog.Load("../entity/testdata/birth.zgpack", hex.EncodeToString(fixtureSHA[:]))
	if err != nil {
		t.Fatal(err)
	}
	options.Content, err = entity.NewContent(pack)
	if err != nil {
		t.Fatal(err)
	}
	// Even a byte-identical catalog in a different Content is another authority.
	if bad, e := New(options); e == nil {
		bad.Close()
		t.Fatal("foreign Content supplied a source sampler")
	}
	options.Content = sourceContent
	options.BirthSamplingLab = append(options.BirthSamplingLab, BirthSamplingSlotLab{Slot: 1, Key: 0, Sampler: sampler, Admit: o.birthSampling[0].config.Admit})
	if bad, err := New(options); err == nil {
		bad.Close()
		t.Fatal("same sampler key assigned twice")
	}
	// A request-frame correlation conflict after sampling must restore the
	// descriptor and source lease, retaining RNG already consumed by the source.
	old, _, _ := o.pool.NPCSlotExpectation(0)
	selectedCalls := 0
	o.birthSampling[0].config.Admit = func(s entity.Spawn, _ int64) ([3]float32, bool, error) {
		selectedCalls++
		o.births[0].active = true
		return [3]float32{s.X, s.Y, s.Z}, true, nil
	}
	// Deliberate invariant fault in this private fixture; production callbacks
	// must never re-enter/mutate Owner. Exercises post-sample rollback itself.
	frame, err := o.RequestBirth(o.ticket, 0, time.Millisecond)
	o.births[0].active = false
	now, _, _ := o.pool.NPCSlotExpectation(0)
	if err == nil || len(frame.Body) != 0 || sampler.Occupancy() != 0 || old != now || selectedCalls != 1 {
		t.Fatal("post-sample failure retained descriptor/lease", err, o.Summary())
	}
}

func TestRuntimeOwnerSampledBirthUsesReasonNotTrailingTypeForAdmissionLab(t *testing.T) {
	for _, reason := range []byte{0, 2} {
		context := entity.SpawnContext{Reason: entity.SpawnReason{Type: reason}, TrailingType: 7}
		calls := 0
		o, sampler, _ := sampledBirthFixtureLab(t, func(entity.Spawn, int64) ([3]float32, bool, error) {
			calls++
			return [3]float32{}, false, errors.New("physics intentionally unavailable")
		}, context)
		frame, err := o.RequestBirth(o.ticket, 0, 0)
		if reason == 0 {
			if !errors.Is(err, entity.ErrSpawnAdmissionUnavailableLab) || calls != 1 || len(frame.Body) != 0 || sampler.Occupancy() != 0 {
				t.Fatal("faction/force guessed a reason bypass", err, calls)
			}
		} else {
			selected, returned, ok := o.pool.NPCSlotExpectation(0)
			want, e := selected.FrameWithContext(context)
			if err != nil || e != nil || !ok || returned != context || calls != 0 || sampler.Occupancy() != 1 || string(want.Body) != string(frame.Body) {
				t.Fatal("nonzero canonical reason did not bypass", err, calls, returned)
			}
			if _, err = o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 3, Body: frame.Body}, time.Millisecond); err != nil || sampler.Occupancy() != 0 {
				t.Fatal("bypassed source lease leaked", err)
			}
		}
		o.Close()
	}
}

func TestRuntimeOwnerSampledBirthBypassNeedsNoPhysicsProducerLab(t *testing.T) {
	o, sampler, _ := sampledBirthFixtureLab(t, nil, entity.SpawnContext{Reason: entity.SpawnReason{Type: 2}})
	if frame, err := o.RequestBirth(o.ticket, 0, 0); err != nil || len(frame.Body) == 0 || sampler.Occupancy() != 1 {
		t.Fatal("canonical bypass required unused physics", err)
	}
	o.Close()
	if sampler.Occupancy() != 0 || o.Summary().SamplingCleanupError {
		t.Fatal(o.Summary())
	}
}

func TestRuntimeOwnerPreparedBirthDoesNotSkipPreparationWithEventReasonLab(t *testing.T) {
	for _, reason := range []byte{0, 2} {
		prepared, admitted := 0, 0
		var raw entity.Spawn
		o, sampler, _ := sampledBirthPreparedFixtureLab(t, func(v entity.Spawn, _ int64) ([3]float32, bool, error) {
			admitted++
			if v.Z != 100 {
				t.Fatal("unprepared input reached ValidateSpawn", v)
			}
			return [3]float32{v.X, v.Y, v.Z + .25}, true, nil
		}, func(v entity.Spawn, _ int64) ([3]float32, error) {
			raw = v
			prepared++
			return [3]float32{v.X, v.Y, 100}, nil
		}, entity.SpawnContext{Reason: entity.SpawnReason{Type: reason}})
		frame, err := o.RequestBirth(o.ticket, 0, 0)
		selected, _, _ := o.pool.NPCSlotExpectation(0)
		want := raw
		want.Z = 100
		if reason == 0 {
			want.Z += .25
		}
		if err != nil || len(frame.Body) == 0 || prepared != 1 || admitted != map[byte]int{0: 1, 2: 0}[reason] || selected != want || sampler.Occupancy() != 1 {
			t.Fatal("source phases or descriptor changed", err, prepared, admitted, selected)
		}
		if o.birthSampling[0].lease.Unit.Anchor[2] != raw.Z {
			t.Fatal("lease anchor replaced by adjusted pose")
		}
		if _, err = o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 3, Body: frame.Body}, time.Millisecond); err != nil || sampler.Occupancy() != 0 {
			t.Fatal(err)
		}
		o.Close()
	}
}
