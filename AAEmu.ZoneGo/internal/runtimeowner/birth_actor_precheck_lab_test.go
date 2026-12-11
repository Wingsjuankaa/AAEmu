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

// This controlled adapter can resolve the qualified static lateral profile.
// All bodies/frames are synthetic; candidate presence alone cannot answer a
// pair query when postprocessing is unavailable or its profile is unsupported.
type sampledContactCandidateSourceLab struct {
	sampledPrecheckSourceLab
	candidates      int
	unprojection    error
	motionFrames    [2]geometry.CapsulePairMotionFrameLab
	motionSquared   float32
	resolveContact  bool
	bodyDelta       [3]float32
	proveAdmission  bool
	materialize     bool
	materialized    bool
	bodyPosition    [3]float32
	adjustLiving    bool
	adjustmentErr   error
	adjusted        bool
	adjustmentCalls int
}

func (s *sampledContactCandidateSourceLab) QuerySpawnActorPairLab(r entity.GoActorRef, q entity.OriginalSpawnActorPairQueryLab) (entity.SpawnActorPairReturnLab, error) {
	query := geometry.CapsuleGeometryPrimitiveIEEELab{Center: geometry.Vec3{X: q.Center[0], Y: q.Center[1], Z: q.Center[2]}, Axis: geometry.Vec3{Z: 1}, Radius: q.Capsule.Radius, HalfHeight: q.Capsule.HalfHeight}
	body := geometry.CapsuleGeometryPrimitiveIEEELab{Center: geometry.Vec3{X: float32(q.Center[0] + s.bodyDelta[0]), Y: float32(q.Center[1] + s.bodyDelta[1]), Z: float32(q.Center[2] + s.bodyDelta[2])}, Axis: geometry.Vec3{Z: 1}, Radius: .4, HalfHeight: .2}
	if s.adjustLiving {
		// Controlled class3 state and an explicitly qualified synthetic World
		// adjustment reply. This is NOT the live Native7648 body producer.
		current := geometry.LivingDimensionsObservedIEEELab{Position: body.Center, Size: geometry.Vec3{X: body.Radius, Y: body.Radius, Z: body.HalfHeight}, Mode: 1, AdjustmentNeeded: true}
		request := geometry.LivingDimensionsRequestIEEELab{Size: geometry.Vec3{X: .8, Y: .8, Z: .4}, Direction: geometry.Vec3{Z: 1}, Limit: 1, Mode: 1, Flag3c: 1}
		plan, err := geometry.ResolveLivingDimensionsAdjustmentIEEELab(current, request, true, func(probe geometry.LivingAdjustmentProbeIEEELab) (geometry.LivingAdjustmentReplyIEEELab, error) {
			s.adjustmentCalls++
			if s.adjustmentErr != nil {
				return geometry.LivingAdjustmentReplyIEEELab{}, s.adjustmentErr
			}
			return geometry.LivingAdjustmentReplyIEEELab{Direction: probe.Direction}, nil
		})
		if err != nil {
			return entity.SpawnActorPairReturnLab{}, err
		}
		if !plan.EnterStorePath || !plan.Changed {
			return entity.SpawnActorPairReturnLab{}, errors.New("controlled dimensions did not reach stores")
		}
		// Apply only the closed geometry writes in this value-only fixture.
		// Native hooks, identity, parts and actual body-at-bank remain unproven.
		body.Center = plan.Position
		body.Radius, body.HalfHeight = plan.Parameters.Size.X, plan.Parameters.Size.Z
		s.adjusted = true
	}
	if s.materialize {
		// Explicit synthetic runtime poses: rotated entity and translated
		// part with already-incorporated scale2, not a native7648 capture.
		frame, err := geometry.ComposePhysicalFrameIEEELab(
			geometry.PhysicalPoseIEEE{Position: geometry.Vec3{X: s.bodyPosition[0], Y: s.bodyPosition[1], Z: s.bodyPosition[2]}, Quaternion: [4]float32{0, 0, .70710677, .70710677}},
			geometry.PhysicalPartPoseIEEE{Position: geometry.Vec3{X: .25, Y: -.125}, Quaternion: [4]float32{0, 0, 0, 1}, Scale: 2},
		)
		if err != nil {
			return entity.SpawnActorPairReturnLab{}, err
		}
		body, err = geometry.MaterializeCapsulePrimitiveIEEELab(geometry.CapsuleGeometryPrimitiveIEEELab{Center: geometry.Vec3{Z: float32(q.Capsule.CenterOffsetZ * .5)}, Axis: geometry.Vec3{Z: 1}, Radius: .2, HalfHeight: .1}, frame.Frame)
		if err != nil {
			return entity.SpawnActorPairReturnLab{}, err
		}
		query, err = geometry.MaterializeCapsulePrimitiveIEEELab(geometry.CapsuleGeometryPrimitiveIEEELab{Axis: geometry.Vec3{Z: 1}, Radius: q.Capsule.Radius, HalfHeight: q.Capsule.HalfHeight}, geometry.PhysicalFrameIEEE{Position: query.Center, Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1})
		if err != nil {
			return entity.SpawnActorPairReturnLab{}, err
		}
		s.materialized = true
	}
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
	_, s.motionSquared, err = geometry.CapsulePairRelativeMotionIEEELab(result.Candidates[0], s.motionFrames[0], s.motionFrames[1])
	if err != nil {
		return entity.SpawnActorPairReturnLab{}, err
	}
	if s.resolveContact {
		if s.proveAdmission {
			proof, err := geometry.ProveOriginalSpawnCapsuleRejectionIEEELab(query, body, s.motionFrames[0], s.motionFrames[1], true) // One complete synthetic eligible capsule piece.
			return entity.SpawnActorPairReturnLab{Ref: r, Result: proof.EAX}, err
		}
		contact, hit, err := geometry.StaticLateralCapsuleContactIEEELab(query, body, s.motionFrames[0], s.motionFrames[1])
		if err != nil {
			return entity.SpawnActorPairReturnLab{}, err
		}
		status := int32(0)
		if hit {
			status = 1
		}
		answer, err := geometry.ReduceSpawnCapsulePairContactIEEELab(query, body, status, contact.Distance)
		return entity.SpawnActorPairReturnLab{Ref: r, Result: answer}, err
	}
	return entity.SpawnActorPairReturnLab{}, s.unprojection
}

func TestRuntimeOwnerSampledBirthCandidateBufferCannotBecomeWorldHitLab(t *testing.T) {
	for _, tc := range []struct {
		name            string
		moving, resolve bool
		delta           [3]float32
		coreUnknown     bool
		proveAdmission  bool
		materialize     bool
		adjustLiving    bool
		adjustUnknown   bool
	}{
		{name: "unqualified_zero_motion", delta: [3]float32{1.7, 0, 0}},
		{name: "zero_query_with_moving_body", moving: true, delta: [3]float32{1.7, 0, 0}},
		{name: "qualified_static_contact", resolve: true, delta: [3]float32{1.7, 0, 0}},
		{name: "qualified_producer_rejects_moving_profile", moving: true, resolve: true, delta: [3]float32{1.7, 0, 0}},
		{name: "qualified_independent_XYZ_contact", resolve: true, delta: [3]float32{1.5, .7, .15}},
		{name: "surviving_core_band_stays_unknown", resolve: true, delta: [3]float32{.1, 1.87, .15}, coreUnknown: true},
		{name: "surviving_core_scalar_rejection", resolve: true, delta: [3]float32{.02, 1.89, .05}, proveAdmission: true},
		{name: "scalar_projection_rejects_moving_profile", moving: true, resolve: true, delta: [3]float32{.02, 1.89, .05}, proveAdmission: true},
		{name: "qualified_materialized_instance_contact", resolve: true, delta: [3]float32{1.4, .6, .15}, materialize: true},
		{name: "qualified_dimensions_before_contact", resolve: true, delta: [3]float32{1.7, 0, 0}, adjustLiving: true},
		{name: "unknown_dimensions_adjustment_stops_contact", resolve: true, delta: [3]float32{1.7, 0, 0}, adjustLiving: true, adjustUnknown: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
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
			source.resolveContact = tc.resolve
			source.proveAdmission = tc.proveAdmission
			source.materialize = tc.materialize
			source.adjustLiving = tc.adjustLiving
			if tc.adjustUnknown {
				source.adjustmentErr = errors.New("Living World adjustment domain not qualified")
			}
			source.bodyDelta = tc.delta
			if tc.moving {
				source.motionFrames[0].Linear34.X = 1
			}
			shape := entity.OriginalSpawnCapsuleLab{TemplateID: 700, Primitive: 6, Axis: [3]float32{0, 0, 1}, Radius: 1.5, HalfHeight: .1, CenterOffsetZ: 2.8}
			nextCalls := 0
			admit, err := cache.OriginalActorPrecheckAdmissionLab(scope, origin, shape, source, func(entity.Spawn, int64) ([3]float32, bool, error) { nextCalls++; return [3]float32{}, true, nil })
			if err != nil {
				t.Fatal(err)
			}
			prepare := func(s entity.Spawn, _ int64) ([3]float32, error) {
				position := [3]float32{float32(float32(s.X+origin[0]) + tc.delta[0]), float32(float32(s.Y+origin[1]) + tc.delta[1]), float32(s.Z + tc.delta[2])}
				source.bodyPosition = position
				_, err := cache.Insert(scope, ref, 1, position)
				return [3]float32{s.X, s.Y, s.Z}, err
			}
			o, sampler, _ := sampledBirthPreparedFixtureLab(t, admit, prepare)
			frame, err := o.RequestBirth(o.ticket, 0, 0)
			wantErr, wantCause := entity.ErrSpawnAdmissionUnavailableLab, missing
			if tc.resolve {
				if tc.moving || tc.coreUnknown {
					wantCause = geometry.ErrCapsuleLateralUnprojectionProfileLab
				} else {
					wantErr, wantCause = entity.ErrSpawnCandidateRejectedLab, entity.ErrSpawnCandidateRejectedLab
				}
			}
			wantCandidates := 4
			if tc.adjustUnknown {
				wantErr, wantCause = entity.ErrSpawnAdmissionUnavailableLab, source.adjustmentErr
				wantCandidates = 0
			}
			if !errors.Is(err, wantErr) || !errors.Is(err, wantCause) || source.candidates != wantCandidates || len(frame.Body) != 0 || nextCalls != 0 || sampler.Occupancy() != 0 || o.Summary().PendingBirths != 0 {
				t.Fatal("candidate EAX became final World result", err, source.candidates, nextCalls, o.Summary())
			}
			wantSquared := float32(0)
			if tc.moving {
				wantSquared = 1
			}
			if source.motionSquared != wantSquared {
				t.Fatal("query direction0 replaced body motion", source.motionSquared, wantSquared)
			}
			if source.materialized != tc.materialize {
				t.Fatal("instance frame/prototype materialization skipped")
			}
			if source.adjusted != (tc.adjustLiving && !tc.adjustUnknown) || source.adjustmentCalls != map[bool]int{false: 0, true: 1}[tc.adjustLiving] {
				t.Fatal("unqualified dimensions became applied geometry", source.adjusted, source.adjustmentCalls)
			}
			o.Close()
			if o.Summary().Actors.NPCs != 0 || o.Summary().SamplingCleanupError {
				t.Fatal(o.Summary())
			}
		})
	}
}
