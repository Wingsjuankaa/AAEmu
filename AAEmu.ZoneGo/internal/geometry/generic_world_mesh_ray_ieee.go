package geometry

import (
	"fmt"
	"math"
)

// GenericRayTriangleControlIEEELab ports3514dfd0's scalar preparation. Geometry
// scalars are explicit inputs, not inferred from a radius or a caller's pose.
// Addition/subtraction can round before the absolute-value reduction; replacing
// this expression with min(a,b)^2 changes the result.
func GenericRayTriangleControlIEEELab(a, b float32) (float32, error) {
	if !physicalFrameFinite(a) || !physicalFrameFinite(b) {
		return 0, ErrPhysicalFrameIEEENonFiniteInput
	}
	var s physicalFrameArithmetic
	sum, difference := s.add32(a, b), s.sub32(a, b)
	abs := math.Float32frombits(math.Float32bits(difference) & 0x7fffffff)
	half := s.mul32(s.sub32(sum, abs), .5)
	control := s.mul32(half, half)
	if s.bad {
		return 0, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return control, nil
}

func genericWorldRayIdentityIEEELab() PhysicalFrameIEEE {
	return PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 1}
}

// GenericWorldRayDistanceIEEELab ports3519a380 for the NULL World ray-frame
// convention: identity basis, position0, scale1. The identity projection is
// still executed in f32 before subtracting the raw CRayGeom origin. Its dot
// reduction is Y+X thenZ, widened to double only at the end. The caller supplies
// the raw ray's already normalized direction; it is not normalized again.
// This differs from103's simple local-hit difference/mesh-scale calculation.
func GenericWorldRayDistanceIEEELab(rawRayOrigin, normalizedDirection, worldHit Vec3) (float64, error) {
	if !physicalFrameVecFinite(rawRayOrigin) || !physicalFrameVecFinite(normalizedDirection) {
		return 0, ErrPhysicalFrameIEEENonFiniteInput
	}
	projected, err := PhysicalFrameRayToLocalIEEELab(genericWorldRayIdentityIEEELab(), PhysicalRayIEEE{Origin: worldHit})
	if err != nil {
		return 0, err
	}
	var s physicalFrameArithmetic
	d := Vec3{s.sub32(projected.Origin.X, rawRayOrigin.X), s.sub32(projected.Origin.Y, rawRayOrigin.Y), s.sub32(projected.Origin.Z, rawRayOrigin.Z)}
	y, x, z := s.mul32(d.Y, normalizedDirection.Y), s.mul32(d.X, normalizedDirection.X), s.mul32(d.Z, normalizedDirection.Z)
	distance := s.add32(s.add32(y, x), z)
	if s.bad {
		return 0, ErrPhysicalFrameIEEENonFiniteIntermediate
	}
	return float64(distance), nil
}

type MeshWorldPrimitiveRayIEEEQuery struct {
	// Ray contains the raw CRayGeom World origin/displacement. The NULL frame
	// convention is explicit; no optional external ray frame is inferred.
	Ray            PhysicalRayIEEE
	Control10      float32
	TriangleBudget int
	//Explicit opt-in to the qualified mode0 COBB ROOT BV predicate. A root
	//rejection is reported separately from triangle exhaustion, never as a
	//complete World/scene miss. Other native tree/filter semantics stay separate.
	UseCOBBRootBVLab bool
}

type MeshWorldPrimitiveRayIEEEContact struct {
	// Candidate.Leaf is in WORLD numeric coordinates. Material/indices and
	// NormalState preserve source provenance. It is not a selected World hit.
	Candidate  MeshRayIEEEContact
	Distance64 float64
}

type MeshWorldPrimitiveRayIEEEProgress struct {
	Scan                         MeshRayIEEEProgress
	ContactsDelivered            int
	RootBVChecked, RootBVOverlap bool
}

// ScanMeshWorldPrimitiveRayIEEELab reuses the exhaustive scanner and IEEE leaf,
// but materializes triangle vertices/normal in World BEFORE intersecting, as
// 351c27a0 and3519a190 do for the generic path. It never inverse-projects the ray
// to mesh-local coordinates. Final normal follows the ray-first registration
// and outer pair swap's two sign flips for CTriMesh14=1/CRayGeom14=0.
//
// This is an explicit candidate algorithm. It does not implement native tree
// order, broadphase/material culling, cached hints, installed/current part
// qualification, life exclusions or final selection. Complete exhausts only
// this supplied mesh/frame; it cannot certify a scene miss or readiness.
func ScanMeshWorldPrimitiveRayIEEELab(blob *PhysicalBlob, frame PhysicalFrameIEEE, q MeshWorldPrimitiveRayIEEEQuery, visit func(MeshWorldPrimitiveRayIEEEContact) bool) (MeshWorldPrimitiveRayIEEEProgress, error) {
	if blob == nil || blob.Kind() != PhysicalTriMesh || visit == nil {
		return MeshWorldPrimitiveRayIEEEProgress{}, ErrMeshRayIEEEProfile
	}

	ray, err := PhysicalFrameRayToWorldIEEELab(genericWorldRayIdentityIEEELab(), q.Ray)
	if err != nil {
		return MeshWorldPrimitiveRayIEEEProgress{}, err
	}
	direction, err := NormalizePhysicsWorldRayIEEELab(q.Ray.Delta)
	if err != nil {
		return MeshWorldPrimitiveRayIEEEProgress{}, err
	}
	var bvProgress MeshWorldPrimitiveRayIEEEProgress
	if q.UseCOBBRootBVLab {
		if q.TriangleBudget <= 0 {
			return bvProgress, ErrMeshRayIEEEBudget
		}
		if !physicalFrameFinite(q.Control10) {
			return bvProgress, ErrMeshRayIEEEProfile
		}
		shape, err := COBBMeshLoadShapeIEEELab(blob)
		if err != nil {
			return bvProgress, err
		}
		ray, err := GenericWorldRayToMeshBVIEEELab(frame, q.Ray)
		if err != nil {
			return bvProgress, err
		}
		overlap, err := OverlapCOBBRayBVIEEELab(shape.Box64, ray)
		if err != nil {
			return bvProgress, err
		}
		bvProgress.RootBVChecked, bvProgress.RootBVOverlap = true, overlap
		if !overlap {
			header, _ := blob.MeshHeader()
			bvProgress.Scan.TrianglesTotal = int(header.TriangleCount)
			return bvProgress, nil
		}
	}
	delivered := 0
	var contactError error
	progress, err := scanTriangleSourceRayMaterializedIEEELab(blob, MeshRayIEEEQuery{
		Origin: ray.Origin, Delta: ray.Delta, Control10: q.Control10, TriangleBudget: q.TriangleBudget,
	}, &frame, func(c MeshRayIEEEContact) bool {
		distance, e := GenericWorldRayDistanceIEEELab(q.Ray.Origin, direction, c.Leaf.Points[0])
		if e != nil {
			contactError = fmt.Errorf("%w: triangle %d generic distance: %w", ErrMeshRayIEEEProfile, c.Triangle, e)
			return false
		}
		delivered++
		return visit(MeshWorldPrimitiveRayIEEEContact{Candidate: c, Distance64: distance})
	})
	if contactError != nil {
		progress.Complete = false
		err = contactError
	}
	bvProgress.Scan, bvProgress.ContactsDelivered = progress, delivered
	return bvProgress, err
}
