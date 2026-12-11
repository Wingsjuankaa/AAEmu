package geometry

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strconv"
	"testing"
)

func TestSpawnCapsuleRejectionMatchesSourceScalarWordsLab(t *testing.T) {
	type capInput struct {
		C, A [3]float32
		R, H float32
	}
	var fixture struct {
		Authority string
		Vectors   []struct {
			Name       string
			A, B       capInput
			Gate       struct{ Count int } `json:"prior_candidate_gate"`
			Projection struct {
				Time      string   `json:"t64_bits"`
				Direction []string `json:"Udir_bits"`
			} `json:"composite_projection"`
			Consumer struct {
				Stored string `json:"stored_distance_f32_bits"`
			} `json:"consumer_guards"`
			EAX *bool `json:"World1e0_EAX_nonzero_if_external_gates_qualified"`
		}
	}
	data, err := os.ReadFile("testdata/spawn-capsule-admission-019.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil || len(fixture.Vectors) != 9 || fixture.Authority == "" {
		t.Fatal(err, len(fixture.Vectors))
	}
	makeCap := func(c capInput) CapsuleGeometryPrimitiveIEEELab {
		return CapsuleGeometryPrimitiveIEEELab{Center: Vec3{X: c.C[0], Y: c.C[1], Z: c.C[2]}, Axis: Vec3{X: c.A[0], Y: c.A[1], Z: c.A[2]}, Radius: c.R, HalfHeight: c.H}
	}
	word := func(t *testing.T, s string, n int) uint64 {
		t.Helper()
		v, e := strconv.ParseUint(s, 0, n)
		if e != nil {
			t.Fatal(e)
		}
		return v
	}
	for _, tc := range fixture.Vectors {
		t.Run(tc.Name, func(t *testing.T) {
			a, b := makeCap(tc.A), makeCap(tc.B)
			candidates, err := ParallelCapsuleCandidatesIEEELab(a, b)
			if err != nil || candidates.CandidateCount != tc.Gate.Count {
				t.Fatal(candidates, err)
			}
			p, err := ProveOriginalSpawnCapsuleRejectionIEEELab(a, b, CapsulePairMotionFrameLab{}, CapsulePairMotionFrameLab{}, true)
			if tc.EAX == nil {
				if !errors.Is(err, ErrSpawnCapsuleRejectionUnqualifiedLab) || p != (SpawnCapsuleRejectionProofLab{}) {
					t.Fatal("missing candidate became an admission answer", p, err)
				}
				return
			}
			if !*tc.EAX || err != nil || p.EAX != 1 || math.Float64bits(p.Time) != word(t, tc.Projection.Time, 64) || math.Float32bits(p.StoredDistance) != uint32(word(t, tc.Consumer.Stored, 32)) {
				t.Fatal(p, err)
			}
			got := [3]uint32{math.Float32bits(p.Direction.X), math.Float32bits(p.Direction.Y), math.Float32bits(p.Direction.Z)}
			if len(tc.Projection.Direction) != 3 {
				t.Fatal(tc.Projection.Direction)
			}
			for i := range got {
				if got[i] != uint32(word(t, tc.Projection.Direction[i], 32)) {
					t.Fatal(i, got, tc.Projection.Direction)
				}
			}
			if _, hit, err := StaticLateralCapsuleContactIEEELab(a, b, CapsulePairMotionFrameLab{}, CapsulePairMotionFrameLab{}); !errors.Is(err, ErrCapsuleLateralUnprojectionProfileLab) || hit {
				t.Fatal("scalar proof fabricated a complete contact", hit, err)
			}
		})
	}
}

func TestSpawnCapsuleRejectionDoesNotInferMissingReducerOrMotionLab(t *testing.T) {
	a := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{Z: 1}, Radius: 1.5, HalfHeight: .1}
	b := CapsuleGeometryPrimitiveIEEELab{Center: Vec3{X: .02, Y: 1.89, Z: .05}, Axis: Vec3{Z: 1}, Radius: .4, HalfHeight: .2}
	for _, tc := range []struct {
		single bool
		motion CapsulePairMotionFrameLab
		change func(*CapsuleGeometryPrimitiveIEEELab)
	}{
		{},
		{single: true, motion: CapsulePairMotionFrameLab{Linear34: Vec3{X: 1}}},
		{single: true, change: func(q *CapsuleGeometryPrimitiveIEEELab) { q.Radius = 1 }},
		{single: true, change: func(q *CapsuleGeometryPrimitiveIEEELab) { q.HalfHeight = .2 }},
		{single: true, motion: CapsulePairMotionFrameLab{Angular40: Vec3{Z: float32(math.NaN())}}},
	} {
		q := a
		if tc.change != nil {
			tc.change(&q)
		}
		p, err := ProveOriginalSpawnCapsuleRejectionIEEELab(q, b, tc.motion, CapsulePairMotionFrameLab{}, tc.single)
		if !errors.Is(err, ErrSpawnCapsuleRejectionUnqualifiedLab) || p != (SpawnCapsuleRejectionProofLab{}) {
			t.Fatal(p, err)
		}
	}
}

func TestSpawnCapsuleRejectionStillComposesEndpointImprovementLab(t *testing.T) {
	// Reused REA019 project_admission.py, method and full trace recorded in
	// capsule-caller-210/endpoint-improvement-derived.v1.json. The initial
	// core time3f847adc00000000 is NOT the composed result below.
	a := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{Z: 1}, Radius: 1.5, HalfHeight: .1}
	b := CapsuleGeometryPrimitiveIEEELab{Center: Vec3{X: .0001, Y: 1.89, Z: .05}, Axis: Vec3{Z: 1}, Radius: .4, HalfHeight: .2}
	p, err := ProveOriginalSpawnCapsuleRejectionIEEELab(a, b, CapsulePairMotionFrameLab{}, CapsulePairMotionFrameLab{}, true)
	if err != nil || p.EAX != 1 || math.Float64bits(p.Time) != 0x3f847ae3a519ea00 || math.Float32bits(p.Direction.X) != 0xb85debbc || math.Float32bits(p.Direction.Y) != 0xbf800000 || math.Float32bits(p.Direction.Z) != 0x80000000 {
		t.Fatal("core result bypassed endpoint selection", p, err)
	}
}
