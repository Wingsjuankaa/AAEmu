package geometry

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strconv"
	"testing"
)

func TestLateralCapsuleUnprojectionAndContactMatchSourceWordsLab(t *testing.T) {
	checkCapsuleContactSourceFixtureLab(t, "testdata/capsule-lateral-017.v1.json", 18)
}

func TestLateralCapsuleIndependentCentersMatchSourceWordsLab(t *testing.T) {
	checkCapsuleContactSourceFixtureLab(t, "testdata/capsule-independent-018.v1.json", 14)
}

func checkCapsuleContactSourceFixtureLab(t *testing.T, path string, count int) {
	t.Helper()
	type capInput struct {
		C, A [3]float32
		R, H float32
	}
	var fixture struct {
		Authority string
		Vectors   []struct {
			Name          string
			A, B          capInput
			CandidateGate struct{ Count int } `json:"candidate_gate"`
			Derived       struct {
				Return      *int
				T           string   `json:"t64_bits"`
				Point       []string `json:"point_bits"`
				Normal      []string `json:"normal_bits"`
				Direction   []string `json:"Udir_bits"`
				Features    [2]uint32
				FinalNormal []string `json:"final_wrapper_normal_bits"`
			}
			Contact struct{ Return *int } `json:"conditional_virtual50_after_prior_gates"`
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil || len(fixture.Vectors) != count || fixture.Authority == "" {
		t.Fatal(err, len(fixture.Vectors))
	}
	parse := func(t *testing.T, s string, bits int) uint64 {
		t.Helper()
		v, err := strconv.ParseUint(s, 0, bits)
		if err != nil {
			t.Fatal(s, err)
		}
		return v
	}
	makeCap := func(c capInput) CapsuleGeometryPrimitiveIEEELab {
		return CapsuleGeometryPrimitiveIEEELab{Center: Vec3{X: c.C[0], Y: c.C[1], Z: c.C[2]}, Axis: Vec3{X: c.A[0], Y: c.A[1], Z: c.A[2]}, Radius: c.R, HalfHeight: c.H}
	}
	checkVec := func(t *testing.T, v Vec3, words []string) {
		t.Helper()
		if len(words) != 3 {
			t.Fatal(words)
		}
		got := [3]uint32{math.Float32bits(v.X), math.Float32bits(v.Y), math.Float32bits(v.Z)}
		for i := range got {
			if got[i] != uint32(parse(t, words[i], 32)) {
				t.Fatalf("word%d: %08x != %s", i, got[i], words[i])
			}
		}
	}
	for _, tc := range fixture.Vectors {
		t.Run(tc.Name, func(t *testing.T) {
			a, b := makeCap(tc.A), makeCap(tc.B)
			r, hit, err := UnprojectLateralCapsulesIEEELab(a, b)
			if tc.Derived.Return == nil {
				if !errors.Is(err, ErrCapsuleLateralUnprojectionProfileLab) || hit {
					t.Fatal("surviving core became a miss", r, hit, err)
				}
			} else if err != nil || hit != (*tc.Derived.Return != 0) || math.Float64bits(r.Distance) != parse(t, tc.Derived.T, 64) {
				t.Fatal(r, hit, err, tc.Derived.T)
			}
			if hit {
				checkVec(t, r.Point, tc.Derived.Point)
				checkVec(t, r.Normal, tc.Derived.Normal)
				checkVec(t, r.Direction, tc.Derived.Direction)
				if r.Features != tc.Derived.Features {
					t.Fatal(r.Features, tc.Derived.Features)
				}
			}
			candidates, err := ParallelCapsuleCandidatesIEEELab(a, b)
			if err != nil || candidates.CandidateCount != tc.CandidateGate.Count {
				t.Fatal(candidates, err)
			}
			r, hit, err = StaticLateralCapsuleContactIEEELab(a, b, CapsulePairMotionFrameLab{}, CapsulePairMotionFrameLab{})
			if tc.Contact.Return == nil {
				if !errors.Is(err, ErrCapsuleLateralUnprojectionProfileLab) || hit {
					t.Fatal("unqualified postprocess became usable", r, hit, err)
				}
			} else if err != nil || hit != (*tc.Contact.Return != 0) {
				t.Fatal(r, hit, err, tc.Contact)
			}
			if hit {
				if math.Float64bits(r.Distance) != parse(t, tc.Derived.T, 64) {
					t.Fatal(r.Distance)
				}
				checkVec(t, r.Point, tc.Derived.Point)
				checkVec(t, r.Normal, tc.Derived.FinalNormal)
				checkVec(t, r.Direction, tc.Derived.Direction)
			}
		})
	}
}

func TestLateralCapsuleUnsupportedOrMovingNeverBecomesMissLab(t *testing.T) {
	a := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{Z: 1}, Radius: 1, HalfHeight: 1}
	b := a
	b.Center.X = 1.7
	for _, change := range []func(*CapsuleGeometryPrimitiveIEEELab){
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Center = Vec3{X: .1, Y: 1.95, Z: .2} },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Center.X = 0 },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Center.X = .5 },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Axis.Y = 1 },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Radius = 0 },
	} {
		c := b
		change(&c)
		if _, hit, err := UnprojectLateralCapsulesIEEELab(a, c); err == nil || hit {
			t.Fatal("unsupported profile became usable", c, hit, err)
		}
	}
	if _, hit, err := StaticLateralCapsuleContactIEEELab(a, b, CapsulePairMotionFrameLab{Linear34: Vec3{X: 1}}, CapsulePairMotionFrameLab{}); !errors.Is(err, ErrCapsuleLateralUnprojectionProfileLab) || hit {
		t.Fatal("zero query assumed static", hit, err)
	}
	b.Radius = float32(math.NaN())
	if _, hit, err := UnprojectLateralCapsulesIEEELab(a, b); !errors.Is(err, ErrCapsuleLateralUnprojectionNonfiniteLab) || hit {
		t.Fatal(hit, err)
	}
}
