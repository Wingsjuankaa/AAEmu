package aggro

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"math"
	"os"
	"testing"
)

const selectionVectorsSHA = "3b5b3fb4a04366d68ba0fe9abf0a6e32816ea26483aadd8773c1b1ccbf3e3a8c"

type selectionFixtureRow struct {
	Components [3]uint32 `json:"components"`
	Factor     uint32    `json:"factor_bits"`
	Ratio      uint32    `json:"ratio_bits"`
	Priority   uint32    `json:"priority"`
}

func (r selectionFixtureRow) row() SelectionRNELabRow {
	return SelectionRNELabRow{Components: r.Components, FactorBits: r.Factor, SwitchRatioBits: r.Ratio, Priority: r.Priority}
}

func TestAggroSelectionIndependentInstructionVectorsLab(t *testing.T) {
	b, err := os.ReadFile("testdata/selection-vectors.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	h := sha256.Sum256(b)
	if hex.EncodeToString(h[:]) != selectionVectorsSHA {
		t.Fatal("independent instruction-vector bytes changed")
	}
	var corpus struct {
		Scores []struct {
			Components [3]uint32 `json:"components"`
			Factor     uint32    `json:"factor_bits"`
			Score      uint32    `json:"score_raw32"`
		}
		Promotions []struct {
			Head, Candidate selectionFixtureRow
			Promote         bool
		}
		Ratios []struct {
			Reference [3]uint32 `json:"reference_bits"`
			Target    [3]uint32 `json:"target_bits"`
			Ratio     uint32    `json:"ratio_bits"`
		}
	}
	if err = json.Unmarshal(b, &corpus); err != nil || len(corpus.Scores) != 56 || len(corpus.Promotions) != 40 || len(corpus.Ratios) != 9 {
		t.Fatal("independent corpus shape", err)
	}
	for i, c := range corpus.Scores {
		got, err := SelectionScoreRNELab(c.Components, c.Factor)
		if err != nil || got != c.Score {
			t.Fatalf("score %d: got %08x want %08x: %v", i, got, c.Score, err)
		}
	}
	for i, c := range corpus.Promotions {
		got, err := PromoteSelectionHeadRNELab(c.Head.row(), c.Candidate.row())
		if err != nil || got != c.Promote {
			t.Fatalf("promotion %d: got %v want %v: %v", i, got, c.Promote, err)
		}
	}
	for i, c := range corpus.Ratios {
		var reference, target [3]float32
		for k := range reference {
			reference[k], target[k] = math.Float32frombits(c.Reference[k]), math.Float32frombits(c.Target[k])
		}
		got, err := SelectionSwitchRatioRNELab(reference, target)
		if err != nil || got != c.Ratio {
			t.Fatalf("ratio %d: got %08x want %08x: %v", i, got, c.Ratio, err)
		}
	}
}

func TestAggroSelectionDoesNotReplacePerComponentTruncationWithScaleOfSumLab(t *testing.T) {
	got, err := SelectionScoreRNELab([3]uint32{1, 1, 1}, math.Float32bits(1.5))
	if err != nil || got != 3 {
		t.Fatal("each component must truncate before wrapping sum", got, err)
	}
	got, err = SelectionScoreRNELab([3]uint32{math.MaxUint32, 0, 0}, math.Float32bits(1))
	if err != nil || got != 0 {
		t.Fatal("uint32-max rounds to2^32 before signed64 truncation/low32", got, err)
	}
}

func TestAggroSelectionQualifiedFieldsAndPriorityControlFlowLab(t *testing.T) {
	head := SelectionRNELabRow{Components: [3]uint32{10}, FactorBits: math.Float32bits(1)}
	candidate := head
	if _, err := PromoteSelectionHeadRNELab(head, candidate); err == nil {
		t.Fatal("invented a default switch ratio")
	}
	candidate.Priority = 1
	if yes, err := PromoteSelectionHeadRNELab(head, candidate); err != nil || !yes {
		t.Fatal("higher unsigned priority does not consume the ratio", yes, err)
	}
	head.Priority = 1
	candidate.Components[0] = math.MaxUint32
	if yes, err := PromoteSelectionHeadRNELab(head, candidate); err != nil || yes {
		t.Fatal("same nonzero priority cannot be displaced by score", yes, err)
	}
	for _, factor := range []float32{float32(math.Inf(1)), float32(math.NaN()), math.MaxFloat32, 0x1p63} {
		if _, err := SelectionScoreRNELab([3]uint32{1}, math.Float32bits(factor)); err == nil {
			t.Fatal("accepted an unqualified scalar conversion", factor)
		}
	}
	if _, err := SelectionSwitchRatioRNELab([3]float32{}, [3]float32{float32(math.Inf(1))}); err == nil {
		t.Fatal("invented a reference for invalid pose")
	}
}

func TestAggroSelectionScalarInputRemainsDetachedAndAllocationFreeLab(t *testing.T) {
	head := SelectionRNELabRow{Components: [3]uint32{100}, FactorBits: math.Float32bits(1)}
	candidate := SelectionRNELabRow{Components: [3]uint32{121}, FactorBits: math.Float32bits(1), SwitchRatioBits: SelectionFarRatioBitsLab}
	oldHead, oldCandidate := head, candidate
	if n := testing.AllocsPerRun(100, func() {
		if yes, err := PromoteSelectionHeadRNELab(head, candidate); err != nil || !yes {
			panic("native scalar result")
		}
	}); n != 0 {
		t.Fatal("scalar comparison allocated", n)
	}
	if head != oldHead || candidate != oldCandidate {
		t.Fatal("comparison mutated actor-independent inputs")
	}
}
