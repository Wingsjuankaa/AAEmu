package geometry

import "errors"

var ErrCapsulePairMotionIEEENonfiniteLab = errors.New("non-finite capsule pair motion input or intermediate")

// CapsulePairMotionFrameLab supplies the already qualified frame fields used
// by35151f20 after static candidates: vector34, vector40 and point4c. It does
// not derive body motion from the direction of the collision query.
type CapsulePairMotionFrameLab struct {
	Linear34, Angular40, Center4c Vec3
}

// CapsulePairRelativeMotionIEEELab reproduces35152e0b..35152f64 under finite
// inputs/intermediates. point is the FIRST candidate, not their centroid.
// Each operator rounds to f32; squared accumulates Y-X-Z. This is only an
// input to unprojection selection, never a contact/admission result.
func CapsulePairRelativeMotionIEEELab(point Vec3, a, b CapsulePairMotionFrameLab) (velocity Vec3, squared float32, err error) {
	for _, v := range [7]Vec3{point, a.Linear34, a.Angular40, a.Center4c, b.Linear34, b.Angular40, b.Center4c} {
		if !finiteVector(v) {
			return Vec3{}, 0, ErrCapsulePairMotionIEEENonfiniteLab
		}
	}
	o := rayTriangleIEEEOps{}
	da := Vec3{o.sub(point.X, a.Center4c.X), o.sub(point.Y, a.Center4c.Y), o.sub(point.Z, a.Center4c.Z)}
	db := Vec3{o.sub(point.X, b.Center4c.X), o.sub(point.Y, b.Center4c.Y), o.sub(point.Z, b.Center4c.Z)}
	velocity = Vec3{
		o.sub(o.sub(o.add(o.sub(o.mul(a.Angular40.Y, da.Z), o.mul(a.Angular40.Z, da.Y)), a.Linear34.X), b.Linear34.X), o.sub(o.mul(db.Z, b.Angular40.Y), o.mul(db.Y, b.Angular40.Z))),
		o.sub(o.sub(o.add(o.sub(o.mul(da.X, a.Angular40.Z), o.mul(a.Angular40.X, da.Z)), a.Linear34.Y), b.Linear34.Y), o.sub(o.mul(db.X, b.Angular40.Z), o.mul(b.Angular40.X, db.Z))),
		o.sub(o.sub(o.add(o.sub(o.mul(a.Angular40.X, da.Y), o.mul(da.X, a.Angular40.Y)), a.Linear34.Z), b.Linear34.Z), o.sub(o.mul(b.Angular40.X, db.Y), o.mul(db.X, b.Angular40.Y))),
	}
	squared = o.add(o.add(o.mul(velocity.Y, velocity.Y), o.mul(velocity.X, velocity.X)), o.mul(velocity.Z, velocity.Z))
	if o.bad {
		return Vec3{}, 0, ErrCapsulePairMotionIEEENonfiniteLab
	}
	return velocity, squared, nil
}
