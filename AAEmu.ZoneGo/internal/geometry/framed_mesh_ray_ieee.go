package geometry

import (
	"errors"
	"fmt"
	"math"
)

var ErrFramedMeshRayIEEEProfile = errors.New("framed mesh ray IEEE lab profile")

// LocalControl10 is already in the direct local leaf's convention. This API
// transforms the ray, not an inferred world radius or tolerance scalar.
type FramedMeshRayIEEEQuery struct {
	Ray            PhysicalRayIEEE
	LocalControl10 float32
	TriangleBudget int
	// Opt-in projection of the original simple post-leaf distance. Requires
	// Control10=+0 and a NULL ray-frame convention, as this existing scanner
	// already takes a World ray. It does not qualify native grids/path/World.
	ProjectSimpleDistance bool
}

// Local preserves face/index/material/leaf provenance. World transforms only
// the leaf point and normal; it is not a native World contact/filter result.
type FramedMeshRayIEEEContact struct {
	Local MeshRayIEEEContact
	World PhysicalContactIEEE
	// Present only for explicit ProjectSimpleDistance. Still a candidate,
	// never an installed/filtered/selected native World contact.
	SimpleDistance64      float64
	SimpleDistancePresent bool
}

// Mesh.HitsDelivered counts local candidates delivered to the projection
// adapter; WorldHitsDelivered counts calls to the external visitor. They can
// differ if projection fails. Complete is only Mesh.Complete with err=nil.
type FramedMeshRayIEEEProgress struct {
	Mesh               MeshRayIEEEProgress
	WorldHitsDelivered int
}

// ScanFramedMeshRayIEEELab composes the already-declared local scanner and
// Physics frame projections without retaining geometry, contacts or caches.
// Frame is explicit, not extracted from a brush matrix. Its Scale already
// includes entity scale. Earlier callbacks on error/interruption are not rolled
// back and must not be promoted to a completed world-query result.
func ScanFramedMeshRayIEEELab(blob *PhysicalBlob, frame PhysicalFrameIEEE, q FramedMeshRayIEEEQuery, visit func(FramedMeshRayIEEEContact) bool) (FramedMeshRayIEEEProgress, error) {
	if blob == nil || blob.Kind() != PhysicalTriMesh || visit == nil {
		return FramedMeshRayIEEEProgress{}, ErrFramedMeshRayIEEEProfile
	}
	return scanFramedTriangleSourceRayIEEELab(blob, frame, q, visit)
}

func scanFramedTriangleSourceRayIEEELab(blob triangleRaySourceIEEE, frame PhysicalFrameIEEE, q FramedMeshRayIEEEQuery, visit func(FramedMeshRayIEEEContact) bool) (FramedMeshRayIEEEProgress, error) {
	if q.ProjectSimpleDistance && math.Float32bits(q.LocalControl10) != 0 {
		return FramedMeshRayIEEEProgress{}, ErrFramedMeshRayIEEEProfile
	}
	local, err := PhysicalFrameRayToLocalIEEELab(frame, q.Ray)
	if err != nil {
		return FramedMeshRayIEEEProgress{}, fmt.Errorf("%w: ray projection: %w", ErrFramedMeshRayIEEEProfile, err)
	}
	var direction Vec3
	if q.ProjectSimpleDistance {
		direction, err = NormalizePhysicsWorldRayIEEELab(q.Ray.Delta)
		if err != nil {
			return FramedMeshRayIEEEProgress{}, fmt.Errorf("%w: direction: %w", ErrFramedMeshRayIEEEProfile, err)
		}
	}
	worldDelivered := 0
	var projectionError error
	progress, err := scanTriangleSourceRayIEEELab(blob, MeshRayIEEEQuery{
		Origin: local.Origin, Delta: local.Delta, Control10: q.LocalControl10, TriangleBudget: q.TriangleBudget,
	}, func(candidate MeshRayIEEEContact) bool {
		world, e := PhysicalFrameContactToWorldIEEELab(frame, PhysicalContactIEEE{Point: candidate.Leaf.Points[0], Normal: candidate.Leaf.Normal})
		if e != nil {
			projectionError = fmt.Errorf("%w: contact triangle %d: %w", ErrFramedMeshRayIEEEProfile, candidate.Triangle, e)
			return false
		}
		contact := FramedMeshRayIEEEContact{Local: candidate, World: world}
		if q.ProjectSimpleDistance {
			contact.SimpleDistance64, e = TriMeshSimpleRayDistanceIEEELab(frame, local.Origin, candidate.Leaf.Points[0], direction)
			if e != nil {
				projectionError = fmt.Errorf("%w: distance triangle %d: %w", ErrFramedMeshRayIEEEProfile, candidate.Triangle, e)
				return false
			}
			contact.SimpleDistancePresent = true
		}
		worldDelivered++
		return visit(contact)
	})
	if projectionError != nil {
		progress.Complete = false
		return FramedMeshRayIEEEProgress{progress, worldDelivered}, projectionError
	}
	return FramedMeshRayIEEEProgress{progress, worldDelivered}, err
}
