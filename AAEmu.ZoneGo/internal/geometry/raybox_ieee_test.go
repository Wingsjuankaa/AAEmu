package geometry

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"math"
	"math/bits"
	"os"
	"sync"
	"testing"
)

func boxRayTestInput(origin, delta Vec3) BoxRayIEEEInput {
	in := BoxRayIEEEInput{Origin: origin, Delta: delta}
	for i, v := range [16]float32{1, 0, 0, 0, 1, 0, 0, 0, 1, 0, 0, 0, 0, 1, 1, 1} {
		binary.LittleEndian.PutUint32(in.Box64[i*4:], math.Float32bits(v))
	}
	return in
}
func boxRayTestWords(w [22]uint32) BoxRayIEEEInput {
	var in BoxRayIEEEInput
	for i := 0; i < 16; i++ {
		binary.LittleEndian.PutUint32(in.Box64[i*4:], w[i])
	}
	in.Origin = Vec3{math.Float32frombits(w[16]), math.Float32frombits(w[17]), math.Float32frombits(w[18])}
	in.Delta = Vec3{math.Float32frombits(w[19]), math.Float32frombits(w[20]), math.Float32frombits(w[21])}
	return in
}
func TestBoxRayIEEEBoundaryBiasAndOrder(t *testing.T) {
	// Expectations use the separate leaf's writes, including normal signed zeros.
	cases := []struct {
		name          string
		origin, delta Vec3
		hit           bool
		fraction      uint32
		normal        [3]uint32
	}{
		{"entry", Vec3{-2, 0, 0}, Vec3{4, 0, 0}, true, 0x3e800000, [3]uint32{0xbf800000, 0x80000000, 0x80000000}},
		{"reverse direction", Vec3{2, 0, 0}, Vec3{-4, 0, 0}, true, 0x3e800000, [3]uint32{0x3f800000, 0, 0}},
		{"inside exits", Vec3{}, Vec3{2, 0, 0}, true, 0x3f000000, [3]uint32{0x3f800000, 0, 0}},
		{"entire segment inside", Vec3{}, Vec3{.5, 0, 0}, false, 0, [3]uint32{}},
		{"bias parallel face", Vec3{-2, 1, 0}, Vec3{4, 0, 0}, false, 0, [3]uint32{}},
		{"bias stationary face", Vec3{1, 0, 0}, Vec3{}, true, 0, [3]uint32{0x3f800000, 0, 0}},
		{"stationary inside", Vec3{}, Vec3{}, false, 0, [3]uint32{}},
		{"edge tie first axis", Vec3{-2, -2, 0}, Vec3{4, 4, 0}, true, 0x3e800000, [3]uint32{0xbf800000, 0x80000000, 0x80000000}},
		{"corner tie first axis", Vec3{-2, -2, -2}, Vec3{4, 4, 4}, true, 0x3e800000, [3]uint32{0xbf800000, 0x80000000, 0x80000000}},
		{"endpoint", Vec3{-2, 0, 0}, Vec3{1, 0, 0}, true, 0x3f800000, [3]uint32{0xbf800000, 0x80000000, 0x80000000}},
		{"origin face", Vec3{-1, 0, 0}, Vec3{1, 0, 0}, false, 0, [3]uint32{}},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			r, hit, e := IntersectBoxRayIEEELab(boxRayTestInput(c.origin, c.delta))
			if e != nil || hit != c.hit {
				t.Fatal(hit, e)
			}
			if !hit {
				if r != (BoxRayIEEEResult{}) {
					t.Fatal("miss result valid")
				}
				return
			}
			raw := r.RawOutputWords()
			if !r.FractionDerived || math.Float32bits(r.DerivedFraction) != c.fraction || [3]uint32{raw[6], raw[7], raw[8]} != c.normal || raw[9] != 0x20402040 {
				t.Fatalf("%08x fraction %08x", raw, math.Float32bits(r.DerivedFraction))
			}
			if [3]uint32{raw[0], raw[1], raw[2]} != [3]uint32{raw[3], raw[4], raw[5]} {
				t.Fatal("point copies")
			}
		})
	}
}
func TestBoxRayIEEEProfilesSignedZeroAndInOut(t *testing.T) {
	in := boxRayTestInput(Vec3{-2, 0, 0}, Vec3{4, 0, 0})
	baseline, _, _ := IntersectBoxRayIEEELab(in)
	for _, opaque := range []uint32{1, 0xffffffff, 0x7fc12345} {
		binary.LittleEndian.PutUint32(in.Box64[36:], opaque)
		r, hit, e := IntersectBoxRayIEEELab(in)
		if e != nil || !hit || r.RawOutputWords() != baseline.RawOutputWords() {
			t.Fatal("ignored orientation read", e)
		}
	}
	previous := [10]uint32{0x7fc00001, 2, 3, 4, 5, 6, 7, 8, 9, 0x12345678}
	out, hit, e := IntersectRayBoxIEEEInOutLab(in, previous)
	if e != nil || !hit || out[9] != 0x40204020 || [3]uint32{out[6], out[7], out[8]} != [3]uint32{0xbf800000, 0x80000000, 0x80000000} {
		t.Fatal(out, hit, e)
	}
	in.Origin.Y = 2
	out, hit, e = IntersectRayBoxIEEEInOutLab(in, previous)
	expected := previous
	expected[9] = 0x78563412
	if e != nil || hit || out != expected || previous[9] != 0x12345678 {
		t.Fatal("miss wrapper effects", out, hit, e)
	}
	binary.LittleEndian.PutUint32(in.Box64[:], 0x7f800000)
	r, hit, e := IntersectBoxRayIEEELab(in)
	if hit || r != (BoxRayIEEEResult{}) || !errors.Is(e, ErrBoxRayIEEENonFiniteInput) || !errors.Is(e, ErrBoxRayIEEEProfile) {
		t.Fatal("input gate", e)
	}
	out, hit, e = IntersectRayBoxIEEEInOutLab(in, previous)
	if hit || out != previous || !errors.Is(e, ErrBoxRayIEEEProfile) {
		t.Fatal("error policy", e)
	}
	in = boxRayTestInput(Vec3{math.MaxFloat32, 0, 0}, Vec3{4, 0, 0})
	binary.LittleEndian.PutUint32(in.Box64[40:], math.Float32bits(-math.MaxFloat32))
	if _, hit, e = IntersectBoxRayIEEELab(in); hit || !errors.Is(e, ErrBoxRayIEEENonFiniteIntermediate) {
		t.Fatal("intermediate gate", e)
	}
	nz := math.Float32frombits(0x80000000)
	in = boxRayTestInput(Vec3{nz, nz, nz}, Vec3{nz, nz, nz})
	for i := 52; i < 64; i += 4 {
		binary.LittleEndian.PutUint32(in.Box64[i:], 0)
	}
	r, hit, e = IntersectBoxRayIEEELab(in)
	raw := r.RawOutputWords()
	if e != nil || !hit || raw[0] != 0x80000000 || raw[6] != 0xbf800000 || raw[7] != 0x80000000 || raw[8] != 0x80000000 {
		t.Fatalf("negative-zero sign: %08x %v", raw, e)
	}
	// Return values own their words; no shared or mutable input slice exists.
	raw[6] = 123
	if r.RawOutputWords()[6] == 123 {
		t.Fatal("output alias")
	}
}
func TestBoxRayIEEEInstructionVectors(t *testing.T) {
	path := os.Getenv("AAEMU_BOXRAY_VECTORS")
	if path == "" {
		t.Skip("set AAEMU_BOXRAY_VECTORS for frozen instruction-derived corpus")
	}
	b, e := os.ReadFile(path)
	if e != nil {
		t.Fatal(e)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != "36a2ec9d91872595de6a0eb8fbfbdc76fb4040dec4ce367defcab690dd3999f9" {
		t.Fatal("corpus SHA")
	}
	type expectation struct {
		Status   string     `json:"status"`
		Words    [10]uint32 `json:"output_words_u32"`
		Fraction *uint32    `json:"derived_fraction_word_u32"`
	}
	var corpus struct {
		Module       string `json:"module_sha256"`
		Export       string `json:"export_sha256"`
		Count        int    `json:"vector_count"`
		Instructions int    `json:"instruction_count"`
		Visited      int    `json:"executed_instruction_addresses"`
		Bias         int    `json:"zero_bias_discriminators"`
		Vectors      []struct {
			Name            string     `json:"name"`
			Words           [22]uint32 `json:"input_words_u32"`
			Previous        [10]uint32 `json:"previous_words_u32"`
			Direct, Reverse expectation
		} `json:"vectors"`
	}
	if e = json.Unmarshal(b, &corpus); e != nil {
		t.Fatal(e)
	}
	if corpus.Count != 1712 || len(corpus.Vectors) != corpus.Count || corpus.Instructions != 332 || corpus.Visited != 332 || corpus.Bias != 8 || corpus.Module != "b558cd33b93177d3163ecf483368e3c7a0612507257ad73bc87a73ee872e2e20" || corpus.Export != "9afe5f9e52bf462450cd3bc7866acf6e97310ca79efea280f2c9d691a684dca3" {
		t.Fatal("provenance/counts")
	}
	for _, v := range corpus.Vectors {
		in := boxRayTestWords(v.Words)
		r, hit, e := IntersectBoxRayIEEELab(in)
		switch v.Direct.Status {
		case "input_error", "intermediate_error":
			want := ErrBoxRayIEEENonFiniteInput
			if v.Direct.Status == "intermediate_error" {
				want = ErrBoxRayIEEENonFiniteIntermediate
			}
			if hit || r != (BoxRayIEEEResult{}) || !errors.Is(e, want) {
				t.Fatalf("%s direct error: %v", v.Name, e)
			}
		case "hit":
			if e != nil || !hit || r.RawOutputWords() != v.Direct.Words || !r.FractionDerived || v.Direct.Fraction == nil || math.Float32bits(r.DerivedFraction) != *v.Direct.Fraction {
				t.Fatalf("%s direct got %08x fraction %08x hit %v err %v want %08x fraction %v", v.Name, r.RawOutputWords(), math.Float32bits(r.DerivedFraction), hit, e, v.Direct.Words, v.Direct.Fraction)
			}
		case "miss":
			if e != nil || hit || r != (BoxRayIEEEResult{}) {
				t.Fatalf("%s direct miss: %v", v.Name, e)
			}
		default:
			t.Fatal("unknown status", v.Name)
		}
		out, reverseHit, reverseError := IntersectRayBoxIEEEInOutLab(in, v.Previous)
		if out != v.Reverse.Words || reverseHit != (v.Reverse.Status == "hit") || (reverseError == nil) != (e == nil) {
			t.Fatalf("%s reverse got %08x hit %v err %v want %08x", v.Name, out, reverseHit, reverseError, v.Reverse.Words)
		}
	}
	t.Logf("1712 instruction-derived inputs, direct+reverse, 332/332 static instructions, 8 bias discriminators; not DLL captures")
}
func TestBoxRayIEEEAllocationAndConcurrency(t *testing.T) {
	in := boxRayTestInput(Vec3{-2, 0, 0}, Vec3{4, 0, 0})
	previous := [10]uint32{9: 0x12345678}
	for _, hitCase := range []bool{true, false} {
		current := in
		if !hitCase {
			current.Origin.Y = 2
		}
		if n := testing.AllocsPerRun(1000, func() {
			r, hit, e := IntersectBoxRayIEEELab(current)
			if e != nil || hit != hitCase || hit && !r.FractionDerived {
				panic("direct")
			}
		}); n != 0 {
			t.Fatal("direct allocations", n)
		}
		if n := testing.AllocsPerRun(1000, func() {
			_, hit, e := IntersectRayBoxIEEEInOutLab(current, previous)
			if e != nil || hit != hitCase {
				panic("inverse")
			}
		}); n != 0 {
			t.Fatal("inverse allocations", n)
		}
	}
	want, _, _ := IntersectBoxRayIEEELab(in)
	var wg sync.WaitGroup
	for k := 0; k < 8; k++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for j := 0; j < 500; j++ {
				r, hit, e := IntersectBoxRayIEEELab(in)
				if e != nil || !hit || r.RawOutputWords() != want.RawOutputWords() {
					t.Error("concurrent value changed")
					return
				}
			}
		}()
	}
	wg.Wait()
}
func FuzzBoxRayIEEE(f *testing.F) {
	for _, in := range []BoxRayIEEEInput{boxRayTestInput(Vec3{-2, 0, 0}, Vec3{4, 0, 0}), boxRayTestInput(Vec3{}, Vec3{}), boxRayTestInput(Vec3{1, 0, 0}, Vec3{})} {
		b := make([]byte, 128)
		copy(b, in.Box64[:])
		for i, v := range []float32{in.Origin.X, in.Origin.Y, in.Origin.Z, in.Delta.X, in.Delta.Y, in.Delta.Z} {
			binary.LittleEndian.PutUint32(b[64+i*4:], math.Float32bits(v))
		}
		binary.LittleEndian.PutUint32(b[124:], 0x12345678)
		f.Add(b)
	}
	f.Fuzz(func(t *testing.T, b []byte) {
		if len(b) != 128 {
			return
		}
		var w [22]uint32
		for i := range w {
			w[i] = binary.LittleEndian.Uint32(b[i*4:])
		}
		var previous [10]uint32
		for i := range previous {
			previous[i] = binary.LittleEndian.Uint32(b[88+i*4:])
		}
		saved := previous
		in := boxRayTestWords(w)
		before := in.Box64
		r, hit, e := IntersectBoxRayIEEELab(in)
		out, rhit, re := IntersectRayBoxIEEEInOutLab(in, previous)
		if previous != saved || in.Box64 != before || hit != rhit || (e == nil) != (re == nil) {
			t.Fatal("purity/status")
		}
		if e != nil {
			if hit || r != (BoxRayIEEEResult{}) || out != previous || !errors.Is(e, ErrBoxRayIEEEProfile) {
				t.Fatal("error contract")
			}
			return
		}
		expected := previous
		if hit {
			expected = r.RawOutputWords()
			if !r.FractionDerived || !boxRayFinite32(r.DerivedFraction) || expected[9] != 0x20402040 {
				t.Fatal("hit metadata")
			}
			for i := 0; i < 9; i++ {
				if !boxRayFinite32(math.Float32frombits(expected[i])) {
					t.Fatal("nonfinite result")
				}
			}
			if [3]uint32{expected[0], expected[1], expected[2]} != [3]uint32{expected[3], expected[4], expected[5]} {
				t.Fatal("points")
			}
		} else if r != (BoxRayIEEEResult{}) {
			t.Fatal("miss result")
		}
		expected[9] = bits.ReverseBytes32(expected[9])
		if out != expected {
			t.Fatal("wrapper effect")
		}
	})
}
