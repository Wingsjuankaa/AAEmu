package geometry

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
)

func normalTestBlob(v [3]Vec3, mapped bool) *PhysicalBlob {
	var b bytes.Buffer
	w := func(v any) {
		if e := binary.Write(&b, binary.LittleEndian, v); e != nil {
			panic(e)
		}
	}
	w(uint32(1))
	w([64]byte{})
	w(uint32(1))
	w([4]uint32{3, 1, 0xffffffff, 0x20})
	if mapped {
		w(byte(1))
		w([3]uint16{2, 1, 0})
	} else {
		w(byte(0))
	}
	w(byte(0))
	for _, p := range v {
		w([3]uint32{math.Float32bits(p.X), math.Float32bits(p.Y), math.Float32bits(p.Z)})
	}
	w([3]uint16{0, 1, 2})
	w(byte(0))
	w([16]byte{})
	w(uint32(0))
	w([8]uint32{})
	w(uint32(0))
	w(uint32(1))
	var node [72]byte
	binary.LittleEndian.PutUint32(node[68:], 1)
	w(node)
	w([16]byte{})
	blob, e := parsePhysicalBlobOwned(b.Bytes())
	if e != nil {
		panic(e)
	}
	return blob
}
func normalTestAxis() [3]Vec3 { return [3]Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}} }
func normalTestBits(v [3]string) [3]uint32 {
	var r [3]uint32
	for i, s := range v {
		u, e := strconv.ParseUint(s, 16, 32)
		if e != nil {
			panic(e)
		}
		r[i] = uint32(u)
	}
	return r
}
func normalTestVertices(v [3][3]string) [3]Vec3 {
	var r [3]Vec3
	for i, s := range v {
		bits := normalTestBits(s)
		r[i] = Vec3{math.Float32frombits(bits[0]), math.Float32frombits(bits[1]), math.Float32frombits(bits[2])}
	}
	return r
}

func TestTriangleNormalIEEEStateRemapAndOwnership(t *testing.T) {
	for _, mapped := range []bool{false, true} {
		p := normalTestBlob(normalTestAxis(), mapped)
		before := sha256.Sum256(p.data)
		want := uint32(0x3f800000)
		if mapped {
			want = 0xbf800000
		}
		r, e := TriangleNormalIEEELab(p, 0)
		if e != nil || r.State != TriangleNormalIEEEComputed || r.NormalBits() != [3]uint32{0, 0, want} {
			t.Fatal(mapped, r, e)
		}
		if sha256.Sum256(p.data) != before {
			t.Fatal("source mutated")
		}
		if allocs := testing.AllocsPerRun(1000, func() {
			r, e := TriangleNormalIEEELab(p, 0)
			if e != nil || r.State != TriangleNormalIEEEComputed {
				panic("normal")
			}
		}); allocs != 0 {
			t.Fatal("computed allocated", allocs)
		}
	}
	p := normalTestBlob([3]Vec3{{2, 3, 4}, {2, 3, 4}, {2, 3, 4}}, false)
	r, e := TriangleNormalIEEELab(p, 0)
	if e != nil || r.State != TriangleNormalIEEENativeDegenerateFallback || r.NormalBits() != [3]uint32{0, 0, 0x3f800000} {
		t.Fatal("native fallback", r, e)
	}
	if allocs := testing.AllocsPerRun(1000, func() {
		r, e := TriangleNormalIEEELab(p, 0)
		if e != nil || r.State != TriangleNormalIEEENativeDegenerateFallback {
			panic("fallback")
		}
	}); allocs != 0 {
		t.Fatal("fallback allocated", allocs)
	}
	p = normalTestBlob(normalTestAxis(), false)
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				r, e := TriangleNormalIEEELab(p, 0)
				if e != nil || r.NormalBits() != [3]uint32{0, 0, 0x3f800000} {
					t.Error(r, e)
					return
				}
			}
		}()
	}
	wg.Wait()
}
func TestTriangleNormalIEEEErrorsAndSqrt(t *testing.T) {
	if r, e := TriangleNormalIEEELab(nil, 0); !errors.Is(e, ErrTriangleNormalIEEEBlob) || r.State != TriangleNormalIEEEUnavailable {
		t.Fatal(r, e)
	}
	box, e := parsePhysicalBlobOwned(physicalTestBox())
	if e != nil {
		t.Fatal(e)
	}
	if r, e := TriangleNormalIEEELab(box, 0); !errors.Is(e, ErrTriangleNormalIEEEBlob) || r.State != TriangleNormalIEEEUnavailable {
		t.Fatal(r, e)
	}
	p := normalTestBlob(normalTestAxis(), false)
	for _, i := range []int{-1, 1, math.MaxInt} {
		if r, e := TriangleNormalIEEELab(p, i); !errors.Is(e, ErrTriangleNormalIEEEIndex) || r.State != TriangleNormalIEEEUnavailable {
			t.Fatal(i, r, e)
		}
	}
	for _, u := range []uint32{0x7fc12345, 0x7f800000, 0xff800000} {
		v := normalTestAxis()
		v[1].X = math.Float32frombits(u)
		r, e := TriangleNormalIEEELab(normalTestBlob(v, false), 0)
		if !errors.Is(e, ErrTriangleNormalIEEENonFiniteInput) || !errors.Is(e, ErrTriangleNormalIEEEProfile) || r.State != TriangleNormalIEEEUnavailable {
			t.Fatal(r, e)
		}
	}
	v := [3]Vec3{{0, 0, 0}, {0x1p100, 0, 0}, {0, 0x1p100, 0}}
	if r, e := TriangleNormalIEEELab(normalTestBlob(v, false), 0); !errors.Is(e, ErrTriangleNormalIEEENonFiniteIntermediate) || r.State != TriangleNormalIEEEUnavailable {
		t.Fatal(r, e)
	}
	for _, tc := range []struct{ in, want uint32 }{{0, 0}, {0x80000000, 0x80000000}, {0x3f800000, 0x3f800000}, {0x40800000, 0x40000000}, {1, 0x1a3504f3}, {0x007fffff, 0x1fffffff}, {0x00800000, 0x20000000}, {0x3eaaaaab, 0x3f13cd3a}, {0x7f7fffff, 0x5f7fffff}} {
		got := math.Float32bits(triangleNormalIEEESqrt(math.Float32frombits(tc.in)))
		if got != tc.want {
			t.Fatalf("sqrt %08x got%08x want%08x", tc.in, got, tc.want)
		}
	}
}

func FuzzTriangleNormalIEEE(f *testing.F) {
	f.Add(make([]byte, 36))
	axis := make([]byte, 36)
	binary.LittleEndian.PutUint32(axis[12:], 0x3f800000)
	binary.LittleEndian.PutUint32(axis[28:], 0x3f800000)
	f.Add(axis)
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 36 {
			return
		}
		var v [3]Vec3
		for i := 0; i < 3; i++ {
			v[i] = Vec3{math.Float32frombits(binary.LittleEndian.Uint32(b[i*12:])), math.Float32frombits(binary.LittleEndian.Uint32(b[i*12+4:])), math.Float32frombits(binary.LittleEndian.Uint32(b[i*12+8:]))}
		}
		r, e := triangleNormalIEEEVertices(v)
		if e != nil {
			if !errors.Is(e, ErrTriangleNormalIEEEProfile) || r.State != TriangleNormalIEEEUnavailable {
				t.Fatal(r, e)
			}
			return
		}
		if r.State == TriangleNormalIEEENativeDegenerateFallback {
			if r.NormalBits() != [3]uint32{0, 0, 0x3f800000} {
				t.Fatal("fallback", r)
			}
		} else if r.State != TriangleNormalIEEEComputed {
			t.Fatal("state", r)
		}
		for _, u := range r.NormalBits() {
			if !triangleNormalIEEEFinite(math.Float32frombits(u)) {
				t.Fatal("nonfinite output", r)
			}
		}
		again, e := triangleNormalIEEEVertices(v)
		if e != nil || again.NormalBits() != r.NormalBits() || again.State != r.State {
			t.Fatal("pure deterministic", r, again, e)
		}
	})
}

type normalExpectedRecord struct {
	Triangle int          `json:"triangle"`
	Indices  [3]uint32    `json:"mapped_indices_u32"`
	Vertices [3][3]string `json:"vertices_bits"`
	Branch   string       `json:"branch"`
	Square   string       `json:"norm_squared_bits"`
	Root     *string      `json:"sqrt_bits"`
	Normal   [3]string    `json:"normal_bits"`
}
type normalExpectedMesh struct {
	Path      string                 `json:"archive_path"`
	Kind      uint32                 `json:"kind"`
	BlobSHA   string                 `json:"blob_sha256"`
	Count     int                    `json:"triangle_count"`
	NormalSHA string                 `json:"normal_stream_f32le_sha256"`
	Records   []normalExpectedRecord `json:"records"`
}

func normalTestCorpus(t testing.TB) ([]normalExpectedMesh, []normalExpectedRecord) {
	t.Helper()
	path := os.Getenv("AAEMU_NORMAL_VECTORS")
	if path == "" {
		t.Skip("optional exact normal corpus")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(b)
	if hex.EncodeToString(sum[:]) != "aade2d1351360e8d5591edc22a409063707048cc90f536de3cd30470f14ffc2b" {
		t.Fatal("normal corpus SHA")
	}
	var v struct {
		Count     int                  `json:"total_real_triangles"`
		Meshes    []normalExpectedMesh `json:"retail_inputs_derived_not_DLL_captures"`
		Synthetic struct {
			Records []normalExpectedRecord `json:"vectors"`
		} `json:"synthetic_separate"`
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	if v.Count != 296 || len(v.Synthetic.Records) != 7 {
		t.Fatal("corpus count")
	}
	return v.Meshes, v.Synthetic.Records
}
func normalTestLoad(t testing.TB, m normalExpectedMesh) *PhysicalBlob {
	t.Helper()
	root := os.Getenv("AAEMU_NORMAL_BLOBS")
	if root == "" {
		t.Skip("optional verified source blobs")
	}
	name := strings.TrimSuffix(filepath.Base(m.Path), ".cgf") + ".blob"
	p, e := LoadPhysicalBlob(filepath.Join(root, name), m.BlobSHA)
	if e != nil {
		t.Fatal(e)
	}
	return p
}
func TestTriangleNormalIEEEExactDerivedCorpus(t *testing.T) {
	meshes, synthetic := normalTestCorpus(t)
	total, notUnit, naiveDifference := 0, 0, 0
	for _, m := range meshes {
		p := normalTestLoad(t, m)
		before := sha256.Sum256(p.data)
		if m.Kind == 0 {
			if _, e := TriangleNormalIEEELab(p, 0); !errors.Is(e, ErrTriangleNormalIEEEBlob) {
				t.Fatal(e)
			}
			continue
		}
		if len(m.Records) != m.Count {
			t.Fatal("mesh count")
		}
		digest := sha256.New()
		var raw [12]byte
		for _, want := range m.Records {
			ids, e := p.Triangle(want.Triangle)
			if e != nil || ids != want.Indices {
				t.Fatal("remapped ids", ids, want.Indices, e)
			}
			for i, id := range ids {
				bits, e := p.VertexBits(int(id))
				if e != nil || bits != normalTestBits(want.Vertices[i]) {
					t.Fatal("source vertex bits", bits, e)
				}
			}
			r, e := TriangleNormalIEEELab(p, want.Triangle)
			if e != nil || r.State != TriangleNormalIEEEComputed || r.NormalBits() != normalTestBits(want.Normal) {
				t.Fatal(m.Path, want.Triangle, r, e, want.Normal)
			}
			for i, u := range r.NormalBits() {
				binary.LittleEndian.PutUint32(raw[i*4:], u)
			}
			digest.Write(raw[:])
			total++
			n := r.Normal
			s := float32(float32(float32(n.Y*n.Y)+float32(n.X*n.X)) + float32(n.Z*n.Z))
			if math.Float32bits(s) != 0x3f800000 {
				notUnit++
			}
			vertices := normalTestVertices(want.Vertices)
			var a, b [3]float64
			a = [3]float64{float64(vertices[1].X) - float64(vertices[0].X), float64(vertices[1].Y) - float64(vertices[0].Y), float64(vertices[1].Z) - float64(vertices[0].Z)}
			b = [3]float64{float64(vertices[2].X) - float64(vertices[0].X), float64(vertices[2].Y) - float64(vertices[0].Y), float64(vertices[2].Z) - float64(vertices[0].Z)}
			cross := [3]float64{a[1]*b[2] - b[1]*a[2], a[2]*b[0] - b[2]*a[0], b[1]*a[0] - a[1]*b[0]}
			root := math.Sqrt((cross[0]*cross[0] + cross[1]*cross[1]) + cross[2]*cross[2])
			var naive [3]uint32
			for i, c := range cross {
				naive[i] = math.Float32bits(float32(c / root))
			}
			if naive != r.NormalBits() {
				naiveDifference++
			}
			if want.Root != nil {
				u, _ := strconv.ParseUint(want.Square, 16, 32)
				got := fmt.Sprintf("%08x", math.Float32bits(triangleNormalIEEESqrt(math.Float32frombits(uint32(u)))))
				if got != *want.Root {
					t.Fatal("root projection", got, *want.Root)
				}
			}
		}
		if hex.EncodeToString(digest.Sum(nil)) != m.NormalSHA {
			t.Fatal("normal stream hash")
		}
		if sha256.Sum256(p.data) != before {
			t.Fatal("source changed")
		}
	}
	if total != 296 || notUnit != 128 || naiveDifference != 171 {
		t.Fatal("integral corpus", total, notUnit, naiveDifference)
	}
	for _, v := range synthetic {
		r, e := TriangleNormalIEEELab(normalTestBlob(normalTestVertices(v.Vertices), false), 0)
		want := TriangleNormalIEEEComputed
		if v.Branch == "fallback_001" {
			want = TriangleNormalIEEENativeDegenerateFallback
		}
		if e != nil || r.State != want || r.NormalBits() != normalTestBits(v.Normal) {
			t.Fatal("synthetic exact", r, e, v)
		}
	}
}
func TestTriangleNormalIEEESqrtProjectionCorpus(t *testing.T) {
	path := os.Getenv("AAEMU_NORMAL_SQRT_VECTORS")
	if path == "" {
		t.Skip("optional exact sqrt/boundary projections")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	var v struct {
		Count int `json:"sqrt_projection_count"`
		Roots []struct {
			Input string `json:"input_bits"`
			Root  string `json:"root_bits"`
		} `json:"sqrt_projections"`
		Boundary []normalExpectedRecord `json:"epsilon_triangle_boundary_cases"`
	}
	if e = json.Unmarshal(b, &v); e != nil {
		t.Fatal(e)
	}
	if v.Count != 1144 || len(v.Roots) != 1144 || len(v.Boundary) != 5 {
		t.Fatal("projection counts")
	}
	for _, c := range v.Roots {
		u, _ := strconv.ParseUint(c.Input, 16, 32)
		got := fmt.Sprintf("%08x", math.Float32bits(triangleNormalIEEESqrt(math.Float32frombits(uint32(u)))))
		if got != c.Root {
			t.Fatal(c.Input, got, c.Root)
		}
	}
	for _, c := range v.Boundary {
		r, e := TriangleNormalIEEELab(normalTestBlob(normalTestVertices(c.Vertices), false), 0)
		want := TriangleNormalIEEEComputed
		if c.Branch == "fallback_001" {
			want = TriangleNormalIEEENativeDegenerateFallback
		}
		if e != nil || r.State != want || r.NormalBits() != normalTestBits(c.Normal) {
			t.Fatal("epsilon boundary", r, e, c)
		}
	}
}

var normalBenchmarkSink TriangleNormalIEEEResult

func BenchmarkTriangleNormalIEEEOnDemand(b *testing.B) {
	meshes, _ := normalTestCorpus(b)
	for _, m := range meshes {
		if m.Kind == 0 {
			continue
		}
		b.Run(filepath.Base(m.Path), func(b *testing.B) {
			p := normalTestLoad(b, m)
			b.ReportAllocs()
			b.ResetTimer()
			var r TriangleNormalIEEEResult
			var e error
			for i := 0; i < b.N; i++ {
				r, e = TriangleNormalIEEELab(p, i%m.Count)
				if e != nil {
					b.Fatal(e)
				}
			}
			normalBenchmarkSink = r
		})
	}
}
