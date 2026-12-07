package geometry

import (
	"bytes"
	"errors"
	"unicode/utf8"
)

var ErrPhysicalScene = errors.New("invalid archived physical scene reference plan")
var ErrPhysicalSceneCoverage = errors.New("archived brushes lack catalog models")

// Status describes catalog reference coverage only, never runtime readiness,
// native collider selection, final transforms or material-surface availability.
type PhysicalSceneReferenceStatus uint8

const (
	PhysicalSceneCatalogued PhysicalSceneReferenceStatus = iota
	PhysicalSceneMissingModel
	PhysicalSceneUnsupportedName
	PhysicalSceneAbsentReference
)

func (s PhysicalSceneReferenceStatus) String() string {
	switch s {
	case PhysicalSceneNoGeometryInitialSimple:
		return "NoGeometryInInitialSimpleLoadProfile"
	case PhysicalSceneCatalogued:
		return "catalogued"
	case PhysicalSceneMissingModel:
		return "missing_catalog_model"
	case PhysicalSceneUnsupportedName:
		return "unsupported_name_profile"
	case PhysicalSceneAbsentReference:
		return "absent_archived_reference"
	default:
		return "invalid_status"
	}
}

// One 8-byte entry per StatObj name; no per-placement index or copied payload.
// A nonnegative catalog row is a match; -1/-2 encode missing/unsupported names.
type physicalSceneName struct {
	catalog int32
	brushes uint32
}

type PhysicalSceneCoverage struct {
	Records, BrushRecords, DecalRecords                                            uint32
	ModelNames, ReferencedModelNames                                               uint32
	CataloguedModelNames, MissingModelNames, UnsupportedModelNames                 uint32
	BrushCatalogued, BrushMissingModel, BrushUnsupportedName, BrushAbsentReference uint32
	AllBrushModelsCatalogued                                                       bool
}

// PhysicalScenePlan shares its existing immutable owners. It resolves exact
// archived name keys to catalog rows but builds no instances or physics scene.
type PhysicalScenePlan struct {
	placements *CompiledPlacements
	catalog    *PhysicalCatalog
	names      []physicalSceneName
	coverage   PhysicalSceneCoverage
}

// NameRaw includes the opaque four-byte prefix and all post-NUL padding.
// KeyBytes counts only the bounded C-string starting at +4. A zero length is
// unsupported in this portable profile, not an invented empty/default model.
type PhysicalSceneModelName struct {
	Index           uint32
	NameRaw         [260]byte
	KeyBytes        uint16
	NameIssue       string
	BrushReferences uint32
	Status          PhysicalSceneReferenceStatus
	CatalogRow      int32
}

func (n PhysicalSceneModelName) Key() (string, bool) {
	if n.KeyBytes == 0 || n.KeyBytes > 255 {
		return "", false
	}
	return string(n.NameRaw[4 : 4+int(n.KeyBytes)]), true
}

// Placement is unchanged archived data, including negative references and all
// raw f32 words. CatalogRow is -1 unless Status is PhysicalSceneCatalogued.
type PhysicalSceneBrush struct {
	Placement  CompiledBrushPlacement
	Status     PhysicalSceneReferenceStatus
	CatalogRow int32
}

// The original 30161ce0 consumer addresses row*0x104+4. Prefix bytes are
// uninterpreted and ignored for lookup. NUL within the remaining 256 bytes and
// valid UTF-8 are additional bounded catalog-key policies, not native guarantees.
func physicalSceneKeyLength(raw *[260]byte) int {
	n := bytes.IndexByte(raw[4:], 0)
	if n <= 0 || !utf8.Valid(raw[4:4+n]) {
		return 0
	}
	return n
}

func physicalSceneNameIssue(raw *[260]byte) string {
	n := bytes.IndexByte(raw[4:], 0)
	if n == 0 {
		return "empty_archived_name_native_skips_lookup"
	}
	if n < 0 {
		return "no_nul_within_path256_portable_gate"
	}
	if !utf8.Valid(raw[4 : 4+n]) {
		return "non_utf8_catalog_key_portable_gate"
	}
	return ""
}

func physicalSceneStatus(index int32) PhysicalSceneReferenceStatus {
	if index >= 0 {
		return PhysicalSceneCatalogued
	}
	if index == -1 {
		return PhysicalSceneMissingModel
	}
	return PhysicalSceneUnsupportedName
}

// PlanPhysicalSceneReferences validates all lookups and counts before publishing
// a plan. Missing models remain diagnostic results; they do not erase records.
// Exact bytes are matched without path/case/extension normalization or fallback.
func PlanPhysicalSceneReferences(p *CompiledPlacements, c *PhysicalCatalog) (*PhysicalScenePlan, error) {
	return planPhysicalSceneReferences(p, c, false)
}

// Only the tagged V2 caller permits an absent physical V1 block.
func planPhysicalSceneReferences(p *CompiledPlacements, c *PhysicalCatalog, permitEmpty bool) (*PhysicalScenePlan, error) {
	if p == nil || p.cell == nil || len(p.cell.data) == 0 || !permitEmpty && (c == nil || c.ModelCount() == 0) {
		return nil, ErrPhysicalScene
	}
	count, e := p.cell.NameCount(CompiledCellStatObjects)
	if e != nil {
		return nil, ErrPhysicalScene
	}
	plan := &PhysicalScenePlan{placements: p, catalog: c, names: make([]physicalSceneName, count)}
	lookup := make(map[string]int32, c.ModelCount())
	for row := 0; row < c.ModelCount(); row++ {
		m, e := c.Model(row)
		if e != nil {
			return nil, ErrPhysicalScene
		}
		source, e := m.Source()
		if e != nil {
			return nil, ErrPhysicalScene
		}
		lookup[source.Key] = int32(row)
	}
	for row := range plan.names {
		raw, e := p.cell.NameRaw(CompiledCellStatObjects, row)
		if e != nil {
			return nil, ErrPhysicalScene
		}
		n := physicalSceneKeyLength(&raw)
		index := int32(-2)
		if n != 0 {
			var ok bool
			index, ok = lookup[string(raw[4:4+n])]
			if !ok {
				index = -1
			}
		}
		plan.names[row].catalog = index
		switch physicalSceneStatus(index) {
		case PhysicalSceneCatalogued:
			plan.coverage.CataloguedModelNames++
		case PhysicalSceneMissingModel:
			plan.coverage.MissingModelNames++
		case PhysicalSceneUnsupportedName:
			plan.coverage.UnsupportedModelNames++
		}
	}
	plan.coverage.Records = uint32(p.RecordCount())
	plan.coverage.ModelNames = uint32(count)
	for row := 0; row < p.RecordCount(); row++ {
		record, e := p.Record(row)
		if e != nil {
			return nil, ErrPhysicalScene
		}
		if record.Kind == CompiledPlacementDecal {
			plan.coverage.DecalRecords++
			continue
		}
		if record.Kind != CompiledPlacementBrush {
			return nil, ErrPhysicalScene
		}
		plan.coverage.BrushRecords++
		brush, e := p.Brush(row)
		if e != nil {
			return nil, ErrPhysicalScene
		}
		if brush.StatObjectIndex < 0 {
			plan.coverage.BrushAbsentReference++
			continue
		}
		if uint64(brush.StatObjectIndex) >= uint64(len(plan.names)) {
			return nil, ErrPhysicalScene
		}
		name := &plan.names[brush.StatObjectIndex]
		if name.brushes == 0 {
			plan.coverage.ReferencedModelNames++
		}
		name.brushes++
		switch physicalSceneStatus(name.catalog) {
		case PhysicalSceneCatalogued:
			plan.coverage.BrushCatalogued++
		case PhysicalSceneMissingModel:
			plan.coverage.BrushMissingModel++
		case PhysicalSceneUnsupportedName:
			plan.coverage.BrushUnsupportedName++
		}
	}
	plan.coverage.AllBrushModelsCatalogued = plan.coverage.BrushCatalogued == plan.coverage.BrushRecords
	return plan, nil
}

func (p *PhysicalScenePlan) Coverage() PhysicalSceneCoverage {
	if p == nil {
		return PhysicalSceneCoverage{}
	}
	return p.coverage
}
func (p *PhysicalScenePlan) IndexBytes() int {
	if p == nil {
		return 0
	}
	return len(p.names) * 8
}
func (p *PhysicalScenePlan) ModelName(row int) (PhysicalSceneModelName, error) {
	if p == nil || row < 0 || row >= len(p.names) {
		return PhysicalSceneModelName{}, ErrPhysicalScene
	}
	entry := p.names[row]
	raw, e := p.placements.cell.NameRaw(CompiledCellStatObjects, row)
	if e != nil {
		return PhysicalSceneModelName{}, ErrPhysicalScene
	}
	n := physicalSceneKeyLength(&raw)
	catalogRow := entry.catalog
	if catalogRow < 0 {
		catalogRow = -1
	}
	return PhysicalSceneModelName{uint32(row), raw, uint16(n), physicalSceneNameIssue(&raw), entry.brushes, physicalSceneStatus(entry.catalog), catalogRow}, nil
}
func (p *PhysicalScenePlan) Record(row int) (CompiledPlacementRecord, error) {
	if p == nil {
		return CompiledPlacementRecord{}, ErrPhysicalScene
	}
	return p.placements.Record(row)
}
func (p *PhysicalScenePlan) Brush(row int) (PhysicalSceneBrush, error) {
	if p == nil {
		return PhysicalSceneBrush{}, ErrPhysicalScene
	}
	b, e := p.placements.Brush(row)
	if e != nil {
		return PhysicalSceneBrush{}, e
	}
	r := PhysicalSceneBrush{Placement: b, Status: PhysicalSceneAbsentReference, CatalogRow: -1}
	if b.StatObjectIndex >= 0 {
		index := p.names[b.StatObjectIndex].catalog
		r.Status = physicalSceneStatus(index)
		if index >= 0 {
			r.CatalogRow = index
		}
	}
	return r, nil
}
func (p *PhysicalScenePlan) Decal(row int) (CompiledDecalPlacement, error) {
	if p == nil {
		return CompiledDecalPlacement{}, ErrPhysicalScene
	}
	return p.placements.Decal(row)
}
func (p *PhysicalScenePlan) PhysicalForBrush(row int) (PhysicalCatalogModel, bool, error) {
	b, e := p.Brush(row)
	if e != nil {
		return PhysicalCatalogModel{}, false, e
	}
	if b.Status != PhysicalSceneCatalogued {
		return PhysicalCatalogModel{}, false, nil
	}
	m, e := p.catalog.Model(int(b.CatalogRow))
	return m, e == nil, e
}

// This gate is only complete brush-to-catalog reference coverage. Even success
// does not certify runtime geometry, transformations, surface maps or readiness.
func (p *PhysicalScenePlan) RequireAllBrushModels() error {
	if p == nil {
		return ErrPhysicalScene
	}
	if !p.coverage.AllBrushModelsCatalogued {
		return ErrPhysicalSceneCoverage
	}
	return nil
}
