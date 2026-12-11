package runtimeowner

import (
	"errors"
	"testing"
	"time"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/entity"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/wire"
)

// Explicit synthetic source adapter: it is not a native body/8592 capture.
type sampledPrecheckSourceLab struct {
	t          *testing.T
	queryCount int
	unknown    error
	world      [3]float32
	skip8592   bool
}

func (s *sampledPrecheckSourceLab) ReadSpawn8592Lab(r entity.GoActorRef) (entity.SpawnActor8592Lab, error) {
	var value byte
	if s.skip8592 {
		value = 1
	}
	return entity.SpawnActor8592Lab{Ref: r, Value: value}, nil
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
	// Controlled identity frames and coincident centers: source capsules have
	// positive extents, their AABBs overlap and center transforms are exact.
	// A reference-point containment is a genuine rejection witness. Outside
	// this witness the contact/broadphase producer remains unavailable.
	query := geometry.CapsuleGeometryPrimitiveIEEELab{Center: geometry.Vec3{X: q.Center[0], Y: q.Center[1], Z: q.Center[2]}, Axis: geometry.Vec3{Z: 1}, Radius: q.Capsule.Radius, HalfHeight: q.Capsule.HalfHeight}
	body := geometry.CapsuleGeometryPrimitiveIEEELab{Center: query.Center, Axis: geometry.Vec3{Z: 1}, Radius: .25, HalfHeight: .1}
	inside, err := query.PointInsideStatus(body.ReferencePoint())
	if err != nil {
		return entity.SpawnActorPairReturnLab{}, err
	}
	if inside == 0 {
		return entity.SpawnActorPairReturnLab{}, errors.New("complete pair query not qualified by this fixture")
	}
	return entity.SpawnActorPairReturnLab{Ref: r, Result: inside}, nil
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
	source.skip8592 = true // Qualified synthetic byte, not inferred from HP/H4Dead.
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
	source.skip8592 = false
	if frame, err := o.RequestBirth(o.ticket, 0, 2*time.Millisecond); !errors.Is(err, entity.ErrSpawnAdmissionUnavailableLab) || !errors.Is(err, source.unknown) || len(frame.Body) != 0 || nextCalls != 1 || sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 {
		t.Fatal("Unknown pair became miss or announced a life", err, o.Summary())
	}
	o.Close()
	if o.Summary().Actors.NPCs != 0 || o.Summary().SamplingCleanupError {
		t.Fatal("precheck closure not clean", o.Summary())
	}
}

// This adapter deliberately cannot complete virtual50. Candidate presence must
// not become a World pair answer while postprocessing/unprojection is unknown.
type sampledContactCandidateSourceLab struct {
	sampledPrecheckSourceLab
	candidates   int
	unprojection error
}

func (s *sampledContactCandidateSourceLab) QuerySpawnActorPairLab(r entity.GoActorRef, q entity.OriginalSpawnActorPairQueryLab) (entity.SpawnActorPairReturnLab, error) {
	query := geometry.CapsuleGeometryPrimitiveIEEELab{Center: geometry.Vec3{X: q.Center[0], Y: q.Center[1], Z: q.Center[2]}, Axis: geometry.Vec3{Z: 1}, Radius: q.Capsule.Radius, HalfHeight: q.Capsule.HalfHeight}
	body := geometry.CapsuleGeometryPrimitiveIEEELab{Center: geometry.Vec3{X: float32(q.Center[0] + 1.7), Y: q.Center[1], Z: q.Center[2]}, Axis: geometry.Vec3{Z: 1}, Radius: 1, HalfHeight: .2}
	for _, pair := range [2][2]geometry.CapsuleGeometryPrimitiveIEEELab{{query, body}, {body, query}} {
		inside, err := pair[0].PointInsideStatus(pair[1].ReferencePoint())
		if err != nil || inside != 0 {
			s.t.Fatal("fixture must require contact, not containment", inside, err)
		}
	}
	result, err := geometry.ParallelCapsuleCandidatesIEEELab(query, body)
	if err != nil {
		return entity.SpawnActorPairReturnLab{}, err
	}
	s.candidates = result.CandidateCount
	if s.candidates == 0 {
		s.t.Fatal("controlled capsules no longer overlap")
	}
	return entity.SpawnActorPairReturnLab{}, s.unprojection
}

func TestRuntimeOwnerSampledBirthCandidateBufferCannotBecomeWorldHitLab(t *testing.T) {
	scope := [32]byte{207}
	cache, err := entity.NewSpawnActorCacheLab(scope, entity.SpawnActorCacheConfigLab{InverseCellSize: 1.0 / 64, NX: 512, NY: 512, Banks: 2, MaxEntries: 1, MaxQueryCells: 16})
	if err != nil {
		t.Fatal(err)
	}
	defer cache.Close()
	ref := entity.GoActorRef{ID: 1, Kind: wire.GoActorNPC, ZoneID: 179, Epoch: 1, WorldToken: 1, Generation: 1, LocalSession: 1}
	origin := [2]float32{14336, 13312}
	missing := errors.New("virtual50 postprocessing/unprojection not qualified")
	source := &sampledContactCandidateSourceLab{sampledPrecheckSourceLab: sampledPrecheckSourceLab{t: t}, unprojection: missing}
	shape := entity.OriginalSpawnCapsuleLab{TemplateID: 700, Primitive: 6, Axis: [3]float32{0, 0, 1}, Radius: 1.5, HalfHeight: .1, CenterOffsetZ: 2.8}
	nextCalls := 0
	admit, err := cache.OriginalActorPrecheckAdmissionLab(scope, origin, shape, source, func(entity.Spawn, int64) ([3]float32, bool, error) { nextCalls++; return [3]float32{}, true, nil })
	if err != nil {
		t.Fatal(err)
	}
	prepare := func(s entity.Spawn, _ int64) ([3]float32, error) {
		position := [3]float32{float32(float32(s.X+origin[0]) + 1.7), float32(s.Y + origin[1]), s.Z}
		_, err := cache.Insert(scope, ref, 1, position)
		return [3]float32{s.X, s.Y, s.Z}, err
	}
	o, sampler, _ := sampledBirthPreparedFixtureLab(t, admit, prepare)
	frame, err := o.RequestBirth(o.ticket, 0, 0)
	if !errors.Is(err, entity.ErrSpawnAdmissionUnavailableLab) || !errors.Is(err, missing) || source.candidates != 4 || len(frame.Body) != 0 || nextCalls != 0 || sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 {
		t.Fatal("candidate EAX became final World result", err, source.candidates, nextCalls, o.Summary())
	}
	o.Close()
	if o.Summary().Actors.NPCs != 0 || o.Summary().SamplingCleanupError {
		t.Fatal(o.Summary())
	}
}
