package geometry

import (
	"errors"
	"math"
	"testing"
)

func TestCapsulePointOriginalBoundaryWordsLab(t *testing.T) {
	p := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{0, 0, 1}, Radius: 1, HalfHeight: 1}
	// Offline vectors derived from the closed500B source, not DLL execution.
	for _, v := range []struct {
		point  Vec3
		bits   uint32
		status int32
	}{
		{Vec3{}, 0xbf800000, 1},
		{Vec3{1, 0, 0}, 0, 0},
		{Vec3{math.Nextafter32(1, 0), 0, 0}, 0xb4000000, 1},
		{Vec3{math.Nextafter32(1, 2), 0, 0}, 0x34800000, 0},
		{Vec3{0, 0, 2}, 0, 0},
		{Vec3{0, 0, -2}, 0, 0},
		{Vec3{0, 0, math.Nextafter32(2, 0)}, 0xb4800000, 1},
		{Vec3{0, 0, math.Nextafter32(2, 3)}, 0x35000000, 0},
	} {
		f, err := p.pointInsideValue(v.point)
		status, e := p.PointInsideStatus(v.point)
		if err != nil || e != nil || math.Float32bits(f) != v.bits || status != v.status {
			t.Fatalf("point%v bits%08x status%d: %v %v", v.point, math.Float32bits(f), status, err, e)
		}
	}
}

func TestCapsulePointPreservesRawAxisAndCancellationLab(t *testing.T) {
	p := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{0, 0, 2}, Radius: 1, HalfHeight: 1}
	if v, err := p.PointInsideStatus(Vec3{0, 0, .5}); err != nil || v != 0 {
		t.Fatal("axis normalized instead of source arithmetic", v, err)
	}
	// A=-2^-23 is lost in both rounded terms of V at h=1024. A max/min
	// or distance-to-segment replacement would return inside for this point.
	p.Axis = Vec3{0, 0, 1}
	p.HalfHeight = 1024
	f, err := p.pointInsideValue(Vec3{math.Nextafter32(1, 0), 0, 0})
	if err != nil || math.Float32bits(f) != 0 {
		t.Fatalf("source cancellation changed: %08x %v", math.Float32bits(f), err)
	}
	p.Center = Vec3{10, -20, 30}
	p.HalfHeight = 1
	if v, err := p.PointInsideStatus(Vec3{10, -20, 30}); err != nil || v != 1 {
		t.Fatal("center/frame translation changed", v, err)
	}
	// The leaf accepts finite raw scalars; geometric-validity policy belongs
	// to its caller and must not silently clamp/abs/normalize these inputs.
	p.Radius = -1
	if v, err := p.PointInsideStatus(p.Center); err != nil || v != 1 {
		t.Fatal("unobserved radius clamp introduced", v, err)
	}
}

func TestCapsuleReferencePointIsExactCenterCopyLab(t *testing.T) {
	words := [3]uint32{0x80000000, 0x7fc12345, 0x00000001}
	p := CapsuleGeometryPrimitiveIEEELab{Center: Vec3{math.Float32frombits(words[0]), math.Float32frombits(words[1]), math.Float32frombits(words[2])}, Radius: float32(math.Inf(1))}
	v := p.ReferencePoint()
	if got := ([3]uint32{math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z)}); got != words {
		t.Fatal("center transformed, validated or canonicalized", got)
	}
	// Detached value, not an alias into mutable actor/geometry state.
	v.X = 1
	if math.Float32bits(p.Center.X) != words[0] {
		t.Fatal("getter exposed storage")
	}
}

func TestCapsulePointNonfiniteNeverProducesUsableStatusLab(t *testing.T) {
	base := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{0, 0, 1}, Radius: 1, HalfHeight: 1}
	for _, mutate := range []func(*CapsuleGeometryPrimitiveIEEELab, *Vec3){
		func(p *CapsuleGeometryPrimitiveIEEELab, _ *Vec3) { p.Center.X = float32(math.NaN()) },
		func(p *CapsuleGeometryPrimitiveIEEELab, _ *Vec3) { p.Axis.Z = float32(math.Inf(1)) },
		func(p *CapsuleGeometryPrimitiveIEEELab, _ *Vec3) { p.Radius = math.MaxFloat32 },
		func(p *CapsuleGeometryPrimitiveIEEELab, _ *Vec3) { p.HalfHeight = math.MaxFloat32 },
		func(_ *CapsuleGeometryPrimitiveIEEELab, v *Vec3) { v.X = float32(math.Inf(-1)) },
	} {
		p, point := base, Vec3{}
		mutate(&p, &point)
		if v, err := p.PointInsideStatus(point); !errors.Is(err, ErrCapsulePointIEEENonfiniteLab) || v != 0 {
			t.Fatal("nonfinite input/operation became a physics answer", v, err)
		}
	}
}
