package geometry

import (
	"math"
	"testing"
)

func skillContactFixtureLab() SkillRayGatesIEEEInputLab {
	return SkillRayGatesIEEEInputLab{RayFlags: 0x2048f, CurrentPartFlagsKnown: true, CurrentPartFlags: 0x18fff,
		NativeContactDistance64: 4, RetainedContactDistance32: InitialSkillRayRetainedDistanceIEEELab(),
		NativeContactNormal: Vec3{X: 1}, NativeTransformedRayDirection: Vec3{X: -1}}
}

func TestSkillRayContactOriginalOpaqueSurfaceBranchLab(t *testing.T) {
	if math.Float32bits(InitialSkillRayRetainedDistanceIEEELab()) != 0x501502f9 {
		t.Fatal("initial slot is not original1e10")
	}
	// All possible low nibbles, high bits and relevant part-flag combinations.
	// 2048f's low15 cannot take351abe0c's pierceable branch;1000 is clear.
	for _, high := range []uint32{0, 0x200, 0x400, 0xfffffff0} {
		for low := uint32(0); low < 16; low++ {
			for _, part := range []uint32{2, 0x18fff, 0xffffffff, 0x8002} {
				in := skillContactFixtureLab()
				in.CurrentPartFlags = part
				out, err := ReduceSkillRayContactIEEELab(in, FreshSurfaceFlagsLab{NativeID: 115, PhysicsFlagsKnown: true, PhysicsFlags: high | low})
				if err != nil || !out.Accepted || !out.Opaque || out.SurfacePierceability != uint8(low) || out.RetainedDistance32 != 4 {
					t.Fatal(in, out, err)
				}
			}
		}
	}
}

func TestSkillRayContactRoundsRetainedSlotBeforeNextContactLab(t *testing.T) {
	in := skillContactFixtureLab()
	surface := FreshSurfaceFlagsLab{NativeID: 115, PhysicsFlagsKnown: true, PhysicsFlags: 3}
	in.NativeContactDistance64 = 1 + math.Ldexp(1, -25)
	first, err := ReduceSkillRayContactIEEELab(in, surface)
	if err != nil || !first.Accepted || math.Float32bits(first.RetainedDistance32) != 0x3f800000 {
		t.Fatal(first, err)
	}
	in.RetainedContactDistance32 = first.RetainedDistance32
	in.NativeContactDistance64 = 1 + math.Ldexp(1, -26) //smaller f64, but greater than retained1: reject.
	second, err := ReduceSkillRayContactIEEELab(in, surface)
	if err != nil || second != (SkillRayContactSelectionLab{}) {
		t.Fatal("f64 minimum replaced native f32-slot semantics", second, err)
	}
	in.NativeContactDistance64 = 1
	if out, err := ReduceSkillRayContactIEEELab(in, surface); err != nil || out.Accepted {
		t.Fatal("retained equality accepted", out, err)
	}
	in.NativeContactDistance64 = 1 - math.Ldexp(1, -25)
	if out, err := ReduceSkillRayContactIEEELab(in, surface); err != nil || !out.Accepted {
		t.Fatal(out, err)
	}
}

func TestSkillRayContactEarlyRejectionsAndUnknownNeverPublishLab(t *testing.T) {
	unknown := FreshSurfaceFlagsLab{NativeID: 115}
	for _, change := range []func(*SkillRayGatesIEEEInputLab){
		func(i *SkillRayGatesIEEEInputLab) { i.CurrentPartFlags = 0 },
		func(i *SkillRayGatesIEEEInputLab) { i.NativeContactDistance64 = float64(i.RetainedContactDistance32) },
		func(i *SkillRayGatesIEEEInputLab) { i.NativeContactNormal.X = -1 },
	} {
		in := skillContactFixtureLab()
		change(&in)
		if out, err := ReduceSkillRayContactIEEELab(in, unknown); err != nil || out != (SkillRayContactSelectionLab{}) {
			t.Fatal("early gate read unknown material", out, err)
		}
	}
	if out, err := ReduceSkillRayContactIEEELab(skillContactFixtureLab(), unknown); err == nil || out != (SkillRayContactSelectionLab{}) {
		t.Fatal("unknown surface became opaque", out, err)
	}
	for _, change := range []func(*SkillRayGatesIEEEInputLab){func(i *SkillRayGatesIEEEInputLab) { i.RayFlags |= 0x1000 }, func(i *SkillRayGatesIEEEInputLab) { i.CurrentPartFlagsKnown = false }, func(i *SkillRayGatesIEEEInputLab) { i.NativeContactDistance64 = math.NaN() }} {
		in := skillContactFixtureLab()
		change(&in)
		if out, err := ReduceSkillRayContactIEEELab(in, FreshSurfaceFlagsLab{NativeID: 115, PhysicsFlagsKnown: true}); err == nil || out != (SkillRayContactSelectionLab{}) {
			t.Fatal(out, err)
		}
	}
}
