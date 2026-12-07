package geometry

import (
	"errors"
	"fmt"
	"math"
)

var ErrArchivedPhysicalInstancesLab = errors.New("archived physical instances lab profile")

// ArchivedPhysicalInstancesLab shares the complete immutable reference plan.
// Each instance adds only a pointer and two cell coordinates; no per-brush
// poses, geometry, materials, caches or mutable physics entities are retained.
// Its numerical candidates are distinct from native physical admission.
type ArchivedPhysicalInstancesLab struct {
	plan         *ProfiledPhysicalScenePlan
	cellX, cellY int32
}

type ArchivedBrushCandidateState uint8

// No runtime admission observations are supplied by an archived plan. Keeping
// unknown typed separately prevents it being mistaken for rejection or success.
type PhysicalNativeEligibility uint8

const PhysicalNativeEligibilityUnknown PhysicalNativeEligibility = 0

const (
	ArchivedBrushCandidateUnavailable ArchivedBrushCandidateState = iota
	ArchivedBrushCandidateGeometry
	ArchivedBrushCandidateNoGeometryInitial
	ArchivedBrushCandidateUnresolved
	ArchivedBrushCandidateNumericError
)

// ArchivedBrushCandidateLab is detached provenance plus optional numerical
// results. Model is an immutable shared catalog view, never an instantiated
// collider. ColumnLengthsMatch/ScaleAbove30 are diagnostics of Pose, not native
// eligibility. A valid candidate may have a false native column predicate.
type ArchivedBrushCandidateLab struct {
	Record                        CompiledPlacementRecord
	Reference                     PhysicalSceneBrush
	Model                         ProfiledPhysicalCatalogModel
	State                         ArchivedBrushCandidateState
	NativeEligibility             PhysicalNativeEligibility
	Matrix                        RawBrushMatrix34
	Pose                          BrushPoseIEEEResult
	Composition                   PhysicalFrameIEEEComposition
	PoseAvailable, FrameAvailable bool
}

func NewArchivedPhysicalInstancesLab(plan *ProfiledPhysicalScenePlan, cellX, cellY int32) (ArchivedPhysicalInstancesLab, error) {
	if plan == nil || plan.base == nil || plan.catalog == nil {
		return ArchivedPhysicalInstancesLab{}, ErrArchivedPhysicalInstancesLab
	}
	return ArchivedPhysicalInstancesLab{plan, cellX, cellY}, nil
}

func (p ArchivedPhysicalInstancesLab) RecordCount() int {
	if p.plan == nil {
		return 0
	}
	return int(p.plan.Coverage().Records)
}

func (p ArchivedPhysicalInstancesLab) Record(row int) (CompiledPlacementRecord, error) {
	if p.plan == nil {
		return CompiledPlacementRecord{}, ErrArchivedPhysicalInstancesLab
	}
	return p.plan.Record(row)
}

// Candidate follows archived reference coverage before evaluating any floats.
// Tagged absence and unresolved references keep raw words and never fabricate
// a pose/part/frame. A decal or invalid row returns an error. Numeric errors
// retain the reference/model and are never converted into geometry misses.
func (p ArchivedPhysicalInstancesLab) Candidate(row int) (ArchivedBrushCandidateLab, error) {
	if p.plan == nil {
		return ArchivedBrushCandidateLab{}, ErrArchivedPhysicalInstancesLab
	}
	record, err := p.plan.Record(row)
	if err != nil || record.Kind != CompiledPlacementBrush {
		return ArchivedBrushCandidateLab{}, ErrArchivedPhysicalInstancesLab
	}
	ref, err := p.plan.Brush(row)
	if err != nil {
		return ArchivedBrushCandidateLab{}, err
	}
	c := ArchivedBrushCandidateLab{Record: record, Reference: ref}
	switch ref.Status {
	case PhysicalSceneNoGeometryInitialSimple:
		c.Model, err = p.plan.catalog.Model(int(ref.CatalogRow))
		c.State = ArchivedBrushCandidateNoGeometryInitial
		return c, err
	case PhysicalSceneCatalogued:
		c.Model, err = p.plan.catalog.Model(int(ref.CatalogRow))
		if err != nil {
			return c, err
		}
	default:
		c.State = ArchivedBrushCandidateUnresolved
		return c, nil
	}
	frame, err := deriveArchivedBrushFrameLab(ref.Placement.TransformBits, p.cellX, p.cellY, row)
	c.Matrix, c.Pose, c.Composition = frame.Matrix, frame.Pose, frame.Composition
	c.PoseAvailable, c.FrameAvailable = frame.PoseAvailable, frame.FrameAvailable
	if err != nil {
		c.State = ArchivedBrushCandidateNumericError
		return c, err
	}
	c.State = ArchivedBrushCandidateGeometry
	return c, nil
}

// Shared numerical recipe for the V2 and explicit compiled-single V3 profiles.
// This helper neither evaluates Node matrices nor decides native admission.
type archivedBrushFrameLab struct {
	Matrix                        RawBrushMatrix34
	Pose                          BrushPoseIEEEResult
	Composition                   PhysicalFrameIEEEComposition
	PoseAvailable, FrameAvailable bool
}

func deriveArchivedBrushFrameLab(words [12]uint32, cellX, cellY int32, row int) (archivedBrushFrameLab, error) {
	var c archivedBrushFrameLab
	var err error
	for i, word := range words {
		c.Matrix[i] = math.Float32frombits(word)
	}
	// Native caller applies 32-bit SHL10 then CVTDQ2PS (signed low lane), and ADDSS on
	// all three translations. Z receives +0, which changes archived -0 to +0.
	// Go int32 left shift has the same low-32-bit result, including overflow.
	c.Matrix[3] = float32(c.Matrix[3] + float32(cellX<<10))
	c.Matrix[7] = float32(c.Matrix[7] + float32(cellY<<10))
	c.Matrix[11] = float32(c.Matrix[11] + float32(0))
	c.Pose, err = ExtractBrushPoseIEEELab(c.Matrix)
	if err != nil {
		return c, fmt.Errorf("%w: brush %d pose: %w", ErrArchivedPhysicalInstancesLab, row, err)
	}
	c.PoseAvailable = true
	// This is the demonstrated initial-simple numeric recipe: local part
	// zero/identity and runtime part scale already incorporating entity scale.
	c.Composition, err = ComposePhysicalFrameIEEELab(
		PhysicalPoseIEEE{c.Pose.EntityPose.Position, c.Pose.EntityPose.Quaternion},
		PhysicalPartPoseIEEE{Quaternion: [4]float32{0, 0, 0, 1}, Scale: c.Pose.Scale})
	if err != nil {
		return c, fmt.Errorf("%w: brush %d frame: %w", ErrArchivedPhysicalInstancesLab, row, err)
	}
	c.FrameAvailable = true
	return c, nil
}
