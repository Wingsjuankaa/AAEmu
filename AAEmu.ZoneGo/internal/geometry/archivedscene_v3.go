package geometry

// V3 keeps exact archived references while independently classifying embedded,
// external and conditional absence data. Coverage is never native admission.
type ArchivedPhysicalSceneV3Coverage struct {
	ProfiledPhysicalSceneCoverage
	EmbeddedModelNames, ExternalModelNames, MixedModelNames uint32
	BrushEmbedded, BrushExternal, BrushMixed                uint32
}
type ArchivedPhysicalSceneV3Plan struct {
	base     *PhysicalScenePlan
	catalog  *ArchivedPhysicalCatalogV3
	coverage ArchivedPhysicalSceneV3Coverage
}

func PlanArchivedPhysicalSceneV3References(p *CompiledPlacements, c *ArchivedPhysicalCatalogV3) (*ArchivedPhysicalSceneV3Plan, error) {
	if c == nil || c.ModelCount() == 0 {
		return nil, ErrPhysicalScene
	}
	base, e := planPhysicalSceneReferences(p, nil, true)
	if e != nil {
		return nil, e
	}
	old := base.Coverage()
	plan := &ArchivedPhysicalSceneV3Plan{base: base, catalog: c, coverage: ArchivedPhysicalSceneV3Coverage{ProfiledPhysicalSceneCoverage: ProfiledPhysicalSceneCoverage{Records: old.Records, BrushRecords: old.BrushRecords, DecalRecords: old.DecalRecords, ModelNames: old.ModelNames, ReferencedModelNames: old.ReferencedModelNames, MissingModelNames: old.MissingModelNames, UnsupportedModelNames: old.UnsupportedModelNames, BrushMissingModel: old.BrushMissingModel, BrushUnsupportedName: old.BrushUnsupportedName, BrushAbsentReference: old.BrushAbsentReference}}}
	lookup := make(map[string]int32, c.ModelCount())
	for row := 0; row < c.ModelCount(); row++ {
		m, _ := c.Model(row)
		s, e := m.Source()
		if e != nil {
			return nil, e
		}
		lookup[s.Key] = int32(row)
	}
	for row := range base.names {
		name := &base.names[row]
		if name.catalog != -1 {
			continue
		}
		raw, e := p.cell.NameRaw(CompiledCellStatObjects, row)
		if e != nil {
			return nil, e
		}
		n := physicalSceneKeyLength(&raw)
		if n == 0 {
			continue
		}
		model, ok := lookup[string(raw[4:4+n])]
		if !ok {
			continue
		}
		name.catalog = model
		m, _ := c.Model(int(model))
		plan.coverage.MissingModelNames--
		plan.coverage.BrushMissingModel -= name.brushes
		switch m.DataKind() {
		case ArchivedPhysicalConditionalAbsence:
			plan.coverage.NoGeometryInitialModelNames++
			plan.coverage.BrushNoGeometryInitial += name.brushes
		case ArchivedPhysicalEmbedded:
			plan.coverage.EmbeddedModelNames++
			plan.coverage.BrushEmbedded += name.brushes
			plan.coverage.GeometryModelNames++
			plan.coverage.BrushWithGeometry += name.brushes
		case ArchivedPhysicalExternal:
			plan.coverage.ExternalModelNames++
			plan.coverage.BrushExternal += name.brushes
			plan.coverage.GeometryModelNames++
			plan.coverage.BrushWithGeometry += name.brushes
		case ArchivedPhysicalMixed:
			plan.coverage.MixedModelNames++
			plan.coverage.BrushMixed += name.brushes
			plan.coverage.GeometryModelNames++
			plan.coverage.BrushWithGeometry += name.brushes
		default:
			return nil, ErrPhysicalScene
		}
	}
	plan.coverage.AllBrushReferencesResolved = plan.coverage.BrushWithGeometry+plan.coverage.BrushNoGeometryInitial == plan.coverage.BrushRecords
	plan.coverage.AllBrushGeometryPresent = plan.coverage.BrushWithGeometry == plan.coverage.BrushRecords
	return plan, nil
}
func (p *ArchivedPhysicalSceneV3Plan) Coverage() ArchivedPhysicalSceneV3Coverage {
	if p == nil {
		return ArchivedPhysicalSceneV3Coverage{}
	}
	return p.coverage
}
func (p *ArchivedPhysicalSceneV3Plan) IndexBytes() int {
	if p == nil {
		return 0
	}
	return p.base.IndexBytes()
}
func (p *ArchivedPhysicalSceneV3Plan) status(row int32, s PhysicalSceneReferenceStatus) PhysicalSceneReferenceStatus {
	if row >= 0 {
		m, e := p.catalog.Model(int(row))
		if e == nil && m.DataKind() == ArchivedPhysicalConditionalAbsence {
			return PhysicalSceneNoGeometryInitialSimple
		}
	}
	return s
}
func (p *ArchivedPhysicalSceneV3Plan) ModelName(row int) (PhysicalSceneModelName, error) {
	if p == nil {
		return PhysicalSceneModelName{}, ErrPhysicalScene
	}
	n, e := p.base.ModelName(row)
	if e == nil {
		n.Status = p.status(n.CatalogRow, n.Status)
	}
	return n, e
}
func (p *ArchivedPhysicalSceneV3Plan) Record(row int) (CompiledPlacementRecord, error) {
	if p == nil {
		return CompiledPlacementRecord{}, ErrPhysicalScene
	}
	return p.base.Record(row)
}
func (p *ArchivedPhysicalSceneV3Plan) Brush(row int) (PhysicalSceneBrush, error) {
	if p == nil {
		return PhysicalSceneBrush{}, ErrPhysicalScene
	}
	b, e := p.base.Brush(row)
	if e == nil {
		b.Status = p.status(b.CatalogRow, b.Status)
	}
	return b, e
}
func (p *ArchivedPhysicalSceneV3Plan) Decal(row int) (CompiledDecalPlacement, error) {
	if p == nil {
		return CompiledDecalPlacement{}, ErrPhysicalScene
	}
	return p.base.Decal(row)
}

// Resolved includes conditional absence. The bool is not a collider result.
func (p *ArchivedPhysicalSceneV3Plan) ModelForBrush(row int) (ArchivedPhysicalCatalogV3Model, bool, error) {
	b, e := p.Brush(row)
	if e != nil {
		return ArchivedPhysicalCatalogV3Model{}, false, e
	}
	if b.Status != PhysicalSceneCatalogued && b.Status != PhysicalSceneNoGeometryInitialSimple {
		return ArchivedPhysicalCatalogV3Model{}, false, nil
	}
	m, e := p.catalog.Model(int(b.CatalogRow))
	return m, e == nil, e
}
func (p *ArchivedPhysicalSceneV3Plan) RequireAllBrushReferencesResolved() error {
	if p == nil {
		return ErrPhysicalScene
	}
	if !p.coverage.AllBrushReferencesResolved {
		return ErrPhysicalSceneCoverage
	}
	return nil
}
func (p *ArchivedPhysicalSceneV3Plan) RequireAllBrushGeometry() error {
	if p == nil {
		return ErrPhysicalScene
	}
	if !p.coverage.AllBrushGeometryPresent {
		return ErrPhysicalSceneCoverage
	}
	return nil
}

// A cell descriptor shares the full immutable plan; no per-brush pose, Node
// matrix, CMesh or geometry copy is retained. Numerical frames follow the
// explicit successful fresh compiled-single profile, not mutable runtime state.
type ArchivedPhysicalInstancesV3Lab struct {
	plan         *ArchivedPhysicalSceneV3Plan
	cellX, cellY int32
}
type ArchivedBrushCandidateV3Lab struct {
	Record                        CompiledPlacementRecord
	Reference                     PhysicalSceneBrush
	Model                         ArchivedPhysicalCatalogV3Model
	State                         ArchivedBrushCandidateState
	NativeEligibility             PhysicalNativeEligibility
	Matrix                        RawBrushMatrix34
	Pose                          BrushPoseIEEEResult
	Composition                   PhysicalFrameIEEEComposition
	PoseAvailable, FrameAvailable bool
}

func NewArchivedPhysicalInstancesV3Lab(plan *ArchivedPhysicalSceneV3Plan, cellX, cellY int32) (ArchivedPhysicalInstancesV3Lab, error) {
	if plan == nil || plan.base == nil || plan.catalog == nil {
		return ArchivedPhysicalInstancesV3Lab{}, ErrArchivedPhysicalInstancesLab
	}
	return ArchivedPhysicalInstancesV3Lab{plan, cellX, cellY}, nil
}
func (p ArchivedPhysicalInstancesV3Lab) RecordCount() int {
	if p.plan == nil {
		return 0
	}
	return int(p.plan.Coverage().Records)
}
func (p ArchivedPhysicalInstancesV3Lab) Record(row int) (CompiledPlacementRecord, error) {
	if p.plan == nil {
		return CompiledPlacementRecord{}, ErrArchivedPhysicalInstancesLab
	}
	return p.plan.Record(row)
}
func (p ArchivedPhysicalInstancesV3Lab) Candidate(row int) (ArchivedBrushCandidateV3Lab, error) {
	if p.plan == nil {
		return ArchivedBrushCandidateV3Lab{}, ErrArchivedPhysicalInstancesLab
	}
	record, e := p.plan.Record(row)
	if e != nil || record.Kind != CompiledPlacementBrush {
		return ArchivedBrushCandidateV3Lab{}, ErrArchivedPhysicalInstancesLab
	}
	ref, e := p.plan.Brush(row)
	if e != nil {
		return ArchivedBrushCandidateV3Lab{}, e
	}
	c := ArchivedBrushCandidateV3Lab{Record: record, Reference: ref}
	switch ref.Status {
	case PhysicalSceneNoGeometryInitialSimple:
		c.Model, e = p.plan.catalog.Model(int(ref.CatalogRow))
		c.State = ArchivedBrushCandidateNoGeometryInitial
		return c, e
	case PhysicalSceneCatalogued:
		c.Model, e = p.plan.catalog.Model(int(ref.CatalogRow))
		if e != nil {
			return c, e
		}
	default:
		c.State = ArchivedBrushCandidateUnresolved
		return c, nil
	}
	frame, e := deriveArchivedBrushFrameLab(ref.Placement.TransformBits, p.cellX, p.cellY, row)
	c.Matrix, c.Pose, c.Composition = frame.Matrix, frame.Pose, frame.Composition
	c.PoseAvailable, c.FrameAvailable = frame.PoseAvailable, frame.FrameAvailable
	if e != nil {
		c.State = ArchivedBrushCandidateNumericError
		return c, e
	}
	c.State = ArchivedBrushCandidateGeometry
	// A compound has several physical frames. Keep the detached entity pose,
	// but require PartFrame rather than advertising one flattened model frame.
	if c.Model.SourceProfile() == ArchivedPhysicalCompiledCompoundIdentityBasis {
		c.FrameAvailable = false
		c.Composition = PhysicalFrameIEEEComposition{}
	}
	return c, nil
}
