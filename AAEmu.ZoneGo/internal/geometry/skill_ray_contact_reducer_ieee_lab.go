package geometry

import (
	"errors"
	"math"
)

var ErrSkillRayContactReducerLab = errors.New("skill ray contact reducer lab profile")

// 351aa730 initializes the hit slots to this word, not to the ray length.
// A caller may instead supply a retained slot from an already running query.
func InitialSkillRayRetainedDistanceIEEELab() float32 {
	return math.Float32frombits(0x501502f9)
}

type SkillRayContactSelectionLab struct {
	Accepted, Opaque     bool
	SurfacePierceability uint8
	RetainedDistance32   float32
}

// Only the exact synchronous skill flags2048f, source-qualified surface table
// and finite contact domain are admitted. 351aa730 toggles200 in the helper;
// that bit affects neither the masks below nor the nonpierceable branch.
// This reduces ONE supplied contact, not a World traversal or collision grant.
// Native351abc10 compares f64 contact distance with the widened f32 retained
// slot, then writes f32(distance). Callers must keep that rounding BETWEEN
// contacts; choosing a minimum in f64 is not equivalent.
func ReduceSkillRayContactIEEELab(in SkillRayGatesIEEEInputLab, surface FreshSurfaceFlagsLab) (SkillRayContactSelectionLab, error) {
	var out SkillRayContactSelectionLab
	gates, err := EvaluateSkillRayGatesIEEELab(in)
	if err != nil {
		return out, err
	}
	if !gates.PartSelected || !gates.ContactCloser || !gates.PassesPartAndFacing {
		return out, nil
	}
	// Native material lookup follows those early gates. The source resolver
	// matches35037930 for nonnegative mesh IDs and an explicit nonempty map.
	if !surface.PhysicsFlagsKnown || surface.NativeID >= 255 {
		return out, ErrSkillRayContactReducerLab
	}
	flags := in.RayFlags ^ 0x200
	pierceability := surface.PhysicsFlags & 15
	// The part-dependent force-pierceability adjustment is multiplied by the
	// sign mask of -(flags&1000). It is ZERO for this admitted skill profile.
	if flags&0x1000 != 0 || (flags&15) < pierceability {
		return out, ErrSkillRayContactReducerLab
	}
	if float32(flags&0x100)*gates.FacingDot32 > 0 {
		return out, nil
	}
	distance := float32(in.NativeContactDistance64)
	if !rayTriangleIEEEFinite(distance) {
		return out, ErrSkillRayContactReducerLab
	}
	return SkillRayContactSelectionLab{Accepted: true, Opaque: true, SurfacePierceability: uint8(pierceability), RetainedDistance32: distance}, nil
}
