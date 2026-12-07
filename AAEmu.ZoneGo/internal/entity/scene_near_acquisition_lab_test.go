package entity

import (
	"math"
	"testing"
)

// Expected words derive from the source 39345570/311679ec/39345770 sequence,
// not an exhaustive scene permission oracle. Native close predicates and
// mapping evidence are in detection-consumer-frontier; World guards are absent.
func TestSceneNearAcquisitionLabBoundaries(t *testing.T) {
	parameters := ScenePerceptionParametersLab{BaseAttackStartRange: 25, AttackStartRange: 25, SpeciesHostility: true}
	for _, tc := range []struct {
		name                  string
		positionBits, squared uint32
		inclusive, strict     bool
	}{
		{"below25", 0x41c7ffff, 0x441c3ffe, true, true},
		{"equal25", 0x41c80000, 0x441c4000, true, false},
		{"above25", 0x41c80001, 0x441c4002, false, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SceneNearAcquisitionLab([3]float32{}, [3]float32{math.Float32frombits(tc.positionBits), 0, 0}, parameters, 25)
			if err != nil {
				t.Fatal(err)
			}
			if math.Float32bits(got.DistanceSquared) != tc.squared || got.WithinBase != tc.inclusive ||
				got.WithinAIAdapted != tc.inclusive || got.PerceptionNear != tc.inclusive || got.ServerNear != tc.strict ||
				got.ServerNearAndHostile != tc.strict || got.NearBranchConditions != tc.strict {
				t.Fatalf("boundary: %+v", got)
			}
			if math.Float32bits(got.BaseRangeSquared) != 0x441c4000 ||
				math.Float32bits(got.AIAdaptedRangeSquared) != 0x441c4000 ||
				math.Float32bits(got.ServerEffectiveRangeSquared) != 0x441c4000 {
				t.Fatalf("range squares: %+v", got)
			}
		})
	}
}

func TestSceneNearAcquisitionLabIndependentConditions(t *testing.T) {
	for _, tc := range []struct {
		name                                       string
		base, ai, server                           float32
		hostile                                    bool
		withinBase, withinAI, serverNear, combined bool
	}{
		{"baseLimitsBoost", 10, 30, 30, true, false, true, true, false},
		{"adapterLimitsBase", 30, 10, 30, true, true, false, true, false},
		{"serverStrictSeparate", 30, 30, 10, true, true, true, false, false},
		{"speciesFalse", 30, 30, 30, false, true, true, true, false},
		{"allNumericAndSpecies", 30, 30, 30, true, true, true, true, true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			p := ScenePerceptionParametersLab{BaseAttackStartRange: tc.base, AttackStartRange: tc.server, SpeciesHostility: tc.hostile}
			got, err := SceneNearAcquisitionLab([3]float32{}, [3]float32{0, 0, 15}, p, tc.ai)
			if err != nil {
				t.Fatal(err)
			}
			if got.WithinBase != tc.withinBase || got.WithinAIAdapted != tc.withinAI ||
				got.PerceptionNear != (tc.withinBase && tc.withinAI) || got.ServerNear != tc.serverNear ||
				got.SpeciesHostility != tc.hostile || got.ServerNearAndHostile != (tc.serverNear && tc.hostile) ||
				got.NearBranchConditions != tc.combined {
				t.Fatalf("independent conditions: %+v", got)
			}
		})
	}
}

func TestSceneNearAcquisitionLabFloat32Order(t *testing.T) {
	p := ScenePerceptionParametersLab{BaseAttackStartRange: 10000, AttackStartRange: 10000, SpeciesHostility: true}
	got, err := SceneNearAcquisitionLab([3]float32{}, [3]float32{1, 4096, 1}, p, 10000)
	if err != nil {
		t.Fatal(err)
	}
	// At 2^24 each separate +1 is an even tie and rounds back down. Replacing
	// (Y²+X²)+Z² with Y²+(X²+Z²), or retaining float64 sums, gives 2^24+2.
	if math.Float32bits(got.YXSquared) != 0x4b800000 || math.Float32bits(got.DistanceSquared) != 0x4b800000 ||
		got.Delta != [3]float32{1, 4096, 1} || got.AxisSquared != [3]float32{1, 16777216, 1} {
		t.Fatalf("rounding order: %+v", got)
	}
	p.BaseAttackStartRange, p.AttackStartRange = 25, 25
	translated, err := SceneNearAcquisitionLab([3]float32{1024.25, -2048.5, 127}, [3]float32{1049.25, -2048.5, 127}, p, 25)
	if err != nil || math.Float32bits(translated.DistanceSquared) != 0x441c4000 || !translated.PerceptionNear || translated.ServerNear {
		t.Fatalf("world positions require one subtraction only: %+v, %v", translated, err)
	}
	minusZero := math.Float32frombits(0x80000000)
	zero, err := SceneNearAcquisitionLab([3]float32{}, [3]float32{minusZero, 0, 0}, p, 25)
	if err != nil || math.Float32bits(zero.Delta[0]) != 0x80000000 || math.Float32bits(zero.DistanceSquared) != 0 || !zero.NearBranchConditions {
		t.Fatalf("signed zero: %+v, %v", zero, err)
	}
	tiny := math.Float32frombits(1)
	p.BaseAttackStartRange, p.AttackStartRange = tiny, tiny
	underflow, err := SceneNearAcquisitionLab([3]float32{}, [3]float32{tiny, 0, 0}, p, tiny)
	if err != nil || underflow.DistanceSquared != 0 || underflow.BaseRangeSquared != 0 ||
		!underflow.PerceptionNear || underflow.ServerNear || underflow.NearBranchConditions {
		t.Fatalf("gradual underflow is not a new positive-square gate: %+v, %v", underflow, err)
	}
}

func TestSceneNearAcquisitionLabRejectsNonfinite(t *testing.T) {
	valid := ScenePerceptionParametersLab{BaseAttackStartRange: 25, AttackStartRange: 25, SpeciesHostility: true}
	for _, tc := range []struct {
		name           string
		npc, candidate [3]float32
		parameters     ScenePerceptionParametersLab
		ai             float32
	}{
		{"npcNaN", [3]float32{float32(math.NaN()), 0, 0}, [3]float32{}, valid, 25},
		{"candidateInf", [3]float32{}, [3]float32{0, 0, float32(math.Inf(1))}, valid, 25},
		{"baseZero", [3]float32{}, [3]float32{}, ScenePerceptionParametersLab{AttackStartRange: 25}, 25},
		{"baseNegative", [3]float32{}, [3]float32{}, ScenePerceptionParametersLab{BaseAttackStartRange: -25, AttackStartRange: 25}, 25},
		{"baseInf", [3]float32{}, [3]float32{}, ScenePerceptionParametersLab{BaseAttackStartRange: float32(math.Inf(1)), AttackStartRange: 25}, 25},
		{"serverZero", [3]float32{}, [3]float32{}, ScenePerceptionParametersLab{BaseAttackStartRange: 25}, 25},
		{"serverNaN", [3]float32{}, [3]float32{}, ScenePerceptionParametersLab{BaseAttackStartRange: 25, AttackStartRange: float32(math.NaN())}, 25},
		{"aiZero", [3]float32{}, [3]float32{}, valid, 0},
		{"aiNegativeZero", [3]float32{}, [3]float32{}, valid, math.Float32frombits(0x80000000)},
		{"aiNegative", [3]float32{}, [3]float32{}, valid, -25},
		{"aiNaN", [3]float32{}, [3]float32{}, valid, float32(math.NaN())},
		{"subtractOverflow", [3]float32{math.MaxFloat32, 0, 0}, [3]float32{-math.MaxFloat32, 0, 0}, valid, 25},
		{"squareOverflow", [3]float32{}, [3]float32{2e20, 0, 0}, valid, 25},
		{"sumOverflow", [3]float32{}, [3]float32{1.5e19, 1.5e19, 0}, valid, 25},
		{"baseSquareOverflow", [3]float32{}, [3]float32{}, ScenePerceptionParametersLab{BaseAttackStartRange: math.MaxFloat32, AttackStartRange: 25}, 25},
		{"serverSquareOverflow", [3]float32{}, [3]float32{}, ScenePerceptionParametersLab{BaseAttackStartRange: 25, AttackStartRange: math.MaxFloat32}, 25},
		{"aiSquareOverflow", [3]float32{}, [3]float32{}, valid, math.MaxFloat32},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := SceneNearAcquisitionLab(tc.npc, tc.candidate, tc.parameters, tc.ai)
			if err == nil || got != (SceneNearAcquisitionMetricsLab{}) {
				t.Fatalf("lab error must not leave usable metrics: %+v, %v", got, err)
			}
		})
	}
}

var sceneNearMetricsSink SceneNearAcquisitionMetricsLab
var sceneNearErrorSink error

func TestSceneNearAcquisitionLabNoAllocation(t *testing.T) {
	p := ScenePerceptionParametersLab{BaseAttackStartRange: 25, AttackStartRange: 25, SpeciesHostility: true}
	allocs := testing.AllocsPerRun(1000, func() {
		sceneNearMetricsSink, sceneNearErrorSink = SceneNearAcquisitionLab([3]float32{10, 20, 30}, [3]float32{11, 22, 33}, p, 25)
	})
	if allocs != 0 || sceneNearErrorSink != nil || !sceneNearMetricsSink.NearBranchConditions {
		t.Fatalf("allocations=%v metrics=%+v err=%v", allocs, sceneNearMetricsSink, sceneNearErrorSink)
	}
}
