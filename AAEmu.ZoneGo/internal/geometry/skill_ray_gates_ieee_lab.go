package geometry

import (
	"errors"
	"math"
)

var ErrSkillRayGatesIEEEProfile = errors.New("skill ray part/facing IEEE lab profile")

// RayPartMasksLab reproduces only the integer mask construction in Physics
// 351aa730. It does not select an entity or establish its current part flags.
type RayPartMasksLab struct {
	RequireAll, RequireAny uint32
}

func DecodeRayPartMasksLab(rayFlags uint32) RayPartMasksLab {
	all := rayFlags >> 16
	if all == 0 {
		all = 0x8000
	}
	if rayFlags&0x40 != 0 {
		all |= 1
	}
	if rayFlags&0x400 != 0 {
		return RayPartMasksLab{RequireAny: all}
	}
	return RayPartMasksLab{RequireAll: all, RequireAny: 0xfdff}
}

func (m RayPartMasksLab) Matches(currentPartFlags uint32) bool {
	return currentPartFlags&m.RequireAll == m.RequireAll && currentPartFlags&m.RequireAny != 0
}

// These are inputs of the native World contact reducer, NOT a triangle leaf's
// fraction/world normal or values inferred from a CGF's material/slot. The
// caller must qualify the actual part flags and contact/direction frame first.
// Unknown current flags fail; no initial registration flags are substituted.
type SkillRayGatesIEEEInputLab struct {
	RayFlags                      uint32
	CurrentPartFlagsKnown         bool
	CurrentPartFlags              uint32
	NativeContactDistance64       float64
	RetainedContactDistance32     float32
	NativeContactNormal           Vec3
	NativeTransformedRayDirection Vec3
}

type SkillRayGatesIEEEResultLab struct {
	PartSelected, ContactCloser, PassesPartAndFacing bool
	FacingDot32                                      float32
}

// EvaluateSkillRayGatesIEEELab ports two gates for the exact synchronous skill
// flags 0x2048f: part masks from351aa730 and strict contact distance/facing
// from351abc10. Equality of contact distances rejects. Dot uses Y+X, then Z,
// and the original f32 multiplication by128 before the sign test. Finite RNE
// with gradual underflow is this lab's explicit numerical domain.
//
// Passing these gates is NOT a hit, a completed scan or a World query result.
// Entity class/registration, skips, geometry, native contact construction,
// material resolution and current-life binding remain the caller's duties.
func EvaluateSkillRayGatesIEEELab(in SkillRayGatesIEEEInputLab) (SkillRayGatesIEEEResultLab, error) {
	var out SkillRayGatesIEEEResultLab
	if in.RayFlags != 0x2048f || !in.CurrentPartFlagsKnown {
		return out, ErrSkillRayGatesIEEEProfile
	}
	out.PartSelected = DecodeRayPartMasksLab(in.RayFlags).Matches(in.CurrentPartFlags)
	if !out.PartSelected {
		return out, nil
	}
	if math.IsNaN(in.NativeContactDistance64) || math.IsInf(in.NativeContactDistance64, 0) || !rayTriangleIEEEFinite(in.RetainedContactDistance32) {
		return out, ErrSkillRayGatesIEEEProfile
	}
	out.ContactCloser = in.NativeContactDistance64 < float64(in.RetainedContactDistance32)
	if !out.ContactCloser {
		return out, nil
	}
	n, d := in.NativeContactNormal, in.NativeTransformedRayDirection
	for _, v := range [...]float32{n.X, n.Y, n.Z, d.X, d.Y, d.Z} {
		if !rayTriangleIEEEFinite(v) {
			return out, ErrSkillRayGatesIEEEProfile
		}
	}
	ops := rayTriangleIEEEOps{}
	y, x, z := ops.mul(d.Y, n.Y), ops.mul(d.X, n.X), ops.mul(d.Z, n.Z)
	out.FacingDot32 = ops.add(ops.add(y, x), z)
	sign := ops.mul(128, out.FacingDot32)
	if ops.bad {
		return out, ErrSkillRayGatesIEEEProfile
	}
	out.PassesPartAndFacing = sign <= 0
	return out, nil
}
