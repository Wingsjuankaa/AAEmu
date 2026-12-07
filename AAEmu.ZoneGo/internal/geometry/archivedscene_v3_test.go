package geometry

import (
	"encoding/binary"
	"errors"
	"math"
	"os"
	"path/filepath"
	"sync"
	"testing"
	"unsafe"
)

func sceneV3ExternalSource(t testing.TB) PhysicalCatalogSource {
	t.Helper()
	raw := cmpdExternal(true)
	_, positions := cgfbTestLocate(raw, 9)
	for i, v := range [6]Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}, {0, 1, 1}} {
		for j, f := range [3]float32{v.X, v.Y, v.Z} {
			catalogPut(raw, positions+40+12*i+4*j, math.Float32bits(f))
		}
	}
	path := filepath.Join(t.TempDir(), "external.cgf")
	if e := os.WriteFile(path, raw, 0600); e != nil {
		t.Fatal(e)
	}
	return PhysicalCatalogSource{"extra/external.cgf", path, cgfbTestSHA(raw)}
}
func sceneV3Fixture(t testing.TB, models []int32, matrices []RawBrushMatrix34, decal bool, sourceEdit ...func([]byte)) (ArchivedPhysicalInstancesV3Lab, ArchivedPhysicalInstancesLab) {
	t.Helper()
	legacyModels := append([]int32(nil), models...)
	for i, v := range legacyModels {
		if v >= 4 {
			legacyModels[i] = 3
		}
	}
	old := sceneRayFixture(t, legacyModels, matrices, decal, 0)
	base := old.plan.catalog
	source := sceneV3ExternalSource(t)
	if len(sourceEdit) != 0 {
		raw, e := os.ReadFile(source.Path)
		if e != nil {
			t.Fatal(e)
		}
		sourceEdit[0](raw)
		if e = os.WriteFile(source.Path, raw, 0600); e != nil {
			t.Fatal(e)
		}
		source.SHA256 = cgfbTestSHA(raw)
	}
	catalog, e := CompileArchivedPhysicalCatalogV3(base, []PhysicalCatalogSource{source})
	if e != nil {
		t.Fatal(e)
	}
	var payload []byte
	for row, model := range models {
		b := placementBrushFixture(model, -1)
		m := sceneRayIdentity()
		if row < len(matrices) {
			m = matrices[row]
		}
		for i, f := range m {
			binary.LittleEndian.PutUint32(b[71+4*i:], math.Float32bits(f))
		}
		payload = append(payload, b...)
	}
	if decal {
		payload = append(payload, placementDecalFixture(0)...)
	}
	names := [][260]byte{sceneName("mesh.cgf", [4]byte{}), sceneName("box.cgf", [4]byte{}), sceneName("none.cgf", [4]byte{}), sceneName("missing.cgf", [4]byte{}), sceneName("extra/external.cgf", [4]byte{}), sceneName("Extra/external.cgf", [4]byte{})}
	cell, e := parseCompiledCellOwned(sceneCell(names, payload))
	if e != nil {
		t.Fatal(e)
	}
	placements, e := IndexCompiledPlacements(cell)
	if e != nil {
		t.Fatal(e)
	}
	plan, e := PlanArchivedPhysicalSceneV3References(placements, catalog)
	if e != nil {
		t.Fatal(e)
	}
	instances, e := NewArchivedPhysicalInstancesV3Lab(plan, 0, 0)
	if e != nil {
		t.Fatal(e)
	}
	return instances, old
}
func sceneV3Slot0(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return 1, nil }
func sceneV3Continue(ArchivedSceneRayV3LabContact) bool            { return true }

func TestArchivedPhysicalSceneV3ReferencesAndFramePolicy(t *testing.T) {
	nan := sceneRayIdentity()
	nan[0] = math.Float32frombits(0x7fc12345)
	models := []int32{0, 1, 2, 3, 4, 4, -1, 5}
	matrices := []RawBrushMatrix34{sceneRayIdentity(), sceneRayIdentity(), nan, nan, sceneRayIdentity(), sceneRayIdentity(), nan, nan}
	// The V2 constructor deliberately receives only its original valid names.
	// Extra V3 names are introduced after that base/legacy fixture is constructed.
	p, _ := sceneV3Fixture(t, models, matrices, true)
	cov := p.plan.Coverage()
	if cov.Records != 9 || cov.BrushRecords != 8 || cov.DecalRecords != 1 || cov.BrushWithGeometry != 4 || cov.BrushEmbedded != 2 || cov.BrushExternal != 2 || cov.BrushNoGeometryInitial != 1 || cov.BrushMissingModel != 2 || cov.BrushAbsentReference != 1 || cov.GeometryModelNames != 3 || cov.ExternalModelNames != 1 || cov.EmbeddedModelNames != 2 || cov.AllBrushReferencesResolved || cov.AllBrushGeometryPresent {
		t.Fatalf("coverage %+v", cov)
	}
	if p.plan.IndexBytes() != 6*8 || unsafe.Sizeof(p) != 16 {
		t.Fatal("duplicated name/instance geometry index")
	}
	for row := 0; row < p.RecordCount(); row++ {
		a, e := p.Record(row)
		b, be := p.plan.base.placements.Record(row)
		if e != nil || be != nil || a != b {
			t.Fatal("record changed")
		}
	}
	for _, row := range []int{2, 3, 6, 7} {
		c, e := p.Candidate(row)
		if e != nil || c.PoseAvailable || c.FrameAvailable || c.NativeEligibility != PhysicalNativeEligibilityUnknown {
			t.Fatal("absence/gap evaluated floats", row, e)
		}
	}
	for _, row := range []int{4, 5} {
		c, e := p.Candidate(row)
		if e != nil || c.State != ArchivedBrushCandidateGeometry || c.Model.DataKind() != ArchivedPhysicalExternal || !c.FrameAvailable || c.Composition.Frame.Scale != 1 {
			t.Fatal("external candidate", e)
		}
		ev, ok, e := c.Model.NodeEvidence()
		if e != nil || !ok || ev.MatrixRaw34Bits[0] != 0x3f999999 {
			t.Fatal("nonidentity Node provenance")
		}
		if c.Matrix[0] != 1 {
			t.Fatal("Node was applied a second time")
		}
	}
	c1, _ := p.Candidate(4)
	c2, _ := p.Candidate(5)
	a, _, _ := c1.Model.External(0)
	b, _, _ := c2.Model.External(0)
	if a != b {
		t.Fatal("perbrush copied CMesh")
	}
	if _, e := p.Candidate(8); e == nil {
		t.Fatal("decal accepted as brush")
	}
	if _, e := p.Candidate(-1); e == nil {
		t.Fatal("negative row")
	}
	if !errors.Is(p.plan.RequireAllBrushGeometry(), ErrPhysicalSceneCoverage) || !errors.Is(p.plan.RequireAllBrushReferencesResolved(), ErrPhysicalSceneCoverage) {
		t.Fatal("missing references certified")
	}
}
func TestArchivedPhysicalSceneV3ExternalSlotsBudgetsAndContacts(t *testing.T) {
	p, _ := sceneV3Fixture(t, []int32{4, 4}, nil, true)
	q := sceneRayQuery()
	q.RecordBudget = 3
	q.LeafBudget = 8
	count := 0
	progress, e := ScanArchivedSceneRayCandidatesV3Lab(p, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return 3, nil }, func(hit ArchivedSceneRayV3LabContact) bool {
		if hit.RecordRow != count/4 || int(hit.Slot) != (count%4)/2 || hit.DataKind != ArchivedPhysicalExternal || hit.Kind != PhysicalTriMesh || hit.Mesh.Triangle != count%2 {
			t.Fatal("slot/instance/provenance", count, hit)
		}
		wantZ := float32(1 - count%2)
		if hit.World.Point.X != .25 || hit.World.Point.Y != .25 || hit.World.Point.Z != wantZ || hit.World.Normal.Z != 1 {
			t.Fatal("external frame/Node applied twice", hit.World)
		}
		count++
		return true
	})
	if e != nil || !progress.Complete || !progress.EnumerationComplete || count != 8 || progress.MeshInstances != 4 || progress.SlotsSelected != 4 || progress.SlotsAbsent != 0 || progress.LeavesProcessed != 8 || progress.Decals != 1 {
		t.Fatal("external dispatch", progress, count, e)
	}
	q.LeafBudget = 3
	progress, e = ScanArchivedSceneRayCandidatesV3Lab(p, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return 3, nil }, sceneV3Continue)
	if !errors.Is(e, ErrArchivedSceneRayLabLeafBudget) || progress.Complete || progress.EnumerationComplete || progress.LeavesProcessed != 3 || progress.HitsDelivered != 3 || progress.RecordsCompleted != 0 {
		t.Fatal("global external budget", progress, e)
	}
	q.LeafBudget = 8
	progress, e = ScanArchivedSceneRayCandidatesV3Lab(p, q, sceneV3Slot0, func(ArchivedSceneRayV3LabContact) bool { return false })
	if !errors.Is(e, ErrArchivedSceneRayLabStopped) || progress.HitsDelivered != 1 || progress.Complete || progress.EnumerationComplete {
		t.Fatal("visitor stop", progress, e)
	}
	q.RecordBudget = 1
	progress, e = ScanArchivedSceneRayCandidatesV3Lab(p, q, sceneV3Slot0, sceneV3Continue)
	if !errors.Is(e, ErrArchivedSceneRayLabRecordBudget) || progress.RecordsCompleted != 1 || progress.LeavesProcessed != 2 {
		t.Fatal("record budget", progress, e)
	}
	q.RecordBudget = 3
	progress, e = ScanArchivedSceneRayCandidatesV3Lab(p, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return 4, nil }, sceneV3Continue)
	if e != nil || !progress.Complete || progress.SlotsAbsent != 2 || progress.LeavesProcessed != 0 {
		t.Fatal("absent selected slot", progress, e)
	}
	progress, e = ScanArchivedSceneRayCandidatesV3Lab(p, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return 0x10, nil }, sceneV3Continue)
	if !errors.Is(e, ErrArchivedSceneRayLabProfile) || progress.Complete {
		t.Fatal("invalid mask", e)
	}
}
func TestArchivedPhysicalSceneV3LegacyParitySharedFramesAndNoAlloc(t *testing.T) {
	models := []int32{0, 1, 0, 2, 3, -1}
	matrices := []RawBrushMatrix34{sceneRayIdentity(), sceneRayIdentity(), brushPoseTestMatrix(-2)}
	p, old := sceneV3Fixture(t, models, matrices, true)
	for _, xy := range [][2]int32{{0, 0}, {1, -2}, {-3, 2}} {
		a, e := NewArchivedPhysicalInstancesV3Lab(p.plan, xy[0], xy[1])
		if e != nil {
			t.Fatal(e)
		}
		b, e := NewArchivedPhysicalInstancesLab(old.plan, xy[0], xy[1])
		if e != nil {
			t.Fatal(e)
		}
		for row := 0; row < len(models); row++ {
			x, xe := a.Candidate(row)
			y, ye := b.Candidate(row)
			if xe != nil || ye != nil || x.Matrix != y.Matrix || x.Pose != y.Pose || x.Composition != y.Composition || x.PoseAvailable != y.PoseAvailable || x.FrameAvailable != y.FrameAvailable || x.State != y.State {
				t.Fatal("legacy numeric candidate changed", row, xe, ye)
			}
		}
	}
	var expected []ArchivedSceneRayLabContact
	legacy, legacyErr := ScanArchivedSceneRayCandidatesLab(old, sceneRayQuery(), sceneRaySlot0, func(c ArchivedSceneRayLabContact) bool { expected = append(expected, c); return true })
	at := 0
	current, currentErr := ScanArchivedSceneRayCandidatesV3Lab(p, sceneRayQuery(), sceneV3Slot0, func(c ArchivedSceneRayV3LabContact) bool {
		if at >= len(expected) || c.ArchivedSceneRayLabContact != expected[at] || c.DataKind != ArchivedPhysicalEmbedded {
			t.Fatal("legacy contact changed", at)
		}
		at++
		return true
	})
	if !errors.Is(legacyErr, ErrArchivedSceneRayLabCoverage) || !errors.Is(currentErr, ErrArchivedSceneRayLabCoverage) || legacy != current || at != len(expected) {
		t.Fatal("legacy progress changed", legacy, current, legacyErr, currentErr)
	}
	simple, _ := sceneV3Fixture(t, []int32{4}, nil, false)
	if a := testing.AllocsPerRun(50, func() {
		_, _ = ScanArchivedSceneRayCandidatesV3Lab(simple, sceneRayQuery(), sceneV3Slot0, sceneV3Continue)
	}); a != 0 {
		t.Fatalf("external query heap allocations=%v", a)
	}
	var wg sync.WaitGroup
	for n := 0; n < 8; n++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 25; i++ {
				progress, e := ScanArchivedSceneRayCandidatesV3Lab(simple, sceneRayQuery(), sceneV3Slot0, sceneV3Continue)
				if e != nil || progress.HitsDelivered != 2 || !progress.Complete {
					t.Error(progress, e)
					return
				}
			}
		}()
	}
	wg.Wait()
	// Exclusion does not hide numeric errors, while absence/missing references
	// remain metadata and cannot become a complete World miss.
	bad := sceneRayIdentity()
	bad[0] = math.Float32frombits(0x7fc12345)
	invalid, _ := sceneV3Fixture(t, []int32{4}, []RawBrushMatrix34{bad}, false)
	progress, e := ScanArchivedSceneRayCandidatesV3Lab(invalid, sceneRayQuery(), func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return 0, nil }, sceneV3Continue)
	if e == nil || progress.Complete || progress.Filtered != 0 {
		t.Fatal("filter swallowed numeric error")
	}
}

func FuzzArchivedSceneRayV3Lab(f *testing.F) {
	p, _ := sceneV3Fixture(f, []int32{0, 1, 2, 3, 4, 4}, nil, true)
	compound, _ := compoundSceneFixture(f)
	seed := make([]byte, 33)
	for i, v := range [6]float32{.25, .25, 3, 0, 0, -4} {
		binary.LittleEndian.PutUint32(seed[4*i:], math.Float32bits(v))
	}
	seed[28] = 7
	seed[29] = 20
	seed[32] = 1
	f.Add(seed)
	compoundSeed := append([]byte(nil), seed...)
	compoundSeed[31] = 1
	f.Add(compoundSeed)
	f.Add([]byte{})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) < 33 {
			return
		}
		v := func(i int) float32 { return math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:])) }
		q := ArchivedSceneRayLabQuery{Ray: PhysicalRayIEEE{Vec3{v(0), v(1), v(2)}, Vec3{v(3), v(4), v(5)}}, LocalControl10: v(6), RecordBudget: int(b[28] % 10), LeafBudget: int(b[29] % 40)}
		instances := p
		if b[31]&1 != 0 {
			instances = compound
		}
		progress, e := ScanArchivedSceneRayCandidatesV3Lab(instances, q, func(int, ArchivedBrushCandidateV3Lab) (uint8, error) { return b[32] & 31, nil }, sceneV3Continue)
		if progress.LeavesProcessed > q.LeafBudget || progress.RecordsVisited > q.RecordBudget || progress.HitsDelivered > progress.LeafHits || progress.Complete && (e != nil || !progress.EnumerationComplete || progress.Unresolved != 0 || progress.UnsupportedSlots != 0) {
			t.Fatal("invalid progress", progress, e)
		}
	})
}

func TestArchivedPhysicalSceneV3ExternalLateProjectionError(t *testing.T) {
	large := RawBrushMatrix34{1, 0, 0, 0, 0, 2, 4.5e19, 0, 0, 0, 1, 0}
	p, _ := sceneV3Fixture(t, []int32{4}, []RawBrushMatrix34{large}, false, func(raw []byte) {
		_, positions := cgfbTestLocate(raw, 9)
		for i := 0; i < 6; i++ {
			z := float32(0)
			if i < 3 {
				z = 2
			}
			catalogPut(raw, positions+40+12*i+8, math.Float32bits(z))
		}
	})
	c, e := p.Candidate(0)
	if e != nil || !c.FrameAvailable {
		t.Fatal(e)
	}
	q := sceneRayQuery()
	q.Ray = PhysicalRayIEEE{Vec3{.25, float32(.25 / c.Composition.Frame.Basis[4]), float32(3 / c.Composition.Frame.Basis[8])}, Vec3{0, 0, float32(-4 / c.Composition.Frame.Basis[8])}}
	progress, e := ScanArchivedSceneRayCandidatesV3Lab(p, q, sceneV3Slot0, sceneV3Continue)
	if !errors.Is(e, ErrPhysicalFrameIEEENonFiniteIntermediate) || errors.Is(e, ErrArchivedSceneRayLabStopped) || progress.Complete || progress.EnumerationComplete || progress.LeavesProcessed != 2 || progress.LeafHits != 2 || progress.HitsDelivered != 1 || progress.RecordsCompleted != 0 {
		t.Fatal("external partial projection", progress, e)
	}
}
