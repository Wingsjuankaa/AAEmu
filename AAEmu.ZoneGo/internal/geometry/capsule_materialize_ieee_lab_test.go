package geometry

import (
	"encoding/json"
	"errors"
	"math"
	"os"
	"strconv"
	"testing"
)

func TestCapsuleMaterializerMatchesOriginalWordsLab(t *testing.T) {
	var fixture struct {
		Authority string
		Vectors   []struct {
			Name   string
			Geom   []string `json:"geom_30_to_4c_f32_bits"`
			Frame  []string `json:"frame_0_to_30_f32_bits"`
			Output []string `json:"output_primitive_0_to_1c_f32_bits"`
		}
	}
	data, err := os.ReadFile("testdata/capsule-materializer-020.v1.json")
	if err != nil {
		t.Fatal(err)
	}
	if err = json.Unmarshal(data, &fixture); err != nil || len(fixture.Vectors) != 14 || fixture.Authority == "" {
		t.Fatal(err, len(fixture.Vectors))
	}
	for _, tc := range fixture.Vectors {
		t.Run(tc.Name, func(t *testing.T) {
			if len(tc.Geom) != 8 || len(tc.Frame) != 13 || len(tc.Output) != 8 {
				t.Fatal("source layout changed")
			}
			f := func(s string) float32 {
				n, e := strconv.ParseUint(s, 0, 32)
				if e != nil {
					t.Fatal(e)
				}
				return math.Float32frombits(uint32(n))
			}
			p := CapsuleGeometryPrimitiveIEEELab{Center: Vec3{X: f(tc.Geom[0]), Y: f(tc.Geom[1]), Z: f(tc.Geom[2])}, Axis: Vec3{X: f(tc.Geom[3]), Y: f(tc.Geom[4]), Z: f(tc.Geom[5])}, Radius: f(tc.Geom[6]), HalfHeight: f(tc.Geom[7])}
			frame := PhysicalFrameIEEE{Position: Vec3{X: f(tc.Frame[0]), Y: f(tc.Frame[1]), Z: f(tc.Frame[2])}, Scale: f(tc.Frame[12])}
			for i := range frame.Basis {
				frame.Basis[i] = f(tc.Frame[3+i])
			}
			beforeP, beforeFrame := p, frame
			r, err := MaterializeCapsulePrimitiveIEEELab(p, frame)
			if err != nil {
				t.Fatal(err)
			}
			got := [8]float32{r.Center.X, r.Center.Y, r.Center.Z, r.Axis.X, r.Axis.Y, r.Axis.Z, r.Radius, r.HalfHeight}
			for i, v := range got {
				if math.Float32bits(v) != math.Float32bits(f(tc.Output[i])) {
					t.Fatalf("word%d %08x != %s", i, math.Float32bits(v), tc.Output[i])
				}
			}
			if p != beforeP || frame != beforeFrame {
				t.Fatal("shared prototype/frame mutated")
			}
		})
	}
}

func TestCapsuleMaterializerExecutedOverflowNeverBecomesZeroScaleResultLab(t *testing.T) {
	p := CapsuleGeometryPrimitiveIEEELab{Center: Vec3{X: math.MaxFloat32}, Axis: Vec3{Z: 1}, Radius: 1, HalfHeight: 1}
	frame := PhysicalFrameIEEE{Basis: [9]float32{2, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: 0}
	if r, err := MaterializeCapsulePrimitiveIEEELab(p, frame); !errors.Is(err, ErrCapsuleMaterializeIEEENonfiniteLab) || r != (CapsuleGeometryPrimitiveIEEELab{}) {
		t.Fatal("zero scale skipped earlier overflow", r, err)
	}
	frame.Basis[0] = float32(math.NaN())
	if _, err := MaterializeCapsulePrimitiveIEEELab(p, frame); !errors.Is(err, ErrCapsuleMaterializeIEEENonfiniteLab) {
		t.Fatal(err)
	}
}

func TestCapsuleMaterializerDoesNotValidateDownstreamCapsuleLab(t *testing.T) {
	p := CapsuleGeometryPrimitiveIEEELab{Axis: Vec3{Z: 1}, Radius: 1, HalfHeight: 1}
	r, err := MaterializeCapsulePrimitiveIEEELab(p, PhysicalFrameIEEE{Basis: [9]float32{1, 0, 0, 0, 1, 0, 0, 0, 1}, Scale: -1})
	if err != nil || r.Radius != -1 || r.HalfHeight != -1 || r.Axis != (Vec3{Z: 1}) {
		t.Fatal(r, err)
	}
	if _, err := ParallelCapsuleCandidatesIEEELab(p, r); !errors.Is(err, ErrCapsuleParallelCandidateProfileLab) {
		t.Fatal("negative scaled dimensions became a usable miss", err)
	}
}
