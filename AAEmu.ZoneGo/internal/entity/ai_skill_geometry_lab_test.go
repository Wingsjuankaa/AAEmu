package entity

import (
	"errors"
	"math"
	"testing"
)

func TestAIAimSphereNativeDistanceWordsLab(t *testing.T) {
	// Analytic/golden inputs for verified0->0 arithmetic, not a Native/World
	// runtime trace or permission to derive a body from these positions.
	for _, v := range []struct {
		name           string
		source, target AIAimSphereLab
		word           uint32
	}{
		{"threeFourFive", AIAimSphereLab{Radius: .5}, AIAimSphereLab{Center: [3]float32{3, 4, 0}, Radius: .5}, 0x40800000},
		{"overlapRemainsNegative", AIAimSphereLab{Radius: .5}, AIAimSphereLab{Radius: .5}, 0xbf800000},
		{"verticalThreeFourFive", AIAimSphereLab{}, AIAimSphereLab{Center: [3]float32{0, 3, 4}}, 0x40a00000},
		{"originalModelRadiiAreF32", AIAimSphereLab{Radius: .55}, AIAimSphereLab{Center: [3]float32{3, 4, 0}, Radius: .55}, 0x4079999a},
		{"radiusAdditionRoundsBeforePromotion", AIAimSphereLab{Radius: 1}, AIAimSphereLab{Center: [3]float32{1, 0, 0}, Radius: 0x1p-24}, 0},
	} {
		t.Run(v.name, func(t *testing.T) {
			distance, err := DistanceAIAimSpheresLab(v.source, v.target)
			if err != nil || math.Float32bits(distance) != v.word {
				t.Fatalf("native distance %08x want %08x: %v", math.Float32bits(distance), v.word, err)
			}
		})
	}
}

func TestAIAimSphereNativeOrderedThresholdScanLab(t *testing.T) {
	source := AIAimSphereLab{Radius: .5}
	targets := []AIAimSphereLab{{Center: [3]float32{3, 0, 0}, Radius: .5}, {Center: [3]float32{1, 0, 0}, Radius: .5}, {Radius: .5}}
	for _, v := range []struct {
		threshold, want float32
		visited         int
	}{{3, 2, 1}, {2, 0, 2}, {0, -1, 3}, {-2, -1, 3}} {
		distance, visited, err := DistanceAIAimSphereSetLab(source, targets, v.threshold)
		if err != nil || distance != v.want || visited != v.visited {
			t.Fatal("ordered scan/equality", v, distance, visited, err)
		}
	}
	distance, visited, err := DistanceAIAimSphereSetLab(source, nil, 0)
	if err != nil || math.Float32bits(distance) != 0x7f7fffff || visited != 0 {
		t.Fatal("empty is originalFLT_MAX", distance, visited, err)
	}
}

func TestAIAimSphereUnknownInvalidAndOverflowNeverBecomeClearRangeLab(t *testing.T) {
	good := AIAimSphereLab{}
	for _, bad := range []AIAimSphereLab{{Radius: -1}, {Radius: float32(math.NaN())}, {Radius: float32(math.Inf(1))}, {Center: [3]float32{float32(math.NaN())}}, {Center: [3]float32{float32(math.Inf(-1))}}} {
		for _, pair := range [][2]AIAimSphereLab{{bad, good}, {good, bad}} {
			if d, err := DistanceAIAimSpheresLab(pair[0], pair[1]); !errors.Is(err, ErrAISequenceUnsupportedLab) || d != 0 {
				t.Fatal("invalid sphere reported as known distance", d, err)
			}
		}
	}
	for _, pair := range [][2]AIAimSphereLab{{{Radius: math.MaxFloat32}, {Radius: math.MaxFloat32}}, {{Center: [3]float32{math.MaxFloat32}}, {Center: [3]float32{-math.MaxFloat32}}}} {
		if _, err := DistanceAIAimSpheresLab(pair[0], pair[1]); !errors.Is(err, ErrAISequenceUnsupportedLab) {
			t.Fatal("overflow reported as known distance", err)
		}
	}
	for _, count := range []int{0, 1} {
		if _, _, err := DistanceAIAimSphereSetLab(good, make([]AIAimSphereLab, count), float32(math.NaN())); !errors.Is(err, ErrAISequenceUnsupportedLab) {
			t.Fatal("unknown threshold accepted", err)
		}
	}
	if _, _, err := DistanceAIAimSphereSetLab(good, make([]AIAimSphereLab, 51), 0); !errors.Is(err, ErrAISequenceUnsupportedLab) {
		t.Fatal("bounded sphere profile silently extended", err)
	}
}
