package geometry

import (
	"errors"
	"math"
	"testing"
)

func TestCapsulePairRelativeMotionUsesBothFramesAndOriginalOrderLab(t *testing.T) {
	// Binary-exact arithmetic from35152e0b..35152f64: angularA=(-13,0,6.5),
	// angularB=(11,7.5,-1), relative=(-20,-14.5,12.5), squared=766.5.
	a := CapsulePairMotionFrameLab{Linear34: Vec3{X: 1, Y: -2, Z: 3}, Angular40: Vec3{X: 2, Y: -1, Z: 4}, Center4c: Vec3{X: .5, Y: -1, Z: 2}}
	b := CapsulePairMotionFrameLab{Linear34: Vec3{X: -3, Y: 5, Z: -2}, Angular40: Vec3{X: -2, Y: 3, Z: .5}, Center4c: Vec3{X: 2, Z: -1}}
	v, r2, err := CapsulePairRelativeMotionIEEELab(Vec3{X: 1, Y: 2, Z: 3}, a, b)
	if err != nil || v != (Vec3{X: -20, Y: -14.5, Z: 12.5}) || r2 != 766.5 {
		t.Fatal(v, r2, err)
	}
	// ADDSS loses the unit before SUBSS cancels2^24. Combining differences
	// before addition would produce1 and change static/directed selection.
	a = CapsulePairMotionFrameLab{Linear34: Vec3{X: 1}, Angular40: Vec3{Z: 1}}
	b = CapsulePairMotionFrameLab{Linear34: Vec3{X: 16777216}}
	v, r2, err = CapsulePairRelativeMotionIEEELab(Vec3{Y: -16777216}, a, b)
	if err != nil || v != (Vec3{}) || math.Float32bits(r2) != 0 {
		t.Fatal("f32 cancellation order changed", v, r2, err)
	}
	v, r2, err = CapsulePairRelativeMotionIEEELab(Vec3{}, CapsulePairMotionFrameLab{Linear34: Vec3{X: 4096, Y: 1, Z: 1}}, CapsulePairMotionFrameLab{})
	if err != nil || v != (Vec3{X: 4096, Y: 1, Z: 1}) || math.Float32bits(r2) != 0x4b800000 {
		t.Fatal("squared motion reassociated from Y-X-Z", v, r2, err)
	}
}

func TestCapsulePairMotionFirstCandidateCannotUseCentroidLab(t *testing.T) {
	a := CapsulePairMotionFrameLab{Linear34: Vec3{Z: 1}, Angular40: Vec3{Y: 1}}
	first, firstSquared, err := CapsulePairRelativeMotionIEEELab(Vec3{X: 1, Z: -1}, a, CapsulePairMotionFrameLab{})
	if err != nil || first != (Vec3{X: -1}) || firstSquared != 1 {
		t.Fatal(first, firstSquared, err)
	}
	mean, meanSquared, err := CapsulePairRelativeMotionIEEELab(Vec3{X: 1}, a, CapsulePairMotionFrameLab{})
	if err != nil || mean != (Vec3{}) || meanSquared != 0 {
		t.Fatal(mean, meanSquared, err)
	}
	// The static query has no direction input here. Both calculations above
	// are possible with that same direction0 and different point choices.
}

func TestCapsulePairMotionRejectsNonfiniteExecutedArithmeticLab(t *testing.T) {
	for _, tc := range []struct {
		point Vec3
		a, b  CapsulePairMotionFrameLab
	}{
		{point: Vec3{X: float32(math.NaN())}},
		{a: CapsulePairMotionFrameLab{Linear34: Vec3{Y: float32(math.Inf(1))}}},
		{point: Vec3{X: math.MaxFloat32}, a: CapsulePairMotionFrameLab{Center4c: Vec3{X: -math.MaxFloat32}}},
		{a: CapsulePairMotionFrameLab{Linear34: Vec3{X: math.MaxFloat32}}},
	} {
		v, r2, err := CapsulePairRelativeMotionIEEELab(tc.point, tc.a, tc.b)
		if !errors.Is(err, ErrCapsulePairMotionIEEENonfiniteLab) || v != (Vec3{}) || r2 != 0 {
			t.Fatal("invalid motion yielded usable static state", v, r2, err)
		}
	}
}
