package geometry

import (
	"errors"
	"math"
	"testing"
)

func TestSpawnCapsulePairReductionUsesFinalDoubleAndOriginalThresholdLab(t *testing.T) {
	q := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{Z: 1}, Radius: 1, HalfHeight: 1}
	b := q
	b.Center.X = 3 // Neither reference center is contained.
	threshold := float64(math.Float32frombits(0x4e6e6b28))
	for _, tc := range []struct {
		status int32
		t64    float64
		want   int32
	}{
		{0, math.NaN(), 0}, // Invalid stale contact output must not be read.
		{1, 0, 1},
		{-1, -1, 1}, // No invented positivity requirement or status==1 gate.
		{1, threshold, 0},
		{1, math.Nextafter(threshold, math.Inf(-1)), 0}, // Narrows back to threshold.
		{1, float64(math.Nextafter32(float32(threshold), float32(math.Inf(-1)))), 1},
		{1, 1e11, 0}, // Does not replace marker with a larger contact distance.
	} {
		got, err := ReduceSpawnCapsulePairContactIEEELab(q, b, tc.status, tc.t64)
		if err != nil || got != tc.want {
			t.Fatal(tc, got, err)
		}
	}
	if _, err := ReduceSpawnCapsulePairContactIEEELab(q, b, 1, math.NaN()); !errors.Is(err, ErrCapsulePairReductionIEEENonfiniteLab) {
		t.Fatal("nonfinite final contact became miss", err)
	}
}

func TestSpawnCapsulePairReductionStillChecksBothContainmentsLab(t *testing.T) {
	q := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{Z: 1}, Radius: 1, HalfHeight: 1}
	b := q
	b.Center.X = 1.5
	for _, swapped := range []bool{false, true} {
		a, c := q, b
		if swapped {
			c.Radius = 2
		} else {
			a.Radius = 2
		}
		got, err := ReduceSpawnCapsulePairContactIEEELab(a, c, 0, math.NaN())
		if err != nil || got != 1 {
			t.Fatal("virtual50 miss skipped reference containment", swapped, got, err)
		}
	}
}
