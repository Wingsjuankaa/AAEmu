package geometry

import (
	"encoding/binary"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"sync"
	"testing"
	"unsafe"
)

func archivedInstancesFixture(t testing.TB, matrices ...RawBrushMatrix34) (ArchivedPhysicalInstancesLab, *ProfiledPhysicalCatalog) {
	t.Helper()
	cat, _ := profiledCatalogFixture(t)
	var payload []byte
	for _, m := range matrices {
		b := placementBrushFixture(0, -1)
		for i, v := range m {
			binary.LittleEndian.PutUint32(b[71+i*4:], math.Float32bits(v))
		}
		payload = append(payload, b...)
	}
	// Absence/unresolved matrices deliberately contain a NaN. They must
	// remain raw provenance, without pose evaluation.
	for _, model := range []int32{1, 2, -1} {
		b := placementBrushFixture(model, -1)
		binary.LittleEndian.PutUint32(b[71:], 0x7fc12345)
		payload = append(payload, b...)
	}
	payload = append(payload, placementDecalFixture(0)...)
	cell, err := parseCompiledCellOwned(sceneCell([][260]byte{
		sceneName("archive/physical.cgf", [4]byte{}), sceneName("archive/ordinary.cgf", [4]byte{}), sceneName("missing.cgf", [4]byte{}),
	}, payload))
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
	instances, err := NewArchivedPhysicalInstancesLab(plan, 1, -2)
	if err != nil {
		t.Fatal(err)
	}
	return instances, cat
}

func TestArchivedInstancesLabCandidateProvenanceAndSharedOwners(t *testing.T) {
	m := brushPoseTestMatrix(2)
	m[3], m[7], m[11] = 0, 0, math.Float32frombits(0x80000000)
	p, cat := archivedInstancesFixture(t, m, m)
	a, err := p.Candidate(0)
	if err != nil || a.State != ArchivedBrushCandidateGeometry || !a.PoseAvailable || !a.FrameAvailable || a.Matrix[3] != 1024 || a.Matrix[7] != -2048 || math.Float32bits(a.Matrix[11]) != 0 || a.Pose.Scale != 2 || a.Composition.Frame.Scale != 2 || !a.Pose.ColumnLengthsMatch {
		t.Fatal(a, err)
	}
	b, err := p.Candidate(1)
	original, _ := cat.physical.Model(0)
	if err != nil || a.Model != b.Model || a.Model.catalog != cat || a.Model.Node() != original.Node() {
		t.Fatal("owner/node sharing", err)
	}
	ab, ok, err := a.Model.Physical(0)
	bb, bok, be := b.Model.Physical(0)
	if err != nil || be != nil || !ok || !bok || ab != bb {
		t.Fatal("geometry copied", err, be)
	}
	other, err := NewArchivedPhysicalInstancesLab(p.plan, -3, 2)
	if err != nil {
		t.Fatal(err)
	}
	c, err := other.Candidate(0)
	if err != nil || c.Composition.Frame.Position.X != -3072 || c.Composition.Frame.Position.Y != 2048 || c.Model != a.Model {
		t.Fatal(c, err)
	}
	a.Matrix[0], a.Pose.Scale, a.Composition.Frame.Scale = 99, 99, 99
	again, _ := p.Candidate(0)
	if again.Matrix[0] != 2 || again.Pose.Scale != 2 || again.Composition.Frame.Scale != 2 {
		t.Fatal("detached results mutated owner")
	}
	if unsafe.Sizeof(p) != 16 {
		t.Fatal("per-instance allocation grew", unsafe.Sizeof(p))
	}
}

func TestArchivedInstancesLabAbsenceGapsAndNumericErrors(t *testing.T) {
	m := brushPoseTestMatrix(1)
	m[5] = 2 // false column predicate stays a numerical candidate.
	nan := m
	nan[3] = float32(math.NaN())
	late := RawBrushMatrix34{1, 0, 0, 0, 0, 2, 3e38, 0, 0, 0, 1, 0}
	p, _ := archivedInstancesFixture(t, m, nan, RawBrushMatrix34{}, late)
	c, err := p.Candidate(0)
	if err != nil || c.State != ArchivedBrushCandidateGeometry || !c.FrameAvailable || c.Pose.ColumnLengthsMatch {
		t.Fatal(c, err)
	}
	for _, row := range []int{1, 2} {
		c, err := p.Candidate(row)
		if !errors.Is(err, ErrArchivedPhysicalInstancesLab) || c.State != ArchivedBrushCandidateNumericError || c.FrameAvailable || c.PoseAvailable || c.Reference.Status != PhysicalSceneCatalogued {
			t.Fatal(row, c, err)
		}
	}
	c, err = p.Candidate(3)
	if !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) || c.State != ArchivedBrushCandidateNumericError || !c.PoseAvailable || c.FrameAvailable {
		t.Fatal("late composition failure", c, err)
	}
	for row, state := range map[int]ArchivedBrushCandidateState{4: ArchivedBrushCandidateNoGeometryInitial, 5: ArchivedBrushCandidateUnresolved, 6: ArchivedBrushCandidateUnresolved} {
		c, err := p.Candidate(row)
		if err != nil || c.State != state || c.PoseAvailable || c.FrameAvailable || c.Matrix != (RawBrushMatrix34{}) || c.Reference.Placement.TransformBits[1] != 0x80000001 {
			t.Fatal(row, c, err)
		}
	}
	for _, row := range []int{-1, 7, 8} {
		if _, err := p.Candidate(row); !errors.Is(err, ErrArchivedPhysicalInstancesLab) {
			t.Fatal("invalid/decal row", row, err)
		}
	}
	if _, err := NewArchivedPhysicalInstancesLab(nil, 0, 0); err == nil {
		t.Fatal("nil plan")
	}
	var zero ArchivedPhysicalInstancesLab
	if zero.RecordCount() != 0 {
		t.Fatal("zero count")
	}
	if _, err := zero.Record(0); err == nil {
		t.Fatal("zero record")
	}
	if _, err := zero.Candidate(0); err == nil {
		t.Fatal("zero candidate")
	}
}

func TestArchivedInstancesLabConcurrentZeroAllocationAndCellShift(t *testing.T) {
	p, _ := archivedInstancesFixture(t, brushPoseTestMatrix(31))
	before, _ := p.Candidate(0)
	run := func() {
		c, err := p.Candidate(0)
		if err != nil || !c.Pose.ScaleAbove30 || c.Composition != before.Composition {
			panic("candidate")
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
	// SAL10 consumes the low 32 bits before signed float conversion. No
	// host-int-width or saturating/cell-clamping policy is introduced.
	for _, xy := range [][2]int32{{2097152, -2097153}, {math.MaxInt32, math.MinInt32}} {
		q, _ := NewArchivedPhysicalInstancesLab(p.plan, xy[0], xy[1])
		c, err := q.Candidate(0)
		if err != nil || c.Matrix[3] != float32(float32(1024)+float32(xy[0]<<10)) || c.Matrix[7] != float32(float32(2048)+float32(xy[1]<<10)) {
			t.Fatal(xy, c, err)
		}
	}
}

func TestArchivedInstancesLabIndependentPlacementCorpus(t *testing.T) {
	var corpus struct {
		Cases []struct {
			Row         int      `json:"record_row"`
			XY          [2]int32 `json:"cell_xy"`
			Pose        []uint32 `json:"pose_words"`
			Composition []uint32 `json:"composition_words"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_BRUSH_PLACEMENT_VECTORS"), &corpus); err != nil {
		t.Fatal(err)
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
	counts := make(map[ArchivedBrushCandidateState]int)
	kinds := make(map[PhysicalKind]int)
	for _, fixture := range corpus.Cases {
		p, err := NewArchivedPhysicalInstancesLab(plan, fixture.XY[0], fixture.XY[1])
		if err != nil {
			t.Fatal(err)
		}
		c, err := p.Candidate(fixture.Row)
		if err != nil {
			t.Fatal(fixture.Row, err)
		}
		counts[c.State]++
		if c.NativeEligibility != PhysicalNativeEligibilityUnknown {
			t.Fatal("invented native admission")
		}
		if c.State != ArchivedBrushCandidateGeometry {
			if c.FrameAvailable || c.PoseAvailable {
				t.Fatal("absence/gap acquired frame")
			}
			continue
		}
		if !reflect.DeepEqual(brushPoseTestWords(c.Pose), fixture.Pose) {
			t.Fatal(fixture.Row, "pose bits")
		}
		words := make([]uint32, 0, 17)
		for _, q := range c.Composition.Quaternion {
			words = append(words, math.Float32bits(q))
		}
		words = append(words, physicalFrameTestWords(c.Composition.Frame.Position)...)
		for _, v := range c.Composition.Frame.Basis {
			words = append(words, math.Float32bits(v))
		}
		words = append(words, math.Float32bits(c.Composition.Frame.Scale))
		if !reflect.DeepEqual(words, fixture.Composition) {
			t.Fatal(fixture.Row, "composed bits")
		}
		blob, ok, err := c.Model.Physical(0)
		if err != nil || !ok {
			t.Fatal("slot0", err)
		}
		kinds[blob.Kind()]++
	}
	if len(corpus.Cases) != 348 || !reflect.DeepEqual(counts, map[ArchivedBrushCandidateState]int{ArchivedBrushCandidateGeometry: 252, ArchivedBrushCandidateNoGeometryInitial: 66, ArchivedBrushCandidateUnresolved: 30}) || kinds[PhysicalTriMesh] != 165 || kinds[PhysicalBox] != 87 {
		t.Fatal(counts, kinds, len(corpus.Cases))
	}
}

func FuzzArchivedInstancesLab(f *testing.F) {
	p, _ := archivedInstancesFixture(f, brushPoseTestMatrix(1))
	seed := make([]byte, 49)
	for i, v := range brushPoseTestMatrix(1) {
		binary.LittleEndian.PutUint32(seed[i*4:], math.Float32bits(v))
	}
	f.Add(seed)
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 49 {
			return
		}
		model := int32(b[48] % 3)
		record := placementBrushFixture(model, -1)
		copy(record[71:119], b[:48])
		cell, err := parseCompiledCellOwned(sceneCell([][260]byte{
			sceneName("archive/physical.cgf", [4]byte{}), sceneName("archive/ordinary.cgf", [4]byte{}), sceneName("missing.cgf", [4]byte{}),
		}, record))
		if err != nil {
			t.Fatal(err)
		}
		placements, err := IndexCompiledPlacements(cell)
		if err != nil {
			t.Fatal(err)
		}
		plan, err := PlanProfiledPhysicalSceneReferences(placements, p.plan.catalog)
		if err != nil {
			t.Fatal(err)
		}
		instance, err := NewArchivedPhysicalInstancesLab(plan, 1, -2)
		if err != nil {
			t.Fatal(err)
		}
		c, err := instance.Candidate(0)
		if model != 0 {
			if err != nil || c.PoseAvailable || c.FrameAvailable || c.State == ArchivedBrushCandidateGeometry {
				t.Fatal("absence/gap evaluated", c.State, err)
			}
			return
		}
		if err != nil {
			if c.State != ArchivedBrushCandidateNumericError || c.FrameAvailable {
				t.Fatal("partial numeric output", c.State, err)
			}
		} else if c.State != ArchivedBrushCandidateGeometry || !c.FrameAvailable || !c.PoseAvailable {
			t.Fatal("missing numeric output")
		}
	})
}
