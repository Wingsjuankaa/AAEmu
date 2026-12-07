package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"reflect"
	"sync"
	"testing"
)

func brushPoseTestMatrix(scale float32) RawBrushMatrix34 {
	return RawBrushMatrix34{scale, 0, 0, 1024, 0, scale, 0, 2048, 0, 0, scale, math.Float32frombits(0x80000000)}
}
func brushPoseTestWords(r BrushPoseIEEEResult) []uint32 {
	out := []uint32{math.Float32bits(r.EntityPose.Position.X), math.Float32bits(r.EntityPose.Position.Y), math.Float32bits(r.EntityPose.Position.Z)}
	for _, v := range r.EntityPose.Quaternion {
		out = append(out, math.Float32bits(v))
	}
	out = append(out, math.Float32bits(r.Scale))
	for _, v := range r.ColumnLengths {
		out = append(out, math.Float32bits(v))
	}
	b := func(v bool) uint32 {
		if v {
			return 1
		}
		return 0
	}
	return append(out, uint32(r.ColumnsComputed), b(r.ColumnLengthsMatch), b(r.ScaleAbove30), uint32(r.QuaternionBranch))
}
func TestBrushPoseIEEEScaleTranslationAndDiagnostic(t *testing.T) {
	for _, scale := range []float32{1, 2, 30, 31, -2, -31} {
		m := brushPoseTestMatrix(scale)
		before := m
		r, e := ExtractBrushPoseIEEELab(m)
		if e != nil || r.EntityPose.Position.X != 1024 || r.EntityPose.Position.Y != 2048 || math.Float32bits(r.EntityPose.Position.Z) != 0x80000000 || r.Scale != float32(math.Abs(float64(scale))) || r.ScaleAbove30 != (float32(math.Abs(float64(scale))) > 30) || !r.ColumnLengthsMatch || r.ColumnsComputed != 3 {
			t.Fatal(scale, r, e)
		}
		if scale > 0 && r.EntityPose.Quaternion != [4]float32{0, 0, 0, 1} {
			t.Fatal("uniform identity", r)
		}
		r.EntityPose.Quaternion[0] = 999
		r.ColumnLengths[0] = 999
		if m != before {
			t.Fatal("result aliases input")
		}
	}
	// A mismatch is a numerical candidate, not proof of model/World rejection.
	m := brushPoseTestMatrix(1)
	m[5] = 2
	r, e := ExtractBrushPoseIEEELab(m)
	if e != nil || r.ColumnLengthsMatch || r.ColumnsComputed != 2 || math.Float32bits(r.ColumnLengths[2]) != 0 {
		t.Fatal(r, e)
	}
	norm := float32(0)
	for _, q := range r.EntityPose.Quaternion {
		norm = float32(norm + float32(q*q))
	}
	if norm == 1 {
		t.Fatal("invented final normalization", r)
	}
	// Equal column lengths do not imply orthogonality or row0==column0 scale.
	m = RawBrushMatrix34{1, .6, 0, 1024, 0, .8, 0, 2048, 0, 0, 1, 30}
	r, e = ExtractBrushPoseIEEELab(m)
	if e != nil || !r.ColumnLengthsMatch || r.Scale == r.ColumnLengths[0] {
		t.Fatal("row scale separated from column predicate", r, e)
	}
}
func TestBrushPoseIEEEColumnsPresenceAndEpsilon(t *testing.T) {
	for _, word := range []uint32{0x3c23d709, 0x3c23d70a, 0x3c23d70b} {
		m := RawBrushMatrix34{0, math.Float32frombits(word), 0, 1024, 0, 0, 0, 0, 0, 0, 0, 0}
		r, e := ExtractBrushPoseIEEELab(m)
		want := word <= 0x3c23d70a
		if e != nil || r.ColumnLengthsMatch != want || r.ColumnsComputed != map[bool]uint8{true: 3, false: 2}[want] {
			t.Fatal(word, r, e)
		}
	}
	m := brushPoseTestMatrix(1)
	m[10] = 2
	r, e := ExtractBrushPoseIEEELab(m)
	if e != nil || r.ColumnLengthsMatch || r.ColumnsComputed != 3 || r.ColumnLengths[2] != 2 {
		t.Fatal("third predicate", r, e)
	}
	// The third column's square would overflow, but native evaluation skips it
	// after the first mismatch. The later finite numeric recipe still succeeds.
	m = RawBrushMatrix34{1, 0, 0, 0, 0, 2, 3e20, 0, 0, 0, 1, 0}
	r, e = ExtractBrushPoseIEEELab(m)
	if e != nil || r.ColumnsComputed != 2 || r.ColumnLengthsMatch {
		t.Fatal("short circuit", r, e)
	}
}
func TestBrushPoseIEEEAdditionalLabErrors(t *testing.T) {
	for _, m := range []RawBrushMatrix34{{}, {0, 0, 0, 0, 1, 0, 0, 0, 0, 0, 1, 0}, brushPoseTestMatrix(float32(math.Ldexp(1, -75)))} {
		r, e := ExtractBrushPoseIEEELab(m)
		if !errors.Is(e, ErrBrushPoseIEEEZeroScale) || r != (BrushPoseIEEEResult{}) {
			t.Fatal(r, e)
		}
	}
	m := brushPoseTestMatrix(1)
	m[3] = float32(math.NaN())
	if _, e := ExtractBrushPoseIEEELab(m); !errors.Is(e, ErrBrushPoseIEEENonFiniteInput) {
		t.Fatal(e)
	}
	m = brushPoseTestMatrix(math.MaxFloat32)
	if _, e := ExtractBrushPoseIEEELab(m); !errors.Is(e, ErrBrushPoseIEEENonFiniteIntermediate) {
		t.Fatal(e)
	}
	if _, _, e := brushMatrixQuaternionIEEELab([9]float32{math.MaxFloat32, 0, 0, 0, math.MaxFloat32, 0, 0, 0, math.MaxFloat32}); !errors.Is(e, ErrBrushPoseIEEENonFiniteIntermediate) {
		t.Fatal(e)
	}
}
func TestBrushPoseIEEESharedZeroAllocation(t *testing.T) {
	m := brushPoseTestMatrix(31)
	before := m
	run := func() {
		r, e := ExtractBrushPoseIEEELab(m)
		if e != nil || !r.ScaleAbove30 || !r.ColumnLengthsMatch {
			panic("candidate")
		}
	}
	if a := testing.AllocsPerRun(100, run); a != 0 {
		t.Fatal(a)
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
	if m != before {
		t.Fatal("shared source mutated")
	}
}
func brushPoseCorpusBytes(t *testing.T, key string) []byte {
	t.Helper()
	p := os.Getenv(key)
	if p == "" {
		t.Skip("optional independent instruction corpus")
	}
	b, e := os.ReadFile(p)
	if e != nil {
		t.Fatal(e)
	}
	sum := sha256.Sum256(b)
	if want := os.Getenv(key + "_SHA"); want == "" || hex.EncodeToString(sum[:]) != want {
		t.Fatal("required corpus SHA", key)
	}
	return b
}
func TestBrushPoseIEEEIndependentInstructionCorpora(t *testing.T) {
	var matrix struct {
		Count  int    `json:"case_count"`
		Method string `json:"method_sha256"`
		Cases  []struct {
			Input          []uint32 `json:"matrix_words"`
			Status, Branch string
			Output         []uint32 `json:"quaternion_words"`
		} `json:"cases"`
	}
	if e := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_BRUSH_MATRIX_VECTORS"), &matrix); e != nil {
		t.Fatal(e)
	}
	if matrix.Count != 1069 || len(matrix.Cases) != 1069 || matrix.Method != "79d8c314714da72e8a5d9082abab379bf34fe7d14fd093aa2090f59f33b650d6" {
		t.Fatal("matrix provenance")
	}
	branches := map[string]BrushQuaternionIEEEBranch{"trace_positive": BrushQuaternionIEEETracePositive, "X_dominant": BrushQuaternionIEEEXDominant, "Y_dominant": BrushQuaternionIEEEYDominant, "Z_dominant": BrushQuaternionIEEEZDominant}
	matrixOK := 0
	for i, c := range matrix.Cases {
		if len(c.Input) != 9 {
			t.Fatal(i)
		}
		var m [9]float32
		for j, b := range c.Input {
			m[j] = math.Float32frombits(b)
		}
		q, branch, e := brushMatrixQuaternionIEEELab(m)
		if c.Status == "nonfinite_input_additional_profile" {
			if !errors.Is(e, ErrBrushPoseIEEENonFiniteInput) {
				t.Fatal(i, e)
			}
			continue
		}
		got := []uint32{math.Float32bits(q[0]), math.Float32bits(q[1]), math.Float32bits(q[2]), math.Float32bits(q[3])}
		if c.Status != "ok" || e != nil || !reflect.DeepEqual(got, c.Output) || branch != branches[c.Branch] {
			t.Fatal(i, c.Branch, got, c.Output, branch, e)
		}
		matrixOK++
	}
	if matrixOK != 1042 {
		t.Fatal(matrixOK)
	}
	var pipeline struct {
		Count  int    `json:"case_count"`
		Method string `json:"method_sha256"`
		Cases  []struct {
			Name, Status string
			Input        []uint32 `json:"matrix_words"`
			Output       []uint32 `json:"output_words"`
		} `json:"cases"`
	}
	if e := json.Unmarshal(brushPoseCorpusBytes(t, "ZONEGO_BRUSH_POSE_VECTORS"), &pipeline); e != nil {
		t.Fatal(e)
	}
	if pipeline.Count != 734 || len(pipeline.Cases) != 734 || pipeline.Method != "842ab12f37dab49548f3feb62aea4c435c0fdff460bb23072e80868f644e49b7" {
		t.Fatal("pose provenance")
	}
	counts := map[string]int{}
	for i, c := range pipeline.Cases {
		if len(c.Input) != 12 {
			t.Fatal(i)
		}
		var m RawBrushMatrix34
		for j, b := range c.Input {
			m[j] = math.Float32frombits(b)
		}
		r, e := ExtractBrushPoseIEEELab(m)
		counts[c.Status]++
		switch c.Status {
		case "ok":
			if e != nil || !reflect.DeepEqual(brushPoseTestWords(r), c.Output) {
				t.Fatalf("%d %s got%08x err%v want%08x", i, c.Name, brushPoseTestWords(r), e, c.Output)
			}
		case "input":
			if !errors.Is(e, ErrBrushPoseIEEENonFiniteInput) {
				t.Fatal(i, e)
			}
		case "intermediate":
			if !errors.Is(e, ErrBrushPoseIEEENonFiniteIntermediate) {
				t.Fatal(i, e)
			}
		case "zero_scale":
			if !errors.Is(e, ErrBrushPoseIEEEZeroScale) {
				t.Fatal(i, e)
			}
		default:
			t.Fatal(c.Status)
		}
	}
	if !reflect.DeepEqual(counts, map[string]int{"ok": 658, "input": 36, "intermediate": 28, "zero_scale": 12}) {
		t.Fatal(counts)
	}
}
func FuzzBrushPoseIEEE(f *testing.F) {
	seed := make([]byte, 48)
	for i, v := range brushPoseTestMatrix(31) {
		binary.LittleEndian.PutUint32(seed[4*i:], math.Float32bits(v))
	}
	f.Add(seed)
	f.Add(make([]byte, 48))
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 48 {
			return
		}
		var m RawBrushMatrix34
		for i := range m {
			m[i] = math.Float32frombits(binary.LittleEndian.Uint32(b[i*4:]))
		}
		r, e := ExtractBrushPoseIEEELab(m)
		if e != nil {
			if !errors.Is(e, ErrBrushPoseIEEENonFiniteInput) && !errors.Is(e, ErrBrushPoseIEEENonFiniteIntermediate) && !errors.Is(e, ErrBrushPoseIEEEZeroScale) {
				t.Fatal(e)
			}
			if r != (BrushPoseIEEEResult{}) {
				t.Fatal("partial result", r)
			}
			return
		}
		if r.Scale <= 0 || r.ColumnsComputed < 2 || r.ColumnsComputed > 3 || r.QuaternionBranch == BrushQuaternionIEEEUnavailable || r.QuaternionBranch > BrushQuaternionIEEEZDominant {
			t.Fatal(r)
		}
		for _, w := range brushPoseTestWords(r)[:11] {
			if !triangleNormalIEEEFinite(math.Float32frombits(w)) {
				t.Fatal(r)
			}
		}
		if math.Float32bits(r.EntityPose.Position.X) != math.Float32bits(m[3]) || math.Float32bits(r.EntityPose.Position.Y) != math.Float32bits(m[7]) || math.Float32bits(r.EntityPose.Position.Z) != math.Float32bits(m[11]) {
			t.Fatal("translation changed", r, m)
		}
	})
}
