package geometry

import (
	"bytes"
	"errors"
	"sync"
	"testing"
	"unsafe"
)

func sceneName(key string, prefix [4]byte) [260]byte {
	var raw [260]byte
	copy(raw[:4], prefix[:])
	copy(raw[4:], key)
	return raw
}
func sceneCell(names [][260]byte, payload []byte) []byte {
	b := placementCellFixture(len(names), 1, compiledNodeFixture(0, payload))
	for i, raw := range names {
		copy(b[4+i*260:], raw[:])
	}
	return b
}
func scenePlanFixture(t testing.TB) (*PhysicalScenePlan, *CompiledPlacements, *PhysicalCatalog) {
	t.Helper()
	catalog, _ := physicalCatalogFixture(t)
	names := [][260]byte{sceneName("archive/a.cgf", [4]byte{0xde, 0xad, 0xbe, 0xef}), sceneName("Archive/a.cgf", [4]byte{}), sceneName(string([]byte{255}), [4]byte{}), {}, sceneName("archive/b.cgf", [4]byte{})}
	var payload []byte
	for _, index := range []int32{0, 1, 2, 3, -7, 0} {
		payload = append(payload, placementBrushFixture(index, -2147483648)...)
	}
	payload = append(payload, placementDecalFixture(0xfa000000)...)
	c, e := parseCompiledCellOwned(sceneCell(names, payload))
	if e != nil {
		t.Fatal(e)
	}
	p, e := IndexCompiledPlacements(c)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := PlanPhysicalSceneReferences(p, catalog)
	if e != nil {
		t.Fatal(e)
	}
	return plan, p, catalog
}
func TestPhysicalSceneCoveragePreservesEveryRecordAndGap(t *testing.T) {
	plan, p, catalog := scenePlanFixture(t)
	want := PhysicalSceneCoverage{Records: 7, BrushRecords: 6, DecalRecords: 1, ModelNames: 5, ReferencedModelNames: 4, CataloguedModelNames: 2, MissingModelNames: 1, UnsupportedModelNames: 2, BrushCatalogued: 2, BrushMissingModel: 1, BrushUnsupportedName: 2, BrushAbsentReference: 1}
	if plan.Coverage() != want {
		t.Fatalf("coverage %+v", plan.Coverage())
	}
	if !errors.Is(plan.RequireAllBrushModels(), ErrPhysicalSceneCoverage) {
		t.Fatal("gaps disappeared")
	}
	if plan.placements != p || plan.catalog != catalog || unsafe.Sizeof(physicalSceneName{}) != 8 || plan.IndexBytes() != 40 {
		t.Fatal("owners duplicated or excessive index")
	}
	states := []PhysicalSceneReferenceStatus{PhysicalSceneCatalogued, PhysicalSceneMissingModel, PhysicalSceneUnsupportedName, PhysicalSceneUnsupportedName, PhysicalSceneAbsentReference, PhysicalSceneCatalogued}
	for row, want := range states {
		r, e := plan.Record(row)
		original, _ := p.Record(row)
		if e != nil || r != original {
			t.Fatal("record metadata changed")
		}
		b, e := plan.Brush(row)
		raw, _ := p.Brush(row)
		if e != nil || b.Placement != raw || b.Status != want {
			t.Fatal("brush bits/references/status", row, b, e)
		}
		if raw.MaterialIndex != -2147483648 || raw.BoundsBits[1] != 0x7fc12345 || raw.TransformBits[0] != 0x80000000 {
			t.Fatal("raw archived bits normalized")
		}
		m, ok, e := plan.PhysicalForBrush(row)
		if e != nil || ok != (want == PhysicalSceneCatalogued) {
			t.Fatal("physical availability")
		}
		if ok {
			source, _ := m.Source()
			if source.Key != "archive/a.cgf" {
				t.Fatal("wrong catalog row")
			}
			q, _, _ := m.Physical(0)
			direct, _ := catalog.Model(0)
			dp, _, _ := direct.Physical(0)
			if q != dp {
				t.Fatal("stream per instance copied")
			}
		} else if b.CatalogRow != -1 {
			t.Fatal("fabricated row for gap")
		}
	}
	d, e := plan.Decal(6)
	original, _ := p.Decal(6)
	if e != nil || d != original || d.MaterialWord != 0xfa000000 {
		t.Fatal("decal changed")
	}
	if _, _, e := plan.PhysicalForBrush(6); e == nil {
		t.Fatal("decal promoted to physical brush")
	}
	if _, e := plan.Brush(6); e == nil {
		t.Fatal("decal treated as brush")
	}
	if _, e := plan.Decal(0); e == nil {
		t.Fatal("brush treated as decal")
	}
}
func TestPhysicalSceneNamesExactCStringPlusFourAndRawTail(t *testing.T) {
	plan, _, _ := scenePlanFixture(t)
	m, e := plan.ModelName(0)
	if e != nil {
		t.Fatal(e)
	}
	key, ok := m.Key()
	if !ok || key != "archive/a.cgf" || m.NameRaw[0] != 0xde || m.BrushReferences != 2 || m.Status != PhysicalSceneCatalogued || m.CatalogRow != 0 {
		t.Fatal("prefix became key/gate")
	}
	m.NameRaw[4] ^= 255
	again, _ := plan.ModelName(0)
	if m.NameRaw == again.NameRaw {
		t.Fatal("name mutable alias")
	}
	for row, issue := range map[int]string{2: "non_utf8_catalog_key_portable_gate", 3: "empty_archived_name_native_skips_lookup"} {
		n, _ := plan.ModelName(row)
		if n.NameIssue != issue {
			t.Fatal("hidden name gate")
		}
		if _, ok := n.Key(); ok {
			t.Fatal("fabricated key")
		}
	}
	missing, _ := plan.ModelName(1)
	if missing.Status != PhysicalSceneMissingModel {
		t.Fatal("case folded")
	}
	unused, _ := plan.ModelName(4)
	if unused.BrushReferences != 0 || unused.Status != PhysicalSceneCatalogued {
		t.Fatal("unused table row omitted")
	}
	catalog, _ := physicalCatalogFixture(t)
	valid := sceneName("archive/a.cgf", [4]byte{9, 8, 7, 6})
	valid[200] = 0xff
	unterminated := [260]byte{}
	for i := 4; i < 260; i++ {
		unterminated[i] = 'a'
	}
	for _, row := range []struct {
		raw    [260]byte
		status PhysicalSceneReferenceStatus
		issue  string
	}{{valid, PhysicalSceneCatalogued, ""}, {unterminated, PhysicalSceneUnsupportedName, "no_nul_within_path256_portable_gate"}, {sceneName("archive\\a.cgf", [4]byte{}), PhysicalSceneMissingModel, ""}, {sceneName("archive/a", [4]byte{}), PhysicalSceneMissingModel, ""}} {
		c, e := parseCompiledCellOwned(sceneCell([][260]byte{row.raw}, placementBrushFixture(0, -1)))
		if e != nil {
			t.Fatal(e)
		}
		p, e := IndexCompiledPlacements(c)
		if e != nil {
			t.Fatal(e)
		}
		plan, e := PlanPhysicalSceneReferences(p, catalog)
		if e != nil {
			t.Fatal(e)
		}
		n, _ := plan.ModelName(0)
		if n.NameRaw != row.raw || n.Status != row.status || n.NameIssue != row.issue {
			t.Fatal("path normalization, tail loss or hidden gate")
		}
	}
}
func TestPhysicalSceneCompleteReferencesAndEmptyCellRemainOnlyDiagnostics(t *testing.T) {
	catalog, _ := physicalCatalogFixture(t)
	for _, payload := range [][]byte{append(placementBrushFixture(0, -1), placementDecalFixture(0)...), nil} {
		c, e := parseCompiledCellOwned(sceneCell([][260]byte{sceneName("archive/a.cgf", [4]byte{})}, payload))
		if e != nil {
			t.Fatal(e)
		}
		p, e := IndexCompiledPlacements(c)
		if e != nil {
			t.Fatal(e)
		}
		plan, e := PlanPhysicalSceneReferences(p, catalog)
		if e != nil {
			t.Fatal(e)
		}
		if !plan.Coverage().AllBrushModelsCatalogued || plan.RequireAllBrushModels() != nil {
			t.Fatal("complete reference set rejected")
		}
		if plan.Coverage().Records != uint32(p.RecordCount()) {
			t.Fatal("empty records were fabricated")
		}
	}
}
func TestPhysicalSceneBoundsOwnershipConcurrentAndNoConsumerAllocations(t *testing.T) {
	plan, p, c := scenePlanFixture(t)
	for _, pair := range []struct {
		p *CompiledPlacements
		c *PhysicalCatalog
	}{{nil, c}, {p, nil}, {&CompiledPlacements{}, c}} {
		if plan, e := PlanPhysicalSceneReferences(pair.p, pair.c); e == nil || plan != nil {
			t.Fatal("invalid owners")
		}
	}
	for _, row := range []int{-1, 5} {
		if _, e := plan.ModelName(row); e == nil {
			t.Fatal("name bounds")
		}
	}
	for _, row := range []int{-1, 7} {
		if _, e := plan.Record(row); e == nil {
			t.Fatal("record bounds")
		}
		if _, e := plan.Brush(row); e == nil {
			t.Fatal("brush bounds")
		}
		if _, _, e := plan.PhysicalForBrush(row); e == nil {
			t.Fatal("physical bounds")
		}
	}
	var nilPlan *PhysicalScenePlan
	if nilPlan.IndexBytes() != 0 || nilPlan.Coverage() != (PhysicalSceneCoverage{}) || nilPlan.RequireAllBrushModels() == nil {
		t.Fatal("nil plan")
	}
	if _, e := nilPlan.ModelName(0); e == nil {
		t.Fatal("nil name")
	}
	if _, e := nilPlan.Record(0); e == nil {
		t.Fatal("nil record")
	}
	if _, e := nilPlan.Brush(0); e == nil {
		t.Fatal("nil brush")
	}
	if _, e := nilPlan.Decal(0); e == nil {
		t.Fatal("nil decal")
	}
	beforeCell := append([]byte(nil), p.cell.data...)
	beforePack := append([]byte(nil), c.data...)
	if n := testing.AllocsPerRun(1000, func() {
		_, _ = plan.Record(0)
		_, _ = plan.Brush(0)
		_, _, _ = plan.PhysicalForBrush(0)
		_, _ = plan.Decal(6)
		_ = plan.Coverage()
	}); n != 0 {
		t.Fatalf("per brush allocations %g", n)
	}
	var wg sync.WaitGroup
	failed := make(chan bool, 8)
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				m, ok, e := plan.PhysicalForBrush(0)
				if e != nil || !ok {
					failed <- true
					return
				}
				n := m.Node()
				n.NameRaw[0] ^= 255
				b, e := plan.Brush(0)
				if e != nil || b.Status != PhysicalSceneCatalogued {
					failed <- true
					return
				}
				b.Placement.TransformBits[0] ^= 255
			}
		}()
	}
	wg.Wait()
	close(failed)
	for range failed {
		t.Fatal("concurrent lookup changed")
	}
	if !bytes.Equal(beforeCell, p.cell.data) || !bytes.Equal(beforePack, c.data) {
		t.Fatal("shared inputs mutated")
	}
}
func FuzzPhysicalSceneReferences(f *testing.F) {
	catalog, _ := physicalCatalogFixture(f)
	f.Add(sceneCell([][260]byte{sceneName("archive/a.cgf", [4]byte{})}, append(placementBrushFixture(0, -1), placementDecalFixture(0)...)))
	f.Add([]byte{0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, raw []byte) {
		if len(raw) > 1024*1024 {
			return
		}
		cell, e := parseCompiledCellOwned(raw)
		if e != nil {
			return
		}
		p, e := IndexCompiledPlacements(cell)
		if e != nil {
			return
		}
		plan, e := PlanPhysicalSceneReferences(p, catalog)
		if e != nil {
			t.Fatal(e)
		}
		s := plan.Coverage()
		if s.BrushCatalogued+s.BrushMissingModel+s.BrushUnsupportedName+s.BrushAbsentReference != s.BrushRecords || s.BrushRecords+s.DecalRecords != s.Records {
			t.Fatal("coverage skipped records")
		}
		for row := 0; row < p.RecordCount(); row++ {
			record, _ := plan.Record(row)
			if record.Kind == CompiledPlacementBrush {
				if _, e := plan.Brush(row); e != nil {
					t.Fatal(e)
				}
				_, _, _ = plan.PhysicalForBrush(row)
			} else {
				if _, e := plan.Decal(row); e != nil {
					t.Fatal(e)
				}
			}
		}
	})
}
