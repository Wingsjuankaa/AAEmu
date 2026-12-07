package geometry

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
)

func sceneRayIdentity() RawBrushMatrix34 { return RawBrushMatrix34{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0} }
func sceneRayQuery() ArchivedSceneRayLabQuery {
	return ArchivedSceneRayLabQuery{Ray: PhysicalRayIEEE{Vec3{.25, .25, 3}, Vec3{0, 0, -4}}, RecordBudget: 100, LeafBudget: 100}
}
func sceneRaySlot0(_ int, _ ArchivedBrushCandidateLab) (uint8, error) { return 1, nil }
func sceneRayContinue(ArchivedSceneRayLabContact) bool                { return true }

func sceneRayFixture(t testing.TB, models []int32, matrices []RawBrushMatrix34, decal bool, meshSlot int) ArchivedPhysicalInstancesLab {
	t.Helper()
	var sources []PhysicalCatalogSource
	box := make([]byte, 204)
	binary.LittleEndian.PutUint32(box, 1)
	in := boxRayTestInput(Vec3{}, Vec3{})
	copy(box[72:], in.Box64[:])
	for i, blob := range [][]byte{meshRayTestBlob(false, true).data, box} {
		entries := cgfbTestEntries()
		for at := range entries {
			if entries[at].id == 13 {
				entries[at].data = make([]byte, 40+len(blob))
				binary.LittleEndian.PutUint32(entries[at].data[16:], uint32(len(blob)))
				copy(entries[at].data[40:], blob)
			}
			if entries[at].id == 14 && i == 0 && meshSlot != 0 {
				cgfbTestPut(entries[at].data, 0x6c, 0)
				cgfbTestPut(entries[at].data, 0x6c+4*meshSlot, 13)
			}
		}
		raw := cgfbTestBuild(entries)
		name := []string{"mesh.cgf", "box.cgf"}[i]
		path := filepath.Join(t.TempDir(), name)
		if err := os.WriteFile(path, raw, 0600); err != nil {
			t.Fatal(err)
		}
		sources = append(sources, PhysicalCatalogSource{name, path, cgfbTestSHA(raw)})
	}
	absent := profiledCatalogSources(t)[1]
	absent.Key = "none.cgf"
	sources = append(sources, absent)
	cat, err := CompileProfiledPhysicalCatalog(sources)
	if err != nil {
		t.Fatal(err)
	}
	var payload []byte
	for row, model := range models {
		b := placementBrushFixture(model, -1)
		m := sceneRayIdentity()
		if row < len(matrices) {
			m = matrices[row]
		}
		for j, v := range m {
			binary.LittleEndian.PutUint32(b[71+4*j:], math.Float32bits(v))
		}
		payload = append(payload, b...)
	}
	if decal {
		payload = append(payload, placementDecalFixture(0)...)
	}
	cell, err := parseCompiledCellOwned(sceneCell([][260]byte{sceneName("mesh.cgf", [4]byte{}), sceneName("box.cgf", [4]byte{}), sceneName("none.cgf", [4]byte{}), sceneName("missing.cgf", [4]byte{})}, payload))
	if err != nil {
		t.Fatal(err)
	}
	placements, err := IndexCompiledPlacements(cell)
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanProfiledPhysicalSceneReferences(placements, cat)
	if err != nil {
		t.Fatal(err)
	}
	p, err := NewArchivedPhysicalInstancesLab(plan, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

func TestArchivedSceneRayLabGlobalBudgetsAndInstanceIdentity(t *testing.T) {
	p := sceneRayFixture(t, []int32{0, 0, 2}, nil, true, 0)
	q := sceneRayQuery()
	q.LeafBudget = 4
	var rows []int
	r, err := ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, func(c ArchivedSceneRayLabContact) bool { rows = append(rows, c.RecordRow); return true })
	if !errors.Is(err, ErrArchivedSceneRayLabLeafBudget) || r.LeavesProcessed != 4 || r.MeshInstances != 2 || r.HitsDelivered != 4 || r.LeafHits != 4 || r.RecordsCompleted != 1 || r.RecordsVisited != 2 || r.Complete || r.EnumerationComplete || len(rows) != 4 || rows[3] != 1 {
		t.Fatal(r, rows, err)
	}
	q.LeafBudget = 6
	r, err = ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue)
	if err != nil || !r.Complete || !r.EnumerationComplete || r.LeavesProcessed != 6 || r.MeshInstances != 2 || r.NoGeometryInitial != 1 || r.Decals != 1 || r.RecordsCompleted != 4 {
		t.Fatal(r, err)
	}
	// Exact leaf exhaustion must still classify later metadata and expose gaps.
	p = sceneRayFixture(t, []int32{0, 0, 2, 3}, nil, true, 0)
	r, err = ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue)
	if !errors.Is(err, ErrArchivedSceneRayLabCoverage) || r.Complete || !r.EnumerationComplete || r.Unresolved != 1 || r.RecordsCompleted != 5 || r.LeavesProcessed != 6 {
		t.Fatal(r, err)
	}
	// Metadata rows have an independent budget, including no-leaf scenes.
	p = sceneRayFixture(t, []int32{2, 2}, nil, true, 0)
	q.RecordBudget, q.LeafBudget = 1, 0
	r, err = ScanArchivedSceneRayCandidatesLab(p, q, func(int, ArchivedBrushCandidateLab) (uint8, error) { t.Fatal("absence selector"); return 0, nil }, sceneRayContinue)
	if !errors.Is(err, ErrArchivedSceneRayLabRecordBudget) || r.NoGeometryInitial != 1 || r.LeavesProcessed != 0 || r.RecordsVisited != 1 || r.Complete {
		t.Fatal(r, err)
	}
	q.RecordBudget = 3
	r, err = ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue)
	if err != nil || !r.Complete || r.NoGeometryInitial != 2 || r.Decals != 1 {
		t.Fatal(r, err)
	}
}

func TestArchivedSceneRayLabMeshBoxSlotsAndExplicitSelection(t *testing.T) {
	p := sceneRayFixture(t, []int32{0, 1, 0}, nil, false, 1)
	q := sceneRayQuery()
	var kinds []PhysicalKind
	r, err := ScanArchivedSceneRayCandidatesLab(p, q, func(row int, c ArchivedBrushCandidateLab) (uint8, error) {
		if c.NativeEligibility != PhysicalNativeEligibilityUnknown {
			t.Fatal("native admission invented")
		}
		if row == 2 {
			return 0, nil
		}
		if row == 0 {
			return 2, nil
		}
		return 1, nil
	}, func(c ArchivedSceneRayLabContact) bool {
		kinds = append(kinds, c.Kind)
		if c.Kind == PhysicalBox && (c.World.Point != c.Box.Points[0] || c.World.Normal != c.Box.Normal) {
			t.Fatal("box projected twice")
		}
		if c.Kind == PhysicalTriMesh && c.Slot != 1 {
			t.Fatal("slot0 hardcoded")
		}
		return true
	})
	if err != nil || !r.Complete || r.LeavesProcessed != 4 || r.MeshInstances != 1 || r.BoxInstances != 1 || r.Filtered != 1 || r.HitsDelivered != 4 || len(kinds) != 4 || kinds[3] != PhysicalBox {
		t.Fatal(r, kinds, err)
	}
	r, err = ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue)
	if err != nil || !r.Complete || r.MeshInstances != 0 || r.SlotsAbsent != 2 || r.BoxInstances != 1 {
		t.Fatal("absent selected slot is not another slot", r, err)
	}
}

func TestArchivedSceneRayLabStopsErrorsAndSharedNoAlloc(t *testing.T) {
	p := sceneRayFixture(t, []int32{0, 1}, nil, false, 0)
	q := sceneRayQuery()
	for _, at := range []int{1, 4} {
		n := 0
		r, err := ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, func(ArchivedSceneRayLabContact) bool { n++; return n < at })
		if !errors.Is(err, ErrArchivedSceneRayLabStopped) || r.Complete || r.EnumerationComplete || r.HitsDelivered != at || r.LeafHits != at {
			t.Fatal(at, r, err)
		}
	}
	selectorErr := errors.New("selector failed")
	if _, err := ScanArchivedSceneRayCandidatesLab(p, q, func(int, ArchivedBrushCandidateLab) (uint8, error) { return 0, selectorErr }, sceneRayContinue); !errors.Is(err, selectorErr) {
		t.Fatal(err)
	}
	if _, err := ScanArchivedSceneRayCandidatesLab(p, q, func(int, ArchivedBrushCandidateLab) (uint8, error) { return 16, nil }, sceneRayContinue); !errors.Is(err, ErrArchivedSceneRayLabProfile) {
		t.Fatal(err)
	}
	q.Ray.Origin.X = float32(math.NaN())
	if r, err := ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue); !errors.Is(err, ErrArchivedSceneRayLabProfile) || r.RecordsVisited != 0 {
		t.Fatal(r, err)
	}
	q = sceneRayQuery()
	run := func() {
		r, err := ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue)
		if err != nil || !r.Complete || r.LeavesProcessed != 4 {
			panic("scene scan")
		}
	}
	if n := testing.AllocsPerRun(100, run); n != 0 {
		t.Fatal(n)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				run()
			}
		}()
	}
	wg.Wait()
}

func FuzzArchivedSceneRayLab(f *testing.F) {
	p := sceneRayFixture(f, []int32{0, 1, 2, 3}, nil, true, 0)
	f.Add([]byte{5, 4, 1, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 8 {
			return
		}
		q := sceneRayQuery()
		q.RecordBudget = int(b[0] % 7)
		q.LeafBudget = int(b[1] % 10)
		q.LocalControl10 = math.Float32frombits(binary.LittleEndian.Uint32(b[4:]))
		calls := 0
		r, _ := ScanArchivedSceneRayCandidatesLab(p, q, func(int, ArchivedBrushCandidateLab) (uint8, error) { return b[2] % 32, nil }, func(ArchivedSceneRayLabContact) bool { calls++; return b[3]%2 == 0 })
		if r.RecordsVisited > q.RecordBudget || r.LeavesProcessed > q.LeafBudget || r.HitsDelivered != calls || r.LeafHits < r.HitsDelivered || r.Complete && (!r.EnumerationComplete || r.Unresolved != 0 || r.UnsupportedSlots != 0) {
			t.Fatal(r)
		}
	})
}

func TestArchivedSceneRayLabMetadataGapsAndLateError(t *testing.T) {
	nan := sceneRayIdentity()
	nan[0] = float32(math.NaN())
	p := sceneRayFixture(t, []int32{2, 3}, []RawBrushMatrix34{nan, nan}, true, 0)
	q := sceneRayQuery()
	q.LeafBudget = 0
	r, err := ScanArchivedSceneRayCandidatesLab(p, q, func(int, ArchivedBrushCandidateLab) (uint8, error) {
		t.Fatal("metadata invoked geometry selector")
		return 0, nil
	}, sceneRayContinue)
	if !errors.Is(err, ErrArchivedSceneRayLabCoverage) || !r.EnumerationComplete || r.Complete || r.NoGeometryInitial != 1 || r.Unresolved != 1 || r.Decals != 1 || r.LeavesProcessed != 0 {
		t.Fatal(r, err)
	}
	left, right := sceneRayIdentity(), sceneRayIdentity()
	left[3] = -3e38
	right[3] = 3e38
	p = sceneRayFixture(t, []int32{0, 0}, []RawBrushMatrix34{left, right}, false, 0)
	q = sceneRayQuery()
	q.Ray.Origin.X = -3e38
	r, err = ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue)
	if !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) || r.Complete || r.EnumerationComplete || r.RecordsVisited != 2 || r.RecordsCompleted != 1 || r.LeafHits != 3 || r.HitsDelivered != 3 {
		t.Fatal("late ray projection error", r, err)
	}
	// A frame derived by the public candidate recipe can project the ray and
	// two contacts finitely, then overflow only the third world contact.
	large := RawBrushMatrix34{1, 0, 0, 0, 0, 2, 4.5e19, 0, 0, 0, 1, 0}
	p = sceneRayFixture(t, []int32{0}, []RawBrushMatrix34{large}, false, 0)
	c, err := p.Candidate(0)
	if err != nil || !c.FrameAvailable {
		t.Fatal("finite numeric frame", err)
	}
	q = sceneRayQuery()
	q.Ray = PhysicalRayIEEE{Vec3{.25, float32(.25 / c.Composition.Frame.Basis[4]), float32(3 / c.Composition.Frame.Basis[8])}, Vec3{0, 0, float32(-4 / c.Composition.Frame.Basis[8])}}
	r, err = ScanArchivedSceneRayCandidatesLab(p, q, sceneRaySlot0, sceneRayContinue)
	if !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) || r.Complete || r.EnumerationComplete || r.LeavesProcessed != 3 || r.LeafHits != 3 || r.HitsDelivered != 2 || r.RecordsCompleted != 0 {
		t.Fatal("partial world contacts", r, err)
	}
	// Defensive consumer handling of a future unsupported kind, without
	// conflating it with an absent slot or a leaf-budget interruption.
	p = sceneRayFixture(t, []int32{0, 1}, nil, false, 0)
	p.plan.catalog.physical.blobs[0].kind = PhysicalKind(99)
	r, err = ScanArchivedSceneRayCandidatesLab(p, sceneRayQuery(), sceneRaySlot0, sceneRayContinue)
	if !errors.Is(err, ErrArchivedSceneRayLabCoverage) || !r.EnumerationComplete || r.Complete || r.UnsupportedSlots != 1 || r.BoxInstances != 1 {
		t.Fatal(r, err)
	}
}

func TestArchivedSceneRayLabIndependentSceneCorpus(t *testing.T) {
	var corpus struct {
		Schema    int `json:"schema_version"`
		Instances int `json:"geometry_instances"`
		Cases     []struct {
			Name     string    `json:"name"`
			Ray      [6]uint32 `json:"world_ray_words"`
			Control  uint32    `json:"control10_word"`
			Mask     uint8     `json:"slot_mask"`
			Count    int       `json:"candidate_count"`
			Leaves   int       `json:"total_leaves"`
			Contacts []struct {
				Row         int                     `json:"record_row"`
				Slot        uint8                   `json:"slot"`
				Kind        PhysicalKind            `json:"kind"`
				Triangle    *int                    `json:"triangle"`
				Leaf        [10]uint32              `json:"leaf_output_words"`
				Fraction    *uint32                 `json:"fraction_word"`
				Point       [3]uint32               `json:"world_point_words"`
				Normal      [3]uint32               `json:"world_normal_words"`
				Material    *byte                   `json:"material_raw"`
				NormalState TriangleNormalIEEEState `json:"normal_state"`
			} `json:"expected_candidates"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_SCENE_RAY_VECTORS"), &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != 1 || corpus.Instances != 84 || len(corpus.Cases) != 3 {
		t.Fatal("scene corpus provenance")
	}
	cell, err := LoadCompiledObjectCell(os.Getenv("ZONEGO_BRUSH_PLACEMENT_CELL"), "29582ca10169c83d22cbca1273f17bc8ac10bcd5a4351e7ba32e8d51d352f819")
	if err != nil {
		t.Fatal(err)
	}
	placements, err := IndexCompiledPlacements(cell)
	if err != nil {
		t.Fatal(err)
	}
	cat, err := LoadProfiledPhysicalCatalog(os.Getenv("ZONEGO_ARCHIVED_INSTANCES_CATALOG"), "dc9e7311c63e0e72ab430bb17b26deef62df4594f2ed3cf36007f85b18e354b0")
	if err != nil {
		t.Fatal(err)
	}
	plan, err := PlanProfiledPhysicalSceneReferences(placements, cat)
	if err != nil {
		t.Fatal(err)
	}
	instances, err := NewArchivedPhysicalInstancesLab(plan, 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	total := 0
	for _, fixture := range corpus.Cases {
		f := func(i int) float32 { return math.Float32frombits(fixture.Ray[i]) }
		q := ArchivedSceneRayLabQuery{Ray: PhysicalRayIEEE{Vec3{f(0), f(1), f(2)}, Vec3{f(3), f(4), f(5)}}, LocalControl10: math.Float32frombits(fixture.Control), RecordBudget: 181, LeafBudget: fixture.Leaves}
		at := 0
		r, err := ScanArchivedSceneRayCandidatesLab(instances, q, func(int, ArchivedBrushCandidateLab) (uint8, error) { return fixture.Mask, nil }, func(c ArchivedSceneRayLabContact) bool {
			if at >= len(fixture.Contacts) {
				t.Fatal(fixture.Name, "extra candidate")
			}
			e := fixture.Contacts[at]
			at++
			var raw [10]uint32
			var fraction float32
			if c.Kind == PhysicalTriMesh {
				raw = c.Mesh.Leaf.RawOutputWords()
				fraction = c.Mesh.Leaf.DerivedFraction
				if e.Triangle == nil || c.Mesh.Triangle != *e.Triangle || c.Mesh.NormalState != e.NormalState || c.Mesh.MaterialPresent != (e.Material != nil) || e.Material != nil && c.Mesh.MaterialRaw != *e.Material {
					t.Fatal(fixture.Name, "mesh provenance", at)
				}
			} else {
				raw = c.Box.RawOutputWords()
				fraction = c.Box.DerivedFraction
				if e.Triangle != nil {
					t.Fatal("box acquired face")
				}
			}
			point := [3]uint32{math.Float32bits(c.World.Point.X), math.Float32bits(c.World.Point.Y), math.Float32bits(c.World.Point.Z)}
			normal := [3]uint32{math.Float32bits(c.World.Normal.X), math.Float32bits(c.World.Normal.Y), math.Float32bits(c.World.Normal.Z)}
			if c.RecordRow != e.Row || c.Slot != e.Slot || c.Kind != e.Kind || raw != e.Leaf || point != e.Point || normal != e.Normal || e.Fraction != nil && math.Float32bits(fraction) != *e.Fraction {
				t.Fatal(fixture.Name, "candidate bits", at, c.RecordRow, e.Row)
			}
			return true
		})
		if !errors.Is(err, ErrArchivedSceneRayLabCoverage) || r.Complete || !r.EnumerationComplete || r.RecordsCompleted != 181 || r.GeometryCandidates != 84 || r.MeshInstances != 55 || r.BoxInstances != 29 || r.NoGeometryInitial != 22 || r.Unresolved != 10 || r.Decals != 65 || r.LeavesProcessed != fixture.Leaves || r.HitsDelivered != fixture.Count || at != fixture.Count {
			t.Fatal(fixture.Name, r, at, err)
		}
		total += at
	}
	if total != 15 {
		t.Fatal("candidate corpus count", total)
	}
}
