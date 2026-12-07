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

func rayTriangleTestInput() RayTriangleIEEEInput {
	return RayTriangleIEEEInput{Origin: Vec3{.25, .25, 1}, Delta: Vec3{0, 0, -2}, Vertices: [3]Vec3{{0, 0, 0}, {1, 0, 0}, {0, 1, 0}}, Normal: Vec3{0, 0, 1}}
}
func rayTriangleTestWords(in RayTriangleIEEEInput) [19]uint32 {
	return [19]uint32{math.Float32bits(in.Origin.X), math.Float32bits(in.Origin.Y), math.Float32bits(in.Origin.Z), math.Float32bits(in.Delta.X), math.Float32bits(in.Delta.Y), math.Float32bits(in.Delta.Z), math.Float32bits(in.Vertices[0].X), math.Float32bits(in.Vertices[0].Y), math.Float32bits(in.Vertices[0].Z), math.Float32bits(in.Vertices[1].X), math.Float32bits(in.Vertices[1].Y), math.Float32bits(in.Vertices[1].Z), math.Float32bits(in.Vertices[2].X), math.Float32bits(in.Vertices[2].Y), math.Float32bits(in.Vertices[2].Z), math.Float32bits(in.Normal.X), math.Float32bits(in.Normal.Y), math.Float32bits(in.Normal.Z), math.Float32bits(in.Control10)}
}
func rayTriangleTestFromWords(w [19]uint32) RayTriangleIEEEInput {
	v := func(i int) Vec3 {
		return Vec3{math.Float32frombits(w[i]), math.Float32frombits(w[i+1]), math.Float32frombits(w[i+2])}
	}
	return RayTriangleIEEEInput{Origin: v(0), Delta: v(3), Vertices: [3]Vec3{v(6), v(9), v(12)}, Normal: v(15), Control10: math.Float32frombits(w[18])}
}

func TestRayTriangleIEEEKnownBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		z, dz    float32
		want     bool
		fraction uint32
	}{
		{"inside", 1, -2, true, 0x3f000000}, {"reverse-ray", -1, 2, true, 0x3f000000}, {"endpoint", 1, -1, true, 0x3f800000}, {"origin", 0, -1, true, 0x80000000}, {"rounded-origin-band", -1e-10, -1, true, math.Float32bits(-1e-10)}, {"behind", -1, -1, false, 0}, {"beyond", 2, -1, false, 0},
	} {
		t.Run(tc.name, func(t *testing.T) {
			in := rayTriangleTestInput()
			in.Origin.Z = tc.z
			in.Delta.Z = tc.dz
			r, hit, e := IntersectRayTriangleIEEELab(in)
			if e != nil || hit != tc.want {
				t.Fatal(r, hit, e)
			}
			if hit && (r.Points[0] != (Vec3{.25, .25, 0}) || r.Points[1] != r.Points[0] || r.FeatureRaw != 0x20402040 || !r.FractionDerived || math.Float32bits(r.DerivedFraction) != tc.fraction) {
				t.Fatal(r)
			}
			if !hit && (r != (RayTriangleIEEEResult{})) {
				t.Fatal("miss output is invalid/zero", r)
			}
		})
	}
	for _, point := range [][2]float32{{0, 0}, {1, 0}, {0, 1}, {.5, 0}, {0, .5}, {.5, .5}} {
		in := rayTriangleTestInput()
		in.Origin.X, in.Origin.Y = point[0], point[1]
		if _, hit, e := IntersectRayTriangleIEEELab(in); e != nil || !hit {
			t.Fatal(point, hit, e)
		}
	}
	for _, bits := range []uint32{0x38d1b715, 0x38d1b716, 0x38d1b717, 0x38d1b718, 0x38d1b719} {
		d := math.Float32frombits(bits)
		in := rayTriangleTestInput()
		in.Origin.Z = d * .5
		in.Delta.Z = -d
		in.Control10 = 1
		_, hit, e := IntersectRayTriangleIEEELab(in)
		if e != nil || hit != (bits >= 0x38d1b718) {
			t.Fatal("near-parallel threshold", bits, hit, e)
		}
	}
	in := rayTriangleTestInput()
	in.Delta.Z = 0
	if _, hit, e := IntersectRayTriangleIEEELab(in); hit || e != nil {
		t.Fatal("parallel", hit, e)
	}
	in.Delta.Z = -1e-23
	in.Origin.Z = 5e-24
	if _, hit, e := IntersectRayTriangleIEEELab(in); hit || e != nil {
		t.Fatal("squared dot underflows to zero", hit, e)
	}
}

func TestRayTriangleIEEEControlNormalAndDegeneracy(t *testing.T) {
	in := rayTriangleTestInput()
	in.Origin.Y = -.05
	if _, hit, e := IntersectRayTriangleIEEELab(in); e != nil || hit {
		t.Fatal("outside without control", hit, e)
	}
	in.Control10 = .01
	if r, hit, e := IntersectRayTriangleIEEELab(in); e != nil || !hit || r.Points[0].Y != -.05 {
		t.Fatal("explicit control branch", r, hit, e)
	}
	in = rayTriangleTestInput()
	in.Control10 = -1
	if _, hit, e := IntersectRayTriangleIEEELab(in); e != nil || hit {
		t.Fatal("negative finite control is evaluated, not given a semantic default", hit, e)
	}
	in = rayTriangleTestInput()
	in.Normal = Vec3{math.Float32frombits(0x80000000), 0, 2}
	r, hit, e := IntersectRayTriangleIEEELab(in)
	if e != nil || !hit || r.RawOutputWords()[6] != 0x80000000 || r.Normal.Z != 2 {
		t.Fatal("normal copied without normalization", r, hit, e)
	}
	in = rayTriangleTestInput()
	in.Normal.Z = -1
	if _, hit, e := IntersectRayTriangleIEEELab(in); e != nil || hit {
		t.Fatal("winding/normal sign", hit, e)
	}
	in.Vertices[1], in.Vertices[2] = in.Vertices[2], in.Vertices[1]
	if r, hit, e := IntersectRayTriangleIEEELab(in); e != nil || !hit || r.Normal.Z != -1 {
		t.Fatal("supplied orientation", r, hit, e)
	}
	in = rayTriangleTestInput()
	in.Vertices = [3]Vec3{}
	if _, hit, e := IntersectRayTriangleIEEELab(in); e != nil || !hit {
		t.Fatal("no invented zero-area rejection", hit, e)
	}
	in = rayTriangleTestInput()
	in.Normal = Vec3{}
	if _, hit, e := IntersectRayTriangleIEEELab(in); e != nil || hit {
		t.Fatal("zero normal near branch", hit, e)
	}
	in.Control10 = -1
	if _, hit, e := IntersectRayTriangleIEEELab(in); hit || !errors.Is(e, ErrRayTriangleIEEENonFiniteIntermediate) {
		t.Fatal("finite profile rejects executed0/0", hit, e)
	}
}

func TestRayTriangleIEEEFiniteProfileAndPurity(t *testing.T) {
	base := rayTriangleTestWords(rayTriangleTestInput())
	for i := range base {
		for _, bad := range []uint32{0x7f800000, 0xff800000, 0x7fc12345} {
			w := base
			w[i] = bad
			_, hit, e := IntersectRayTriangleIEEELab(rayTriangleTestFromWords(w))
			if hit || !errors.Is(e, ErrRayTriangleIEEENonFiniteInput) || !errors.Is(e, ErrRayTriangleIEEEProfile) {
				t.Fatal(i, bad, hit, e)
			}
		}
	}
	mx := float32(math.MaxFloat32)
	for _, change := range []func(*RayTriangleIEEEInput){
		func(in *RayTriangleIEEEInput) { in.Normal = Vec3{mx, 0, 1}; in.Delta = Vec3{mx, 0, -2} },
		func(in *RayTriangleIEEEInput) { in.Origin.X = mx; in.Delta.X = -mx },
		func(in *RayTriangleIEEEInput) { in.Vertices[1].X = 1e30 },
		func(in *RayTriangleIEEEInput) {
			in.Origin.X = mx / 2
			in.Vertices = [3]Vec3{{-mx / 2, 0, 0}, {-mx / 2, 0, 0}, {-mx / 2, 0, 0}}
		},
		func(in *RayTriangleIEEEInput) {
			in.Origin = Vec3{mx, .25, 5e-20}
			in.Delta = Vec3{mx, 0, -1e-19}
			in.Vertices = [3]Vec3{{mx, 0, 0}, {mx, 0, 0}, {mx, 0, 0}}
		},
	} {
		in := rayTriangleTestInput()
		change(&in)
		if _, hit, e := IntersectRayTriangleIEEELab(in); hit || !errors.Is(e, ErrRayTriangleIEEENonFiniteIntermediate) {
			t.Fatal("executed overflow", in, hit, e)
		}
	}
	in := rayTriangleTestInput()
	before := rayTriangleTestWords(in)
	want, _, _ := IntersectRayTriangleIEEELab(in)
	if allocs := testing.AllocsPerRun(1000, func() {
		r, hit, e := IntersectRayTriangleIEEELab(in)
		if e != nil || !hit || r.RawOutputWords() != want.RawOutputWords() {
			panic("query")
		}
	}); allocs != 0 {
		t.Fatal("allocations", allocs)
	}
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 1000; j++ {
				r, hit, e := IntersectRayTriangleIEEELab(in)
				if e != nil || !hit || r.RawOutputWords() != want.RawOutputWords() {
					t.Error(r, hit, e)
					return
				}
			}
		}()
	}
	wg.Wait()
	if rayTriangleTestWords(in) != before {
		t.Fatal("input mutated")
	}
}

func FuzzRayTriangleIEEE(f *testing.F) {
	encode := func(w [19]uint32) []byte {
		b := make([]byte, 76)
		for i, v := range w {
			binary.LittleEndian.PutUint32(b[i*4:], v)
		}
		return b
	}
	f.Add(encode(rayTriangleTestWords(rayTriangleTestInput())))
	f.Add(make([]byte, 76))
	f.Add([]byte("ray"))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 76 {
			return
		}
		var w [19]uint32
		for i := range w {
			w[i] = binary.LittleEndian.Uint32(b[i*4:])
		}
		in := rayTriangleTestFromWords(w)
		r, hit, e := IntersectRayTriangleIEEELab(in)
		if e != nil {
			if hit || !errors.Is(e, ErrRayTriangleIEEEProfile) || r != (RayTriangleIEEEResult{}) {
				t.Fatal("error contract", r, hit, e)
			}
			return
		}
		if !hit {
			if r != (RayTriangleIEEEResult{}) {
				t.Fatal("miss result")
			}
			return
		}
		if !r.FractionDerived || !rayTriangleIEEEFinite(r.DerivedFraction) || r.FeatureRaw != 0x20402040 {
			t.Fatal("hit contract", r)
		}
		out := r.RawOutputWords()
		for i := 0; i < 3; i++ {
			if out[i] != out[i+3] || out[i+6] != w[i+15] || !rayTriangleIEEEFinite(math.Float32frombits(out[i])) {
				t.Fatal("hit words", out)
			}
		}
		again, hit2, e2 := IntersectRayTriangleIEEELab(in)
		if e2 != nil || !hit2 || again.RawOutputWords() != out || math.Float32bits(again.DerivedFraction) != math.Float32bits(r.DerivedFraction) || rayTriangleTestWords(in) != w {
			t.Fatal("purity")
		}
	})
}

// The optional corpus is derived by a static instruction interpreter. It is not
// a capture from executing the retail DLL and does not fix the engine's MXCSR.
func TestRayTriangleIEEEInstructionDerivedVectors(t *testing.T) {
	path := os.Getenv("AAEMU_RAYTRIANGLE_VECTORS")
	if path == "" {
		t.Skip("optional Python instruction-derived vectors")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	if expected := os.Getenv("AAEMU_RAYTRIANGLE_VECTOR_SHA"); expected != "" {
		sum := sha256.Sum256(b)
		if hex.EncodeToString(sum[:]) != expected {
			t.Fatal("vector SHA")
		}
	}
	var corpus struct {
		Entry        string `json:"entry"`
		ModuleSHA    string `json:"module_sha256"`
		ExportSHA    string `json:"export_sha256"`
		Count        int    `json:"vector_count"`
		Coverage     int    `json:"executed_instruction_addresses"`
		Instructions int    `json:"instruction_count"`
		Sensitive    int    `json:"edge_f64_sensitive_count"`
		Vectors      []struct {
			Name      string     `json:"name"`
			Input     [19]uint32 `json:"input_words_u32"`
			Status    string     `json:"status"`
			Output    [10]uint32 `json:"output_words_u32"`
			Fraction  uint32     `json:"derived_fraction_word_u32"`
			Sensitive bool       `json:"edge_f64_sensitive"`
		} `json:"vectors"`
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if corpus.Entry != "3515ab20" || corpus.ModuleSHA != "b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20" || corpus.ExportSHA != "c471aaf8e98963a36c984003d6324a93399a9d6e6d9bc22f4d22664b774130bf" || corpus.Count != 3732 || len(corpus.Vectors) != 3732 || corpus.Coverage != 395 || corpus.Instructions != 395 || corpus.Sensitive != 169 {
		t.Fatal("corpus provenance/coverage")
	}
	counts := map[string]int{}
	sensitive := 0
	for _, v := range corpus.Vectors {
		in := rayTriangleTestFromWords(v.Input)
		r, hit, e := IntersectRayTriangleIEEELab(in)
		counts[v.Status]++
		if v.Sensitive {
			sensitive++
		}
		switch v.Status {
		case "hit":
			if e != nil || !hit || !r.FractionDerived || r.RawOutputWords() != v.Output || math.Float32bits(r.DerivedFraction) != v.Fraction {
				t.Fatalf("%s hit=%v err=%v output=%08x expected=%08x fraction=%08x expected=%08x", v.Name, hit, e, r.RawOutputWords(), v.Output, math.Float32bits(r.DerivedFraction), v.Fraction)
			}
		case "miss":
			if e != nil || hit || r != (RayTriangleIEEEResult{}) {
				t.Fatal(v.Name, r, hit, e)
			}
		case "input_error":
			if hit || !errors.Is(e, ErrRayTriangleIEEENonFiniteInput) {
				t.Fatal(v.Name, hit, e)
			}
		case "intermediate_error":
			if hit || !errors.Is(e, ErrRayTriangleIEEENonFiniteIntermediate) {
				t.Fatal(v.Name, hit, e)
			}
		default:
			t.Fatal("unknown vector status", v.Status)
		}
	}
	if counts["hit"] != 2159 || counts["miss"] != 1506 || counts["input_error"] != 57 || counts["intermediate_error"] != 10 || sensitive != 169 {
		t.Fatal("incomplete vector set", counts, sensitive)
	}
}
