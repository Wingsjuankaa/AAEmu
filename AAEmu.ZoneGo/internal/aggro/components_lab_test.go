package aggro

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"sync"
	"testing"
)

const scalarVectorsSHA = "bc8c0d8a6c3613474ed592881969ee5bacd4da011fd40a9ca5ba84a53f2d08b7"

func TestTransferComponentsRNELabEdges(t *testing.T) {
	for _, v := range []struct {
		name       string
		initial    [3]uint32
		input      [3]uint32
		stat       int32
		want       [3]uint32
		delta      [3]uint32
		factorBits uint32
		sum        uint32
	}{
		{"unsigned max rounds to 2^32", [3]uint32{}, [3]uint32{0, 0, math.MaxUint32}, 0, [3]uint32{}, [3]uint32{}, 0x3f800000, math.MaxUint32},
		{"raw sum wraps despite nonzero delta", [3]uint32{}, [3]uint32{math.MaxUint32, 1, 0}, 0, [3]uint32{0, 1, 0}, [3]uint32{0, 1, 0}, 0x3f800000, 0},
		{"nonzero input sum zero deltas", [3]uint32{1, 2, 3}, [3]uint32{1, 2, 3}, -100, [3]uint32{1, 2, 3}, [3]uint32{}, 0, 6},
		{"wrap initial state", [3]uint32{math.MaxUint32, math.MaxInt32, 0x80000000}, [3]uint32{1, 1, 1}, 0, [3]uint32{0, 0x80000000, 0x80000001}, [3]uint32{1, 1, 1}, 0x3f800000, 3},
		{"negative factor truncates toward zero", [3]uint32{}, [3]uint32{100, 1, 0}, -200, [3]uint32{0xffffff9c, math.MaxUint32, 0}, [3]uint32{0xffffff9c, math.MaxUint32, 0}, 0xbf800000, 101},
		{"negative fraction truncates toward zero", [3]uint32{}, [3]uint32{50, 150, 0}, -101, [3]uint32{0, math.MaxUint32, 0}, [3]uint32{0, math.MaxUint32, 0}, 0xbc23d70a, 200},
		{"unsigned high bit", [3]uint32{}, [3]uint32{0x80000000, 0, 0}, 0, [3]uint32{0x80000000, 0, 0}, [3]uint32{0x80000000, 0, 0}, 0x3f800000, 0x80000000},
	} {
		t.Run(v.name, func(t *testing.T) {
			got := TransferComponentsRNELab(v.initial, v.input, v.stat)
			if got.Words != v.want || got.DeltaWords != v.delta || got.FactorBits != v.factorBits || got.InputSumRaw != v.sum || got.PostprocessBranch != (v.sum != 0) {
				t.Fatal(got)
			}
		})
	}
}

func TestTransferComponentsRNELabIndependentRNECorpus(t *testing.T) {
	path := os.Getenv("ZONEGO_AGGRO_COMPONENT_VECTORS")
	if path == "" {
		t.Skip("explicit pinned independent RNE instruction vectors")
	}
	b, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != scalarVectorsSHA {
		t.Fatal("independent scalar corpus SHA")
	}
	var corpus struct {
		Cases []struct {
			Stat       int32     `json:"signed_stat_0x5a"`
			Input      [3]uint32 `json:"input_components_raw32"`
			Initial    [3]uint32 `json:"old_components_raw32"`
			Factor     uint32    `json:"factor_f32_bits"`
			Products   [3]uint32 `json:"product_f32_bits"`
			Truncated  [3]int64  `json:"cvttss2si_i64"`
			Delta      [3]uint32 `json:"delta_low32"`
			Words      [3]uint32 `json:"components_after_local_add32"`
			Sum        uint32    `json:"input_sum_modulo32"`
			Postbranch bool      `json:"nonzero_input_sum_postprocess_branch"`
		}
	}
	if err = json.Unmarshal(b, &corpus); err != nil || len(corpus.Cases) != 50 {
		t.Fatal("independent scalar corpus shape", err)
	}
	for row, v := range corpus.Cases {
		got := TransferComponentsRNELab(v.Initial, v.Input, v.Stat)
		if got != (ComponentsRNELabResult{v.Words, v.Delta, v.Factor, v.Sum, v.Postbranch}) {
			t.Fatalf("row %d stat=%d input=%v got=%+v", row, v.Stat, v.Input, got)
		}
		factor := math.Float32frombits(got.FactorBits)
		for i, amount := range v.Input {
			product := float32(float32(int64(uint64(amount))) * factor)
			if math.Float32bits(product) != v.Products[i] || int64(product) != v.Truncated[i] {
				t.Fatalf("row %d component %d: conversion/product/truncation", row, i)
			}
		}
		componentLabCheckBound(t, v.Input, factor)
	}
	t.Log("independent exact-rational RNE cases=50; native MXCSR not observed")
}

func componentLabCheckBound(t testing.TB, input [3]uint32, factor float32) {
	t.Helper()
	if math.IsNaN(float64(factor)) || math.IsInf(float64(factor), 0) || math.Abs(float64(factor)) >= 1<<25 {
		t.Fatal("factor outside finite typed-domain bound", factor)
	}
	for _, amount := range input {
		product := float32(float32(int64(uint64(amount))) * factor)
		if math.IsNaN(float64(product)) || math.IsInf(float64(product), 0) || math.Abs(float64(product)) >= 1<<57 {
			t.Fatal("product outside finite i64 conversion bound", amount, factor, product)
		}
		z := int64(product)
		if z <= -(1<<57) || z >= 1<<57 {
			t.Fatal("truncated delta outside i64 bound", z)
		}
	}
}

func TestTransferComponentsRNELabTypedBounds(t *testing.T) {
	// Rounded factor and product are monotone in the signed stat and unsigned
	// amount on each sign interval; these extrema bound the full typed domain.
	for _, stat := range []int32{math.MinInt32, math.MinInt32 + 1, -201, -200, -101, -100, -99, 0, math.MaxInt32 - 1, math.MaxInt32} {
		for _, v := range []uint32{0, 1, 0xffffff, 0x1000001, math.MaxInt32, 0x80000000, math.MaxUint32} {
			input := [3]uint32{v, v, v}
			got := TransferComponentsRNELab([3]uint32{}, input, stat)
			componentLabCheckBound(t, input, math.Float32frombits(got.FactorBits))
		}
	}
}

var componentLabSink ComponentsRNELabResult

func TestTransferComponentsRNELabDetachedConcurrentZeroAllocation(t *testing.T) {
	initial, input := [3]uint32{1, 2, math.MaxUint32}, [3]uint32{math.MaxUint32, 1, 17}
	beforeInitial, beforeInput := initial, input
	want := TransferComponentsRNELab(initial, input, -101)
	r := want
	r.Words[0] ^= 255
	r.DeltaWords[1] ^= 255
	if initial != beforeInitial || input != beforeInput || TransferComponentsRNELab(initial, input, -101) != want {
		t.Fatal("arrays alias or retained state")
	}
	var wg sync.WaitGroup
	for range 8 {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for range 128 {
				if got := TransferComponentsRNELab(initial, input, -101); got != want {
					t.Error("shared pure calculation differs", got)
					return
				}
			}
		}()
	}
	wg.Wait()
	if n := testing.AllocsPerRun(100, func() { componentLabSink = TransferComponentsRNELab(initial, input, -101) }); n != 0 {
		t.Fatal("allocation per call", n)
	}
}

func FuzzTransferComponentsRNELab(f *testing.F) {
	for _, stat := range []int32{math.MinInt32, -200, -101, -100, 0, math.MaxInt32} {
		f.Add(uint32(1), uint32(2), uint32(math.MaxUint32), uint32(math.MaxUint32), uint32(1), uint32(0), stat)
	}
	f.Fuzz(func(t *testing.T, a, b, c, x, y, z uint32, stat int32) {
		initial, input := [3]uint32{a, b, c}, [3]uint32{x, y, z}
		got := TransferComponentsRNELab(initial, input, stat)
		componentLabCheckBound(t, input, math.Float32frombits(got.FactorBits))
		if got.InputSumRaw != uint32(uint64(x)+uint64(y)+uint64(z)) || got.PostprocessBranch != (got.InputSumRaw != 0) {
			t.Fatal("raw input sum guard", got)
		}
		for i := range initial {
			if got.Words[i]-initial[i] != got.DeltaWords[i] {
				t.Fatal("modular accumulation", got)
			}
		}
		permuted := TransferComponentsRNELab([3]uint32{c, a, b}, [3]uint32{z, x, y}, stat)
		if permuted.Words != [3]uint32{got.Words[2], got.Words[0], got.Words[1]} || permuted.DeltaWords != [3]uint32{got.DeltaWords[2], got.DeltaWords[0], got.DeltaWords[1]} || permuted.FactorBits != got.FactorBits || permuted.InputSumRaw != got.InputSumRaw || permuted.PostprocessBranch != got.PostprocessBranch {
			t.Fatal("components contaminate one another", got, permuted)
		}
	})
}

func BenchmarkTransferComponentsRNELab(b *testing.B) {
	initial, input := [3]uint32{1, 2, math.MaxUint32}, [3]uint32{math.MaxUint32, 1, 17}
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		input[2] = uint32(i)
		componentLabSink = TransferComponentsRNELab(initial, input, -101)
	}
}
