package geometry

import (
	"errors"
	"fmt"
)

var ErrArchivedSceneRayLabProfile = errors.New("archived scene ray lab profile")
var ErrArchivedSceneRayLabRecordBudget = errors.New("archived scene ray record budget exhausted")
var ErrArchivedSceneRayLabLeafBudget = errors.New("archived scene ray leaf budget exhausted")
var ErrArchivedSceneRayLabStopped = errors.New("archived scene ray visitor stopped")
var ErrArchivedSceneRayLabCoverage = errors.New("archived scene ray unresolved or unsupported geometry")

const MaxArchivedSceneRayLabLeaves = 10_000_000

type ArchivedSceneRayLabQuery struct {
	Ray                      PhysicalRayIEEE
	LocalControl10           float32
	RecordBudget, LeafBudget int
}

// Selection is explicit and independent of native masks/materials/admission.
// Return a four-bit slot mask; zero excludes this geometry candidate from the
// laboratory query scope. Tagged absence/gaps/decals are classified separately
// and never passed to this filter or silently converted to geometry misses.
type ArchivedSceneRayLabSelect func(recordRow int, candidate ArchivedBrushCandidateLab) (uint8, error)

// Mesh.Leaf is local and World projects its point/normal. Box.NativeLeaf is
// already world-space; it must not be projected again. Only the field selected
// by Kind is valid. RecordRow/Slot preserve per-instance provenance, including
// repeated instances of the same shared blob.
type ArchivedSceneRayLabContact struct {
	RecordRow int
	Slot      uint8
	Kind      PhysicalKind
	Mesh      MeshRayIEEEContact
	Box       BoxRayIEEEResult
	World     PhysicalContactIEEE
}

type ArchivedSceneRayLabProgress struct {
	RecordsTotal, RecordsVisited, RecordsCompleted                      int
	Decals, NoGeometryInitial, Unresolved, GeometryCandidates, Filtered int
	SlotsSelected, SlotsAbsent, UnsupportedSlots                        int
	MeshInstances, BoxInstances, LeavesProcessed                        int
	LeafHits, HitsDelivered                                             int
	EnumerationComplete, Complete                                       bool
}

// ScanArchivedSceneRayCandidatesLab is an exhaustive bounded laboratory
// algorithm over immutable archived instances, not native BVH/World query
// selection. Both budgets are global across all records, slots and instances.
// Metadata-only records consume RecordBudget even when no leaves are queried.
// Complete with nil error proves exhaustion of selected supported geometry
// and absence of unresolved references, under the explicit initial-simple
// offline profile. NativeEligibility remains unknown; no World miss/readiness
// follows. Earlier callbacks on any error/interruption are not rolled back.
func ScanArchivedSceneRayCandidatesLab(instances ArchivedPhysicalInstancesLab, q ArchivedSceneRayLabQuery, selectSlots ArchivedSceneRayLabSelect, visit func(ArchivedSceneRayLabContact) bool) (ArchivedSceneRayLabProgress, error) {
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
		for slot := 0; slot < 4; slot++ {
			if mask&(1<<slot) == 0 {
				continue
			}
			p.SlotsSelected++
			blob, present, err := c.Model.Physical(slot)
			if err != nil {
				return p, err
			}
			if !present {
				p.SlotsAbsent++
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
				mesh, scanErr := ScanFramedMeshRayIEEELab(blob, c.Composition.Frame, FramedMeshRayIEEEQuery{
					Ray: q.Ray, LocalControl10: q.LocalControl10, TriangleBudget: remaining,
				}, func(hit FramedMeshRayIEEEContact) bool {
					p.HitsDelivered++
					return visit(ArchivedSceneRayLabContact{RecordRow: row, Slot: uint8(slot), Kind: PhysicalTriMesh, Mesh: hit.Local, World: hit.World})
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
				box, hit, err := IntersectFramedBoxRayIEEELab(blob, c.Composition.Frame, q.Ray)
				if err != nil {
					return p, fmt.Errorf("%w: record %d slot %d: %w", ErrArchivedSceneRayLabProfile, row, slot, err)
				}
				p.LeavesProcessed++
				if hit {
					p.LeafHits++
					p.HitsDelivered++
					if !visit(ArchivedSceneRayLabContact{RecordRow: row, Slot: uint8(slot), Kind: PhysicalBox, Box: box.NativeLeaf,
						World: PhysicalContactIEEE{Point: box.NativeLeaf.Points[0], Normal: box.NativeLeaf.Normal}}) {
						return p, ErrArchivedSceneRayLabStopped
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
