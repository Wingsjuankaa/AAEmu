package geometry

import (
	"errors"
	"fmt"
)

var ErrMeshRayIEEEProfile = errors.New("local mesh ray IEEE lab profile")
var ErrMeshRayIEEEBudget = errors.New("local mesh ray scan triangle budget exhausted")
var ErrMeshRayIEEEStopped = errors.New("local mesh ray scan stopped by visitor")

// MeshRayIEEEQuery uses mesh-local coordinates and an explicit displacement
// and Control10. TriangleBudget bounds work, not retained data or native BVH
// traversal. A positive budget smaller than the mesh is allowed, but cannot
// produce a completed scan.
type MeshRayIEEEQuery struct {
	Origin, Delta  Vec3
	Control10      float32
	TriangleBudget int
}

// MeshRayIEEEContact is a detached candidate in archived triangle order.
// MaterialRaw is a source byte with explicit presence, not a resolved surface
// or a collision filter. Leaf is the already-declared direct triangle result.
type MeshRayIEEEContact struct {
	Triangle        int
	ArchivedIndices [3]uint16
	MappedIndices   [3]uint32
	MaterialRaw     byte
	MaterialPresent bool
	NormalState     TriangleNormalIEEEState
	Leaf            RayTriangleIEEEResult
}

// MeshRayIEEEProgress is diagnostic on interruption/error: previously delivered
// callbacks are not rolled back. Only Complete=true with err=nil establishes
// exhaustion of this mesh's candidates. It does not establish a scene miss.
type MeshRayIEEEProgress struct {
	TrianglesTotal, TrianglesProcessed, HitsDelivered int
	Complete                                          bool
}

// ScanMeshRayIEEELab enumerates every admitted triangle candidate using mapped
// source vertices, on-demand source normals and the direct IEEE triangle leaf.
// It retains no per-triangle array, result list, cache or mutable blob state.
// The visitor must return true to continue; false is explicit incomplete work,
// including on the last candidate. Earlier callbacks on a failed/incomplete
// scan must not be treated as an accepted final world-query result.
//
// This is a portable exhaustive algorithm, not a port of CTriMesh's full ray
// caller/BVH/hints, inverse wrapper, hit selection, surface filters, transforms
// or a World/worker collision query. Normal/leaf finite policies still apply.
func ScanMeshRayIEEELab(blob *PhysicalBlob, q MeshRayIEEEQuery, visit func(MeshRayIEEEContact) bool) (MeshRayIEEEProgress, error) {
	if blob == nil || blob.Kind() != PhysicalTriMesh {
		return MeshRayIEEEProgress{}, ErrMeshRayIEEEProfile
	}
	return scanTriangleSourceRayIEEELab(blob, q, visit)
}

// Both supported sources expose mapped triangles and their matching effective
// vertex view. The kernel does not apply another vertex map or compaction.
func scanTriangleSourceRayIEEELab(blob triangleRaySourceIEEE, q MeshRayIEEEQuery, visit func(MeshRayIEEEContact) bool) (MeshRayIEEEProgress, error) {
	return scanTriangleSourceRayMaterializedIEEELab(blob, q, nil, visit)
}

// A nonnil frame materializes the original source vertices and source normal
// BEFORE the leaf, as351c27a0 does for generic traversal. A nil frame preserves
// the existing local scanner. This does not add native culling or hit selection.
func scanTriangleSourceRayMaterializedIEEELab(blob triangleRaySourceIEEE, q MeshRayIEEEQuery, frame *PhysicalFrameIEEE, visit func(MeshRayIEEEContact) bool) (MeshRayIEEEProgress, error) {
	var progress MeshRayIEEEProgress
	if visit == nil || q.TriangleBudget < 1 || q.TriangleBudget > MaxPhysicalTriangles {
		return progress, ErrMeshRayIEEEProfile
	}
	if frame != nil && !physicalFrameValid(*frame) {
		return progress, fmt.Errorf("%w: %w", ErrMeshRayIEEEProfile, ErrPhysicalFrameIEEENonFiniteInput)
	}
	for _, v := range [...]float32{q.Origin.X, q.Origin.Y, q.Origin.Z, q.Delta.X, q.Delta.Y, q.Delta.Z, q.Control10} {
		if !rayTriangleIEEEFinite(v) {
			return progress, fmt.Errorf("%w: %w", ErrMeshRayIEEEProfile, ErrRayTriangleIEEENonFiniteInput)
		}
	}
	count, err := blob.meshRayIEEETriangleCount()
	if err != nil {
		return progress, fmt.Errorf("%w: %w", ErrMeshRayIEEEProfile, err)
	}
	progress.TrianglesTotal = count
	for row := 0; row < progress.TrianglesTotal; row++ {
		if progress.TrianglesProcessed == q.TriangleBudget {
			return progress, ErrMeshRayIEEEBudget
		}
		ids, err := blob.Triangle(row)
		if err != nil {
			return progress, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
		}
		var vertices [3]Vec3
		for i, id := range ids {
			vertices[i], err = blob.Vertex(int(id))
			if err != nil {
				return progress, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
			}
		}
		// Reuse the verified arithmetic with the same fetched vertices. This
		// avoids fetching/map-applying a second time just to obtain the normal.
		normal, err := triangleNormalIEEEVertices(vertices)
		if err != nil {
			return progress, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
		}
		if frame != nil {
			// Preserve the normal derived from LOCAL source vertices; deriving
			// it again from rounded World vertices changes the native inputs.
			sourceNormal := normal.Normal
			for i := range vertices {
				world, err := PhysicalFrameContactToWorldIEEELab(*frame, PhysicalContactIEEE{Point: vertices[i], Normal: sourceNormal})
				if err != nil {
					return progress, fmt.Errorf("%w: triangle %d materialization: %w", ErrMeshRayIEEEProfile, row, err)
				}
				vertices[i], normal.Normal = world.Point, world.Normal
			}
		}
		leaf, hit, err := IntersectRayTriangleIEEELab(RayTriangleIEEEInput{
			Origin: q.Origin, Delta: q.Delta, Vertices: vertices, Normal: normal.Normal, Control10: q.Control10,
		})
		if err != nil {
			return progress, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
		}
		progress.TrianglesProcessed++
		if !hit {
			continue
		}
		archived, err := blob.ArchivedTriangle(row)
		if err != nil {
			return progress, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
		}
		material, present, err := blob.Material(row)
		if err != nil {
			return progress, fmt.Errorf("%w: triangle %d: %w", ErrMeshRayIEEEProfile, row, err)
		}
		progress.HitsDelivered++
		if !visit(MeshRayIEEEContact{Triangle: row, ArchivedIndices: archived, MappedIndices: ids,
			MaterialRaw: material, MaterialPresent: present, NormalState: normal.State, Leaf: leaf}) {
			return progress, ErrMeshRayIEEEStopped
		}
	}
	progress.Complete = true
	return progress, nil
}
