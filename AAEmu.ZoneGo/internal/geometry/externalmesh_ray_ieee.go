package geometry

// The interface is private to this package and deliberately excludes raw
// materialization, native flags and visual buffers. Each source supplies its
// matching effective vertices and already-remapped triangle indices.
type triangleRaySourceIEEE interface {
	meshRayIEEETriangleCount() (int, error)
	Vertex(int) (Vec3, error)
	Triangle(int) ([3]uint32, error)
	ArchivedTriangle(int) ([3]uint16, error)
	Material(int) (byte, bool, error)
}

func (p *PhysicalBlob) meshRayIEEETriangleCount() (int, error) {
	h, err := p.MeshHeader()
	return int(h.TriangleCount), err
}

func (m *ExternalPhysicalMesh) meshRayIEEETriangleCount() (int, error) {
	if m == nil || !m.valid() {
		return 0, ErrExternalPhysicalMesh
	}
	n := m.Counts().Triangles
	if n == 0 || n > MaxPhysicalTriangles {
		return 0, ErrExternalPhysicalMesh
	}
	return int(n), nil
}

// ScanExternalMeshRayIEEELab shares the established normal/triangle scanner
// with an explicitly imported external source. TriangleMap and vertexMap are
// resolved by that source; they are not applied a second time here. It does
// not resolve a Node, material surfaces, collider admission or World results.
func ScanExternalMeshRayIEEELab(mesh *ExternalPhysicalMesh, q MeshRayIEEEQuery, visit func(MeshRayIEEEContact) bool) (MeshRayIEEEProgress, error) {
	if mesh == nil || !mesh.valid() {
		return MeshRayIEEEProgress{}, ErrMeshRayIEEEProfile
	}
	return scanTriangleSourceRayIEEELab(mesh, q, visit)
}

// ScanFramedExternalMeshRayIEEELab consumes an explicit caller-supplied frame.
// It does not infer or apply an archived Node matrix, nor assume that an
// archived CMesh equals every possible mutable intermediate of the engine.
func ScanFramedExternalMeshRayIEEELab(mesh *ExternalPhysicalMesh, frame PhysicalFrameIEEE, q FramedMeshRayIEEEQuery, visit func(FramedMeshRayIEEEContact) bool) (FramedMeshRayIEEEProgress, error) {
	if mesh == nil || !mesh.valid() || visit == nil {
		return FramedMeshRayIEEEProgress{}, ErrFramedMeshRayIEEEProfile
	}
	return scanFramedTriangleSourceRayIEEELab(mesh, frame, q, visit)
}
