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
)

func externalRayFixture(t testing.TB, compact bool) *ExternalPhysicalMesh {
	t.Helper()
	nv, base := uint32(9), uint16(0)
	if compact {
		nv, base = 25, 15
	}
	idx := make([]uint16, 9)
	vm := make([]uint16, nv)
	for i := range vm {
		vm[i] = uint16(i)
	}
	for i := range idx {
		idx[i] = base + uint16(i)
	}
	for i, v := range []uint16{2, 0, 1, 5, 3, 4, 8, 6, 7} {
		vm[int(base)+i] = base + v
	}
	if compact {
		vm[24] = 2
	} // unused native tail-map value becomes negative.
	raw := xpmFixture(nv, idx, vm, []uint16{2, 0, 1, 1}, []byte{11, 22, 33})
	_, at := cgfbTestLocate(raw, 9)
	for i, v := range [9]Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}, {0, 0, 1}, {1, 0, 1}, {0, 1, 1}, {0, 0, 2}, {1, 0, 2}, {0, 1, 2}} {
		for axis, f := range []float32{v.X, v.Y, v.Z} {
			binary.LittleEndian.PutUint32(raw[at+40+(int(base)+i)*12+axis*4:], math.Float32bits(f))
		}
	}
	m, err := xpmImport(raw)
	if err != nil {
		t.Fatal(err)
	}
	return m
}

func TestExternalMeshRayIEEEEffectiveVerticesMapsAndFaceOrder(t *testing.T) {
	for _, compact := range []bool{false, true} {
		mesh := externalRayFixture(t, compact)
		if mesh.VertexView().Compacted != compact {
			t.Fatal(mesh.VertexView())
		}
		before := mesh.CompactSHA256()
		var n int
		p, err := ScanExternalMeshRayIEEELab(mesh, MeshRayIEEEQuery{Origin: Vec3{.25, .25, 3}, Delta: Vec3{0, 0, -4}, TriangleBudget: 4}, func(c MeshRayIEEEContact) bool {
			z := []float32{2, 0, 1, 1}[n]
			if c.Triangle != n || c.Leaf.Points[0] != (Vec3{.25, .25, z}) || !c.MaterialPresent || c.MaterialRaw != []byte{33, 11, 22, 22}[n] || c.Leaf.DerivedFraction != (3-z)/4 {
				t.Fatal(compact, c, n)
			}
			want, _ := mesh.Triangle(n)
			if c.MappedIndices != want {
				t.Fatal("second map applied", c.MappedIndices, want)
			}
			n++
			return true
		})
		if err != nil || !p.Complete || p.TrianglesProcessed != 4 || p.HitsDelivered != 4 || n != 4 || mesh.CompactSHA256() != before {
			t.Fatal(p, n, err)
		}
	}
}

func TestExternalMeshRayIEEEFramesIncompleteAndZeroValues(t *testing.T) {
	mesh := externalRayFixture(t, true)
	for _, scale := range []float32{2, -2} {
		frame := framedMeshTestFrame(scale)
		q := framedMeshTestQuery(scale)
		q.TriangleBudget = 4
		n := 0
		p, err := ScanFramedExternalMeshRayIEEELab(mesh, frame, q, func(c FramedMeshRayIEEEContact) bool {
			z := []float32{2, 0, 1, 1}[n]
			if c.World.Point != (Vec3{100 - .25*scale, 200 + .25*scale, 300 + z*scale}) || c.World.Normal != (Vec3{0, 0, 1}) {
				t.Fatal(scale, c)
			}
			n++
			return true
		})
		if err != nil || !p.Mesh.Complete || p.WorldHitsDelivered != 4 || n != 4 {
			t.Fatal(p, n, err)
		}
	}
	q := MeshRayIEEEQuery{Origin: Vec3{.25, .25, 3}, Delta: Vec3{0, 0, -4}, TriangleBudget: 2}
	p, err := ScanExternalMeshRayIEEELab(mesh, q, func(MeshRayIEEEContact) bool { return true })
	if !errors.Is(err, ErrMeshRayIEEEBudget) || p.Complete || p.TrianglesProcessed != 2 || p.HitsDelivered != 2 {
		t.Fatal(p, err)
	}
	q.TriangleBudget = 4
	p, err = ScanExternalMeshRayIEEELab(mesh, q, func(c MeshRayIEEEContact) bool { return c.Triangle < 3 })
	if !errors.Is(err, ErrMeshRayIEEEStopped) || p.Complete || p.HitsDelivered != 4 {
		t.Fatal(p, err)
	}
	for _, invalid := range []*ExternalPhysicalMesh{nil, {}} {
		if _, err := ScanExternalMeshRayIEEELab(invalid, q, func(MeshRayIEEEContact) bool { return true }); !errors.Is(err, ErrMeshRayIEEEProfile) {
			t.Fatal("empty source", err)
		}
		if _, err := ScanFramedExternalMeshRayIEEELab(invalid, physicalFrameTestIdentity(), FramedMeshRayIEEEQuery{}, func(FramedMeshRayIEEEContact) bool { return true }); !errors.Is(err, ErrFramedMeshRayIEEEProfile) {
			t.Fatal("empty framed source", err)
		}
	}
	if _, err := ScanExternalMeshRayIEEELab(mesh, q, nil); !errors.Is(err, ErrMeshRayIEEEProfile) {
		t.Fatal(err)
	}
	if _, err := ScanFramedExternalMeshRayIEEELab(mesh, physicalFrameTestIdentity(), FramedMeshRayIEEEQuery{}, nil); !errors.Is(err, ErrFramedMeshRayIEEEProfile) {
		t.Fatal(err)
	}
	// A finite explicit frame may overflow on a later contact. Retain local
	// candidate and external callback counts independently.
	frame := PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 0x1p127}, Scale: 1}
	fq := FramedMeshRayIEEEQuery{Ray: PhysicalRayIEEE{Origin: Vec3{.25, .25, 0x1p-126}, Delta: Vec3{0, 0, -0x1p-125}}, TriangleBudget: 4}
	// The first physical face is Z2 and fails before the first world callback.
	fr, err := ScanFramedExternalMeshRayIEEELab(mesh, frame, fq, func(FramedMeshRayIEEEContact) bool { t.Fatal("failed projection delivered"); return true })
	if !errors.Is(err, ErrPhysicalFrameIEEENonFiniteIntermediate) || fr.Mesh.Complete || fr.Mesh.HitsDelivered != 1 || fr.WorldHitsDelivered != 0 {
		t.Fatal(fr, err)
	}
}

func TestExternalMeshRayIEEESharedNoAllocation(t *testing.T) {
	mesh := externalRayFixture(t, true)
	q := MeshRayIEEEQuery{Origin: Vec3{.25, .25, 3}, Delta: Vec3{0, 0, -4}, TriangleBudget: 4}
	run := func() {
		r, err := ScanExternalMeshRayIEEELab(mesh, q, func(MeshRayIEEEContact) bool { return true })
		if err != nil || !r.Complete || r.HitsDelivered != 4 {
			panic("external scan")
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

func FuzzExternalMeshRayIEEE(f *testing.F) {
	mesh := externalRayFixture(f, true)
	f.Add([]byte{4, 0, 0, 0, 0, 0, 0, 0})
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 8 {
			return
		}
		q := MeshRayIEEEQuery{Origin: Vec3{.25, .25, 3}, Delta: Vec3{0, 0, -4}, Control10: math.Float32frombits(binary.LittleEndian.Uint32(b[4:])), TriangleBudget: int(b[0] % 6)}
		calls := 0
		r, _ := ScanExternalMeshRayIEEELab(mesh, q, func(MeshRayIEEEContact) bool { calls++; return b[1]%2 == 0 })
		if r.TrianglesProcessed > q.TriangleBudget || r.HitsDelivered != calls || r.HitsDelivered > r.TrianglesProcessed || r.Complete && r.TrianglesProcessed != 4 {
			t.Fatal(r, calls)
		}
	})
}

func TestExternalMeshRayIEEEIndependentShieldCorpus(t *testing.T) {
	var corpus struct {
		Schema int                              `json:"schema_version"`
		CGFSHA string                           `json:"source_cgf_sha256"`
		Counts struct{ Triangles, Queries int } `json:"counts"`
		Cases  []struct {
			Name     string     `json:"name"`
			Frame    [13]uint32 `json:"frame_words"`
			WorldRay [6]uint32  `json:"world_ray_words"`
			LocalRay [6]uint32  `json:"inverse_local_ray_words"`
			Count    int        `json:"candidate_count"`
			Leaves   int        `json:"total_leaves"`
			Control  uint32     `json:"control10_word"`
			Contacts []struct {
				Triangle    int                     `json:"triangle"`
				External    int                     `json:"external_triangle"`
				Archived    [3]uint16               `json:"archived_indices"`
				Mapped      [3]uint32               `json:"mapped_indices"`
				Material    byte                    `json:"material_raw"`
				NormalState TriangleNormalIEEEState `json:"normal_state"`
				Leaf        [10]uint32              `json:"leaf_output_words"`
				Fraction    uint32                  `json:"local_fraction_word"`
				Point       [3]uint32               `json:"world_point_words"`
				Normal      [3]uint32               `json:"world_normal_words"`
			} `json:"expected_candidates"`
		} `json:"cases"`
	}
	if err := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_EXTERNAL_MESH_RAY_VECTORS"), &corpus); err != nil {
		t.Fatal(err)
	}
	if corpus.Schema != 1 || corpus.Counts.Triangles != 74 || corpus.Counts.Queries != 9 || len(corpus.Cases) != 9 || corpus.CGFSHA != "394086bb273e05f29f547a74ed3c24b704190864a0e0ae227d9f4102fc24fb47" {
		t.Fatal("external ray corpus provenance")
	}
	cgf, err := LoadCGF(os.Getenv("ZONEGO_EXTERNAL_SHIELD"), corpus.CGFSHA)
	if err != nil {
		t.Fatal(err)
	}
	mesh, err := ImportCGFExternalPhysicalMesh(cgf, 15, 0)
	if err != nil {
		t.Fatal(err)
	}
	cgf = nil // The importer retains neither this object nor its full buffer.
	before := mesh.CompactSHA256()
	total := 0
	for _, fixture := range corpus.Cases {
		f := func(w uint32) float32 { return math.Float32frombits(w) }
		frame := PhysicalFrameIEEE{Position: Vec3{f(fixture.Frame[0]), f(fixture.Frame[1]), f(fixture.Frame[2])}, Scale: f(fixture.Frame[12])}
		for i := range frame.Basis {
			frame.Basis[i] = f(fixture.Frame[3+i])
		}
		ray := PhysicalRayIEEE{Origin: Vec3{f(fixture.WorldRay[0]), f(fixture.WorldRay[1]), f(fixture.WorldRay[2])}, Delta: Vec3{f(fixture.WorldRay[3]), f(fixture.WorldRay[4]), f(fixture.WorldRay[5])}}
		local, err := PhysicalFrameRayToLocalIEEELab(frame, ray)
		if err != nil {
			t.Fatal(err)
		}
		gotRay := append(physicalFrameTestWords(local.Origin), physicalFrameTestWords(local.Delta)...)
		if !reflect.DeepEqual(gotRay, fixture.LocalRay[:]) {
			t.Fatal(fixture.Name, "inverse rounding")
		}
		at := 0
		p, err := ScanFramedExternalMeshRayIEEELab(mesh, frame, FramedMeshRayIEEEQuery{Ray: ray, LocalControl10: f(fixture.Control), TriangleBudget: fixture.Leaves}, func(c FramedMeshRayIEEEContact) bool {
			if at >= len(fixture.Contacts) {
				t.Fatal(fixture.Name, "extra contact")
			}
			e := fixture.Contacts[at]
			at++
			point := [3]uint32{math.Float32bits(c.World.Point.X), math.Float32bits(c.World.Point.Y), math.Float32bits(c.World.Point.Z)}
			normal := [3]uint32{math.Float32bits(c.World.Normal.X), math.Float32bits(c.World.Normal.Y), math.Float32bits(c.World.Normal.Z)}
			ext, ee := mesh.ExternalTriangle(c.Local.Triangle)
			if ee != nil || int(ext) != e.External || c.Local.Triangle != e.Triangle || c.Local.ArchivedIndices != e.Archived || c.Local.MappedIndices != e.Mapped || !c.Local.MaterialPresent || c.Local.MaterialRaw != e.Material || c.Local.NormalState != e.NormalState || c.Local.Leaf.RawOutputWords() != e.Leaf || math.Float32bits(c.Local.Leaf.DerivedFraction) != e.Fraction || point != e.Point || normal != e.Normal {
				t.Fatal(fixture.Name, "contact bits/provenance", at)
			}
			return true
		})
		if err != nil || !p.Mesh.Complete || p.Mesh.TrianglesProcessed != 74 || p.Mesh.HitsDelivered != fixture.Count || p.WorldHitsDelivered != fixture.Count || at != fixture.Count {
			t.Fatal(fixture.Name, p, at, err)
		}
		total += at
	}
	if total != 12 || mesh.CompactSHA256() != before {
		t.Fatal("retail result/owner changed", total)
	}
}
