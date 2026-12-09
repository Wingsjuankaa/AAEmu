package geometry

import "math"

// NormalizePhysicsWorldRayIEEELab ports351aa730's ray-direction construction.
// Delta remains a displacement elsewhere. The small-vector fallback is+Z,
// threshold bits1e3ce508; this differs from the Game skill's tiny-vector branch.
// This helper alone does not select a query or imply a nonzero ray World hit.
func NormalizePhysicsWorldRayIEEELab(delta Vec3) (Vec3, error) {
	if !physicalFrameVecFinite(delta) {
		return Vec3{}, ErrPhysicalFrameIEEENonFiniteInput
	}
	var s physicalFrameArithmetic
	x, y, z := s.mul32(delta.X, delta.X), s.mul32(delta.Y, delta.Y), s.mul32(delta.Z, delta.Z)
	squared := s.add32(s.add32(x, y), z)
	if s.bad {
		return Vec3{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	if squared <= math.Float32frombits(0x1e3ce508) {
		return Vec3{Z: 1}, nil
	}
	root := s.to32(math.Sqrt(float64(squared)))
	inverse := s.div32(1, root)
	result := Vec3{s.mul32(delta.X, inverse), s.mul32(delta.Y, inverse), s.mul32(delta.Z, inverse)}
	if s.bad {
		return Vec3{}, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return result, nil
}

// TriMeshSimpleRayDistanceIEEELab ports351cb57e..351cb63d, the simple
// no-unprojection post-leaf branch of351c9910 with a NULL ray frame. It uses
// LOCAL hit-origin, rotates without scale, dots the supplied WORLD normalized
// direction in Y+X thenZ order, and applies scale BEFORE converting to double.
// It never recomputes distance from rounded World points or a leaf fraction.
//
// Inputs are explicit numerical values. A triangle leaf hit, actual selection
// of this native path, registered entity/part flags and current-life/exclusion
// binding remain separate caller obligations. No World contact is accepted by
// this arithmetic alone. The direction is not silently normalized again.
func TriMeshSimpleRayDistanceIEEELab(frame PhysicalFrameIEEE, localOrigin, localHit, worldDirection Vec3) (float64, error) {
	if !physicalFrameValid(frame) || !physicalFrameVecFinite(localOrigin) || !physicalFrameVecFinite(localHit) || !physicalFrameVecFinite(worldDirection) {
		return 0, ErrPhysicalFrameIEEENonFiniteInput
	}
	var s physicalFrameArithmetic
	delta := Vec3{s.sub32(localHit.X, localOrigin.X), s.sub32(localHit.Y, localOrigin.Y), s.sub32(localHit.Z, localOrigin.Z)}
	rotated := physicalFrameForward(&s, frame.Basis, delta)
	y, x, z := s.mul32(rotated.Y, worldDirection.Y), s.mul32(rotated.X, worldDirection.X), s.mul32(rotated.Z, worldDirection.Z)
	dot := s.add32(s.add32(y, x), z)
	distance32 := s.mul32(dot, frame.Scale)
	if s.bad {
		return 0, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return float64(distance32), nil
}
