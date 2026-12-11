package entity

import (
	"math"
	"testing"
)

func TestOriginalSpawnSpatialRadiusPreservesLiteralRoundingLab(t *testing.T) {
	shape, err := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		h, offset, radius float32
		bits              uint32
	}{
		{.1, 2.8, 1.5, 0x40000000},
		{.35, 1.2, .4, 0x3ff9999a},
		{0, 0, .01, 0x3dcccccd},
		{0, -1, .4, 0x3dccccce},
		{0, 1e10, 1, 0x3dcccccd},
		{0, 33554436, 1, 0x40800000},
		{0, 33554432, 1, 0x3f800000},
	} {
		shape.HalfHeight, shape.CenterOffsetZ, shape.Radius = tc.h, tc.offset, tc.radius
		q, err := NewOriginalSpawnOccupancySpatialQueryLab([3]float32{1, 2, 3}, shape)
		if err != nil || math.Float32bits(q.Radius()) != tc.bits || q.Candidate() != ([3]float32{1, 2, 3}) || q.Bank() != 1 {
			t.Fatal("literal source radius/center/bank", tc, q, err)
		}
	}
	// Finite cancellation is observable: min/max would give2 for these cases,
	// but the original stores produce0.1,4 and1. Do not simplify the expression.
}

func TestOriginalSpawnSpatialSphereUsesCachedXYZStrictFloat32Lab(t *testing.T) {
	shape, err := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if err != nil {
		t.Fatal(err)
	}
	q, err := NewOriginalSpawnOccupancySpatialQueryLab([3]float32{}, shape)
	if err != nil || q.Radius() != 2 {
		t.Fatal(q, err)
	}
	for _, tc := range []struct {
		position [3]float32
		inside   bool
	}{
		{[3]float32{}, true}, {[3]float32{1, 1, 1}, true},
		{[3]float32{0, 0, 1.99}, true}, {[3]float32{0, 0, 2}, false},
		{[3]float32{0, 0, 2.5}, false}, {[3]float32{2, 0, 0}, false},
		{[3]float32{math.Nextafter32(2, 0), .0006, 0}, false},
	} {
		inside, err := q.ContainsCachedPosition(tc.position)
		if err != nil || inside != tc.inside {
			t.Fatal("cached3D strict sphere", tc, inside, err)
		}
	}
	x, y := float64(math.Nextafter32(2, 0)), float64(float32(.0006))
	if x*x+y*y >= 4 {
		t.Fatal("rounding negative vector no longer distinguishes double distance")
	}
	for _, v := range []float32{float32(math.NaN()), float32(math.Inf(1)), float32(math.Inf(-1))} {
		if _, err := q.ContainsCachedPosition([3]float32{0, 0, v}); err == nil {
			t.Fatal("unqualified cached position", v)
		}
	}
	if _, err := (OriginalSpawnOccupancySpatialQueryLab{}).ContainsCachedPosition([3]float32{}); err == nil {
		t.Fatal("unprepared query")
	}
}

func TestOriginalSpawnSpatialCellBoundsKeepExplicitFrameAndGridLab(t *testing.T) {
	shape, err := spawnCapsuleTestModels(t).ActorSpawnCapsuleLab(1)
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		position [3]float32
		nx, ny   int32
		want     OriginalSpawnSpatialCellRangeLab
	}{
		{[3]float32{64, 128, 10}, 4, 4, OriginalSpawnSpatialCellRangeLab{0, 1, 1, 2}},
		{[3]float32{}, 4, 4, OriginalSpawnSpatialCellRangeLab{}},
		{[3]float32{-100, -200, 0}, 4, 4, OriginalSpawnSpatialCellRangeLab{}},
		{[3]float32{4000, 5000, 0}, 4, 7, OriginalSpawnSpatialCellRangeLab{3, 3, 6, 6}},
	} {
		q, err := NewOriginalSpawnOccupancySpatialQueryLab(tc.position, shape)
		if err != nil {
			t.Fatal(err)
		}
		bounds, err := q.CellRange(1.0/64, tc.nx, tc.ny)
		if err != nil || bounds != tc.want {
			t.Fatal("inclusive source cell bounds", tc, bounds, err)
		}
	}
	q, _ := NewOriginalSpawnOccupancySpatialQueryLab([3]float32{}, shape)
	for _, inv := range []float32{0, -1, float32(math.Inf(1)), float32(math.NaN())} {
		if _, err := q.CellRange(inv, 4, 4); err == nil {
			t.Fatal("invalid grid scale")
		}
	}
	if _, err := q.CellRange(1, 0, 4); err == nil {
		t.Fatal("zero grid dimension")
	}
	large, err := NewOriginalSpawnOccupancySpatialQueryLab([3]float32{math.MaxFloat32, 0, 0}, shape)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := large.CellRange(1, 4, 4); err == nil {
		t.Fatal("unqualified signed32 cell conversion")
	}
	if _, err := large.ContainsCachedPosition([3]float32{-math.MaxFloat32, 0, 0}); err == nil {
		t.Fatal("overflow became a usable negative")
	}
	shape.HalfHeight, shape.CenterOffsetZ, shape.Radius = math.MaxFloat32, math.MaxFloat32, math.MaxFloat32
	if _, err := NewOriginalSpawnOccupancySpatialQueryLab([3]float32{}, shape); err == nil {
		t.Fatal("overflow radius preparation")
	}
}
