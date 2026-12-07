package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"sync"
	"testing"
)

func meshRayTestBlob(mapped, materials bool) *PhysicalBlob {
	var b bytes.Buffer
	w := func(v any) {
		if e := binary.Write(&b, binary.LittleEndian, v); e != nil {
			panic(e)
		}
	}
	w(uint32(1))
	w([64]byte{})
	w(uint32(1))
	w([4]uint32{9, 3, 0xffffffff, 0x40})
	if mapped {
		w(byte(1))
		w([9]uint16{2, 1, 0, 5, 4, 3, 8, 7, 6})
	} else {
		w(byte(0))
	}
	w(byte(0))
	for z := 0; z < 3; z++ {
		for _, v := range [3]Vec3{{0, 0, float32(z)}, {1, 0, float32(z)}, {0, 1, float32(z)}} {
			w([3]uint32{math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z)})
		}
	}
	w([9]uint16{0, 1, 2, 3, 4, 5, 6, 7, 8})
	if materials {
		w(byte(1))
		w([3]byte{11, 0, 33})
	} else {
		w(byte(0))
	}
	w([16]byte{})
	w(uint32(0))
	w([8]uint32{})
	w(uint32(0))
	w(uint32(1))
	var node [72]byte
	binary.LittleEndian.PutUint32(node[68:], 3)
	w(node)
	w([16]byte{})
	p, e := parsePhysicalBlobOwned(b.Bytes())
	if e != nil {
		panic(e)
	}
	return p
}
func meshRayTestQuery() MeshRayIEEEQuery {
	return MeshRayIEEEQuery{Origin: Vec3{.25, .25, 3}, Delta: Vec3{0, 0, -4}, Control10: 0, TriangleBudget: 3}
}

func TestMeshRayIEEEOrderedCandidatesAndMaterials(t *testing.T) {
	for _, mapped := range []bool{false, true} {
		for _, materials := range []bool{false, true} {
			p := meshRayTestBlob(mapped, materials)
			before := sha256.Sum256(p.data)
			var contacts [3]MeshRayIEEEContact
			n := 0
			progress, e := ScanMeshRayIEEELab(p, meshRayTestQuery(), func(c MeshRayIEEEContact) bool {
				if n >= len(contacts) {
					t.Fatal("too many hits")
				}
				contacts[n] = c
				n++
				return true
			})
			if e != nil || progress != (MeshRayIEEEProgress{3, 3, 3, true}) || n != 3 {
				t.Fatal(progress, e, n)
			}
			for row, c := range contacts {
				wantRaw := [3]uint16{uint16(3 * row), uint16(3*row + 1), uint16(3*row + 2)}
				wantMapped := [3]uint32{uint32(3 * row), uint32(3*row + 1), uint32(3*row + 2)}
				if mapped {
					wantMapped[0], wantMapped[2] = wantMapped[2], wantMapped[0]
				}
				normal, ne := TriangleNormalIEEELab(p, row)
				if ne != nil || c.Triangle != row || c.ArchivedIndices != wantRaw || c.MappedIndices != wantMapped || c.NormalState != normal.State || c.Leaf.Normal != normal.Normal {
					t.Fatal("identity/normal", c, normal, ne)
				}
				if c.MaterialPresent != materials || (materials && c.MaterialRaw != [3]byte{11, 0, 33}[row]) || (!materials && c.MaterialRaw != 0) {
					t.Fatal("material presence", c)
				}
				if !c.Leaf.FractionDerived || c.Leaf.DerivedFraction != float32(3-row)/4 || c.Leaf.Points[0].Z != float32(row) || c.Leaf.FeatureRaw != 0x20402040 {
					t.Fatal("leaf output/order", c)
				}
				contacts[row].MappedIndices[0] = 999
				contacts[row].Leaf.Normal.Z = 999
			}
			if sha256.Sum256(p.data) != before {
				t.Fatal("mutated shared input")
			}
		}
	}
}

func TestMeshRayIEEEIncompleteAndFailureAreNotMisses(t *testing.T) {
	p := meshRayTestBlob(false, true)
	q := meshRayTestQuery()
	q.TriangleBudget = 1
	progress, e := ScanMeshRayIEEELab(p, q, func(MeshRayIEEEContact) bool { return true })
	if !errors.Is(e, ErrMeshRayIEEEBudget) || progress != (MeshRayIEEEProgress{3, 1, 1, false}) {
		t.Fatal("budget", progress, e)
	}
	for _, stopAt := range []int{1, 3} {
		seen := 0
		progress, e = ScanMeshRayIEEELab(p, meshRayTestQuery(), func(MeshRayIEEEContact) bool { seen++; return seen < stopAt })
		if !errors.Is(e, ErrMeshRayIEEEStopped) || progress.Complete || progress.TrianglesProcessed != stopAt || progress.HitsDelivered != stopAt {
			t.Fatal("visitor", progress, e)
		}
	}
	q = meshRayTestQuery()
	q.Origin.Y = 2
	progress, e = ScanMeshRayIEEELab(p, q, func(MeshRayIEEEContact) bool { t.Fatal("outside hit"); return true })
	if e != nil || progress != (MeshRayIEEEProgress{3, 3, 0, true}) {
		t.Fatal("complete local empty set", progress, e)
	}
	q = meshRayTestQuery()
	q.Origin.Z = 0
	q.Delta = Vec3{}
	q.Control10 = -1
	progress, e = ScanMeshRayIEEELab(p, q, func(MeshRayIEEEContact) bool { t.Fatal("invalid candidate delivered"); return true })
	if !errors.Is(e, ErrRayTriangleIEEENonFiniteIntermediate) || progress.Complete || progress.TrianglesProcessed != 0 {
		t.Fatal("finite profile failure", progress, e)
	}
	q = meshRayTestQuery()
	q.Origin.X = float32(math.Inf(1))
	progress, e = ScanMeshRayIEEELab(p, q, func(MeshRayIEEEContact) bool { t.Fatal("invalid query callback"); return true })
	if !errors.Is(e, ErrRayTriangleIEEENonFiniteInput) || progress != (MeshRayIEEEProgress{}) {
		t.Fatal(progress, e)
	}
	for _, budget := range []int{0, -1, MaxPhysicalTriangles + 1} {
		q = meshRayTestQuery()
		q.TriangleBudget = budget
		if _, e := ScanMeshRayIEEELab(p, q, func(MeshRayIEEEContact) bool { return true }); !errors.Is(e, ErrMeshRayIEEEProfile) {
			t.Fatal(e)
		}
	}
	if _, e := ScanMeshRayIEEELab(nil, meshRayTestQuery(), func(MeshRayIEEEContact) bool { return true }); !errors.Is(e, ErrMeshRayIEEEProfile) {
		t.Fatal(e)
	}
	if _, e := ScanMeshRayIEEELab(p, meshRayTestQuery(), nil); !errors.Is(e, ErrMeshRayIEEEProfile) {
		t.Fatal(e)
	}
	box, be := parsePhysicalBlobOwned(physicalTestBox())
	if be != nil {
		t.Fatal(be)
	}
	if _, e := ScanMeshRayIEEELab(box, meshRayTestQuery(), func(MeshRayIEEEContact) bool { return true }); !errors.Is(e, ErrMeshRayIEEEProfile) {
		t.Fatal(e)
	}
}

func TestMeshRayIEEESharedZeroAllocation(t *testing.T) {
	p := meshRayTestBlob(true, true)
	before := sha256.Sum256(p.data)
	if a := testing.AllocsPerRun(100, func() {
		count := 0
		r, e := ScanMeshRayIEEELab(p, meshRayTestQuery(), func(MeshRayIEEEContact) bool { count++; return true })
		if e != nil || !r.Complete || count != 3 {
			panic("scan")
		}
	}); a != 0 {
		t.Fatal("scan allocated", a)
	}
	var wg sync.WaitGroup
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				count := 0
				r, e := ScanMeshRayIEEELab(p, meshRayTestQuery(), func(MeshRayIEEEContact) bool { count++; return true })
				if e != nil || !r.Complete || count != 3 {
					t.Error(r, e, count)
					return
				}
			}
		}()
	}
	wg.Wait()
	if sha256.Sum256(p.data) != before {
		t.Fatal("shared scan mutated blob")
	}
}

func FuzzMeshRayIEEE(f *testing.F) {
	var seed [28]byte
	for i, v := range [...]float32{.25, .25, 3, 0, 0, -4, 0} {
		binary.LittleEndian.PutUint32(seed[i*4:], math.Float32bits(v))
	}
	f.Add(seed[:], uint8(3))
	f.Add(make([]byte, 28), uint8(1))
	p := meshRayTestBlob(true, true)
	f.Fuzz(func(t *testing.T, b []byte, limit uint8) {
		if len(b) != 28 {
			return
		}
		var values [7]float32
		for i := range values {
			values[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
		}
		q := MeshRayIEEEQuery{Origin: Vec3{values[0], values[1], values[2]}, Delta: Vec3{values[3], values[4], values[5]}, Control10: values[6], TriangleBudget: int(limit%3) + 1}
		n := 0
		r, e := ScanMeshRayIEEELab(p, q, func(c MeshRayIEEEContact) bool {
			if c.Triangle < 0 || c.Triangle >= 3 || !c.Leaf.FractionDerived {
				t.Fatal(c)
			}
			n++
			return true
		})
		if r.HitsDelivered != n || r.HitsDelivered > r.TrianglesProcessed || r.TrianglesProcessed > q.TriangleBudget || r.TrianglesProcessed > r.TrianglesTotal || r.Complete != (e == nil) {
			t.Fatal(r, e, n)
		}
	})
}

func TestMeshRayIEEEIndependentDerivedCorpus(t *testing.T) {
	path, pack := os.Getenv("ZONEGO_MESH_RAY_VECTORS"), os.Getenv("ZONEGO_MESH_RAY_CATALOG")
	if path == "" || pack == "" {
		t.Skip("optional independently derived local mesh candidates")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	digest := sha256.Sum256(b)
	if expected := os.Getenv("ZONEGO_MESH_RAY_VECTOR_SHA"); expected == "" || hex.EncodeToString(digest[:]) != expected {
		t.Fatal("corpus SHA required/mismatch")
	}
	var corpus struct {
		Schema         int    `json:"schema_version"`
		NormalOracle   string `json:"normal_oracle_sha256"`
		RayInterpreter string `json:"ray_interpreter_sha256"`
		MeshCount      int    `json:"mesh_count"`
		Normals        int    `json:"triangle_normals"`
		Queries        int    `json:"queries"`
		Evaluations    int    `json:"leaf_evaluations"`
		Candidates     int    `json:"expected_candidates"`
		Meshes         []struct {
			Key          string                    `json:"key"`
			BlobSHA      string                    `json:"blob_sha256"`
			Count        int                       `json:"triangle_count"`
			NormalWords  [][3]uint32               `json:"normal_words"`
			NormalStates []TriangleNormalIEEEState `json:"normal_states"`
			Queries      []struct {
				Name     string    `json:"name"`
				Words    [7]uint32 `json:"query_words"`
				Contacts []struct {
					Triangle int                     `json:"triangle"`
					Archived [3]uint16               `json:"archived_indices"`
					Mapped   [3]uint32               `json:"mapped_indices"`
					Material byte                    `json:"material_raw"`
					Present  bool                    `json:"material_present"`
					State    TriangleNormalIEEEState `json:"normal_state"`
					Output   [10]uint32              `json:"output_words"`
					Fraction uint32                  `json:"derived_fraction_word"`
				} `json:"contacts"`
			} `json:"queries"`
		} `json:"meshes"`
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if corpus.Schema != 1 || corpus.NormalOracle != "65e6455ca84320f513f8e6eed348c398f0c8bb8533fda98551fb4540c12de4a0" || corpus.RayInterpreter != "755089dd4746bf73081d39229cf6be3992597ccf13f52ddbda72f05cc39b0f0f" || corpus.MeshCount != 6 || len(corpus.Meshes) != 6 || corpus.Normals != 1038 || corpus.Queries != 120 || corpus.Evaluations != 20760 || corpus.Candidates != 304 {
		t.Fatal("corpus provenance/scope")
	}
	catalog, e := LoadPhysicalCatalog(pack, "30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0")
	if e != nil {
		t.Fatal(e)
	}
	normals, queries, evaluations, candidates := 0, 0, 0, 0
	for _, m := range corpus.Meshes {
		var blob *PhysicalBlob
		for row := 0; row < catalog.ModelCount(); row++ {
			model, me := catalog.Model(row)
			if me != nil {
				t.Fatal(me)
			}
			source, se := model.Source()
			if se != nil {
				t.Fatal(se)
			}
			if source.Key == m.Key {
				var present bool
				blob, present, e = model.Physical(0)
				if e != nil || !present {
					t.Fatal(e, present)
				}
				break
			}
		}
		if blob == nil || blob.InputSHA256() != m.BlobSHA || len(m.NormalWords) != m.Count || len(m.NormalStates) != m.Count {
			t.Fatal("model identity/normal count", m.Key)
		}
		before := sha256.Sum256(blob.data)
		for row, want := range m.NormalWords {
			n, e := TriangleNormalIEEELab(blob, row)
			if e != nil || n.NormalBits() != want || n.State != m.NormalStates[row] {
				t.Fatal("exact source normal", m.Key, row, n, e)
			}
			normals++
		}
		for _, q := range m.Queries {
			f := func(i int) float32 { return math.Float32frombits(q.Words[i]) }
			query := MeshRayIEEEQuery{Origin: Vec3{f(0), f(1), f(2)}, Delta: Vec3{f(3), f(4), f(5)}, Control10: f(6), TriangleBudget: m.Count}
			n := 0
			r, e := ScanMeshRayIEEELab(blob, query, func(c MeshRayIEEEContact) bool {
				if n >= len(q.Contacts) {
					t.Fatal("unexpected candidate", m.Key, q.Name, c.Triangle)
				}
				want := q.Contacts[n]
				n++
				if c.Triangle != want.Triangle || c.ArchivedIndices != want.Archived || c.MappedIndices != want.Mapped || c.MaterialRaw != want.Material || c.MaterialPresent != want.Present || c.NormalState != want.State || c.Leaf.RawOutputWords() != want.Output || !c.Leaf.FractionDerived || math.Float32bits(c.Leaf.DerivedFraction) != want.Fraction {
					t.Fatal("independent candidate differs", m.Key, q.Name, c, want)
				}
				return true
			})
			if e != nil || !r.Complete || r.TrianglesTotal != m.Count || r.TrianglesProcessed != m.Count || r.HitsDelivered != len(q.Contacts) || n != len(q.Contacts) {
				t.Fatal(m.Key, q.Name, r, e, n)
			}
			queries++
			evaluations += r.TrianglesProcessed
			candidates += n
		}
		if sha256.Sum256(blob.data) != before {
			t.Fatal("packed blob mutated", m.Key)
		}
	}
	if normals != 1038 || queries != 120 || evaluations != 20760 || candidates != 304 {
		t.Fatal("integral corpus totals", normals, queries, evaluations, candidates)
	}
}
