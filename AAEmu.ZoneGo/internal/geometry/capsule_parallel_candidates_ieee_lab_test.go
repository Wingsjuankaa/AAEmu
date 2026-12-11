package geometry

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strconv"
	"testing"
)

func TestParallelCapsuleCandidatesMatchSourceWordsLab(t *testing.T) {
	raw, err := os.ReadFile("testdata/capsule-parallel-015.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	type primitive struct {
		C, Axis [3]float32
		R, H    float32
	}
	var fixture struct {
		Cases []struct {
			Name       string
			A, B       primitive
			EAX, Count int
			PointsBits [][3]string `json:"points_bits"`
			First      [3]string   `json:"first_point_bits"`
			Normal     [3]string   `json:"last_normal_bits"`
			Feature    string      `json:"feature_dword"`
		}
	}
	if err = json.Unmarshal(raw, &fixture); err != nil || len(fixture.Cases) != 11 {
		t.Fatal("source fixture", err)
	}
	makePrimitive := func(p primitive) CapsuleGeometryPrimitiveIEEELab {
		return CapsuleGeometryPrimitiveIEEELab{Center: Vec3{p.C[0], p.C[1], p.C[2]}, Axis: Vec3{p.Axis[0], p.Axis[1], p.Axis[2]}, Radius: p.R, HalfHeight: p.H}
	}
	bits := func(s string) uint32 {
		n, e := strconv.ParseUint(s, 0, 32)
		if e != nil {
			t.Fatal(e)
		}
		return uint32(n)
	}
	check := func(t *testing.T, v Vec3, expected [3]string) {
		t.Helper()
		for i, x := range [3]float32{v.X, v.Y, v.Z} {
			if math.Float32bits(x) != bits(expected[i]) {
				t.Fatalf("word%d:got%08x want%s", i, math.Float32bits(x), expected[i])
			}
		}
	}
	for _, c := range fixture.Cases {
		t.Run(c.Name, func(t *testing.T) {
			result, err := ParallelCapsuleCandidatesIEEELab(makePrimitive(c.A), makePrimitive(c.B))
			if err != nil || result.CandidateCount != c.Count || (result.CandidateCount > 0) != (c.EAX != 0) {
				t.Fatal(result, err)
			}
			if c.Count == 0 {
				return
			} // Native miss only qualifies count; no other outputs.
			for i := 0; i < c.Count; i++ {
				check(t, result.Candidates[i], c.PointsBits[i])
			}
			check(t, result.Points[0], c.First)
			check(t, result.Points[1], c.First)
			check(t, result.Normal, c.Normal)
			if result.FeatureRaw != bits(c.Feature) {
				t.Fatal("feature word", result.FeatureRaw)
			}
		})
	}
}

func TestParallelCapsuleContactExistsWithoutCenterContainmentLab(t *testing.T) {
	a := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{0, 0, 1}, Radius: 1, HalfHeight: 1}
	b := a
	b.Center.X = 1.7
	for _, pair := range [2][2]CapsuleGeometryPrimitiveIEEELab{{a, b}, {b, a}} {
		inside, err := pair[0].PointInsideStatus(pair[1].ReferencePoint())
		if err != nil || inside != 0 {
			t.Fatal("case no longer distinguishes contact and containment", inside, err)
		}
	}
	result, err := ParallelCapsuleCandidatesIEEELab(a, b)
	if err != nil || result.CandidateCount != 4 {
		t.Fatal("contact missed by center tests", result, err)
	}
}

func TestParallelCapsuleUnsupportedNeverBecomesMissLab(t *testing.T) {
	base := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{0, 0, 1}, Radius: 1, HalfHeight: 1}
	for _, mutate := range []func(*CapsuleGeometryPrimitiveIEEELab){
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Axis.X = .1 },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Axis.Z = -1 },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Axis.X = math.Float32frombits(0x80000000) },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Radius = 0 },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.HalfHeight = -1 },
	} {
		bad := base
		mutate(&bad)
		if _, err := ParallelCapsuleCandidatesIEEELab(base, bad); !errors.Is(err, ErrCapsuleParallelCandidateProfileLab) {
			t.Fatal("unsupported geometry became a usable miss", err)
		}
	}
	for _, mutate := range []func(*CapsuleGeometryPrimitiveIEEELab){
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Center.X = float32(math.NaN()) },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Radius = math.MaxFloat32 },
		func(p *CapsuleGeometryPrimitiveIEEELab) { p.Center.Z = math.MaxFloat32 },
	} {
		bad := base
		mutate(&bad)
		if _, err := ParallelCapsuleCandidatesIEEELab(base, bad); !errors.Is(err, ErrCapsulePointIEEENonfiniteLab) {
			t.Fatal("nonfinite operation became a usable miss", err)
		}
	}
}
