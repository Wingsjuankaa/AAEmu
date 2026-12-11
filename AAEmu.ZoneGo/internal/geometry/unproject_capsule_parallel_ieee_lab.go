package geometry

import "math"

// CapsuleTriangleParallelIEEEInput is the original capsule's axis(0,0,1)
// profile with translation parallel to that axis in the SAME prepared frame.
// It supplies an unprojection leaf, not a world-space capsule-cast result.
// Direction moves the first primitive of the selected function.
type CapsuleTriangleParallelIEEEInput struct {
	Vertices       [3]Vec3
	TriangleNormal Vec3
	Center         Vec3
	Radius         float32
	HalfHeight     float32
	Direction      Vec3
	MinDistance    float32
}

type CapsuleTriangleParallelIEEEResult struct {
	T                               float64
	Point, Normal                   Vec3
	CapsuleFeature, TriangleFeature uint32
}

// UnprojectTriangleCapsuleParallelIEEELab specializes351767c0 to the actual
// vertical source profile. Cylinder call351716d0 receives0x43: it skips its
// remaining block, and both initial candidate denominators are exactly+0 for
// axisZ/parallel translation. Their strict sign-bit gates cannot select a hit.
// Thus the original two ENDPOINT sphere calls are the complete remaining leaf
// for this profile, not a replacement capsule made from a single sphere.
// The caller still owns proof of the prepared frame, bounds and World query.
func UnprojectTriangleCapsuleParallelIEEELab(in CapsuleTriangleParallelIEEEInput) (CapsuleTriangleParallelIEEEResult, bool, error) {
	if !finite(in.HalfHeight) || !finiteVector(in.Direction) {
		return CapsuleTriangleParallelIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
	}
	if in.HalfHeight < 0 || in.Direction.X != 0 || in.Direction.Y != 0 || in.Direction.Z == 0 {
		return CapsuleTriangleParallelIEEEResult{}, false, ErrSphereTriangleIEEEProfile
	}
	o := rayTriangleIEEEOps{}
	sphere := SphereTriangleUnprojectionIEEEInput{Vertices: in.Vertices, TriangleNormal: in.TriangleNormal, Center: in.Center, Radius: in.Radius, Direction: in.Direction, MinDistance: in.MinDistance}
	//351767c0 sets contact.t=0 before the cylinder. Even its no-hit update
	// performs the double blend and stores f32; preserve signed zero too.
	sphere.MinDistance = o.fromDouble(o.doubleAdd(o.doubleMul(o.doubleSub(0, float64(in.MinDistance)), 0), float64(in.MinDistance)))
	var result CapsuleTriangleParallelIEEEResult
	anyHit := false
	for endpoint := 0; endpoint < 2; endpoint++ {
		center := in.Center
		// Native updates all components, including zero-axis products.
		if endpoint == 0 {
			center.X = o.sub(center.X, o.mul(0, in.HalfHeight))
			center.Y = o.sub(center.Y, o.mul(0, in.HalfHeight))
			center.Z = o.sub(center.Z, o.mul(1, in.HalfHeight))
		} else {
			center.X = o.add(o.mul(0, in.HalfHeight), center.X)
			center.Y = o.add(o.mul(0, in.HalfHeight), center.Y)
			center.Z = o.add(o.mul(1, in.HalfHeight), center.Z)
		}
		if o.bad {
			return CapsuleTriangleParallelIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
		}
		sphere.Center = center
		contact, hit, err := UnprojectSphereTriangleIEEELab(sphere)
		if err != nil {
			return CapsuleTriangleParallelIEEEResult{}, false, err
		}
		if hit {
			result = CapsuleTriangleParallelIEEEResult{T: contact.T, Point: contact.Point, Normal: contact.Normal, CapsuleFeature: contact.SphereFeature, TriangleFeature: contact.TriangleFeature}
			anyHit = true
		}
		if endpoint == 0 {
			flag := float64(0)
			if hit {
				flag = 1
			}
			sphere.MinDistance = o.fromDouble(o.doubleAdd(o.doubleMul(o.doubleSub(result.T, float64(sphere.MinDistance)), flag), float64(sphere.MinDistance)))
			if hit {
				result.CapsuleFeature++
			}
		} else if hit {
			result.CapsuleFeature += 2
		}
	}
	if o.bad {
		return CapsuleTriangleParallelIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
	}
	return result, anyHit, nil
}

// UnprojectCapsuleTriangleParallelIEEELab preserves the reversed351769e0
// wrapper: negate direction bits, call the triangle/capsule leaf, restore the
// contact point, invert its raw normal and swap the native primitive features.
// Input is by value; no retained mode or caller geometry is mutated.
func UnprojectCapsuleTriangleParallelIEEELab(in CapsuleTriangleParallelIEEEInput) (CapsuleTriangleParallelIEEEResult, bool, error) {
	flip := func(v float32) float32 { return math.Float32frombits(math.Float32bits(v) ^ 0x80000000) }
	in.Direction = Vec3{flip(in.Direction.X), flip(in.Direction.Y), flip(in.Direction.Z)}
	result, hit, err := UnprojectTriangleCapsuleParallelIEEELab(in)
	if err != nil || !hit {
		return result, hit, err
	}
	o := rayTriangleIEEEOps{}
	t := o.fromDouble(result.T)
	result.Point = Vec3{o.sub(result.Point.X, o.mul(in.Direction.X, t)), o.sub(result.Point.Y, o.mul(in.Direction.Y, t)), o.sub(result.Point.Z, o.mul(in.Direction.Z, t))}
	result.Normal = Vec3{flip(result.Normal.X), flip(result.Normal.Y), flip(result.Normal.Z)}
	// Field names describe the original primitive identities already; the
	// native wrapper swaps WORD POSITIONS, not which named shape they identify.
	if o.bad {
		return CapsuleTriangleParallelIEEEResult{}, false, ErrSphereTriangleIEEENonfinite
	}
	return result, true, nil
}
