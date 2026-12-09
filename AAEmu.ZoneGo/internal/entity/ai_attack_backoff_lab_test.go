package entity

import (
	"errors"
	"math"
	"testing"
)

func TestOriginalAIUnitDistanceUsesGeometryWithoutClampingOverlapLab(t *testing.T) {
	a := AIAimSphereLab{Center: [3]float32{0, 0, 1}, Radius: .5}
	b := AIAimSphereLab{Center: [3]float32{1, 0, 1}, Radius: .75}
	d, e := OriginalAIUnitDistanceLab([3]float32{}, [3]float32{1, 0, 0}, a, b)
	if e != nil || d != -.25 {
		t.Fatal("overlap must remain negative", d, e)
	}
	// Offset model geometry may be farther apart than root transforms. The
	// original server returns the smaller root distance in this case.
	b.Center[0] = 10
	d, e = OriginalAIUnitDistanceLab([3]float32{}, [3]float32{3, 4, 0}, a, b)
	if e != nil || d != 5 {
		t.Fatal("root minimum", d, e)
	}
	for _, bad := range []float32{float32(math.NaN()), float32(math.Inf(1)), math.MaxFloat32} {
		if _, e = OriginalAIUnitDistanceLab([3]float32{bad, 0, 0}, [3]float32{}, a, b); e == nil {
			t.Fatal("invalid/overflow root accepted", bad)
		}
	}
	if _, e = OriginalAIUnitDistanceLab([3]float32{}, [3]float32{}, AIAimSphereLab{Radius: -1}, b); e == nil {
		t.Fatal("invalid geometry accepted")
	}
}

func TestOriginalBackoffClockStrictHalfSecondAndPathAdmissionOriginLab(t *testing.T) {
	c := OriginalAttackBackoffClockLab{StartedMicros: 9_000_000}
	for _, v := range []struct {
		delta int64
		want  bool
	}{{0, false}, {499999, false}, {500000, false}, {500001, true}} {
		got, e := c.ExpiredLab(c.StartedMicros + v.delta)
		if e != nil || got != v.want {
			t.Fatal(v, got, e)
		}
	}
	if _, e := c.ExpiredLab(c.StartedMicros - 1); e == nil {
		t.Fatal("backward time")
	}
	if _, e := (OriginalAttackBackoffClockLab{StartedMicros: -1}).ExpiredLab(0); e == nil {
		t.Fatal("negative origin")
	}
}

func TestOriginalBackoffReferenceUsesTargetAndTwicePassRadiusLab(t *testing.T) {
	// root separation1, qualified surface gap-.25, min gap.5 and pass
	// radius.25 -> step2.25 from TARGET away from caster. Ground retains
	// target Z; this is not a root separation/radius-only estimate.
	p, e := OriginalAttackBackoffReferenceLab([3]float32{0, 0, 3}, [3]float32{1, 0, 3}, -.25, .25)
	if e != nil || p != ([3]float32{-1.25, 0, 3}) {
		t.Fatal(p, e)
	}
	// Zero horizontal direction follows source NormalizeSafe fallback+X.
	p, e = OriginalAttackBackoffReferenceLab([3]float32{2, 3, 8}, [3]float32{2, 3, 8}, -.5, .25)
	if e != nil || p != ([3]float32{3.5, 3, 8}) {
		t.Fatal("fallback", p, e)
	}
	for _, v := range []float32{-1, float32(math.NaN()), float32(math.Inf(1))} {
		if _, e = OriginalAttackBackoffReferenceLab([3]float32{}, [3]float32{1, 0, 0}, 0, v); e == nil {
			t.Fatal("invalid pass radius", v)
		}
	}
	if _, e = OriginalAttackBackoffReferenceLab([3]float32{}, [3]float32{math.MaxFloat32, 0, 0}, 0, 1); e == nil {
		t.Fatal("overflow candidate")
	}
}

func TestOriginalBackoffAnchorLimitUsesFull3DAndStrictComparisonLab(t *testing.T) {
	// Ground direction ignores Z, but the ORIGINAL pre-path anchor limit does
	// not. Equality proceeds; one f32 ULP higher finishes before any route.
	p, e := OriginalAttackBackoffReferenceLab([3]float32{}, [3]float32{0, 0, 1}, 0, .25)
	if e != nil || p != ([3]float32{1, 0, 1}) {
		t.Fatal("anchor equality", p, e)
	}
	p, e = OriginalAttackBackoffReferenceLab([3]float32{}, [3]float32{0, 0, math.Nextafter32(1, 2)}, 0, .25)
	if !errors.Is(e, ErrOriginalBackoffAnchorSeparatedLab) || p != ([3]float32{}) {
		t.Fatal("anchor strict 3D limit", p, e)
	}
}
