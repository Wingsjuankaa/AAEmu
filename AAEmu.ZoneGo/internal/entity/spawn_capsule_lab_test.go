package entity

import (
	"encoding/json"
	"math"
	"os"
	"testing"

	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/catalog"
	"github.com/Wingsjuankaa/AAEmu/AAEmu.ZoneGo/internal/geometry"
)

func spawnCapsuleTestModels(t *testing.T) *MotionModels {
	t.Helper()
	asset := fixtureAsset(t, "spawn-capsule-motion.zgpack")
	cat, err := catalog.Load(asset.Path, asset.SHA256)
	if err != nil {
		t.Fatal(err)
	}
	content, err := NewContent(cat)
	if err != nil {
		t.Fatal(err)
	}
	models, err := NewMotionModels(content, cat)
	if err != nil {
		t.Fatal(err)
	}
	return models
}

func TestOriginalActorSpawnCapsuleSelectionDoesNotReuseAIOrGroundPolicyLab(t *testing.T) {
	m := spawnCapsuleTestModels(t)
	first, err := m.ActorSpawnCapsuleLab(1)
	if err != nil || first.StanceRowID != 1000 || !first.UsesStance || first.Radius != .7 || first.HalfHeight != .2 || first.CenterOffsetZ != 1.7 || first.Axis != ([3]float32{0, 0, 1}) || first.Primitive != 6 {
		t.Fatal("skip uncapsulated stance2; ignore size_y99 and NPCscale.5", first, err)
	}
	next, err := m.ActorSpawnCapsuleLab(9)
	if err != nil || next.StanceRowID != 999 || !next.UsesStance {
		t.Fatal("original first eligible selection", next, err)
	}
	missing, err := m.ActorSpawnCapsuleLab(8)
	if err != nil || missing.UsesStance || missing.StanceRowID != 0 || math.Float32bits(missing.Radius) != 0x3ecccccd || math.Float32bits(missing.HalfHeight) != 0x3eb33333 || math.Float32bits(missing.CenterOffsetZ) != 0x3f99999a {
		t.Fatal("original no-stance constants", missing, err)
	}
	// These fields exclude a ground agent, but the Native spawn preparation
	// does not read them. They must not become invented spawn restrictions.
	for _, id := range []uint32{3, 4, 5, 6, 7, 13} {
		if _, err := m.ActorSpawnCapsuleLab(id); err != nil {
			t.Fatal(id, err)
		}
	}
	for _, id := range []uint32{2, 10, 12, 14, 15, 16, 999} {
		if _, err := m.ActorSpawnCapsuleLab(id); err == nil {
			t.Fatal("missing/unsupported source silently defaulted", id)
		}
	}
	var absent *MotionModels
	if _, err := absent.ActorSpawnCapsuleLab(1); err == nil {
		t.Fatal("nil source")
	}
}

func TestOriginalAreaSpawnSweepKeepsOriginalLiftAndThresholdLab(t *testing.T) {
	capsule, err := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if err != nil {
		t.Fatal(err)
	}
	q, err := NewOriginalAreaSpawnSweepLab([3]float32{1, 2, 100}, capsule)
	if err != nil || q.Center != ([3]float32{1, 2, 600}) || q.Direction != ([3]float32{0, 0, -500}) || q.EntityMask != 5 || q.PartFlags != 3 {
		t.Fatal("area request uses500 rather than collider height", q, err)
	}
	for _, tc := range []struct {
		distance, z float32
		accept      bool
	}{{0, 100, true}, {-1, 100, true}, {500, 100, true}, {499.5, 100.5, true}, {499, 100, false}, {498, 100, false}, {501, 99, true}} {
		position, accepted, err := q.ApplySourceResult(true, tc.distance)
		if err != nil || accepted != tc.accept || position != ([3]float32{1, 2, tc.z}) {
			t.Fatal("original result branch or an invented distance clamp", tc, position, accepted, err)
		}
	}
	justUnderRiseOne := math.Nextafter32(499, float32(math.Inf(1)))
	if _, ok, err := q.ApplySourceResult(true, justUnderRiseOne); err != nil || !ok {
		t.Fatal("exact float32 step threshold", ok, err)
	}
	if _, _, err := q.ApplySourceResult(false, 0); err == nil {
		t.Fatal("unknown query became Clear")
	}
	for _, value := range []float32{float32(math.NaN()), float32(math.Inf(1))} {
		if _, _, err := q.ApplySourceResult(true, value); err == nil {
			t.Fatal("non-finite result admitted")
		}
	}
	if _, _, err := (OriginalAreaSpawnSweepLab{}).ApplySourceResult(true, 0); err == nil {
		t.Fatal("unprepared query admitted")
	}
	q.Direction[2] = -499
	if _, _, err := q.ApplySourceResult(true, 0); err == nil {
		t.Fatal("changed original sweep admitted")
	}
}

func TestOriginalSpawnOccupancyPhysicalStageKeepsOffsetMaskAndOneMetreLab(t *testing.T) {
	shape, err := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, read := range []int32{0, 1, -1, 7} {
		q, err := NewOriginalSpawnOccupancyQueryLab([3]float32{1, 2, 100}, shape, read)
		mask := uint32(8)
		if read == 0 {
			mask = 13
		}
		if err != nil || q.Center != ([3]float32{1, 2, float32(100 + shape.CenterOffsetZ)}) || q.Direction != ([3]float32{}) || q.EntityMask != mask || q.PartFlags != 3 {
			t.Fatal("occupancy uses helper offset and its own zero sweep/mask", q, err)
		}
		for _, value := range []float32{0, math.Float32frombits(0x80000000), -1, math.SmallestNonzeroFloat32, .25, 500} {
			position, err := q.ApplyPhysicalResult(true, value)
			z := float32(100)
			if value > 0 {
				z = 101
			}
			if err != nil || position != ([3]float32{1, 2, z}) {
				t.Fatal("positive result adds exactly one, not penetration distance", read, value, position, err)
			}
		}
		if _, err := q.ApplyPhysicalResult(false, 0); err == nil {
			t.Fatal("unknown occupancy physics became a known result")
		}
		for _, value := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
			if _, err := q.ApplyPhysicalResult(true, value); err == nil {
				t.Fatal("nonfinite occupancy result", value)
			}
		}
		q.Direction[2] = -500
		if _, err := q.ApplyPhysicalResult(true, 0); err == nil {
			t.Fatal("area sweep substituted for occupancy")
		}
	}
	shape.CenterOffsetZ = float32(math.Inf(1))
	if _, err := NewOriginalSpawnOccupancyQueryLab([3]float32{1, 2, 100}, shape, 1); err == nil {
		t.Fatal("nonfinite collider offset")
	}
	if _, err := (OriginalSpawnOccupancyQueryLab{}).ApplyPhysicalResult(true, 0); err == nil {
		t.Fatal("unprepared physical query")
	}
}

func TestOriginalActorSpawnCapsuleRetailSourceLab(t *testing.T) {
	basePath, motionPath := os.Getenv("ZONEGO_GUARD_CATALOG"), os.Getenv("ZONEGO_MOVEMENT_CATALOG")
	if basePath == "" || motionPath == "" {
		t.Skip("explicit original source catalogs required")
	}
	base, err := catalog.Load(basePath, "3eec314ea7ada8265fc44b37a0c2d7e662b7ff28cd8857195174305bb00147b7")
	if err != nil {
		t.Fatal(err)
	}
	content, err := NewContent(base)
	if err != nil {
		t.Fatal(err)
	}
	source, err := catalog.Load(motionPath, "ad8e9c4483a7817c51452b6e4b5a83a91451aa4a42845cc66de61418b5f61d61")
	if err != nil {
		t.Fatal(err)
	}
	m, err := NewMotionModels(content, source)
	if err != nil {
		t.Fatal(err)
	}
	shape, err := m.ActorSpawnCapsuleLab(7648)
	if err != nil || shape.ModelID != 219 || shape.ActorModelID != 77 || shape.StanceRowID != 1626 || !shape.UsesStance || shape.Radius != 1.5 || shape.HalfHeight != .1 || shape.CenterOffsetZ != 2.8 {
		t.Fatal("original bear source capsule", shape, err)
	}
	ground, err := m.Ground(7648, .6, 1)
	if err != nil || ground.Radius == shape.Radius {
		t.Fatal("ground scaled policy must remain distinct", ground, shape, err)
	}
	if path := os.Getenv("ZONEGO_SPAWN_CAPSULE_RESULT"); path != "" {
		body, err := json.Marshal(map[string]any{"capsule": shape, "source_only": true, "physics_query_executed": false, "spawn_position_changed": false})
		if err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, body, 0600); err != nil {
			t.Fatal(err)
		}
	}
}

func TestOriginalAreaSweepPreparedGeometryRoundTripLab(t *testing.T) {
	shape, err := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if err != nil {
		t.Fatal(err)
	}
	q, err := NewOriginalAreaSpawnSweepLab([3]float32{1, 2, 100}, shape)
	if err != nil {
		t.Fatal(err)
	}
	// A complete synthetic source set of ONE triangle, not a retail World.
	// This checks the existing original request/consumer with the prepared
	// geometry leaf, retained double travel and native final f32 conversion.
	for _, tc := range []struct {
		plane          float32
		contact, admit bool
		z              float32
	}{
		{102, true, false, 100}, {100, true, true, 100.899994}, {99, false, true, 100}, {100.1, true, false, 100},
	} {
		pair, err := geometry.PrepareOriginalAreaCapsuleTrianglePairIEEELab(geometry.AreaCapsuleTrianglePairIEEEInput{
			SweepCenter: geometry.Vec3{X: q.Center[0], Y: q.Center[1], Z: q.Center[2]}, Radius: shape.Radius, HalfHeight: shape.HalfHeight,
			MeshFrame:     geometry.PhysicalFrameIEEE{Position: geometry.Vec3{X: 1, Y: 2, Z: tc.plane}, Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1},
			LocalVertices: [3]geometry.Vec3{{X: -10, Y: -10}, {X: 10, Y: -10}, {Y: 10}}, LocalNormal: geometry.Vec3{Z: 1}})
		if err != nil {
			t.Fatal(err)
		}
		leaf, hit, err := geometry.UnprojectCapsuleTriangleParallelIEEELab(pair.Leaf)
		if err != nil || hit != tc.contact {
			t.Fatal(tc, leaf, hit, err)
		}
		retained := float64(pair.CastLength)
		if hit {
			var selected bool
			retained, selected, err = geometry.ReduceCapsuleSweepContactIEEELab(leaf, pair.CastDirection, pair.CastLength, retained)
			if err != nil || !selected {
				t.Fatal(tc, retained, selected, err)
			}
		}
		distance := float32(0)
		if retained < float64(pair.CastLength) {
			distance = float32(retained)
		}
		position, admit, err := q.ApplySourceResult(true, distance)
		if err != nil || admit != tc.admit || position != ([3]float32{1, 2, tc.z}) {
			t.Fatal(tc, position, admit, err, distance, leaf)
		}
	}
}
