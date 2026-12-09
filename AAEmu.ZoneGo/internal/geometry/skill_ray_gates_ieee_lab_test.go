package geometry

import (
	"errors"
	"math"
	"testing"
)

func TestRayPartMasksOriginalBranchesLab(t *testing.T) {
	for _, tc := range []struct {
		flags, all, any uint32
	}{
		{0, 0x8000, 0xfdff}, {0x40, 0x8001, 0xfdff},
		{0x400, 0, 0x8000}, {0x440, 0, 0x8001},
		{0x2000f, 2, 0xfdff}, {0x2048f, 0, 2},
		{0x30040, 3, 0xfdff}, {0x30440, 0, 3},
		{0xffffffff, 0, 0xffff},
	} {
		if got := DecodeRayPartMasksLab(tc.flags); got != (RayPartMasksLab{tc.all, tc.any}) {
			t.Fatalf("flags=%x got=%+v", tc.flags, got)
		}
	}
	// All low words, including high word noise: both original AI queries
	// require part bit2 even though their all/any construction differs.
	for flags := uint32(0); flags <= 0xffff; flags++ {
		for _, high := range []uint32{0, 0xffff0000} {
			for _, ray := range []uint32{0x2000f, 0x2048f} {
				if got := DecodeRayPartMasksLab(ray).Matches(flags | high); got != (flags&2 != 0) {
					t.Fatalf("ray=%x part=%x got=%v", ray, flags|high, got)
				}
			}
		}
	}
	// Bit400 changes ALL to ANY. With selected bits1+2, either alone then
	// passes; without bit400 neither alone passes.
	for _, part := range []uint32{1, 2} {
		if DecodeRayPartMasksLab(0x30000).Matches(part) || !DecodeRayPartMasksLab(0x30400).Matches(part) {
			t.Fatal("all/any distinction lost", part)
		}
	}
}

func skillRayGatesTestInput() SkillRayGatesIEEEInputLab {
	return SkillRayGatesIEEEInputLab{RayFlags: 0x2048f, CurrentPartFlagsKnown: true, CurrentPartFlags: 2,
		NativeContactDistance64: 1, RetainedContactDistance32: 2,
		NativeContactNormal: Vec3{X: -1}, NativeTransformedRayDirection: Vec3{X: 1}}
}

func TestSkillRayGatesFacingAndDistanceLab(t *testing.T) {
	for _, tc := range []struct {
		normal float32
		pass   bool
	}{{-1, true}, {0, true}, {math.Float32frombits(0x80000000), true}, {1, false}} {
		in := skillRayGatesTestInput()
		in.NativeContactNormal.X = tc.normal
		got, err := EvaluateSkillRayGatesIEEELab(in)
		if err != nil || !got.PartSelected || !got.ContactCloser || got.PassesPartAndFacing != tc.pass {
			t.Fatal(tc, got, err)
		}
	}
	for _, tc := range []struct {
		distance float64
		closer   bool
	}{{2, false}, {math.Nextafter(2, math.Inf(-1)), true}, {math.Nextafter(2, math.Inf(1)), false}, {-1, true}} {
		in := skillRayGatesTestInput()
		in.NativeContactDistance64 = tc.distance
		got, err := EvaluateSkillRayGatesIEEELab(in)
		if err != nil || got.ContactCloser != tc.closer || got.PassesPartAndFacing != tc.closer {
			t.Fatal(tc, got, err)
		}
	}
}

func TestSkillRayGatesFloat32ReductionLab(t *testing.T) {
	in := skillRayGatesTestInput()
	in.NativeTransformedRayDirection = Vec3{1, 1, 1}
	in.NativeContactNormal = Vec3{1, 16777216, -16777216}
	got, err := EvaluateSkillRayGatesIEEELab(in)
	// Y+X rounds away1, then Z cancels. X+(Y+Z) would give1 and reject.
	if err != nil || math.Float32bits(got.FacingDot32) != 0 || !got.PassesPartAndFacing {
		t.Fatal("ordered f32 dot", got, err)
	}
	in.NativeTransformedRayDirection = Vec3{1, math.Float32frombits(0x3f800001), 0}
	in.NativeContactNormal = Vec3{-1, math.Float32frombits(0x3f7ffffe), 0}
	got, err = EvaluateSkillRayGatesIEEELab(in)
	// The rounded Y product is1. Fusing Y's multiply with X's addition
	// would retain a negative residue; raw zero verifies the f32 barrier.
	if err != nil || math.Float32bits(got.FacingDot32) != 0 || !got.PassesPartAndFacing {
		t.Fatal("multiply/add barrier", got, err)
	}
}

func TestSkillRayGatesRejectUnknownAndExecutedNonfiniteLab(t *testing.T) {
	mutations := []func(*SkillRayGatesIEEEInputLab){
		func(in *SkillRayGatesIEEEInputLab) { in.CurrentPartFlagsKnown = false },
		func(in *SkillRayGatesIEEEInputLab) { in.RayFlags = 0x2000f },
		func(in *SkillRayGatesIEEEInputLab) { in.NativeContactDistance64 = math.NaN() },
		func(in *SkillRayGatesIEEEInputLab) { in.NativeContactDistance64 = math.Inf(1) },
		func(in *SkillRayGatesIEEEInputLab) { in.RetainedContactDistance32 = float32(math.Inf(1)) },
		func(in *SkillRayGatesIEEEInputLab) { in.NativeContactNormal.Y = float32(math.NaN()) },
		func(in *SkillRayGatesIEEEInputLab) { in.NativeTransformedRayDirection.Z = float32(math.Inf(-1)) },
		func(in *SkillRayGatesIEEEInputLab) {
			in.NativeContactNormal.X, in.NativeTransformedRayDirection.X = math.MaxFloat32, 2
		},
		func(in *SkillRayGatesIEEEInputLab) { in.NativeContactNormal.X = -math.MaxFloat32 },
	}
	for i, mutate := range mutations {
		in := skillRayGatesTestInput()
		mutate(&in)
		got, err := EvaluateSkillRayGatesIEEELab(in)
		if !errors.Is(err, ErrSkillRayGatesIEEEProfile) || got.PassesPartAndFacing {
			t.Fatal(i, got, err)
		}
	}
}

func TestSkillRayGatesPreserveEarlyRejectionLab(t *testing.T) {
	in := skillRayGatesTestInput()
	in.CurrentPartFlags = 0
	in.NativeContactDistance64 = math.NaN()
	in.NativeContactNormal.X = float32(math.Inf(1))
	got, err := EvaluateSkillRayGatesIEEELab(in)
	if err != nil || got != (SkillRayGatesIEEEResultLab{}) {
		t.Fatal("part rejection must not inspect contact", got, err)
	}
	in = skillRayGatesTestInput()
	in.NativeContactDistance64 = 2
	in.NativeContactNormal.X = float32(math.Inf(1))
	got, err = EvaluateSkillRayGatesIEEELab(in)
	if err != nil || !got.PartSelected || got.ContactCloser || got.PassesPartAndFacing {
		t.Fatal("distance rejection must not inspect facing", got, err)
	}
}
