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
	"runtime"
	"sync"
	"testing"
	"time"
	"unsafe"
)

func meshRayIndexIEEECompare(t testing.TB, p *PhysicalBlob, x *MeshRayIndexIEEELab, q MeshRayIEEEQuery, stop int) MeshRayIndexIEEEMetrics {
	t.Helper()
	var a, b []MeshRayIEEEContact
	pa, ea := ScanMeshRayIEEELab(p, q, func(c MeshRayIEEEContact) bool { a = append(a, c); return stop <= 0 || len(a) < stop })
	pb, m, eb := ScanIndexedMeshRayIEEELab(x, q, func(c MeshRayIEEEContact) bool { b = append(b, c); return stop <= 0 || len(b) < stop })
	if pa != pb || (ea == nil) != (eb == nil) || (ea != nil && ea.Error() != eb.Error()) || len(a) != len(b) {
		t.Fatalf("progress/error/callback prefix differs: %v %v / %v %v, hits%d/%d", pa, ea, pb, eb, len(a), len(b))
	}
	for i := range a {
		u, v := a[i], b[i]
		if u.Triangle != v.Triangle || u.ArchivedIndices != v.ArchivedIndices || u.MappedIndices != v.MappedIndices || u.MaterialRaw != v.MaterialRaw || u.MaterialPresent != v.MaterialPresent || u.NormalState != v.NormalState || u.Leaf.RawOutputWords() != v.Leaf.RawOutputWords() || math.Float32bits(u.Leaf.DerivedFraction) != math.Float32bits(v.Leaf.DerivedFraction) || u.Leaf.FractionDerived != v.Leaf.FractionDerived {
			t.Fatalf("contact words/provenance differs at%d: %#v %#v", i, u, v)
		}
	}
	if m.TrianglesCertifiedMiss+m.LeafEvaluations < pa.TrianglesProcessed {
		t.Fatal("metrics lost logical work", m, pa)
	}
	return m
}
func meshRayIndexIEEEBuild(t testing.TB, p *PhysicalBlob) *MeshRayIndexIEEELab {
	t.Helper()
	x, e := BuildMeshRayIndexIEEELab(p, MaxMeshRayIndexIEEEBytes)
	if e != nil {
		t.Fatal(e)
	}
	return x
}

func TestMeshRayIndexIEEEOrderedLogicalProgress(t *testing.T) {
	for _, mapped := range []bool{false, true} {
		for _, materials := range []bool{false, true} {
			p := meshRayTestBlob(mapped, materials)
			x := meshRayIndexIEEEBuild(t, p)
			before := sha256.Sum256(p.data)
			info := x.Info()
			if unsafe.Sizeof(meshRayIndexIEEERecord{}) != 200 || info.SourceSHA256 != p.inputSHA || info.CertificateBytes != 200 || info.RetainedBytes != 200+int(unsafe.Sizeof(*x)) || info.BorrowedCAABBPartition {
				t.Fatal(info)
			}
			q := meshRayTestQuery()
			for _, budget := range []int{0, 1, 2, 3, 4, MaxPhysicalTriangles + 1} {
				q.TriangleBudget = budget
				for _, stop := range []int{0, 1, 3} {
					meshRayIndexIEEECompare(t, p, x, q, stop)
				}
			}
			q = meshRayTestQuery()
			q.Origin = Vec3{-100, -100, 3}
			for _, budget := range []int{1, 2, 3, 4} {
				q.TriangleBudget = budget
				m := meshRayIndexIEEECompare(t, p, x, q, 0)
				if m.TrianglesCertifiedMiss == 0 {
					t.Fatal("no actual pruning", m)
				}
			}
			if sha256.Sum256(p.data) != before {
				t.Fatal("mutated owner")
			}
		}
	}
	for _, p := range []*PhysicalBlob{nil, {}, {kind: PhysicalTriMesh}} {
		if _, e := BuildMeshRayIndexIEEELab(p, 4096); e == nil {
			t.Fatal("invalid owner accepted")
		}
	}
	p := meshRayTestBlob(false, true)
	x := meshRayIndexIEEEBuild(t, p)
	for _, budget := range []int{-1, 0, x.Info().RetainedBytes - 1} {
		if _, e := BuildMeshRayIndexIEEELab(p, budget); !errors.Is(e, ErrMeshRayIndexIEEEBudget) {
			t.Fatal(budget, e)
		}
	}
	if _, e := BuildMeshRayIndexIEEELab(p, x.Info().RetainedBytes); e != nil {
		t.Fatal("exact budget", e)
	}
	if _, _, e := ScanIndexedMeshRayIEEELab(nil, meshRayTestQuery(), func(MeshRayIEEEContact) bool { return true }); !errors.Is(e, ErrMeshRayIEEEProfile) {
		t.Fatal(e)
	}
	if _, _, e := ScanIndexedMeshRayIEEELab(x, meshRayTestQuery(), nil); !errors.Is(e, ErrMeshRayIEEEProfile) {
		t.Fatal(e)
	}
}

func meshRayIndexIEEETreeFixture(t testing.TB, nodes [][12]byte) *PhysicalBlob {
	t.Helper()
	p := meshRayTestBlob(false, true)
	raw := append([]byte(nil), p.data[:p.layout.TreeNodes.Offset-8]...)
	put := func(v uint32) { var b [4]byte; binary.LittleEndian.PutUint32(b[:], v); raw = append(raw, b[:]...) }
	put(1)
	put(0xffffffff)
	put(uint32(len(nodes)))
	for _, n := range nodes {
		raw = append(raw, n[:]...)
	}
	raw = append(raw, make([]byte, 76)...)
	q, e := parsePhysicalBlobOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	return q
}
func TestMeshRayIndexIEEEReachablePartitionOnly(t *testing.T) {
	var nodes [][12]byte = make([][12]byte, 6)
	binary.LittleEndian.PutUint32(nodes[0][:], 2)
	nodes[1] = [12]byte{255, 255, 255, 255, 123} // unreachable opaque, not a zero sentinel
	binary.LittleEndian.PutUint32(nodes[2][:], 0)
	nodes[2][10] = 1
	binary.LittleEndian.PutUint32(nodes[3][:], 4)
	binary.LittleEndian.PutUint32(nodes[4][:], 1)
	nodes[4][10] = 1
	binary.LittleEndian.PutUint32(nodes[5][:], 2)
	nodes[5][10] = 1
	p := meshRayIndexIEEETreeFixture(t, nodes)
	x := meshRayIndexIEEEBuild(t, p)
	if x.Info().Groups != 3 || !x.Info().BorrowedCAABBPartition {
		t.Fatal(x.Info())
	}
	meshRayIndexIEEECompare(t, p, x, meshRayTestQuery(), 0)
	for _, mutate := range []func([][12]byte){
		func(n [][12]byte) { binary.LittleEndian.PutUint32(n[0][:], 0) }, // reachable cycle
		func(n [][12]byte) { binary.LittleEndian.PutUint32(n[0][:], 99) },
		func(n [][12]byte) { binary.LittleEndian.PutUint32(n[3][:], 2) }, // shared subtree
		func(n [][12]byte) { binary.LittleEndian.PutUint32(n[4][:], 0) }, // repeated/overlap
		func(n [][12]byte) { binary.LittleEndian.PutUint32(n[5][:], 1) },
	} {
		n := append([][12]byte(nil), nodes...)
		mutate(n)
		p := meshRayIndexIEEETreeFixture(t, n)
		if _, e := BuildMeshRayIndexIEEELab(p, 4096); !errors.Is(e, ErrMeshRayIndexIEEEProfile) {
			t.Fatal("invalid topology", e)
		}
	}
}
func meshRayIndexIEEEVertices(t testing.TB, vertices [3]Vec3) *PhysicalBlob {
	t.Helper()
	p := meshRayTestBlob(false, true)
	raw := append([]byte(nil), p.data...)
	for j, v := range vertices {
		for k, z := range [3]float32{v.X, v.Y, v.Z} {
			binary.LittleEndian.PutUint32(raw[int(p.layout.Vertices.Offset)+12*j+4*k:], math.Float32bits(z))
		}
	}
	q, e := parsePhysicalBlobOwned(raw)
	if e != nil {
		t.Fatal(e)
	}
	return q
}
func TestMeshRayIndexIEEEFallbackAndEarlierError(t *testing.T) {
	cases := [][3]Vec3{{{0, 0, 0}, {0, 0, 0}, {0, 0, 0}}, {{0, 0, 0}, {1e20, 0, 0}, {0, 1e-10, 0}}, {{0, 0, 0}, {math.MaxFloat32, 0, 0}, {0, math.MaxFloat32, 0}}, {{float32(math.NaN()), 0, 0}, {1, 0, 0}, {0, 1, 0}}}
	for _, vs := range cases {
		p := meshRayIndexIEEEVertices(t, vs)
		x := meshRayIndexIEEEBuild(t, p)
		for _, q := range []MeshRayIEEEQuery{{Origin: Vec3{123, -456, 1}, Delta: Vec3{0, 0, -2}, TriangleBudget: 3}, {Origin: Vec3{-1e10, 0.5e-10, 1}, Delta: Vec3{0, 0, -2}, TriangleBudget: 3}, meshRayTestQuery()} {
			meshRayIndexIEEECompare(t, p, x, q, 0)
		}
	}
	p := meshRayTestBlob(false, true)
	x := meshRayIndexIEEEBuild(t, p)
	for _, control := range []float32{math.Float32frombits(0x80000000), 0.01, -0.01, math.SmallestNonzeroFloat32, float32(math.NaN()), float32(math.Inf(1))} {
		q := meshRayTestQuery()
		q.Control10 = control
		m := meshRayIndexIEEECompare(t, p, x, q, 0)
		if m.TrianglesCertifiedMiss != 0 {
			t.Fatal("non+0 pruned", control, m)
		}
	}
	for _, q := range []MeshRayIEEEQuery{{Origin: Vec3{.25, .25, 1.0 / (1 << 27)}, Delta: Vec3{0, 0, 1}, TriangleBudget: 3}, {Origin: Vec3{math.MaxFloat32, math.MaxFloat32, 1}, Delta: Vec3{math.MaxFloat32, 0, -2}, TriangleBudget: 3}, {Origin: Vec3{}, Delta: Vec3{math.Float32frombits(0x80000000), 0, 0}, TriangleBudget: 3}, {Origin: Vec3{.25, .25, 1}, Delta: Vec3{0, 0, math.SmallestNonzeroFloat32}, TriangleBudget: 3}, {Origin: Vec3{float32(math.Inf(1)), 0, 0}, TriangleBudget: 3}} {
		meshRayIndexIEEECompare(t, p, x, q, 0)
	}
}
func TestMeshRayIndexIEEEImmutableSharedZeroAlloc(t *testing.T) {
	p := meshRayTestBlob(true, true)
	x := meshRayIndexIEEEBuild(t, p)
	before := sha256.Sum256(p.data)
	run := func() {
		r, m, e := ScanIndexedMeshRayIEEELab(x, meshRayTestQuery(), func(MeshRayIEEEContact) bool { return true })
		if e != nil || !r.Complete || r.HitsDelivered != 3 || m.LeafEvaluations != 3 {
			panic("indexed scan")
		}
	}
	if a := testing.AllocsPerRun(100, run); a != 0 {
		t.Fatal("query allocations", a)
	}
	q := meshRayTestQuery()
	q.Origin = Vec3{-100, -100, 3}
	if a := testing.AllocsPerRun(100, func() {
		r, _, e := ScanIndexedMeshRayIEEELab(x, q, func(MeshRayIEEEContact) bool { return true })
		if e != nil || !r.Complete {
			panic("pruned scan")
		}
	}); a != 0 {
		t.Fatal("pruned query allocations", a)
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
	if sha256.Sum256(p.data) != before {
		t.Fatal("shared owner mutation")
	}
	v := x.Info()
	v.SourceSHA256[0] ^= 255
	if x.Info().SourceSHA256 != p.inputSHA {
		t.Fatal("Info alias")
	}
}
func FuzzMeshRayIndexIEEE(f *testing.F) {
	var seed [64]byte
	for i, z := range []float32{.25, .25, 3, 0, 0, -4, 0} {
		binary.LittleEndian.PutUint32(seed[4*i:], math.Float32bits(z))
	}
	f.Add(seed[:], uint8(3))
	f.Add(make([]byte, 64), uint8(1))
	f.Add(bytes.Repeat([]byte{255}, 64), uint8(2))
	f.Fuzz(func(t *testing.T, b []byte, mode uint8) {
		if len(b) != 64 {
			return
		}
		p := meshRayTestBlob(mode&1 != 0, mode&2 != 0)
		raw := append([]byte(nil), p.data...)
		if mode&4 != 0 {
			copy(raw[p.layout.Vertices.Offset:p.layout.Vertices.Offset+36], b[28:64])
		}
		p, e := parsePhysicalBlobOwned(raw)
		if e != nil {
			t.Fatal(e)
		}
		x := meshRayIndexIEEEBuild(t, p)
		var v [7]float32
		for i := range v {
			v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[4*i:]))
		}
		q := MeshRayIEEEQuery{Origin: Vec3{v[0], v[1], v[2]}, Delta: Vec3{v[3], v[4], v[5]}, Control10: v[6], TriangleBudget: int(mode%4) + 1}
		meshRayIndexIEEECompare(t, p, x, q, int(mode/8)%4)
	})
}

// Optional source-only corpora are explicit and SHA-pinned; no Pak/CGF reads.
func meshRayIndexIEEERead(t testing.TB, env, sha string) []byte {
	t.Helper()
	path := os.Getenv(env)
	if path == "" {
		t.Skip("optional pinned " + env)
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != sha {
		t.Fatal("SHA mismatch", env)
	}
	return b
}
func TestMeshRayIndexIEEEIndependent120(t *testing.T) {
	b := meshRayIndexIEEERead(t, "ZONEGO_INDEX_LEGACY_ORACLE", "903469e1496502f1ece247185c0693b06a3026fbe1d22c3e3dd39e1be317d9b9")
	path := os.Getenv("ZONEGO_INDEX_LEGACY_PACK")
	if path == "" {
		t.Fatal("pack required")
	}
	catalog, e := LoadPhysicalCatalog(path, "30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0")
	if e != nil {
		t.Fatal(e)
	}
	var j struct {
		Meshes []struct {
			Key     string
			Queries []struct {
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
			}
		}
	}
	if e = json.Unmarshal(b, &j); e != nil {
		t.Fatal(e)
	}
	queries, hits, evals := 0, 0, 0
	for _, source := range j.Meshes {
		var p *PhysicalBlob
		for row := 0; row < catalog.ModelCount(); row++ {
			m, _ := catalog.Model(row)
			s, _ := m.Source()
			if s.Key == source.Key {
				p, _, e = m.Physical(0)
				break
			}
		}
		if p == nil || e != nil {
			t.Fatal("model", source.Key, e)
		}
		x := meshRayIndexIEEEBuild(t, p)
		for _, a := range source.Queries {
			v := a.Words
			q := MeshRayIEEEQuery{Origin: Vec3{math.Float32frombits(v[0]), math.Float32frombits(v[1]), math.Float32frombits(v[2])}, Delta: Vec3{math.Float32frombits(v[3]), math.Float32frombits(v[4]), math.Float32frombits(v[5])}, Control10: math.Float32frombits(v[6]), TriangleBudget: int(p.mesh.TriangleCount)}
			meshRayIndexIEEECompare(t, p, x, q, 0)
			at := 0
			r, m, e := ScanIndexedMeshRayIEEELab(x, q, func(c MeshRayIEEEContact) bool {
				if at >= len(a.Contacts) {
					t.Fatal("extra hit")
				}
				w := a.Contacts[at]
				at++
				if c.Triangle != w.Triangle || c.ArchivedIndices != w.Archived || c.MappedIndices != w.Mapped || c.MaterialRaw != w.Material || c.MaterialPresent != w.Present || c.NormalState != w.State || c.Leaf.RawOutputWords() != w.Output || math.Float32bits(c.Leaf.DerivedFraction) != w.Fraction || !c.Leaf.FractionDerived {
					t.Fatal("independent source output differs", source.Key, at)
				}
				return true
			})
			if e != nil || !r.Complete || at != len(a.Contacts) {
				t.Fatal(r, e, at)
			}
			queries++
			hits += at
			evals += m.LeafEvaluations
		}
	}
	if queries != 120 || hits != 304 || evals >= 20760 {
		t.Fatal(queries, hits, evals)
	}
	t.Log("independent120 exact", queries, hits, "leaf evaluations", evals)
}

type meshRayIndexIEEEVoxelOracle struct {
	Rays []struct {
		Model   int
		Name    string
		Frame   [13]uint32
		Ray     [6]uint32
		Control uint32
	}
	Expected []struct {
		Candidates []struct {
			Triangle int                     `json:"triangle"`
			Archived [3]uint16               `json:"archived_indices"`
			Mapped   [3]uint32               `json:"mapped_indices"`
			Material byte                    `json:"material_raw"`
			Present  bool                    `json:"material_present"`
			State    TriangleNormalIEEEState `json:"normal_state"`
			Output   [10]uint32              `json:"leaf_output_words"`
			Fraction uint32                  `json:"fraction_word"`
			Derived  bool                    `json:"fraction_derived"`
			Point    [3]uint32               `json:"projected_point_words"`
			Normal   [3]uint32               `json:"projected_normal_words"`
		}
	} `json:"expected_rays"`
}

func meshRayIndexIEEEVoxelInputs(t testing.TB) (*VoxelPhysicalCatalogLab, meshRayIndexIEEEVoxelOracle) {
	t.Helper()
	b := meshRayIndexIEEERead(t, "ZONEGO_INDEX_VOXEL_ORACLE", os.Getenv("ZONEGO_INDEX_VOXEL_ORACLE_SHA"))
	path := os.Getenv("ZONEGO_INDEX_VOXEL_PACK")
	if path == "" {
		t.Fatal("voxel pack required")
	}
	c, e := LoadVoxelPhysicalCatalogLab(path, "d019e85107762c745683b0011d810dac937a5658311780e0f311d425b37702b6")
	if e != nil {
		t.Fatal(e)
	}
	var j meshRayIndexIEEEVoxelOracle
	if e = json.Unmarshal(b, &j); e != nil || len(j.Rays) != 9 || len(j.Expected) != 9 {
		t.Fatal(e, len(j.Rays))
	}
	return c, j
}
func meshRayIndexIEEELocalQuery(frame [13]uint32, ray [6]uint32, control uint32, count int) (PhysicalFrameIEEE, MeshRayIEEEQuery, error) {
	f := func(w uint32) float32 { return math.Float32frombits(w) }
	fr := PhysicalFrameIEEE{Position: Vec3{f(frame[0]), f(frame[1]), f(frame[2])}, Scale: f(frame[12])}
	for i := range fr.Basis {
		fr.Basis[i] = f(frame[3+i])
	}
	local, e := PhysicalFrameRayToLocalIEEELab(fr, PhysicalRayIEEE{Origin: Vec3{f(ray[0]), f(ray[1]), f(ray[2])}, Delta: Vec3{f(ray[3]), f(ray[4]), f(ray[5])}})
	return fr, MeshRayIEEEQuery{Origin: local.Origin, Delta: local.Delta, Control10: f(control), TriangleBudget: count}, e
}
func TestMeshRayIndexIEEEVoxelPackProof(t *testing.T) {
	c, j := meshRayIndexIEEEVoxelInputs(t)
	indexes := make([]*MeshRayIndexIEEELab, c.StreamCount())
	runtime.GC()
	var before, after runtime.MemStats
	runtime.ReadMemStats(&before)
	start := time.Now()
	bytesRetained, always := 0, 0
	for i := range c.blobs {
		indexes[i] = meshRayIndexIEEEBuild(t, &c.blobs[i])
		info := indexes[i].Info()
		bytesRetained += info.RetainedBytes
		always += info.AlwaysVisitGroups
	}
	build := time.Since(start)
	runtime.GC()
	runtime.ReadMemStats(&after)
	queries, hits, baseline, indexed := 0, 0, 0, 0
	for k, a := range j.Rays {
		m, e := c.Model(a.Model)
		if e != nil {
			t.Fatal(e)
		}
		p, e := m.Physical()
		if e != nil {
			t.Fatal(e)
		}
		var x *MeshRayIndexIEEELab
		for i := range c.blobs {
			if &c.blobs[i] == p {
				x = indexes[i]
				break
			}
		}
		if x == nil {
			t.Fatal("index sharing")
		}
		fr, q, e := meshRayIndexIEEELocalQuery(a.Frame, a.Ray, a.Control, int(p.mesh.TriangleCount))
		if e != nil {
			t.Fatal(e)
		}
		meshRayIndexIEEECompare(t, p, x, q, 0)
		at := 0
		r, metrics, e := ScanIndexedMeshRayIEEELab(x, q, func(v MeshRayIEEEContact) bool {
			if at >= len(j.Expected[k].Candidates) {
				t.Fatal("extra candidate")
			}
			w := j.Expected[k].Candidates[at]
			at++
			world, e := PhysicalFrameContactToWorldIEEELab(fr, PhysicalContactIEEE{Point: v.Leaf.Points[0], Normal: v.Leaf.Normal})
			pw := [3]uint32{math.Float32bits(world.Point.X), math.Float32bits(world.Point.Y), math.Float32bits(world.Point.Z)}
			nw := [3]uint32{math.Float32bits(world.Normal.X), math.Float32bits(world.Normal.Y), math.Float32bits(world.Normal.Z)}
			if e != nil || v.Triangle != w.Triangle || v.ArchivedIndices != w.Archived || v.MappedIndices != w.Mapped || v.MaterialRaw != w.Material || v.MaterialPresent != w.Present || v.NormalState != w.State || v.Leaf.RawOutputWords() != w.Output || math.Float32bits(v.Leaf.DerivedFraction) != w.Fraction || v.Leaf.FractionDerived != w.Derived || pw != w.Point || nw != w.Normal {
				t.Fatal("original source candidate differs", a.Name, at, e)
			}
			return true
		})
		if e != nil || !r.Complete || at != len(j.Expected[k].Candidates) {
			t.Fatal(a.Name, r, e, at)
		}
		queries++
		hits += at
		baseline += q.TriangleBudget
		indexed += metrics.LeafEvaluations
	}
	if c.StreamCount() != 238 || queries != 9 || hits != 6 || baseline != 28431 || indexed >= baseline {
		t.Fatal(queries, hits, baseline, indexed)
	}
	t.Logf("pack-only original9 exact: baseline=%d indexed=%d hits=%d; shared238 index retained=%d certificate=%d headers=%d always=%d build=%s heapDelta=%d heapobjectsDelta=%d", baseline, indexed, hits, bytesRetained, bytesRetained-int(unsafe.Sizeof(MeshRayIndexIEEELab{}))*238, int(unsafe.Sizeof(MeshRayIndexIEEELab{}))*238, always, build, int64(after.HeapAlloc)-int64(before.HeapAlloc), int64(after.HeapObjects)-int64(before.HeapObjects))
	runtime.KeepAlive(indexes)
	runtime.KeepAlive(c)
}
func BenchmarkMeshRayIndexIEEEVoxelPack(b *testing.B) {
	c, j := meshRayIndexIEEEVoxelInputs(b)
	type item struct {
		p *PhysicalBlob
		x *MeshRayIndexIEEELab
		q MeshRayIEEEQuery
	}
	var items [9]item
	for i, a := range j.Rays {
		m, _ := c.Model(a.Model)
		p, _ := m.Physical()
		x := meshRayIndexIEEEBuild(b, p)
		_, q, e := meshRayIndexIEEELocalQuery(a.Frame, a.Ray, a.Control, int(p.mesh.TriangleCount))
		if e != nil {
			b.Fatal(e)
		}
		items[i] = item{p, x, q}
	}
	visit := func(MeshRayIEEEContact) bool { return true }
	b.Run("exhaustive-nine", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			for _, a := range items {
				r, e := ScanMeshRayIEEELab(a.p, a.q, visit)
				if e != nil || !r.Complete {
					b.Fatal(r, e)
				}
			}
		}
	})
	b.Run("indexed-nine", func(b *testing.B) {
		b.ReportAllocs()
		b.ResetTimer()
		for n := 0; n < b.N; n++ {
			for _, a := range items {
				r, _, e := ScanIndexedMeshRayIEEELab(a.x, a.q, visit)
				if e != nil || !r.Complete {
					b.Fatal(r, e)
				}
			}
		}
	})
}
