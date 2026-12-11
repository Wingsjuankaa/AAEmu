package geometry

import (
	"math"
	"testing"
)

func TestAreaSweepWorldRestoresPointAfterPairLab(t *testing.T) {
	// Preserve f64 origin until after addition. Premature f32 conversion loses
	// the half unit here and rounds the final point to a different integer.
	got, err := RestoreAreaSweepPairWorldResultIEEELab(true, 497, Vec3{1, -2, 3}, [3]float64{16777216.5, 100, 200})
	if err != nil || !got.HasContact || got.Travel64 != 497 || got.Point != (Vec3{16777218, 98, 203}) {
		t.Fatal(got, err)
	}
	if premature := float32(float32(16777216.5) + float32(1)); premature == got.Point.X {
		t.Fatal("reassociated restoration")
	}
	poison := math.NaN()
	missing, err := RestoreAreaSweepPairWorldResultIEEELab(false, poison, Vec3{float32(poison), 0, 0}, [3]float64{poison, poison, poison})
	if err != nil || missing != (AreaSweepPairWorldResultIEEELab{}) {
		t.Fatal("count0 consumed invalid contact", missing, err)
	}
	if _, err := RestoreAreaSweepPairWorldResultIEEELab(true, 500, Vec3{}, [3]float64{}); err == nil {
		t.Fatal("pair T0 tie incorrectly became a contact")
	}
	if _, err := RestoreAreaSweepPairWorldResultIEEELab(true, 1, Vec3{math.MaxFloat32, 0, 0}, [3]float64{math.MaxFloat64, 0, 0}); err == nil {
		t.Fatal("overflow became a known point")
	}
}

func TestAreaSweepWorldMinimumKeepsDoubleAndWinningPointLab(t *testing.T) {
	seed := Vec3{8, 9, 10}
	s, err := InitialAreaSweepWorldRetainedIEEELab(seed)
	if err != nil {
		t.Fatal(err)
	}
	first := AreaSweepPairWorldResultIEEELab{HasContact: true, Travel64: 100, Point: Vec3{1, 2, 3}}
	s, selected, err := ReduceAreaSweepWorldPairIEEELab(s, first)
	if err != nil || !selected || s.Distance64 != 100 || s.Point != first.Point {
		t.Fatal(s, selected, err)
	}
	tie := first
	tie.Point = Vec3{4, 5, 6}
	if next, selected, err := ReduceAreaSweepWorldPairIEEELab(s, tie); err != nil || selected || next != s {
		t.Fatal("tie replaced prior point", next, selected, err)
	}
	closer := tie
	closer.Travel64 = math.Nextafter(100, 0)
	if float32(closer.Travel64) != float32(first.Travel64) {
		t.Fatal("test no longer distinguishes f64 from early f32")
	}
	next, selected, err := ReduceAreaSweepWorldPairIEEELab(s, closer)
	if err != nil || !selected || next.Distance64 != closer.Travel64 || next.Point != closer.Point {
		t.Fatal("rounded between pairs", next, selected, err)
	}
	if scalar, err := AreaSweepWorldDistanceIEEELab(next); err != nil || scalar != 100 {
		t.Fatal(scalar, err)
	}
	poison := AreaSweepPairWorldResultIEEELab{Travel64: math.NaN(), Point: Vec3{float32(math.NaN()), 0, 0}}
	if kept, selected, err := ReduceAreaSweepWorldPairIEEELab(next, poison); err != nil || selected || kept != next {
		t.Fatal("count0 changed retained state", kept, selected, err)
	}
}

func TestAreaSweepWorldZeroAndMissingHaveDifferentStateLab(t *testing.T) {
	empty, err := InitialAreaSweepWorldRetainedIEEELab(Vec3{1, 2, 3})
	if err != nil {
		t.Fatal(err)
	}
	zero := AreaSweepPairWorldResultIEEELab{HasContact: true, Travel64: 0, Point: Vec3{4, 5, 6}}
	hit, selected, err := ReduceAreaSweepWorldPairIEEELab(empty, zero)
	if err != nil || !selected || !hit.HasContact || hit.Point != zero.Point {
		t.Fatal(hit, selected, err)
	}
	a, ea := AreaSweepWorldDistanceIEEELab(empty)
	b, eb := AreaSweepWorldDistanceIEEELab(hit)
	if ea != nil || eb != nil || a != 0 || b != 0 || empty.HasContact || !hit.HasContact {
		t.Fatal(empty, hit, a, b, ea, eb)
	}
	bad := zero
	bad.Travel64 = math.NaN()
	if kept, selected, err := ReduceAreaSweepWorldPairIEEELab(hit, bad); err == nil || selected || kept != hit {
		t.Fatal("invalid pair partially mutated winner", kept, selected, err)
	}
}
