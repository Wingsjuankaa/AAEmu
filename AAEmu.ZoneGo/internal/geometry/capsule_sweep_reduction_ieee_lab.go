package geometry

import "math"

// ReduceCapsuleSweepContactIEEELab ports3514e580's scalar selection after the
// unprojection leaf. Direction is the original normalized CAST direction;
// length is the f32 cast length. REA-039: retained is double(length) at the
// START OF A GEOMETRY PAIR (35151897), then persists across all its leaves.
// The outer World minimum 1e10 belongs to a separate reduction. A T=0 hit
// initially ties length and cannot create a pair contact/count.
// 35093100 converts the FINAL retained double to f32 before its caller computes
// 500-result; comparing unprojection directly to the caller's1m limit is wrong.
// A false selection does NOT prove Clear: another pair may be unprocessed or
// unsupported. No world result, entity/part registration or default is created.
func ReduceCapsuleSweepContactIEEELab(contact CapsuleTriangleParallelIEEEResult, direction Vec3, length float32, retained float64) (float64, bool, error) {
	if !finiteVector(contact.Normal) || !finiteVector(direction) || !finite(length) || math.IsNaN(contact.T) || math.IsInf(contact.T, 0) || math.IsNaN(retained) || math.IsInf(retained, 0) {
		return 0, false, ErrSphereTriangleIEEENonfinite
	}
	if length <= 0 || retained < 0 || retained > float64(length) || contact.T < 0 || direction.X != 0 || direction.Y != 0 || (direction.Z != 1 && direction.Z != -1) {
		return 0, false, ErrSphereTriangleIEEEProfile
	}
	o := rayTriangleIEEEOps{}
	facing := o.add(o.add(o.mul(contact.Normal.X, direction.X), o.mul(contact.Normal.Y, direction.Y)), o.mul(contact.Normal.Z, direction.Z))
	if o.bad {
		return 0, false, ErrSphereTriangleIEEENonfinite
	}
	if facing <= 0 || contact.T > float64(length) {
		return retained, false, nil
	}
	travel := o.doubleSub(float64(length), contact.T)
	if o.bad {
		return 0, false, ErrSphereTriangleIEEENonfinite
	}
	if travel < retained {
		return travel, true, nil
	}
	return retained, false, nil
}
