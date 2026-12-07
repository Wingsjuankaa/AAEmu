package geometry

import (
	"errors"
	"testing"
)

func TestProfiledPhysicalSceneSeparatesGeometryAbsenceAndGaps(t *testing.T) {
	catalog, _ := profiledCatalogFixture(t)
	names := [][260]byte{sceneName("archive/physical.cgf", [4]byte{1, 2, 3, 4}), sceneName("archive/ordinary.cgf", [4]byte{9, 8, 7, 6}), sceneName("Archive/ordinary.cgf", [4]byte{}), sceneName("unknown.cgf", [4]byte{})}
	var payload []byte
	for _, i := range []int32{0, 1, 1, 2, 3, -1} {
		payload = append(payload, placementBrushFixture(i, -2147483648)...)
	}
	payload = append(payload, placementDecalFixture(0xfa000000)...)
	cell, e := parseCompiledCellOwned(sceneCell(names, payload))
	if e != nil {
		t.Fatal(e)
	}
	placements, e := IndexCompiledPlacements(cell)
	if e != nil {
		t.Fatal(e)
	}
	v1, e := PlanPhysicalSceneReferences(placements, catalog.physical)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := PlanProfiledPhysicalSceneReferences(placements, catalog)
	if e != nil {
		t.Fatal(e)
	}
	cov := plan.Coverage()
	if cov.Records != 7 || cov.BrushRecords != 6 || cov.DecalRecords != 1 || cov.BrushWithGeometry != 1 || cov.BrushNoGeometryInitial != 2 || cov.BrushMissingModel != 2 || cov.BrushAbsentReference != 1 || cov.AllBrushGeometryPresent || cov.AllBrushReferencesResolved || cov.GeometryModelNames != 1 || cov.NoGeometryInitialModelNames != 1 || cov.MissingModelNames != 2 {
		t.Fatalf("coverage %+v", cov)
	}
	if v1.Coverage().BrushCatalogued != 1 || v1.Coverage().BrushMissingModel != 4 || plan.IndexBytes() != 8*len(names) {
		t.Fatal("V1 changed or duplicate name index")
	}
	for row := 0; row < placements.RecordCount(); row++ {
		r, e := plan.Record(row)
		old, _ := placements.Record(row)
		if e != nil || r != old {
			t.Fatal("placement dropped")
		}
	}
	for _, row := range []int{1, 2} {
		m, ok, e := plan.ModelForBrush(row)
		if e != nil || !ok || m.Profile() != PhysicalModelNoGeometryInitialSimple {
			t.Fatal("absence reference not resolved")
		}
		b, e := plan.Brush(row)
		raw, _ := placements.Brush(row)
		if e != nil || b.Status != PhysicalSceneNoGeometryInitialSimple || b.Placement != raw {
			t.Fatal("absence changed raw placement")
		}
		for j := 0; j < 4; j++ {
			p, ok, e := m.Physical(j)
			if e != nil || ok || p != nil {
				t.Fatal("absence became collider")
			}
		}
	}
	m, e := plan.ModelName(1)
	if e != nil || m.NameRaw[:4][0] != 9 || m.Status != PhysicalSceneNoGeometryInitialSimple || m.BrushReferences != 2 || m.CatalogRow != 1 {
		t.Fatal("+4 name/status/provenance")
	}
	if _, ok, e := plan.ModelForBrush(3); e != nil || ok {
		t.Fatal("casefold matched")
	}
	if !errors.Is(plan.RequireAllBrushGeometry(), ErrPhysicalSceneCoverage) || !errors.Is(plan.RequireAllBrushReferencesResolved(), ErrPhysicalSceneCoverage) {
		t.Fatal("gaps hidden")
	}
	if _, _, e := plan.ModelForBrush(6); e == nil {
		t.Fatal("decal promoted")
	}
}
func TestProfiledPhysicalSceneResolvedIsNotGeometryGate(t *testing.T) {
	sources := profiledCatalogSources(t)
	catalog, e := CompileProfiledPhysicalCatalog(sources[1:])
	if e != nil {
		t.Fatal(e)
	}
	raw := sceneCell([][260]byte{sceneName("archive/ordinary.cgf", [4]byte{})}, placementBrushFixture(0, -1))
	cell, e := parseCompiledCellOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacements(cell)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := PlanProfiledPhysicalSceneReferences(p, catalog)
	if e != nil {
		t.Fatal(e)
	}
	if !plan.Coverage().AllBrushReferencesResolved || plan.Coverage().AllBrushGeometryPresent || plan.RequireAllBrushReferencesResolved() != nil || !errors.Is(plan.RequireAllBrushGeometry(), ErrPhysicalSceneCoverage) {
		t.Fatal("tagged absence counted as geometry")
	}
	if catalog.physical != nil || plan.Coverage().BrushWithGeometry != 0 || plan.Coverage().BrushNoGeometryInitial != 1 {
		t.Fatal("absence-only scene fabricated geometry")
	}
	if _, e = PlanPhysicalSceneReferences(p, nil); e == nil {
		t.Fatal("V1 empty catalog gate changed")
	}
}
