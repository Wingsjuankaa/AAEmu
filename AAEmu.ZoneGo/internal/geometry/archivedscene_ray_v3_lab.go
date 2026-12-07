package geometry

import (
	"errors"
	"fmt"
)

type ArchivedSceneRayV3LabSelect func(recordRow int, candidate ArchivedBrushCandidateV3Lab) (uint8, error)

// Per-slot data kind distinguishes an external source from the embedded kernel.
// Slot always names the requested reference, even when payload aliases use the
// first canonical source slot. Embedded mesh/Box contact contracts stay exact.
type ArchivedSceneRayV3LabContact struct {
	ArchivedSceneRayLabContact
	DataKind       ArchivedPhysicalDataKind
	ProfilePartRow uint32
	ArchivedNodeID int32
}

// Explicit V3 laboratory enumeration. This preserves V2 budgets, partial-result
// and coverage semantics while dispatching genuine archived external inputs to
// their typed shared triangle kernel. It never creates a fake PhysicalBlob.
func ScanArchivedSceneRayCandidatesV3Lab(instances ArchivedPhysicalInstancesV3Lab, q ArchivedSceneRayLabQuery, selectSlots ArchivedSceneRayV3LabSelect, visit func(ArchivedSceneRayV3LabContact) bool) (ArchivedSceneRayLabProgress, error) {
	var p ArchivedSceneRayLabProgress
	if instances.plan == nil || selectSlots == nil || visit == nil || q.RecordBudget < 0 || q.LeafBudget < 0 || q.LeafBudget > MaxArchivedSceneRayLabLeaves {
		return p, ErrArchivedSceneRayLabProfile
	}
	for _, v := range [...]float32{q.Ray.Origin.X, q.Ray.Origin.Y, q.Ray.Origin.Z, q.Ray.Delta.X, q.Ray.Delta.Y, q.Ray.Delta.Z, q.LocalControl10} {
		if !physicalFrameFinite(v) {
			return p, ErrArchivedSceneRayLabProfile
		}
	}
	p.RecordsTotal = instances.RecordCount()
	for row := 0; row < p.RecordsTotal; row++ {
		if p.RecordsVisited == q.RecordBudget {
			return p, ErrArchivedSceneRayLabRecordBudget
		}
		p.RecordsVisited++
		r, err := instances.Record(row)
		if err != nil {
			return p, err
		}
		if r.Kind == CompiledPlacementDecal {
			p.Decals++
			p.RecordsCompleted++
			continue
		}
		c, err := instances.Candidate(row)
		if err != nil {
			return p, fmt.Errorf("%w: record %d: %w", ErrArchivedSceneRayLabProfile, row, err)
		}
		switch c.State {
		case ArchivedBrushCandidateNoGeometryInitial:
			p.NoGeometryInitial++
			p.RecordsCompleted++
			continue
		case ArchivedBrushCandidateUnresolved:
			p.Unresolved++
			p.RecordsCompleted++
			continue
		case ArchivedBrushCandidateGeometry:
			p.GeometryCandidates++
		default:
			return p, ErrArchivedSceneRayLabProfile
		}
		mask, err := selectSlots(row, c)
		if err != nil {
			return p, fmt.Errorf("%w: selector record %d: %w", ErrArchivedSceneRayLabProfile, row, err)
		}
		if mask&0xf0 != 0 {
			return p, ErrArchivedSceneRayLabProfile
		}
		if mask == 0 {
			p.Filtered++
			p.RecordsCompleted++
			continue
		}
		for partRow := 0; partRow < c.Model.PartCount(); partRow++ {
			part, err := c.Model.Part(partRow)
			if err != nil {
				return p, err
			}
			var frame PhysicalFrameIEEEComposition
			frameReady := false
			for slot := 0; slot < 4; slot++ {
				if mask&(1<<slot) == 0 {
					continue
				}
				p.SlotsSelected++
				blob, present, err := part.Physical(slot)
				if err != nil {
					return p, err
				}
				ext, external, extErr := part.External(slot)
				if extErr != nil {
					return p, extErr
				}
				if !present && !external {
					p.SlotsAbsent++
					continue
				}
				if !frameReady {
					frame, err = c.PartFrame(partRow)
					if err != nil {
						return p, fmt.Errorf("%w: record %d part %d: %w", ErrArchivedSceneRayLabProfile, row, partRow, err)
					}
					frameReady = true
				}
				if external {
					if present {
						return p, ErrArchivedSceneRayLabProfile
					}
					remaining := q.LeafBudget - p.LeavesProcessed
					if remaining == 0 {
						return p, ErrArchivedSceneRayLabLeafBudget
					}
					if remaining > MaxPhysicalTriangles {
						remaining = MaxPhysicalTriangles
					}
					p.MeshInstances++
					mesh, scanErr := ScanFramedExternalMeshRayIEEELab(ext, frame.Frame, FramedMeshRayIEEEQuery{Ray: q.Ray, LocalControl10: q.LocalControl10, TriangleBudget: remaining}, func(hit FramedMeshRayIEEEContact) bool {
						p.HitsDelivered++
						return visit(ArchivedSceneRayV3LabContact{ArchivedSceneRayLabContact: ArchivedSceneRayLabContact{RecordRow: row, Slot: uint8(slot), Kind: PhysicalTriMesh, Mesh: hit.Local, World: hit.World}, DataKind: ArchivedPhysicalExternal, ProfilePartRow: uint32(partRow), ArchivedNodeID: part.Node().NodeChunk.ID})
					})
					p.LeavesProcessed += mesh.Mesh.TrianglesProcessed
					p.LeafHits += mesh.Mesh.HitsDelivered
					if scanErr != nil {
						if errors.Is(scanErr, ErrMeshRayIEEEBudget) {
							return p, ErrArchivedSceneRayLabLeafBudget
						}
						if errors.Is(scanErr, ErrMeshRayIEEEStopped) {
							return p, ErrArchivedSceneRayLabStopped
						}
						return p, fmt.Errorf("%w: record %d slot %d: %w", ErrArchivedSceneRayLabProfile, row, slot, scanErr)
					}
					continue
				}
				if blob.Kind() != PhysicalTriMesh && blob.Kind() != PhysicalBox {
					p.UnsupportedSlots++
					continue
				}
				remaining := q.LeafBudget - p.LeavesProcessed
				if remaining == 0 {
					return p, ErrArchivedSceneRayLabLeafBudget
				}
				if blob.Kind() == PhysicalTriMesh {
					p.MeshInstances++
					if remaining > MaxPhysicalTriangles {
						remaining = MaxPhysicalTriangles
					}
					mesh, scanErr := ScanFramedMeshRayIEEELab(blob, frame.Frame, FramedMeshRayIEEEQuery{
						Ray: q.Ray, LocalControl10: q.LocalControl10, TriangleBudget: remaining,
					}, func(hit FramedMeshRayIEEEContact) bool {
						p.HitsDelivered++
						return visit(ArchivedSceneRayV3LabContact{ArchivedSceneRayLabContact: ArchivedSceneRayLabContact{RecordRow: row, Slot: uint8(slot), Kind: PhysicalTriMesh, Mesh: hit.Local, World: hit.World}, DataKind: ArchivedPhysicalEmbedded, ProfilePartRow: uint32(partRow), ArchivedNodeID: part.Node().NodeChunk.ID})
					})
					p.LeavesProcessed += mesh.Mesh.TrianglesProcessed
					p.LeafHits += mesh.Mesh.HitsDelivered
					if scanErr != nil {
						if errors.Is(scanErr, ErrMeshRayIEEEBudget) {
							return p, ErrArchivedSceneRayLabLeafBudget
						}
						if errors.Is(scanErr, ErrMeshRayIEEEStopped) {
							return p, ErrArchivedSceneRayLabStopped
						}
						return p, fmt.Errorf("%w: record %d slot %d: %w", ErrArchivedSceneRayLabProfile, row, slot, scanErr)
					}
				} else {
					p.BoxInstances++
					box, hit, err := IntersectFramedBoxRayIEEELab(blob, frame.Frame, q.Ray)
					if err != nil {
						return p, fmt.Errorf("%w: record %d slot %d: %w", ErrArchivedSceneRayLabProfile, row, slot, err)
					}
					p.LeavesProcessed++
					if hit {
						p.LeafHits++
						p.HitsDelivered++
						if !visit(ArchivedSceneRayV3LabContact{ArchivedSceneRayLabContact: ArchivedSceneRayLabContact{RecordRow: row, Slot: uint8(slot), Kind: PhysicalBox, Box: box.NativeLeaf,
							World: PhysicalContactIEEE{Point: box.NativeLeaf.Points[0], Normal: box.NativeLeaf.Normal}}, DataKind: ArchivedPhysicalEmbedded, ProfilePartRow: uint32(partRow), ArchivedNodeID: part.Node().NodeChunk.ID}) {
							return p, ErrArchivedSceneRayLabStopped
						}
					}
				}
			}
		}
		p.RecordsCompleted++
	}
	p.EnumerationComplete = true
	if p.Unresolved != 0 || p.UnsupportedSlots != 0 {
		return p, ErrArchivedSceneRayLabCoverage
	}
	p.Complete = true
	return p, nil
}
