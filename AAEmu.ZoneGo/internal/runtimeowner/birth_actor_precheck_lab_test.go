package runtimeowner

import (
	"errors"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Explicit synthetic source adapter: it is not a native body/8592 capture.
type sampledPrecheckSourceLab struct {
	t          *testing.T
	queryCount int
	unknown    error
	world      [3]float32
}

func (s *sampledPrecheckSourceLab) ReadSpawn8592Lab(r entity.GoActorRef) (entity.SpawnActor8592Lab, error) {
	return entity.SpawnActor8592Lab{Ref: r}, nil
}
func (s *sampledPrecheckSourceLab) ReadSpawnModelBodyLab(r entity.GoActorRef) (entity.SpawnActorModelBodyLab, error) {
	return entity.SpawnActorModelBodyLab{Ref: r, Kind: entity.SpawnActorBodyPresentLab}, nil
}
func (s *sampledPrecheckSourceLab) QuerySpawnActorPairLab(r entity.GoActorRef, q entity.OriginalSpawnActorPairQueryLab) (entity.SpawnActorPairReturnLab, error) {
	s.queryCount++
	if q.Center != ([3]float32{s.world[0], s.world[1], float32(s.world[2] + 2.8)}) || q.PartMaskAny != 1 || q.AdditionalFlag != 0 || q.Direction != ([3]float32{}) {
		s.t.Fatal("original pair input or World frame changed", q)
	}
	if s.unknown != nil {
		return entity.SpawnActorPairReturnLab{}, s.unknown
	}
	result := int32(0)
	if s.queryCount == 1 {
		result = -1
	}
	return entity.SpawnActorPairReturnLab{Ref: r, Result: result}, nil
}

func TestRuntimeOwnerSampledBirthConsumesOriginalActorPrecheckBeforeWZ2Lab(t *testing.T) {
	scope := [32]byte{204}
	cache, err := entity.NewSpawnActorCacheLab(scope, entity.SpawnActorCacheConfigLab{InverseCellSize: 1.0 / 64, NX: 512, NY: 512, Banks: 2, MaxEntries: 1, MaxQueryCells: 16})
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	ref := entity.GoActorRef{ID: 1, Kind: wire.GoActorNPC, ZoneID: 179, Epoch: 1, WorldToken: 1, Generation: 1, LocalSession: 1}
	origin := [2]float32{14336, 13312}
	source := &sampledPrecheckSourceLab{t: t}
	shape := entity.OriginalSpawnCapsuleLab{TemplateID: 700, Primitive: 6, Axis: [3]float32{0, 0, 1}, Radius: 1.5, HalfHeight: .1, CenterOffsetZ: 2.8}
	nextCalls := 0
	admit, err := cache.OriginalActorPrecheckAdmissionLab(scope, origin, shape, source, func(s entity.Spawn, _ int64) ([3]float32, bool, error) {
		nextCalls++
		return [3]float32{s.X, s.Y, s.Z + .25}, true, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	var samples []entity.Spawn
	prepare := func(s entity.Spawn, _ int64) ([3]float32, error) {
		samples = append(samples, s)
		source.world = [3]float32{float32(s.X + origin[0]), float32(s.Y + origin[1]), s.Z}
		var err error
		if len(samples) == 1 {
			_, err = cache.Insert(scope, ref, 1, source.world)
		} else {
			_, err = cache.Move(scope, ref, source.world)
		}
		return [3]float32{s.X, s.Y, s.Z}, err
	}
	o, sampler, _ := sampledBirthPreparedFixtureLab(t, admit, prepare)
	if frame, err := o.RequestBirth(o.ticket, 0, 0); !errors.Is(err, entity.ErrSpawnCandidateRejectedLab) || len(frame.Body) != 0 || source.queryCount != 1 || nextCalls != 0 || sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 {
		t.Fatal("pair rejection escaped or called later World stage", err, source.queryCount, nextCalls, o.Summary())
	}
	request, err := o.RequestBirth(o.ticket, 0, time.Millisecond)
	if err != nil || len(samples) != 2 || samples[0] == samples[1] || nextCalls != 1 || sampler.Occupancy() != 1 {
		t.Fatal("rejection did not retain original RNG/release lease", err, samples, nextCalls)
	}
	selected, _, _ := o.pool.NPCSlotExpectation(0)
	want := samples[1]
	want.Z += .25
	if selected != want {
		t.Fatal("remaining stage lost final descriptor", selected, want)
	}
	if _, err = o.Handle(o.ticket, SideNormal, wire.Frame{Opcode: 3, Body: request.Body}, time.Millisecond); err != nil || sampler.Occupancy() != 0 {
		t.Fatal("World rejection retained lease", err)
	}
	source.unknown = errors.New("living geometry remains unqualified")
	if frame, err := o.RequestBirth(o.ticket, 0, 2*time.Millisecond); !errors.Is(err, entity.ErrSpawnAdmissionUnavailableLab) || !errors.Is(err, source.unknown) || len(frame.Body) != 0 || nextCalls != 1 || sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 {
		t.Fatal("Unknown pair became miss or announced a life", err, o.Summary())
	}
	o.Close()
	if o.Summary().Actors.NPCs != 0 || o.Summary().SamplingCleanupError {
		t.Fatal("precheck closure not clean", o.Summary())
	}
}
