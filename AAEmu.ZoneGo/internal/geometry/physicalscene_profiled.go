package geometry

// Only V2 opt-in APIs produce this status. Existing V1 values/JSON stay unchanged.
const PhysicalSceneNoGeometryInitialSimple PhysicalSceneReferenceStatus = 4

type ProfiledPhysicalSceneCoverage struct {
	Records, BrushRecords, DecalRecords                                                                      uint32
	ModelNames, ReferencedModelNames                                                                         uint32
	GeometryModelNames, NoGeometryInitialModelNames, MissingModelNames, UnsupportedModelNames                uint32
	BrushWithGeometry, BrushNoGeometryInitial, BrushMissingModel, BrushUnsupportedName, BrushAbsentReference uint32
	AllBrushReferencesResolved, AllBrushGeometryPresent                                                      bool
}

// The V1 plan is private to this V2 wrapper. Its single 8B/name index is reused
// with global V2 rows; no alias to that private V1 plan is published.
type ProfiledPhysicalScenePlan struct {
	base     *PhysicalScenePlan
	catalog  *ProfiledPhysicalCatalog
	coverage ProfiledPhysicalSceneCoverage
}

func PlanProfiledPhysicalSceneReferences(p *CompiledPlacements, c *ProfiledPhysicalCatalog) (*ProfiledPhysicalScenePlan, error) {
	if c == nil {
		return nil, ErrPhysicalScene
	}
	base, e := planPhysicalSceneReferences(p, c.physical, true)
	if e != nil {
		return nil, e
	}
	old := base.Coverage()
	plan := &ProfiledPhysicalScenePlan{base: base, catalog: c, coverage: ProfiledPhysicalSceneCoverage{Records: old.Records, BrushRecords: old.BrushRecords, DecalRecords: old.DecalRecords, ModelNames: old.ModelNames, ReferencedModelNames: old.ReferencedModelNames, GeometryModelNames: old.CataloguedModelNames, MissingModelNames: old.MissingModelNames, UnsupportedModelNames: old.UnsupportedModelNames, BrushWithGeometry: old.BrushCatalogued, BrushMissingModel: old.BrushMissingModel, BrushUnsupportedName: old.BrushUnsupportedName, BrushAbsentReference: old.BrushAbsentReference}}
	lookup := make(map[string]int32, c.NoGeometryModelCount())
	for row := c.GeometryModelCount(); row < c.ModelCount(); row++ {
		m, _ := c.Model(row)
		s, e := m.Source()
		if e != nil {
			return nil, ErrPhysicalScene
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
			return nil, ErrPhysicalScene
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
		plan.coverage.NoGeometryInitialModelNames++
		plan.coverage.MissingModelNames--
		plan.coverage.BrushNoGeometryInitial += name.brushes
		plan.coverage.BrushMissingModel -= name.brushes
	}
	plan.coverage.AllBrushReferencesResolved = plan.coverage.BrushWithGeometry+plan.coverage.BrushNoGeometryInitial == plan.coverage.BrushRecords
	plan.coverage.AllBrushGeometryPresent = plan.coverage.BrushWithGeometry == plan.coverage.BrushRecords
	return plan, nil
}
func (p *ProfiledPhysicalScenePlan) Coverage() ProfiledPhysicalSceneCoverage {
	if p == nil {
		return ProfiledPhysicalSceneCoverage{}
	}
	return p.coverage
}
func (p *ProfiledPhysicalScenePlan) IndexBytes() int {
	if p == nil {
		return 0
	}
	return p.base.IndexBytes()
}
func (p *ProfiledPhysicalScenePlan) status(row int32, s PhysicalSceneReferenceStatus) PhysicalSceneReferenceStatus {
	if row >= int32(p.catalog.GeometryModelCount()) {
		return PhysicalSceneNoGeometryInitialSimple
	}
	return s
}
func (p *ProfiledPhysicalScenePlan) ModelName(row int) (PhysicalSceneModelName, error) {
	if p == nil {
		return PhysicalSceneModelName{}, ErrPhysicalScene
	}
	n, e := p.base.ModelName(row)
	if e != nil {
		return n, e
	}
	n.Status = p.status(n.CatalogRow, n.Status)
	return n, nil
}
func (p *ProfiledPhysicalScenePlan) Record(row int) (CompiledPlacementRecord, error) {
	if p == nil {
		return CompiledPlacementRecord{}, ErrPhysicalScene
	}
	return p.base.Record(row)
}
func (p *ProfiledPhysicalScenePlan) Brush(row int) (PhysicalSceneBrush, error) {
	if p == nil {
		return PhysicalSceneBrush{}, ErrPhysicalScene
	}
	b, e := p.base.Brush(row)
	if e != nil {
		return b, e
	}
	b.Status = p.status(b.CatalogRow, b.Status)
	return b, nil
}
func (p *ProfiledPhysicalScenePlan) Decal(row int) (CompiledDecalPlacement, error) {
	if p == nil {
		return CompiledDecalPlacement{}, ErrPhysicalScene
	}
	return p.base.Decal(row)
}

// The bool means reference resolved, including a tagged absence model. Callers
// must inspect Profile/Physical presence, not reinterpret it as a collider bool.
func (p *ProfiledPhysicalScenePlan) ModelForBrush(row int) (ProfiledPhysicalCatalogModel, bool, error) {
	b, e := p.Brush(row)
	if e != nil {
		return ProfiledPhysicalCatalogModel{}, false, e
	}
	if b.Status != PhysicalSceneCatalogued && b.Status != PhysicalSceneNoGeometryInitialSimple {
		return ProfiledPhysicalCatalogModel{}, false, nil
	}
	m, e := p.catalog.Model(int(b.CatalogRow))
	return m, e == nil, e
}
func (p *ProfiledPhysicalScenePlan) RequireAllBrushGeometry() error {
	if p == nil {
		return ErrPhysicalScene
	}
	if !p.coverage.AllBrushGeometryPresent {
		return ErrPhysicalSceneCoverage
	}
	return nil
}
func (p *ProfiledPhysicalScenePlan) RequireAllBrushReferencesResolved() error {
	if p == nil {
		return ErrPhysicalScene
	}
	if !p.coverage.AllBrushReferencesResolved {
		return ErrPhysicalSceneCoverage
	}
	return nil
}
