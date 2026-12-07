package geometry

import (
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

func framedMeshTestFrame(scale float32) PhysicalFrameIEEE {
	return PhysicalFrameIEEE{Position: Vec3{100, 200, 300}, Basis: [9]float32{0, -1, 0, 1, 0, 0, 0, 0, 1}, Scale: scale}
}
func framedMeshTestQuery(scale float32) FramedMeshRayIEEEQuery {
	return FramedMeshRayIEEEQuery{Ray: PhysicalRayIEEE{Origin: Vec3{100 - .25*scale, 200 + .25*scale, 300 + 3*scale}, Delta: Vec3{0, 0, -4 * scale}}, LocalControl10: 0, TriangleBudget: 3}
}

func TestFramedMeshRayIEEEInstanceProjectionAndSharedGeometry(t *testing.T) {
	p := meshRayTestBlob(false, true)
	before := sha256.Sum256(p.data)
	for _, scale := range []float32{2, -2} {
		n := 0
		r, e := ScanFramedMeshRayIEEELab(p, framedMeshTestFrame(scale), framedMeshTestQuery(scale), func(c FramedMeshRayIEEEContact) bool {
			if c.Local.Triangle != n || c.World.Point != (Vec3{100 - .25*scale, 200 + .25*scale, 300 + float32(n)*scale}) || c.World.Normal != (Vec3{0, 0, 1}) || c.Local.Leaf.DerivedFraction != float32(3-n)/4 {
				t.Fatal(scale, c)
			}
			n++
			c.World.Point.X = 999
			c.Local.MappedIndices[0] = 999
			return true
		})
		if e != nil || r != (FramedMeshRayIEEEProgress{MeshRayIEEEProgress{3, 3, 3, true}, 3}) || n != 3 {
			t.Fatal(r, e, n)
		}
	}
	if sha256.Sum256(p.data) != before {
		t.Fatal("instance queries changed shared geometry")
	}
}

func TestFramedMeshRayIEEEIncompleteAndProjectionFailure(t *testing.T) {
	p := meshRayTestBlob(false, true)
	frame := framedMeshTestFrame(2)
	q := framedMeshTestQuery(2)
	q.TriangleBudget = 1
	r, e := ScanFramedMeshRayIEEELab(p, frame, q, func(FramedMeshRayIEEEContact) bool { return true })
	if !errors.Is(e, ErrMeshRayIEEEBudget) || r != (FramedMeshRayIEEEProgress{MeshRayIEEEProgress{3, 1, 1, false}, 1}) {
		t.Fatal(r, e)
	}
	q = framedMeshTestQuery(2)
	r, e = ScanFramedMeshRayIEEELab(p, frame, q, func(FramedMeshRayIEEEContact) bool { return false })
	if !errors.Is(e, ErrMeshRayIEEEStopped) || r.Mesh.Complete || r.WorldHitsDelivered != 1 {
		t.Fatal(r, e)
	}
	frame.Scale = math.Float32frombits(0x80000000)
	r, e = ScanFramedMeshRayIEEELab(p, frame, q, func(FramedMeshRayIEEEContact) bool { t.Fatal("zero-scale callback"); return true })
	if !errors.Is(e, ErrPhysicalFrameIEEEZeroScale) || r != (FramedMeshRayIEEEProgress{}) {
		t.Fatal(r, e)
	}
	// A finite nonorthogonal numeric frame can project the ray finitely but
	// overflow a later contact. Keep local candidates and external calls distinct.
	frame = PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 0x1p127}, Scale: 1}
	q = FramedMeshRayIEEEQuery{Ray: PhysicalRayIEEE{Origin: Vec3{.25, .25, 0x1p-126}, Delta: Vec3{0, 0, -0x1p-125}}, TriangleBudget: 3}
	n := 0
	r, e = ScanFramedMeshRayIEEELab(p, frame, q, func(FramedMeshRayIEEEContact) bool { n++; return true })
	if !errors.Is(e, ErrPhysicalFrameIEEENonFiniteIntermediate) || r.Mesh.Complete || r.Mesh.TrianglesProcessed != 3 || r.Mesh.HitsDelivered != 3 || r.WorldHitsDelivered != 2 || n != 2 {
		t.Fatal("late contact failure", r, e, n)
	}
	if _, e = ScanFramedMeshRayIEEELab(nil, frame, q, func(FramedMeshRayIEEEContact) bool { return true }); !errors.Is(e, ErrFramedMeshRayIEEEProfile) {
		t.Fatal(e)
	}
	if _, e = ScanFramedMeshRayIEEELab(p, frame, q, nil); !errors.Is(e, ErrFramedMeshRayIEEEProfile) {
		t.Fatal(e)
	}
}

func TestFramedMeshRayIEEENoRetainedInstanceState(t *testing.T) {
	p := meshRayTestBlob(false, true)
	frame := framedMeshTestFrame(2)
	q := framedMeshTestQuery(2)
	if a := testing.AllocsPerRun(100, func() {
		n := 0
		r, e := ScanFramedMeshRayIEEELab(p, frame, q, func(FramedMeshRayIEEEContact) bool { n++; return true })
		if e != nil || !r.Mesh.Complete || n != 3 {
			panic("framed scan")
		}
	}); a != 0 {
		t.Fatal("framed scan allocated", a)
	}
	var wg sync.WaitGroup
	for k := 0; k < 4; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				n := 0
				r, e := ScanFramedMeshRayIEEELab(p, frame, q, func(FramedMeshRayIEEEContact) bool { n++; return true })
				if e != nil || !r.Mesh.Complete || n != 3 {
					t.Error(r, e, n)
					return
				}
			}
		}()
	}
	wg.Wait()
}

func FuzzFramedMeshRayIEEE(f *testing.F) {
	seed := make([]byte, 32)
	for i, v := range []float32{.25, .25, 3, 0, 0, -4, 0, 1} {
		binary.LittleEndian.PutUint32(seed[i*4:], math.Float32bits(v))
	}
	f.Add(seed, uint8(3))
	p := meshRayTestBlob(false, true)
	f.Fuzz(func(t *testing.T, b []byte, limit uint8) {
		if len(b) != 32 {
			return
		}
		var v [8]float32
		for i := range v {
			v[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
		}
		frame := PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: v[7]}
		q := FramedMeshRayIEEEQuery{Ray: PhysicalRayIEEE{Origin: Vec3{v[0], v[1], v[2]}, Delta: Vec3{v[3], v[4], v[5]}}, LocalControl10: v[6], TriangleBudget: int(limit%3) + 1}
		n := 0
		r, e := ScanFramedMeshRayIEEELab(p, frame, q, func(FramedMeshRayIEEEContact) bool { n++; return true })
		if n != r.WorldHitsDelivered || n > r.Mesh.HitsDelivered || r.Mesh.HitsDelivered > r.Mesh.TrianglesProcessed || r.Mesh.TrianglesProcessed > q.TriangleBudget || r.Mesh.Complete != (e == nil) {
			t.Fatal(r, e, n)
		}
	})
}

func framedMeshCompositionWords(c PhysicalFrameIEEEComposition) [17]uint32 {
	var out [17]uint32
	for i, v := range c.Quaternion {
		out[i] = math.Float32bits(v)
	}
	out[4], out[5], out[6] = math.Float32bits(c.Frame.Position.X), math.Float32bits(c.Frame.Position.Y), math.Float32bits(c.Frame.Position.Z)
	for i, v := range c.Frame.Basis {
		out[7+i] = math.Float32bits(v)
	}
	out[16] = math.Float32bits(c.Frame.Scale)
	return out
}
func TestFramedMeshRayIEEEIndependentMeshCorpus(t *testing.T) {
	path, pack := os.Getenv("ZONEGO_FRAMED_MESH_VECTORS"), os.Getenv("ZONEGO_FRAMED_MESH_CATALOG")
	if path == "" || pack == "" {
		t.Skip("optional independent frame plus mesh corpus")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	digest := sha256.Sum256(b)
	if wanted := os.Getenv("ZONEGO_FRAMED_MESH_VECTOR_SHA"); wanted == "" || hex.EncodeToString(digest[:]) != wanted {
		t.Fatal("framed corpus SHA")
	}
	var corpus struct {
		Schema      int    `json:"schema_version"`
		FrameOracle string `json:"frame_oracle_sha256"`
		RayOracle   string `json:"ray_oracle_sha256"`
		Base        string `json:"base_mesh_corpus_sha256"`
		Queries     int    `json:"queries"`
		Evaluations int    `json:"evaluations"`
		Candidates  int    `json:"candidates"`
		MeshesCount int    `json:"mesh_count"`
		Poses       int    `json:"explicit_poses"`
		Meshes      []struct {
			Key     string `json:"key"`
			BlobSHA string `json:"blob_sha256"`
			Count   int    `json:"triangle_count"`
			Cases   []struct {
				Name        string     `json:"name"`
				Pose        [15]uint32 `json:"pose_words"`
				Composition [17]uint32 `json:"composition_words"`
				WorldRay    [6]uint32  `json:"world_ray"`
				LocalRay    [6]uint32  `json:"local_ray"`
				Control     uint32     `json:"local_control"`
				Contacts    []struct {
					Triangle    int                     `json:"triangle"`
					Archived    [3]uint16               `json:"archived_indices"`
					Mapped      [3]uint32               `json:"mapped_indices"`
					Material    byte                    `json:"material_raw"`
					State       TriangleNormalIEEEState `json:"normal_state"`
					LocalOutput [10]uint32              `json:"local_output"`
					Fraction    uint32                  `json:"local_fraction"`
					World       [6]uint32               `json:"world_contact"`
				} `json:"contacts"`
			} `json:"cases"`
		} `json:"meshes"`
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if corpus.Schema != 1 || corpus.FrameOracle != "e1bbc5cdc2bba3b9940d17c6d6b5b159bbcb8eaa4b3f49b33c9ac1f0e1e03682" || corpus.RayOracle != "755089dd4746bf73081d39229cf6be3992597ccf13f52ddbda72f05cc39b0f0f" || corpus.Base != "903469e1496502f1ece247185c0693b06a3026fbe1d22c3e3dd39e1be317d9b9" || corpus.Queries != 180 || corpus.Evaluations != 31140 || corpus.Candidates != 381 || corpus.MeshesCount != 6 || len(corpus.Meshes) != 6 || corpus.Poses != 5 {
		t.Fatal("framed corpus provenance")
	}
	catalog, e := LoadPhysicalCatalog(pack, "30a2d1f367fbbb600b0d0ad996f22ccdf43bcb11a61ec6d832ea25e5510b7dd0")
	if e != nil {
		t.Fatal(e)
	}
	queries, evaluations, candidates := 0, 0, 0
	for _, m := range corpus.Meshes {
		var blob *PhysicalBlob
		var model PhysicalCatalogModel
		for row := 0; row < catalog.ModelCount(); row++ {
			candidate, ce := catalog.Model(row)
			if ce != nil {
				t.Fatal(ce)
			}
			source, se := candidate.Source()
			if se != nil {
				t.Fatal(se)
			}
			if source.Key == m.Key {
				model = candidate
				var present bool
				blob, present, e = model.Physical(0)
				if e != nil || !present {
					t.Fatal(e, present)
				}
				break
			}
		}
		if blob == nil || blob.InputSHA256() != m.BlobSHA || len(m.Cases) != 30 {
			t.Fatal("framed mesh identity", m.Key)
		}
		before := sha256.Sum256(blob.data)
		for _, c := range m.Cases {
			f := func(i int) float32 { return math.Float32frombits(c.Pose[i]) }
			entity := PhysicalPoseIEEE{Position: Vec3{f(0), f(1), f(2)}, Quaternion: [4]float32{f(3), f(4), f(5), f(6)}}
			part := PhysicalPartPoseIEEE{Position: Vec3{f(7), f(8), f(9)}, Quaternion: [4]float32{f(10), f(11), f(12), f(13)}, Scale: f(14)}
			composed, ce := ComposePhysicalFrameIEEELab(entity, part)
			if ce != nil || framedMeshCompositionWords(composed) != c.Composition {
				t.Fatal("composition", m.Key, c.Name, ce)
			}
			w := func(i int) float32 { return math.Float32frombits(c.WorldRay[i]) }
			query := FramedMeshRayIEEEQuery{Ray: PhysicalRayIEEE{Origin: Vec3{w(0), w(1), w(2)}, Delta: Vec3{w(3), w(4), w(5)}}, LocalControl10: math.Float32frombits(c.Control), TriangleBudget: m.Count}
			local, le := PhysicalFrameRayToLocalIEEELab(composed.Frame, query.Ray)
			localBits := [6]uint32{math.Float32bits(local.Origin.X), math.Float32bits(local.Origin.Y), math.Float32bits(local.Origin.Z), math.Float32bits(local.Delta.X), math.Float32bits(local.Delta.Y), math.Float32bits(local.Delta.Z)}
			if le != nil || localBits != c.LocalRay {
				t.Fatal("local projection", m.Key, c.Name, le)
			}
			n := 0
			r, e := ScanFramedMeshRayIEEELab(blob, composed.Frame, query, func(hit FramedMeshRayIEEEContact) bool {
				if n >= len(c.Contacts) {
					t.Fatal("extra framed candidate", m.Key, c.Name)
				}
				want := c.Contacts[n]
				n++
				world := [6]uint32{math.Float32bits(hit.World.Point.X), math.Float32bits(hit.World.Point.Y), math.Float32bits(hit.World.Point.Z), math.Float32bits(hit.World.Normal.X), math.Float32bits(hit.World.Normal.Y), math.Float32bits(hit.World.Normal.Z)}
				if hit.Local.Triangle != want.Triangle || hit.Local.ArchivedIndices != want.Archived || hit.Local.MappedIndices != want.Mapped || !hit.Local.MaterialPresent || hit.Local.MaterialRaw != want.Material || hit.Local.NormalState != want.State || hit.Local.Leaf.RawOutputWords() != want.LocalOutput || math.Float32bits(hit.Local.Leaf.DerivedFraction) != want.Fraction || world != want.World {
					t.Fatal("framed candidate differs", m.Key, c.Name, hit, want)
				}
				return true
			})
			if e != nil || !r.Mesh.Complete || r.Mesh.TrianglesProcessed != m.Count || r.Mesh.HitsDelivered != len(c.Contacts) || r.WorldHitsDelivered != n || n != len(c.Contacts) {
				t.Fatal(m.Key, c.Name, r, e, n)
			}
			again, present, ae := model.Physical(0)
			if ae != nil || !present || again != blob {
				t.Fatal("instance duplicated blob owner", ae)
			}
			queries++
			evaluations += r.Mesh.TrianglesProcessed
			candidates += n
		}
		if sha256.Sum256(blob.data) != before {
			t.Fatal("framed queries mutated shared pack", m.Key)
		}
	}
	if queries != 180 || evaluations != 31140 || candidates != 381 {
		t.Fatal(queries, evaluations, candidates)
	}
}
