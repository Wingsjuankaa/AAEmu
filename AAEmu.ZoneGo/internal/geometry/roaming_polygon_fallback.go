package geometry

import "errors"

var ErrRoamingPolygonFallback = errors.New("unsupported archived roaming polygon fallback")

// ContainsArchivedRoamingPolygonFallbackIEEE reconstructs only the unindexed
// branch of r575 AI 3117c328 -> 3102cb40 (module SHA a740d58c...aadfe921).
// The optional original bbox is half-open in XY; Z and modifier Height are not
// consulted. Inputs are borrowed in their already prepared coordinate frame.
// No polygon copies, index, cache, actor state or coordinate offsets are created.
//
// This is NOT the original accelerated-bin branch, proof of area registration,
// path clearance or permission to omit an unresolved source roamingArea. The
// caller must still resolve the original name, producer and coordinate frame.
// Finite inputs and 3..10000 vertices are additional laboratory restrictions;
// native MXCSR and execution parity have not been observed.
func ContainsArchivedRoamingPolygonFallbackIEEE(vertices []Vec3, point Vec3, bounds *Bounds) (bool, error) {
	if len(vertices) < 3 || len(vertices) > MaxAreaRecordPoints || !finiteVector(point) {
		return false, ErrRoamingPolygonFallback
	}
	for _, vertex := range vertices {
		if !finiteVector(vertex) {
			return false, ErrAreaQueryNonfinite
		}
	}
	if bounds != nil && (!finite(bounds.Min.X) || !finite(bounds.Min.Y) ||
		!finite(bounds.Max.X) || !finite(bounds.Max.Y) ||
		bounds.Min.X > bounds.Max.X || bounds.Min.Y > bounds.Max.Y) {
		return false, ErrRoamingPolygonFallback
	}
	return containsArchivedPolygonXYIEEE(len(vertices), point, bounds, func(i int) (Vec3, error) {
		return vertices[i], nil
	})
}
