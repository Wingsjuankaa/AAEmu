package geometry

import (
	"math"
	"testing"
)

func TestCapsuleSweepOriginalTravelReductionLab(t *testing.T) {
	contact := CapsuleTriangleParallelIEEEResult{T: 2.5, Normal: Vec3{0, 0, -1}}
	dir := Vec3{0, 0, -1}
	travel, selected, err := ReduceCapsuleSweepContactIEEELab(contact, dir, 500, 1e10)
	if err != nil || !selected || travel != 497.5 {
		t.Fatal("travel is length minus unprojection", travel, selected, err)
	}
	if got, selected, err := ReduceCapsuleSweepContactIEEELab(contact, dir, 500, travel); err != nil || selected || got != travel {
		t.Fatal("strict retained tie", got, selected, err)
	}
	contact.T = 2
	if got, selected, err := ReduceCapsuleSweepContactIEEELab(contact, dir, 500, travel); err != nil || selected || got != travel {
		t.Fatal("farther contact cannot replace nearer", got, selected, err)
	}
	contact.T = 3
	if got, selected, err := ReduceCapsuleSweepContactIEEELab(contact, dir, 500, travel); err != nil || !selected || got != 497 {
		t.Fatal("larger unprojection is earlier cast contact", got, selected, err)
	}
	contact.T = 500
	if got, selected, err := ReduceCapsuleSweepContactIEEELab(contact, dir, 500, 1e10); err != nil || !selected || got != 0 {
		t.Fatal("known zero travel contact retained", got, selected, err)
	}
	for _, change := range []func(*CapsuleTriangleParallelIEEEResult){
		func(r *CapsuleTriangleParallelIEEEResult) { r.Normal.Z = 1 },
		func(r *CapsuleTriangleParallelIEEEResult) { r.Normal.Z = 0 },
		func(r *CapsuleTriangleParallelIEEEResult) { r.T = math.Nextafter(500, math.Inf(1)) },
	} {
		contact = CapsuleTriangleParallelIEEEResult{T: 2.5, Normal: Vec3{0, 0, -1}}
		change(&contact)
		if got, selected, err := ReduceCapsuleSweepContactIEEELab(contact, dir, 500, 1e10); err != nil || selected || got != 1e10 {
			t.Fatal("discard preserves retained state, not Clear", got, selected, err)
		}
	}
}

func TestCapsuleSweepOriginalLeafToTravelLab(t *testing.T) {
	in := capsuleTriangleFixture()
	in.Direction.Z = 1
	contact, hit, err := UnprojectCapsuleTriangleParallelIEEELab(in)
	if err != nil || !hit {
		t.Fatal(contact, hit, err)
	}
	travel, selected, err := ReduceCapsuleSweepContactIEEELab(contact, Vec3{0, 0, -1}, 500, 1e10)
	if err != nil || !selected || travel != 497.5 || float32(500-travel) != 2.5 {
		t.Fatal(contact, travel, selected, err)
	}
	// The existing area consumer rejects a rise>=1. Boundary unprojection1
	// produces travel499, while the preceding double represents a later hit.
	for _, tc := range []struct {
		t    float64
		want float64
	}{{1, 499}, {.5, 499.5}, {0, 500}} {
		contact.T = tc.t
		got, selected, err := ReduceCapsuleSweepContactIEEELab(contact, Vec3{0, 0, -1}, 500, 1e10)
		if err != nil || !selected || got != tc.want {
			t.Fatal(tc, got, selected, err)
		}
	}
	contact.T = 1 - math.Ldexp(1, -18)
	travel, selected, err = ReduceCapsuleSweepContactIEEELab(contact, Vec3{0, 0, -1}, 500, 1e10)
	if err != nil || !selected || float32(500-float32(travel)) != 1 || !(contact.T < 1) {
		t.Fatal("PWI rounds travel before the area threshold", travel, selected, err)
	}
}
