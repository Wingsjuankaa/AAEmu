package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strings"
	"sync"
	"testing"
)

func physicalMatrixPoseIdentity() [12]float32 { return [12]float32{1, 0, 0, 0, 0, 1, 0, 0, 0, 0, 1, 0} }
func physicalMatrixPoseBits(r PhysicalMatrixPoseIEEEResult) [8]uint32 {
	return [8]uint32{math.Float32bits(r.Pose.Position.X), math.Float32bits(r.Pose.Position.Y), math.Float32bits(r.Pose.Position.Z), math.Float32bits(r.Pose.Quaternion[0]), math.Float32bits(r.Pose.Quaternion[1]), math.Float32bits(r.Pose.Quaternion[2]), math.Float32bits(r.Pose.Quaternion[3]), math.Float32bits(r.Scale)}
}
func TestPhysicalMatrixPoseIEEEOriginalDerivedVectors(t *testing.T) {
	path := os.Getenv("ZONEGO_PHYSICAL_MATRIX_POSE_VECTORS")
	if path == "" {
		t.Skip("explicit pinned instruction-derived finite-RNE corpus")
	}
	data, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(data)
	const expectedSHA = "3dccb60765dfecd2f5238874264325b4fe2dff61eedf5a93ea305d6e2910b0d1"
	if hex.EncodeToString(h[:]) != expectedSHA {
		t.Fatal("corpus SHA")
	}
	var corpus struct {
		Cases []struct {
			Name    string
			M34     *[12]uint32
			M33     *[9]uint32
			Initial struct {
				Position   [3]uint32
				Quaternion [4]uint32
				Scale      uint32
			}
			Expected     []json.RawMessage
			Status, Gate string
		}
	}
	if e = json.Unmarshal(data, &corpus); e != nil {
		t.Fatal(e)
	}
	if len(corpus.Cases) != 19 {
		t.Fatal("19 independent cases required")
	}
	computed, gates := 0, 0
	for _, v := range corpus.Cases {
		t.Run(v.Name, func(t *testing.T) {
			var m34 *[12]float32
			var m33 *[9]float32
			var a [12]float32
			var b [9]float32
			if v.M34 != nil {
				for i, w := range *v.M34 {
					a[i] = math.Float32frombits(w)
				}
				m34 = &a
			}
			if v.M33 != nil {
				for i, w := range *v.M33 {
					b[i] = math.Float32frombits(w)
				}
				m33 = &b
			}
			initial := PhysicalPoseIEEE{Position: Vec3{math.Float32frombits(v.Initial.Position[0]), math.Float32frombits(v.Initial.Position[1]), math.Float32frombits(v.Initial.Position[2])}}
			for i, w := range v.Initial.Quaternion {
				initial.Quaternion[i] = math.Float32frombits(w)
			}
			result, err := AdaptPhysicalMatrixPoseIEEELab(m34, m33, initial, math.Float32frombits(v.Initial.Scale))
			if v.Status == "additional-lab-gate" {
				gates++
				want := ErrPhysicalMatrixPoseIEEENonFiniteIntermediate
				if strings.Contains(v.Gate, "zero scale") {
					want = ErrPhysicalMatrixPoseIEEEZeroScale
				}
				if !errors.Is(err, want) || result != (PhysicalMatrixPoseIEEEResult{}) {
					t.Fatal("additional gate", err, want, result)
				}
				return
			}
			computed++
			if err != nil || len(v.Expected) != 2 {
				t.Fatal(err)
			}
			var expected struct {
				Position   [3]uint32
				Quaternion [4]uint32
				Scale      uint32
			}
			var meta struct {
				Path   string
				Writes []string
				Branch string `json:"quaternion_branch"`
			}
			if e = json.Unmarshal(v.Expected[0], &expected); e != nil {
				t.Fatal(e)
			}
			if e = json.Unmarshal(v.Expected[1], &meta); e != nil {
				t.Fatal(e)
			}
			want := [8]uint32{expected.Position[0], expected.Position[1], expected.Position[2], expected.Quaternion[0], expected.Quaternion[1], expected.Quaternion[2], expected.Quaternion[3], expected.Scale}
			if physicalMatrixPoseBits(result) != want {
				t.Fatalf("bits got%08x want%08x", physicalMatrixPoseBits(result), want)
			}
			if result.PositionWritten != (m34 != nil) || result.RotationScaleWritten != (m34 != nil || m33 != nil) {
				t.Fatal("write masks", result)
			}
			branch := meta.Branch
			if branch == "" {
				branch = "no-write"
			}
			if result.QuaternionBranch.String() != branch {
				t.Fatal("native branch", result.QuaternionBranch, branch)
			}
			if m34 != nil {
				direct, e := PhysicalMatrix34PoseIEEELab(a)
				if e != nil || physicalMatrixPoseBits(direct) != want || direct.QuaternionBranch != result.QuaternionBranch {
					t.Fatal("M34 entry", e)
				}
			}
		})
	}
	if computed != 16 || gates != 3 {
		t.Fatal(computed, gates)
	}
	t.Log("19 exact Fraction/RNE derivations:16 successful adapters,3 additional lab stops; no DLL captures")
}

func TestPhysicalMatrixPoseIEEEBranchesAndUnnormalizedCandidates(t *testing.T) {
	cases := []struct {
		m      [12]float32
		branch PhysicalMatrixQuaternionIEEEBranch
	}{
		{physicalMatrixPoseIdentity(), PhysicalMatrixQuaternionIEEETracePositive},
		{[12]float32{1, 0, 0, 0, 0, -1, 0, 0, 0, 0, -1, 0}, PhysicalMatrixQuaternionIEEEXDominant},
		{[12]float32{-1, 0, 0, 0, 0, 1, 0, 0, 0, 0, -1, 0}, PhysicalMatrixQuaternionIEEEYDominant},
		{[12]float32{-1, 0, 0, 0, 0, -1, 0, 0, 0, 0, 1, 0}, PhysicalMatrixQuaternionIEEEZDominant},
		{[12]float32{0, 1, 0, 0, 1, 0, 0, 0, 0, 0, -1, 0}, PhysicalMatrixQuaternionIEEEXDominant},
		{[12]float32{-1, 0, 0, 0, 0, 0, 1, 0, 0, 1, 0, 0}, PhysicalMatrixQuaternionIEEEYDominant},
		{[12]float32{0, 1, 0, 0, 0, 0, 1, 0, 1, 0, 0, 0}, PhysicalMatrixQuaternionIEEEXDominant},
	}
	for _, v := range cases {
		got, e := PhysicalMatrix34PoseIEEELab(v.m)
		if e != nil || got.QuaternionBranch != v.branch || !got.PositionWritten || !got.RotationScaleWritten {
			t.Fatal(got, e)
		}
	}
	m := physicalMatrixPoseIdentity()
	m[0] = -2
	m[5] = -2
	m[10] = -2
	r, e := PhysicalMatrix34PoseIEEELab(m)
	if e != nil || r.Scale != 2 {
		t.Fatal(r, e)
	}
	q := r.Pose.Quaternion
	norm := float32(float32(float32(q[0]*q[0])+float32(q[1]*q[1])) + float32(float32(q[2]*q[2])+float32(q[3]*q[3])))
	if norm == 1 || math.Abs(float64(norm)-0.5) > 0.00001 {
		t.Fatal("reflection candidate normalized or signed scale invented", r, norm)
	}
	m = physicalMatrixPoseIdentity()
	m[0] = 2
	m[5] = 3
	m[10] = 4
	r, e = PhysicalMatrix34PoseIEEELab(m)
	if e != nil || r.Scale != 2 {
		t.Fatal("first row replaced withcolumn/determinant scale", r, e)
	}
	m = physicalMatrixPoseIdentity()
	m[1] = 1
	if _, e = PhysicalMatrix34PoseIEEELab(m); e != nil {
		t.Fatal("shear silently used as native eligibility gate", e)
	}
	m = physicalMatrixPoseIdentity()
	m[3] = math.Float32frombits(0x80000000)
	m[7] = 9
	m[11] = 11
	r, e = PhysicalMatrix34PoseIEEELab(m)
	if e != nil || math.Float32bits(r.Pose.Position.X) != 0x80000000 || r.Pose.Position.Y != 9 || r.Pose.Position.Z != 11 {
		t.Fatal("translation copied/translated", r, e)
	}
}

func TestPhysicalMatrixPoseIEEEExecutedInputsAndWritePreservation(t *testing.T) {
	nan := math.Float32frombits(0x7fc12345)
	negzero := math.Float32frombits(0x80000000)
	initial := PhysicalPoseIEEE{Position: Vec3{nan, negzero, float32(math.Inf(-1))}, Quaternion: [4]float32{nan, negzero, 1, nan}}
	scale := math.Float32frombits(0x7fa54321)
	r, e := AdaptPhysicalMatrixPoseIEEELab(nil, nil, initial, scale)
	want := PhysicalMatrixPoseIEEEResult{Pose: initial, Scale: scale}
	if e != nil || r.PositionWritten || r.RotationScaleWritten || r.QuaternionBranch != PhysicalMatrixQuaternionIEEENoWrite || physicalMatrixPoseBits(r) != physicalMatrixPoseBits(want) {
		t.Fatal("nil inputs fabricated/validated a pose", r, e)
	}
	m33 := [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}
	r, e = AdaptPhysicalMatrixPoseIEEELab(nil, &m33, initial, scale)
	if e != nil || r.PositionWritten || !r.RotationScaleWritten || r.Scale != 1 || r.Pose.Quaternion != [4]float32{0, 0, 0, 1} {
		t.Fatal("M33 output scope", r, e)
	}
	if math.Float32bits(r.Pose.Position.X) != 0x7fc12345 || math.Float32bits(r.Pose.Position.Y) != 0x80000000 || !math.IsInf(float64(r.Pose.Position.Z), -1) {
		t.Fatal("M33 fabricated initialposition")
	}
	m34 := physicalMatrixPoseIdentity()
	m33[0] = nan
	r, e = AdaptPhysicalMatrixPoseIEEELab(&m34, &m33, initial, scale)
	if e != nil || physicalMatrixPoseBits(r) != [8]uint32{0, 0, 0, 0, 0, 0, 0x3f800000, 0x3f800000} {
		t.Fatal("unselectedM33/overwritteninitial inspected", r, e)
	}
	m34 = [12]float32{}
	if _, e = AdaptPhysicalMatrixPoseIEEELab(&m34, &m33, initial, scale); !errors.Is(e, ErrPhysicalMatrixPoseIEEEZeroScale) {
		t.Fatal("M33 used torepair selectedM34", e)
	}
	if _, e = AdaptPhysicalMatrixPoseIEEELab(nil, &m33, initial, scale); !errors.Is(e, ErrPhysicalMatrixPoseIEEENonFiniteInput) {
		t.Fatal("selectedM33 ignored", e)
	}
}

func TestPhysicalMatrixPoseIEEEAdditionalStops(t *testing.T) {
	for i := 0; i < 12; i++ {
		for _, bad := range []float32{math.Float32frombits(0x7fa54321), float32(math.Inf(1)), float32(math.Inf(-1))} {
			m := physicalMatrixPoseIdentity()
			m[i] = bad
			r, e := PhysicalMatrix34PoseIEEELab(m)
			if !errors.Is(e, ErrPhysicalMatrixPoseIEEENonFiniteInput) || r != (PhysicalMatrixPoseIEEEResult{}) {
				t.Fatal(i, e)
			}
		}
	}
	for _, bits := range []uint32{0, 0x80000000, 1, 0x00800000} {
		m := [12]float32{}
		m[0] = math.Float32frombits(bits)
		if _, e := PhysicalMatrix34PoseIEEELab(m); !errors.Is(e, ErrPhysicalMatrixPoseIEEEZeroScale) {
			t.Fatal("zero/underflow gate", bits, e)
		}
	}
	m := physicalMatrixPoseIdentity()
	m[0] = math.MaxFloat32
	if _, e := PhysicalMatrix34PoseIEEELab(m); !errors.Is(e, ErrPhysicalMatrixPoseIEEENonFiniteIntermediate) {
		t.Fatal("squareoverflow", e)
	}
	// A finite first row can coexist with an overflowing normalized later row.
	m = physicalMatrixPoseIdentity()
	m[0] = 0.5
	m[5] = math.MaxFloat32
	if _, e := PhysicalMatrix34PoseIEEELab(m); !errors.Is(e, ErrPhysicalMatrixPoseIEEENonFiniteIntermediate) {
		t.Fatal("normalizeoverflow", e)
	}
}

func TestPhysicalMatrixPoseIEEESharedValuesZeroAllocation(t *testing.T) {
	m := physicalMatrixPoseIdentity()
	m[0] = 2
	m[1] = 1
	m[7] = math.Float32frombits(0x80000000)
	before := m
	want, e := PhysicalMatrix34PoseIEEELab(m)
	if e != nil {
		t.Fatal(e)
	}
	var sink PhysicalMatrixPoseIEEEResult
	if n := testing.AllocsPerRun(1000, func() {
		var err error
		sink, err = PhysicalMatrix34PoseIEEELab(m)
		if err != nil {
			panic(err)
		}
		_, err = AdaptPhysicalMatrixPoseIEEELab(&m, nil, PhysicalPoseIEEE{}, 0)
		if err != nil {
			panic(err)
		}
	}); n != 0 {
		t.Fatal("allocations", n)
	}
	if physicalMatrixPoseBits(sink) != physicalMatrixPoseBits(want) {
		t.Fatal("sink")
	}
	var wg sync.WaitGroup
	for g := 0; g < 4; g++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for i := 0; i < 100; i++ {
				r, e := AdaptPhysicalMatrixPoseIEEELab(&m, nil, PhysicalPoseIEEE{}, 0)
				if e != nil || physicalMatrixPoseBits(r) != physicalMatrixPoseBits(want) {
					t.Error("shared source", e)
					return
				}
				r.Pose.Quaternion[0] = 99
			}
		}()
	}
	wg.Wait()
	if m != before {
		t.Fatal("inputmutation")
	}
}

func FuzzPhysicalMatrixPoseIEEE(f *testing.F) {
	pack := func(m [12]float32) []byte {
		b := make([]byte, 48)
		for i, x := range m {
			binary.LittleEndian.PutUint32(b[4*i:], math.Float32bits(x))
		}
		return b
	}
	f.Add(pack(physicalMatrixPoseIdentity()), uint8(0))
	f.Add(make([]byte, 48), uint8(1))
	m := physicalMatrixPoseIdentity()
	m[0] = math.MaxFloat32
	f.Add(pack(m), uint8(2))
	f.Add([]byte{0xff, 0x7f}, uint8(3))
	f.Fuzz(func(t *testing.T, data []byte, mode uint8) {
		if len(data) > 128 {
			return
		}
		var raw [48]byte
		copy(raw[:], data)
		var m34 [12]float32
		var before [12]uint32
		for i := range m34 {
			before[i] = binary.LittleEndian.Uint32(raw[4*i:])
			m34[i] = math.Float32frombits(before[i])
		}
		m33 := [9]float32{m34[0], m34[1], m34[2], m34[4], m34[5], m34[6], m34[8], m34[9], m34[10]}
		var a *[12]float32
		var b *[9]float32
		switch mode % 4 {
		case 0:
			a = &m34
		case 1:
			b = &m33
		case 2:
			a = &m34
			b = &m33
		}
		initial := PhysicalPoseIEEE{Position: Vec3{m34[3], m34[7], m34[11]}, Quaternion: [4]float32{m34[0], m34[1], m34[2], m34[3]}}
		r, e := AdaptPhysicalMatrixPoseIEEELab(a, b, initial, m34[0])
		r2, e2 := AdaptPhysicalMatrixPoseIEEELab(a, b, initial, m34[0])
		if e != e2 || physicalMatrixPoseBits(r) != physicalMatrixPoseBits(r2) || r.QuaternionBranch != r2.QuaternionBranch || r.PositionWritten != r2.PositionWritten || r.RotationScaleWritten != r2.RotationScaleWritten {
			t.Fatal("nondeterministic")
		}
		for i, v := range m34 {
			if math.Float32bits(v) != before[i] {
				t.Fatal("mutated input")
			}
		}
		if e != nil {
			if r != (PhysicalMatrixPoseIEEEResult{}) {
				t.Fatal("partial lab result")
			}
			return
		}
		if r.RotationScaleWritten {
			if !triangleNormalIEEEFinite(r.Scale) || r.Scale <= 0 {
				t.Fatal("scale")
			}
			for _, q := range r.Pose.Quaternion {
				if !triangleNormalIEEEFinite(q) {
					t.Fatal("quaternion")
				}
			}
		}
		if r.PositionWritten {
			if !physicalFrameVecFinite(r.Pose.Position) || math.Float32bits(r.Pose.Position.X) != before[3] || math.Float32bits(r.Pose.Position.Y) != before[7] || math.Float32bits(r.Pose.Position.Z) != before[11] {
				t.Fatal("translation")
			}
		}
	})
}
